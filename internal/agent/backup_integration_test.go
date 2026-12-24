// A real backup: restic in its pinned image, an S3 bucket (rclone serve s3), a volume with
// files and a PostgreSQL database with a table. It needs Docker on Linux
// (make test-docker PKGS=./internal/agent/).
package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// realWorld is a reconciler on the real Docker with an S3 repository.
type realWorld struct {
	d       *docker.Driver
	r       *agent.Reconciler
	repo    proto.Repo
	wrapped []byte
	key     []byte
}

func newRealWorld(t *testing.T) *realWorld {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("real backups run on Linux (make test-docker PKGS=./internal/agent/)")
	}
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	s3, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			// rclone serves a folder as an S3-compatible bucket store.
			Image:        "rclone/rclone:1.75.2",
			Entrypoint:   []string{"sh", "-c", "mkdir -p /data/backups && exec rclone serve s3 --addr :9000 --auth-key stackstead,stackstead-secret /data"},
			ExposedPorts: []string{"9000/tcp"},
			WaitingFor:   wait.ForListeningPort("9000/tcp").WithStartupTimeout(time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s3.Terminate(context.Background()) })
	ip, err := s3.ContainerIP(ctx) // restic reaches it over Docker's default network
	if err != nil {
		t.Fatal(err)
	}
	r, err := agent.NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.Restic = &agent.Restic{Driver: d}
	priv, err := agent.LoadOrCreateBackupKey(r.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{0x33}, 32)
	w, _ := keywrap.Wrap(priv.PublicKey(), key)
	return &realWorld{d: d, r: r, key: key, wrapped: w,
		repo: proto.Repo{URL: "s3:http://" + ip + ":9000/backups/stackstead/ws1", Region: "us-east-1", AccessKeyID: "stackstead", SecretKey: "stackstead-secret"}}
}

func (w *realWorld) job(t *testing.T, kind proto.JobKind, b proto.BackupJob) proto.JobResult {
	t.Helper()
	b.Repo, b.Wrapped = w.repo, w.wrapped
	return w.r.RunJobWith(context.Background(), proto.Job{ID: "it-" + string(kind), Kind: kind, Backup: &b, Timeout: 5 * time.Minute}, nil)
}

// startPostgres runs a PostgreSQL container as the database service db-it
// with one table of three rows.
func startPostgres(t *testing.T, d *docker.Driver, id, name string) {
	t.Helper()
	ctx := context.Background()
	if err := d.Pull(ctx, "postgres:18-alpine", nil); err != nil {
		t.Fatal(err)
	}
	cid, err := d.Start(ctx, proto.DesiredService{ID: id, Name: name, Image: "postgres:18-alpine",
		Env: map[string]string{"POSTGRES_USER": "app", "POSTGRES_DB": "app", "POSTGRES_HOST_AUTH_METHOD": "trust"}}, name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveWithVolumes(context.Background(), cid) })
	deadline := time.Now().Add(90 * time.Second)
	for {
		_, err := d.ExecIn(ctx, name, []string{"psql", "-U", "app", "-d", "app", "-c", "select 1"}, nil, io.Discard)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("PostgreSQL did not start: %v", err)
		}
		time.Sleep(time.Second)
	}
}

func psql(t *testing.T, d *docker.Driver, name, sql string) string {
	t.Helper()
	var out bytes.Buffer
	if stderr, err := d.ExecIn(context.Background(), name, []string{"psql", "-U", "app", "-d", "app", "-tAc", sql}, nil, &out); err != nil {
		t.Fatalf("psql %q: %v %s", sql, err, stderr)
	}
	return strings.TrimSpace(out.String())
}

