// Base backups and removal of a generation on the helper (Phase 9
// point-in-time, task 2): WAL-G runs beside the database, never in it, with
// its settings only in a secret file; the newest base backup is reported;
// base backups the window no longer needs are removed; a generation is
// removed whole; a job for another database's place is refused.
package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// besideDocker is the fake Docker that can also describe a container.
type besideDocker struct {
	*dbDocker
	asked []string
}

func (b *besideDocker) Beside(_ context.Context, name string) (docker.Beside, error) {
	b.asked = append(b.asked, name)
	return docker.Beside{Image: "sha256:pg18", Network: "container:abc123", Password: "pg-pass-1",
		Volumes: []docker.Mount{{Volume: "ss-vol-db-data", Target: "/var/lib/postgresql"}}}, nil
}

// walgCalls records the WAL-G commands run on the server.
type walgCalls struct {
	mu   sync.Mutex
	args [][]string
	envs [][]string
	list string
}

func (w *walgCalls) run(_ context.Context, env []string, args ...string) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.args = append(w.args, args)
	w.envs = append(w.envs, env)
	if args[0] == "backup-list" {
		return []byte(w.list), nil
	}
	return nil, nil
}

func (w *walgCalls) find(word string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, a := range w.args {
		if a[0] == word {
			return a
		}
	}
	return nil
}

const pitrPrefix = "stackstead/wal/db1/0a1b"

