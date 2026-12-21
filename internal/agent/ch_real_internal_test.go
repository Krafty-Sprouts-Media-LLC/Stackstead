package agent

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// chPart is a ClickHouse part started as Stackstead starts it (#715).
type chPart struct {
	d    *docker.Driver
	r    *Reconciler
	name string // the container
	host string // its name on the network
	net  string
	part proto.DesiredService
	app  proto.DesiredService
}

// chImage is the real image to run, or the test is skipped: it needs
// Docker and pulls the image, so it runs only when asked:
//
//	STACKSTEAD_CLICKHOUSE_IMAGE=clickhouse/clickhouse-server:26.8 go test ./internal/agent -run TestClickHouseManagedReal -v
func chImage(t *testing.T) string {
	t.Helper()
	image := os.Getenv("STACKSTEAD_CLICKHOUSE_IMAGE")
	switch {
	case image == "":
		t.Skip("set STACKSTEAD_CLICKHOUSE_IMAGE to run against the real image")
	case runtime.GOOS != "linux":
		t.Skip("real databases run on Linux")
	}
	return image
}

func startCHPart(t *testing.T, image string) *chPart {
	t.Helper()
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	stamp := strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	p := &chPart{d: d, name: "ss-ch-" + stamp, host: "events", net: "ss-ch-net-" + stamp}
	if err := d.EnsureNetwork(ctx, p.net, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveNetwork(context.Background(), p.net) })
	p.part = proto.DesiredService{ID: "db-" + stamp, Name: p.name, Image: image, Network: p.net, Aliases: []string{p.host},
		MemoryBytes: 1 << 30, Env: map[string]string{}}
	// The part's own variables, placed as a deploy places them.
	if err := databases.ClickHouseVariables(databases.Password(), func(n, v string, m variables.Meta) error {
		if m.AsFile != "" {
			p.part.Files = append(p.part.Files, proto.File{Path: m.AsFile, Content: []byte(v), Mode: 0o444})
		} else {
			p.part.Env[n] = v
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	id, err := d.Start(ctx, p.part, p.name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveWithVolumes(context.Background(), id) })
	p.app = proto.DesiredService{ID: "app-" + stamp, Name: "events-web", Network: p.net}
	if p.r, err = NewReconciler(d, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	p.r.desired.Services = []proto.DesiredService{p.part, p.app}
	hc := proto.HealthCheck{Kind: "exec", Command: proto.ClickHouseHealth, Timeout: 5 * time.Second}
	if err := d.Health(ctx, id, hc, 4*time.Minute); err != nil {
		var logs bytes.Buffer
		ch, _ := d.LogsTail(ctx, id, 30)
		for l := range ch {
			logs.WriteString(l.Text + "\n")
		}
		t.Fatalf("%s never became healthy: %v\n%s", image, err, logs.String())
	}
	return p
}

// owner runs a query as Stackstead's owner, signed in by the client file.
func (p *chPart) owner(t *testing.T, q string) string {
	t.Helper()
	var out bytes.Buffer
	if se, err := p.d.ExecIn(context.Background(), p.name, chClient("-q", q), nil, &out); err != nil {
		t.Fatalf("as the owner %q: %v %s", q, err, se)
	}
	return strings.TrimSpace(out.String())
}

// from signs in from a short-lived container on the part's network, as an
// app would, and runs q.
func (p *chPart) from(t *testing.T, user, pw, q string) (string, int) {
	t.Helper()
	probe := proto.DesiredService{ID: p.app.ID, Name: "events-web-it", Network: p.net, MemoryBytes: 256 << 20}
	cmd := []string{"clickhouse-client", "-h", p.host, "--user", user, "--password", pw, "-q", q}
	out, code, err := p.d.Exec(context.Background(), p.part.Image, probe, cmd, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out), code
}

func (p *chPart) userJob(op, user, pw string, dbs ...string) proto.JobResult {
	return p.r.dbUser(context.Background(), proto.Job{ID: "j", Kind: proto.JobDBUser, DBUser: &proto.DBUserJob{
		Database: proto.DBRef{ServiceID: p.part.ID, Engine: proto.EngineClickHouse}, Op: op, User: user, Password: pw,
		AppID: p.app.ID, Host: p.host, Databases: dbs}})
}

// TestClickHouseManagedReal: a ClickHouse part started as Stackstead starts
// it. The default user is gone; the helper makes an app's user and
// database, a name used is said as taken, the user sees only its own
// database; a backup counts each table's rows; a restore into a fresh copy
// makes the user again with the same rows, and merges run again after it;
// drop removes the user and keeps its data.
func TestClickHouseManagedReal(t *testing.T) {
	image := chImage(t)
	p := startCHPart(t, image)
	if out, code := p.from(t, "default", "", "SELECT 1"); code == 0 {
		t.Fatalf("the default user signs in: %s", out)
	}
	if got := p.owner(t, "SELECT value FROM system.server_settings WHERE name = 'max_server_memory_usage_to_ram_ratio'"); got != "0.8" {
		t.Fatalf("the settings file was not read: ratio %s", got)
	}
	pw := databases.Password()
	if res := p.userJob(proto.DBUserMake, "events_web", pw, "events_web"); !res.OK {
		t.Fatalf("make: %s", res.Message)
	}
	if res := p.userJob(proto.DBUserMake, "events_web", databases.Password(), "events_web"); res.OK || res.DBUser == nil || !res.DBUser.Taken {
		t.Fatalf("a name used = %+v", res)
	}
	if res := p.userJob(proto.DBUserProve, "events_web", pw, "events_web"); !res.OK {
		t.Fatalf("prove: %s", res.Message)
	}
	// What an app makes, as the app's own user.
	for _, q := range []string{
		"CREATE TABLE events_web.visits (d Date, n UInt32) ENGINE = MergeTree ORDER BY d",
		// A view's inner table is named .inner_id.…, escaped in the backup.
		"CREATE MATERIALIZED VIEW events_web.by_day ENGINE = SummingMergeTree ORDER BY d AS SELECT d, count() AS c FROM events_web.visits GROUP BY d",
		"CREATE VIEW events_web.recent AS SELECT * FROM events_web.visits WHERE d > today() - 7",
		"CREATE TABLE events_web.empty (n UInt8) ENGINE = MergeTree ORDER BY n",
		"CREATE TABLE events_web.mem (n UInt8) ENGINE = Memory",
		"INSERT INTO events_web.mem VALUES (1), (2), (3)",
		"INSERT INTO events_web.visits SELECT today() - number % 30, number FROM numbers(100000)",
		"CREATE TABLE events_web.pages (p String) ENGINE = MergeTree ORDER BY p",
		"INSERT INTO events_web.pages VALUES ('/'), ('/about')",
	} {
		if out, code := p.from(t, "events_web", pw, q); code != 0 {
			t.Fatalf("%q: %s", q, out)
		}
	}
	if out, _ := p.from(t, "events_web", pw, "SHOW DATABASES"); strings.Contains(out, "system\n") && strings.Contains(out, "default") {
		t.Logf("databases the app's user sees: %q", out)
	}
	p.owner(t, "CREATE DATABASE other")
	if out, code := p.from(t, "events_web", pw, "CREATE TABLE other.x (n UInt8) ENGINE = Memory"); code == 0 {
		t.Fatalf("the app's user wrote into another database: %s", out)
	}

	repo := newMySQLRepo(t, p.r)
	if res := repo.job(p.r, proto.JobStorageCheck, proto.BackupJob{}); !res.OK {
		t.Fatalf("storage check: %s", res.Message)
	}
	ref := proto.DBRef{ServiceID: p.part.ID, Engine: proto.EngineClickHouse}
	res := repo.job(p.r, proto.JobBackup, proto.BackupJob{Parts: []string{"database"}, Database: &ref, Tags: []string{"service:ch"}})
	if !res.OK {
		t.Fatalf("backup: %s", res.Message)
	}
	// Each table's rows; one the backup holds no count of shows as "?".
	rows := func(s *proto.BackupSaved, counted bool) string {
		var b strings.Builder
		for _, r := range s.Rows {
			if r.Database != "events_web" {
				continue
			}
			name := r.Table
			if strings.HasPrefix(name, ".inner") {
				name = ".inner"
			}
			if counted && !r.Counted {
				fmt.Fprintf(&b, "%s=? ", name)
			} else {
				fmt.Fprintf(&b, "%s=%d ", name, r.Rows)
			}
		}
		return b.String()
	}
	saved := res.Backup.Saved
	// A view's rows are under its own name in the backup.
	inner := p.owner(t, "SELECT sum(rows) FROM system.parts WHERE database = 'events_web' AND table LIKE '.inner%' AND active")
	if want := "by_day=" + inner + " empty=0 mem=? pages=2 recent=0 visits=100000 "; saved == nil || rows(saved, true) != want {
		t.Fatalf("the backup counted %s, want %s", rows(saved, true), want)
	}
	if out := p.owner(t, "SELECT count() FROM system.tables WHERE database = 'events_web'"); out != "7" {
		t.Fatalf("tables after the backup: %s", out)
	}
	snap := res.Backup.SnapshotIDs["database"]

	// Into a fresh copy, with the app's user made again.
	c := startCHPart(t, image)
	c.r.Restic, c.r.StateDir = p.r.Restic, p.r.StateDir
	c.r.DiskFree = roomEnough
	users := []proto.MySQLUser{{Name: "events_web", Password: pw, Databases: []string{"events_web"}}}
	rr := repo.job(c.r, proto.JobBackupRestore, proto.BackupJob{SnapshotID: snap,
		Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: c.part.ID, Engine: proto.EngineClickHouse}, Users: users}})
	if !rr.OK {
		t.Fatalf("restore: %s", rr.Message)
	}
	// The same tables and rows. A Memory table is there; its rows are not
	// compared: it loses them at every restart, and RESTORE does not load them.
	if got, want := regexp.MustCompile(`mem=\d+`).ReplaceAllString(rows(rr.Backup.Saved, false), "mem=?"), rows(saved, true); got != want {
		t.Fatalf("restored %s, backed up %s", got, want)
	}
	if out, code := c.from(t, "events_web", pw, "SELECT count(), sum(n) FROM events_web.visits"); code != 0 || out != "100000\t4999950000" {
		t.Fatalf("the app's user after the restore: %q (%d)", out, code)
	}
	// Merges run again: an OPTIMIZE FINAL merges the restored parts.
	c.owner(t, "INSERT INTO events_web.pages VALUES ('/x')")
	c.owner(t, "OPTIMIZE TABLE events_web.pages FINAL")
	if n := c.owner(t, "SELECT count() FROM system.parts WHERE database = 'events_web' AND table = 'pages' AND active"); n != "1" {
		t.Fatalf("parts of pages after OPTIMIZE FINAL = %s: merges did not run again", n)
	}

	// Drop removes the user and keeps its data.
	if res := p.userJob(proto.DBUserDrop, "events_web", ""); !res.OK {
		t.Fatalf("drop: %s", res.Message)
	}
	if out, code := p.from(t, "events_web", pw, "SELECT 1"); code == 0 {
		t.Fatalf("the dropped user still signs in: %s", out)
	}
	if n := p.owner(t, "SELECT count() FROM events_web.visits"); n != "100000" {
		t.Fatalf("rows after the drop: %s", n)
	}
	// Ensure puts it back.
	if res := p.userJob(proto.DBUserEnsure, "events_web", pw, "events_web"); !res.OK {
		t.Fatalf("ensure: %s", res.Message)
	}
	if out, code := p.from(t, "events_web", pw, "SELECT count() FROM events_web.pages"); code != 0 || out != "2" {
		t.Fatalf("after ensure: %q (%d)", out, code)
	}
}
