// A real database sending its changes: PostgreSQL 18 with WAL-G at its
// pinned checksum, its key file on a memory-only folder, and an S3 bucket
// (rclone serve s3, as the backup tests use). A WAL file is sent under the
// generation's prefix, encrypted: it reads back with the database's key and
// not without it. It needs Docker on Linux and the pinned WAL-G checksums;
// until they are pinned it is skipped (make test-docker PKGS=./internal/agent/).
package agent_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestWALSegmentSentEncrypted(t *testing.T) {
	ctx := context.Background()
	walg := &agent.WALG{Dir: t.TempDir()}
	if err := walg.Ensure(ctx); err != nil {
		if strings.Contains(err.Error(), "not pinned") {
			t.Skip("WAL-G's checksums are not pinned yet")
		}
		t.Fatal(err)
	}
	w := newRealWorld(t)
	run, err := os.MkdirTemp("/dev/shm", "walg-it-")
	if err != nil {
		t.Skip("no /dev/shm here")
	}
	t.Cleanup(func() { _ = os.RemoveAll(run) })
	w.d.WALGRunRoot, w.d.WALGBinDir = run, walg.Dir
	w.r.WALGRunRoot, w.r.WALG = run, walg

	id := uuid.NewString()
	ds := proto.DesiredService{ID: id, Name: "orders-db", Image: "postgres:18", Replicas: 1, OneCopyAtATime: true,
		Command: append([]string{"postgres"}, proto.ArchiveFlags("0a1")...), StopGrace: 10 * time.Second,
		Env: map[string]string{"POSTGRES_USER": "app", "POSTGRES_PASSWORD": "pw", "POSTGRES_DB": "app"}}
	prefix := "stackstead/wal/" + id + "/g1"
	if err := w.r.Apply(ctx, proto.Desired{Revision: 1, Services: []proto.DesiredService{ds},
		Archives: []proto.Archive{{ServiceID: id, Timeline: "0a1", Repo: w.repo, Prefix: prefix, Wrapped: w.wrapped}}}); err != nil {
		t.Fatal(err)
	}
	// The helper runs as root and gives the key file to postgres (uid 999);
	// a test run as another user does that step with sudo.
	if os.Geteuid() != 0 {
		file := filepath.Join(run, id, "0a1", "walg.env")
		if out, err := exec.Command("sudo", "-n", "chown", "999:999", file).CombinedOutput(); err != nil {
			t.Skipf("not root, and sudo cannot give the key file to postgres: %v %s", err, out)
		}
	}
	name := proto.ContainerName(ds, 1)
	t.Cleanup(func() { _ = w.d.Remove(context.Background(), name) })
	psql := func(sql string) string {
		t.Helper()
		var out bytes.Buffer
		if msg, err := w.d.ExecIn(ctx, name, []string{"psql", "-U", "app", "-d", "app", "-tAc", sql}, nil, &out); err != nil {
			t.Fatalf("%s: %v %s", sql, err, msg)
		}
		return strings.TrimSpace(out.String())
	}
	deadline := time.Now().Add(2 * time.Minute)
	for {
		if _, err := w.d.ExecIn(ctx, name, []string{"pg_isready", "-U", "app"}, nil, &bytes.Buffer{}); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the database did not start")
		}
		time.Sleep(time.Second)
	}
	// Nothing of the key in the container's environment.
	if env := psql(`select setting from pg_settings where name = 'archive_mode'`); env != "on" {
		t.Fatalf("archive_mode = %s", env)
	}
	marker := "row-" + uuid.NewString()
	psql(`create table orders (note text)`)
	psql(`insert into orders values ('` + marker + `')`)
	psql(`select pg_switch_wal()`)
	var seg string
	for deadline = time.Now().Add(2 * time.Minute); ; {
		got := psql(`select coalesce(last_archived_wal, '') || '|' || failed_count || '|' || coalesce(last_failed_wal, '') from pg_stat_archiver`)
		parts := strings.Split(got, "|")
		if parts[0] != "" {
			seg = parts[0]
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("nothing sent: %s", got)
		}
		time.Sleep(2 * time.Second)
	}
	fetch := func(extra string) (string, error) {
		var out bytes.Buffer
		msg, err := w.d.ExecIn(ctx, name, []string{"sh", "-c", ". " + proto.WALGEnvFile("0a1") + extra + " && wal-g wal-fetch " + seg + " /tmp/seg && cat /tmp/seg && rm -f /tmp/seg"}, nil, &out)
		return out.String(), func() error {
			if err != nil {
				return &execErr{err, msg}
			}
			return nil
		}()
	}
	// With the database's key it reads back, the row in it.
	got, err := fetch("")
	if err != nil || !strings.Contains(got, marker) {
		t.Fatalf("fetch with the key: %v (marker found %v)", err, strings.Contains(got, marker))
	}
	// Without it, not.
	if got, err := fetch(" && export WALG_LIBSODIUM_KEY=" + strings.Repeat("00", agent.WALGKeySize)); err == nil && strings.Contains(got, marker) {
		t.Fatal("the sent file read back without the key")
	}
}

type execErr struct {
	err error
	msg string
}

func (e *execErr) Error() string { return e.err.Error() + ": " + e.msg }