func TestBackupAgainstS3(t *testing.T) {
	w := newRealWorld(t)
	ctx := context.Background()
	vol := "ss-vol-it-" + time.Now().Format("150405")
	if err := w.d.EnsureVolume(ctx, vol, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.d.RemoveVolume(context.Background(), vol) })
	fill := docker.OneShot{Image: "busybox:1.37", Cmd: []string{"sh", "-c", "echo hello > /v/a.txt && echo sqlite > /v/app.db"},
		Mounts: []docker.Mount{{Volume: vol, Target: "/v"}}}
	if err := w.d.Pull(ctx, "busybox:1.37", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := w.d.RunOnce(ctx, fill, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	startPostgres(t, w.d, "db-it", "ss-db-it")
	psql(t, w.d, "ss-db-it", "create table orders (id int); insert into orders values (1), (2), (3)")

	if res := w.job(t, proto.JobStorageCheck, proto.BackupJob{}); !res.OK {
		t.Fatalf("storage check: %s", res.Message)
	}
	res := w.job(t, proto.JobBackup, proto.BackupJob{
		Parts: []string{"volumes", "database", "settings"}, Volumes: []string{vol},
		Database: &proto.DBRef{ServiceID: "db-it", Engine: "postgres"}, Settings: []byte(`{"image":"shop"}`),
		Tags: []string{"service:svc-it", "run:r1"}, Keep: &proto.Retention{Daily: 7},
	})
	if !res.OK {
		t.Fatalf("backup: %s", res.Message)
	}
	if len(res.Backup.SnapshotIDs) != 3 || !res.Backup.SQLite {
		t.Fatalf("result = %+v", res.Backup)
	}
	var out bytes.Buffer
	if _, err := w.r.Restic.Run(ctx, w.repo, []byte(strings.ToLower(hexOf(w.key))), []string{"snapshots", "--json"}, nil, nil, &out); err != nil {
		t.Fatal(err)
	}
	var snaps []struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(out.Bytes(), &snaps); err != nil || len(snaps) != 3 {
		t.Fatalf("snapshots = %s (%v)", out.String(), err)
	}
	parts := map[string]bool{}
	for _, s := range snaps {
		for _, tag := range s.Tags {
			if p, ok := strings.CutPrefix(tag, "part:"); ok {
				parts[p] = true
			}
		}
	}
	if !parts["volumes"] || !parts["database"] || !parts["settings"] {
		t.Fatalf("parts = %v", parts)
	}
}

func hexOf(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, x := range b {
		out = append(out, digits[x>>4], digits[x&15])
	}
	return string(out)
}

func TestRestoreRoundTrip(t *testing.T) {
	w := newRealWorld(t)
	ctx := context.Background()
	stamp := time.Now().Format("150405")
	vol, newVol := "ss-vol-rt-"+stamp, "ss-vol-rt-"+stamp+"-r1"
	if err := w.d.EnsureVolume(ctx, vol, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = w.d.RemoveVolume(context.Background(), vol)
		_ = w.d.RemoveVolume(context.Background(), newVol)
	})
	if err := w.d.Pull(ctx, "busybox:1.37", nil); err != nil {
		t.Fatal(err)
	}
	fill := docker.OneShot{Image: "busybox:1.37", Cmd: []string{"sh", "-c", "mkdir -p /v/up && echo hello > /v/up/a.txt"},
		Mounts: []docker.Mount{{Volume: vol, Target: "/v"}}}
	if _, err := w.d.RunOnce(ctx, fill, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	startPostgres(t, w.d, "db-rt", "ss-db-rt-"+stamp)
	psql(t, w.d, "ss-db-rt-"+stamp, "create table orders (id int); insert into orders values (1), (2), (3)")
	// A table outside public counts on both sides of the restore test (#603).
	psql(t, w.d, "ss-db-rt-"+stamp, "create schema billing; create table billing.invoices (id int); insert into billing.invoices values (1)")
	if res := w.job(t, proto.JobStorageCheck, proto.BackupJob{}); !res.OK {
		t.Fatalf("storage check: %s", res.Message)
	}
	res := w.job(t, proto.JobBackup, proto.BackupJob{Parts: []string{"volumes", "database", "settings"}, Volumes: []string{vol},
		Database: &proto.DBRef{ServiceID: "db-rt", Engine: "postgres"}, Settings: []byte(`{"image":"shop"}`), Tags: []string{"service:svc-rt"}})
	if !res.OK {
		t.Fatalf("backup: %s", res.Message)
	}
	snaps := res.Backup.SnapshotIDs

	// Files into a new volume; the live one is untouched.
	if r := w.job(t, proto.JobBackupRestore, proto.BackupJob{SnapshotID: snaps["volumes"],
		Into: &proto.RestoreTarget{Volumes: map[string]string{vol: newVol}}}); !r.OK {
		t.Fatalf("restore files: %s", r.Message)
	}
	var out bytes.Buffer
	read := docker.OneShot{Image: "busybox:1.37", Cmd: []string{"cat", "/n/up/a.txt"}, Mounts: []docker.Mount{{Volume: newVol, Target: "/n"}}}
	if _, err := w.d.RunOnce(ctx, read, nil, &out); err != nil || strings.TrimSpace(out.String()) != "hello" {
		t.Fatalf("restored file = %q, %v", out.String(), err)
	}

	// The database into a fresh copy.
	startPostgres(t, w.d, "db-rt-copy", "ss-db-rt-copy-"+stamp)
	r := w.job(t, proto.JobBackupRestore, proto.BackupJob{SnapshotID: snaps["database"],
		Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: "db-rt-copy", Engine: "postgres"}}})
	want := []proto.Count{{Name: "billing.invoices", N: 1}, {Name: "orders", N: 3}}
	if !r.OK || !slices.Equal(r.Backup.Tables, want) || r.Backup.Saved == nil || r.Backup.Saved.Tables != 2 {
		t.Fatalf("restore database: %+v", r)
	}
	if got := psql(t, w.d, "ss-db-rt-copy-"+stamp, "select count(*) from orders"); got != "3" {
		t.Fatalf("rows in the copy = %q", got)
	}

	// The settings read back.
	if r := w.job(t, proto.JobBackupRestore, proto.BackupJob{SnapshotID: snaps["settings"], Parts: []string{"settings"}}); !r.OK || string(r.Backup.Settings) != `{"image":"shop"}` {
		t.Fatalf("settings: %+v", r)
	}
}