func newBaseWorld(t *testing.T) (*helperWorld, *besideDocker, *walgCalls) {
	t.Helper()
	h := newHelperWorld(t)
	ca := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(ca, []byte("authorities"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(agent.SetCABundles(ca))
	b := &besideDocker{dbDocker: h.d}
	h.d.execOut = func(cmd []string) (string, bool) {
		if strings.Contains(strings.Join(cmd, " "), "show data_directory") {
			return "/var/lib/postgresql/18/docker\n", true
		}
		return "", false
	}
	h.r.Driver = b
	h.r.WALG = &agent.WALG{Dir: filepath.Join(h.dir, "walg")}
	w := &walgCalls{}
	h.r.WALGRun = w.run
	return h, b, w
}

func baseList(t *testing.T, finishes ...time.Time) string {
	t.Helper()
	var list []map[string]any
	for i, f := range finishes {
		list = append(list, map[string]any{"backup_name": "base_00000001000000000000000" + string(rune('1'+i)),
			"finish_time": f.Format(time.RFC3339Nano), "compressed_size": 1000 * (i + 1)})
	}
	b, _ := json.Marshal(list)
	return string(b)
}

func TestBaseBackupBesideTheDatabase(t *testing.T) {
	h, b, w := newBaseWorld(t)
	now := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	// Listed out of order: the newest is the one just taken.
	w.list = baseList(t, now.Add(-8*24*time.Hour), now.Add(-9*24*time.Hour), now.Add(-time.Minute), now.Add(-24*time.Hour))
	res := h.job(proto.JobPITRBase, proto.BackupJob{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres", User: "app", Name: "app"},
		PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix, KeepFrom: now.Add(-7 * 24 * time.Hour)}})
	if !res.OK {
		t.Fatalf("base backup failed: %s", res.Message)
	}
	if res.Backup.Base == nil || res.Backup.Base.Name != "base_000000010000000000000003" || res.Backup.Base.Bytes != 3000 ||
		!res.Backup.Base.FinishedAt.Equal(now.Add(-time.Minute)) {
		t.Fatalf("base = %+v", res.Backup.Base)
	}
	if len(b.asked) != 1 || b.asked[0] != "ss-db-1" {
		t.Fatalf("described %v", b.asked)
	}
	calls := h.f.find("--config")
	if len(calls) != 1 {
		t.Fatalf("one-offs = %d", len(h.f.calls))
	}
	o := calls[0].o
	if o.Image != "sha256:pg18" || o.Network != "container:abc123" || !slices.Equal(o.Entrypoint, []string{"/stackstead/wal-g"}) ||
		!slices.Equal(o.Cmd, []string{"--config", "/run/stackstead/walg.json", "backup-push", "/var/lib/postgresql/18/docker"}) {
		t.Fatalf("one-off = %+v", o)
	}
	// The database's volume at the same place, and the pinned binary
	// read-only. No spool folder.
	if len(o.Mounts) != 2 || o.Mounts[0].Volume != "ss-vol-db-data" || o.Mounts[0].Target != "/var/lib/postgresql" ||
		o.Mounts[1].Bind != filepath.Join(h.dir, "walg", "wal-g") || o.Mounts[1].Target != "/stackstead/wal-g" || !o.Mounts[1].ReadOnly {
		t.Fatalf("mounts = %+v", o.Mounts)
	}
	// Secrets only in the root-only file: never the environment or command.
	// The server's certificate authorities go with them: the database's image
	// may hold none (#2227).
	if !slices.Equal(o.Env, []string{"HOME=/tmp", "SSL_CERT_FILE=/run/stackstead/ca.pem"}) {
		t.Fatalf("env = %v", o.Env)
	}
	if len(o.Files) != 2 || string(o.Files["/run/stackstead/ca.pem"]) != "authorities" {
		t.Fatalf("files = %v, authorities %q", len(o.Files), o.Files["/run/stackstead/ca.pem"])
	}
	var cfg map[string]string
	if err := json.Unmarshal(o.Files["/run/stackstead/walg.json"], &cfg); err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{
		{"PGHOST", "127.0.0.1"}, {"PGPORT", "5432"}, {"PGUSER", "app"}, {"PGDATABASE", "app"}, {"PGPASSWORD", "pg-pass-1"},
		{"AWS_SECRET_ACCESS_KEY", "s3cr3t-key"}, {"AWS_ACCESS_KEY_ID", "AKIA1"}, {"WALG_S3_PREFIX", "s3://b/" + pitrPrefix},
	} {
		if cfg[kv[0]] != kv[1] {
			t.Fatalf("%s = %q, want %q", kv[0], cfg[kv[0]], kv[1])
		}
	}
	if len(cfg["WALG_LIBSODIUM_KEY"]) != 64 || cfg["PATH"] != "" || cfg["HOME"] != "" {
		t.Fatalf("config = key %d bytes, path %q, home %q", len(cfg["WALG_LIBSODIUM_KEY"]), cfg["PATH"], cfg["HOME"])
	}
	everywhere := strings.Join(append(append(slices.Clone(o.Cmd), o.Env...), o.Entrypoint...), " ")
	if strings.Contains(everywhere, "s3cr3t-key") || strings.Contains(everywhere, cfg["WALG_LIBSODIUM_KEY"]) || strings.Contains(everywhere, "pg-pass-1") {
		t.Fatal("a secret reached the one-off's command or environment")
	}
	// The newest base at or before KeepFrom stays, with everything after.
	if del := w.find("delete"); !slices.Equal(del, []string{"delete", "before", "base_000000010000000000000001", "--confirm"}) {
		t.Fatalf("delete = %v", del)
	}
}

func TestBaseBackupKeepsWhatTheWindowNeeds(t *testing.T) {
	h, _, w := newBaseWorld(t)
	now := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	// The oldest base is the one the window starts from: nothing goes.
	w.list = baseList(t, now.Add(-8*24*time.Hour), now.Add(-time.Minute))
	res := h.job(proto.JobPITRBase, proto.BackupJob{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
		PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix, KeepFrom: now.Add(-7 * 24 * time.Hour)}})
	if !res.OK {
		t.Fatal(res.Message)
	}
	if del := w.find("delete"); del != nil {
		t.Fatalf("removed what the window needs: %v", del)
	}
}