// #808: an app whose tables belong to its own role works after a restore.
// The copy gets the role (with its password, read from the live database
// beside it) and the role still owns its tables and keeps its grants. With
// no live database to read from (a deleted app), the roles are made
// without a login, and the owners are still kept.
func TestRestoreKeepsTheAppsOwnRoles(t *testing.T) {
	w := newRealWorld(t)
	stamp := time.Now().Format("150405")
	live := "ss-db-roles-" + stamp
	startPostgres(t, w.d, "db-roles", live)
	psql(t, w.d, live, `create role owner1 login password 'pw1';
		create role reader nologin;
		create role "Mixed Case" nologin;
		grant owner1 to app;
		create schema shop authorization owner1;
		create table shop.items (id int); insert into shop.items values (1), (2);
		alter table shop.items owner to owner1;
		grant select on shop.items to reader;
		create table plain (id int); alter table plain owner to "Mixed Case"`)
	if res := w.job(t, proto.JobStorageCheck, proto.BackupJob{}); !res.OK {
		t.Fatalf("storage check: %s", res.Message)
	}
	res := w.job(t, proto.JobBackup, proto.BackupJob{Parts: []string{"database"},
		Database: &proto.DBRef{ServiceID: "db-roles", Engine: "postgres"}, Tags: []string{"service:svc-roles"}})
	if !res.OK {
		t.Fatalf("backup: %s", res.Message)
	}
	snap := res.Backup.SnapshotIDs["database"]
	owners := `select string_agg(tablename || '=' || tableowner, ',' order by tablename) from pg_tables where schemaname in ('public', 'shop')`

	for _, c := range []struct {
		name   string
		source *proto.DBRef
		login  string // owner1's login and password, as the copy has them
	}{
		{"beside the live database", &proto.DBRef{ServiceID: "db-roles", Engine: "postgres"}, "true|true"},
		{"with no live database", nil, "false|false"},
	} {
		t.Run(c.name, func(t *testing.T) {
			copyName := live + "-copy" + map[bool]string{true: "a", false: "b"}[c.source != nil]
			copyID := "db-roles-copy" + map[bool]string{true: "a", false: "b"}[c.source != nil]
			startPostgres(t, w.d, copyID, copyName)
			r := w.job(t, proto.JobBackupRestore, proto.BackupJob{SnapshotID: snap, Database: c.source,
				Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: copyID, Engine: "postgres"}}})
			if !r.OK {
				t.Fatalf("restore: %s", r.Message)
			}
			if got := psql(t, w.d, copyName, owners); got != "items=owner1,plain=Mixed Case" {
				t.Fatalf("owners in the copy = %q", got)
			}
			if got := psql(t, w.d, copyName, `select has_table_privilege('reader', 'shop.items', 'select')`); got != "t" {
				t.Fatalf("reader's grant in the copy = %q", got)
			}
			if got := psql(t, w.d, copyName, `select rolcanlogin || '|' || (rolpassword is not null) from pg_authid where rolname = 'owner1'`); got != c.login {
				t.Fatalf("owner1 in the copy = %q, want %q", got, c.login)
			}
			if got := psql(t, w.d, copyName, `select count(*) from shop.items`); got != "2" {
				t.Fatalf("rows = %q", got)
			}
		})
	}
}