func TestBaseBackupRefusesAnotherPlace(t *testing.T) {
	for _, c := range []struct {
		name string
		p    proto.PITRJob
		db   *proto.DBRef
	}{
		{"another database's place", proto.PITRJob{ServiceID: "db1", Prefix: "stackstead/wal/db2/0a1b"}, &proto.DBRef{ServiceID: "db1", Engine: "postgres"}},
		{"a place outside", proto.PITRJob{ServiceID: "db1", Prefix: "stackstead/wal/db1/../../x"}, &proto.DBRef{ServiceID: "db1", Engine: "postgres"}},
		{"another database", proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}, &proto.DBRef{ServiceID: "db2", Engine: "postgres"}},
		{"Redis", proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}, &proto.DBRef{ServiceID: "db1", Engine: "redis"}},
	} {
		h, _, w := newBaseWorld(t)
		p := c.p
		res := h.job(proto.JobPITRBase, proto.BackupJob{Database: c.db, PITR: &p})
		if res.OK || len(h.f.calls) != 0 || len(w.args) != 0 {
			t.Fatalf("%s: ok %v, one-offs %d, commands %v", c.name, res.OK, len(h.f.calls), w.args)
		}
	}
}

func TestDropRemovesTheGeneration(t *testing.T) {
	h, _, w := newBaseWorld(t)
	res := h.job(proto.JobPITRDrop, proto.BackupJob{PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}})
	if !res.OK {
		t.Fatal(res.Message)
	}
	if len(w.args) != 1 || !slices.Equal(w.args[0], []string{"delete", "everything", "FORCE", "--confirm"}) || len(h.f.calls) != 0 {
		t.Fatalf("commands = %v", w.args)
	}
	if !slices.Contains(w.envs[0], "WALG_S3_PREFIX=s3://b/"+pitrPrefix) {
		t.Fatalf("the removal ran on another place: %v", w.envs[0][2])
	}
}

func TestBaseBackupWaitsForWALG(t *testing.T) {
	h, _, _ := newBaseWorld(t)
	h.r.WALGRun = nil // the real one: the binary was never fetched here
	h.r.WALG.Get = func(context.Context, string) (io.ReadCloser, error) { return nil, errors.New("offline") }
	res := h.job(proto.JobPITRBase, proto.BackupJob{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
		PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}})
	if res.OK || !strings.Contains(res.Message, "not ready") || len(h.f.calls) != 0 {
		t.Fatalf("res = %+v", res)
	}
}

// A base backup waits for PostgreSQL to copy its last change to the spool;
// when it cannot, it would wait for ever and hold the server's one backup
// slot (#1950). It is stopped within a few looks, with the reason.
func TestBaseBackupStoppedWhenPostgresCannotCopyItsChanges(t *testing.T) {
	defer agent.SetArchiveWatch(5*time.Millisecond, 3, 1000)()
	h, _, _ := newBaseWorld(t)
	h.f.gate = make(chan struct{}) // WAL-G never ends
	h.r.PGArchive = func(context.Context, string) (agent.PGArchive, error) {
		return agent.PGArchive{SpoolMissing: true, Failing: true}, nil
	}
	done := make(chan proto.JobResult, 1)
	go func() {
		done <- h.job(proto.JobPITRBase, proto.BackupJob{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
			PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}})
	}()
	select {
	case res := <-done:
		if res.OK || !strings.Contains(res.Message, "cannot copy its changes into the server's spool folder") {
			t.Fatalf("res = %+v", res)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the base backup was never stopped")
	}
}

// Failing copies alone, without a missing folder, are given far longer.
func TestBaseBackupGivesFailingCopiesTimeToMend(t *testing.T) {
	defer agent.SetArchiveWatch(5*time.Millisecond, 3, 1000)()
	h, _, w := newBaseWorld(t)
	w.list = baseList(t, time.Now())
	h.r.PGArchive = func(context.Context, string) (agent.PGArchive, error) { return agent.PGArchive{Failing: true}, nil }
	h.f.gate = make(chan struct{})
	go func() {
		time.Sleep(150 * time.Millisecond) // many looks
		close(h.f.gate)
	}()
	res := h.job(proto.JobPITRBase, proto.BackupJob{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
		PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}})
	if !res.OK {
		t.Fatalf("res = %+v", res)
	}
}

// One failing look that clears is not a reason to stop a base backup.
func TestBaseBackupGoesOnWhenCopyingRecovers(t *testing.T) {
	defer agent.SetArchiveWatch(5*time.Millisecond, 3, 1000)()
	h, _, w := newBaseWorld(t)
	w.list = baseList(t, time.Now())
	var mu sync.Mutex
	asked := 0
	h.r.PGArchive = func(context.Context, string) (agent.PGArchive, error) {
		mu.Lock()
		defer mu.Unlock()
		asked++
		return agent.PGArchive{Failing: asked == 1}, nil
	}
	h.f.gate = make(chan struct{})
	go func() {
		time.Sleep(100 * time.Millisecond)
		close(h.f.gate)
	}()
	res := h.job(proto.JobPITRBase, proto.BackupJob{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
		PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}})
	if !res.OK {
		t.Fatalf("res = %+v", res)
	}
}

// After a base backup the database writes one more change and starts a new
// file of changes, so a quiet database still sends one and the window opens.
func TestBaseBackupStartsANewFileOfChanges(t *testing.T) {
	h, _, w := newBaseWorld(t)
	w.list = baseList(t, time.Now())
	res := h.job(proto.JobPITRBase, proto.BackupJob{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
		PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}})
	if !res.OK {
		t.Fatal(res.Message)
	}
	if h.d.findExec("checkpoint") != nil || h.d.findExec("pg_logical_emit_message") == nil {
		t.Fatalf("the nudge is not the light one: %v", h.d.execs)
	}
	if h.d.findExec("pg_switch_wal") == nil {
		t.Fatalf("no new file of changes was started: %v", h.d.execs)
	}
}

// A job that runs past its time limit says so in words, not as the tools
// underneath say it, and frees its slot.
func TestBackupJobPastItsLimitSaysSo(t *testing.T) {
	h, _, _ := newBaseWorld(t)
	h.f.gate = make(chan struct{})
	res := h.r.RunJobWith(context.Background(), proto.Job{ID: "slow", Kind: proto.JobPITRBase, Timeout: 100 * time.Millisecond,
		Backup: &proto.BackupJob{Repo: repo, Wrapped: h.wrapped, Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
			PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}}}, nil)
	if res.OK || !strings.Contains(res.Message, "time limit of") {
		t.Fatalf("res = %+v", res)
	}
	if strings.Contains(res.Message, "deadline") {
		t.Fatalf("the reason is the tools' words: %q", res.Message)
	}
}

// A JobCancel stops any backup job, so the control server frees a stuck slot.
func TestJobCancelStopsABackupJob(t *testing.T) {
	h, _, _ := newBaseWorld(t)
	h.f.gate = make(chan struct{})
	done := make(chan proto.JobResult, 1)
	go func() {
		done <- h.r.RunJobWith(context.Background(), proto.Job{ID: "stuck", Kind: proto.JobPITRBase, Timeout: time.Minute,
			Backup: &proto.BackupJob{Repo: repo, Wrapped: h.wrapped, Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
				PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}}}, nil)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if res := h.r.RunJob(context.Background(), proto.Job{ID: "c", Kind: proto.JobCancel, Target: "stuck"}); !res.OK {
			t.Fatal(res.Message)
		}
		select {
		case res := <-done:
			if res.OK || !strings.Contains(res.Message, "stopped") {
				t.Fatalf("res = %+v", res)
			}
			return
		case <-time.After(20 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("the job was not stopped")
		}
	}
}