// #546: a move's last copy restores over the copy's volume: changed files
// come back as backed up, and files the backup lacks are removed.
func TestRestoreOverACopyAgainstS3(t *testing.T) {
	w := newRealWorld(t)
	ctx := context.Background()
	stamp := time.Now().Format("150405")
	vol, copyVol := "ss-vol-ov-"+stamp, "ss-vol-ov-"+stamp+"-r1"
	t.Cleanup(func() {
		_ = w.d.RemoveVolume(context.Background(), vol)
		_ = w.d.RemoveVolume(context.Background(), copyVol)
	})
	if err := w.d.Pull(ctx, "busybox:1.37", nil); err != nil {
		t.Fatal(err)
	}
	run := func(v, script string) string {
		var out bytes.Buffer
		if err := w.d.EnsureVolume(ctx, v, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := w.d.RunOnce(ctx, docker.OneShot{Image: "busybox:1.37", Cmd: []string{"sh", "-c", script},
			Mounts: []docker.Mount{{Volume: v, Target: "/v"}}}, nil, &out); err != nil {
			t.Fatalf("%s: %v", script, err)
		}
		return strings.TrimSpace(out.String())
	}
	run(vol, "mkdir -p /v/up && echo new > /v/up/a.txt && echo kept > /v/b.txt")
	// The copy holds an earlier state: a changed file and one since removed.
	run(copyVol, "mkdir -p /v/up && echo old > /v/up/a.txt && echo gone > /v/up/removed.txt")
	if res := w.job(t, proto.JobStorageCheck, proto.BackupJob{}); !res.OK {
		t.Fatalf("storage check: %s", res.Message)
	}
	res := w.job(t, proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{vol}, Tags: []string{"service:svc-ov"}})
	if !res.OK {
		t.Fatalf("backup: %s", res.Message)
	}
	r := w.job(t, proto.JobBackupRestore, proto.BackupJob{SnapshotID: res.Backup.SnapshotIDs["volumes"],
		Into: &proto.RestoreTarget{Over: true, Volumes: map[string]string{vol: copyVol}}})
	if !r.OK {
		t.Fatalf("restore over: %s", r.Message)
	}
	if got := run(copyVol, "cat /v/up/a.txt /v/b.txt; ls /v/up"); got != "new\nkept\na.txt" {
		t.Fatalf("the copy after the restore over = %q", got)
	}
	if got := run(vol, "cat /v/up/a.txt"); got != "new" {
		t.Fatalf("the live volume = %q", got)
	}
}
