// Integration test for snapshots against a real PostgreSQL 18: each
// snapshot is written as a partial file and renamed when whole, with its
// record beside it, the last three are kept, and a restore runs in one
// transaction, so one that fails changes nothing.
package docker_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
)

// postgres starts a PostgreSQL 18 container for the test and returns how to
// run commands in it.
func postgres(t *testing.T, d *docker.Driver, run string) func(ctx context.Context, cmd []string, in io.Reader, out io.Writer) (string, error) {
	t.Helper()
	ctx := context.Background()
	if err := d.Pull(ctx, "postgres:18", nil); err != nil {
		t.Fatal(err)
	}
	raw, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	name := "ss-test-pg-" + run
	t.Cleanup(func() {
		_, _ = raw.ContainerRemove(context.Background(), name, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		_ = raw.Close()
	})
	c, err := raw.ContainerCreate(ctx, client.ContainerCreateOptions{Name: name, Config: &container.Config{Image: "postgres:18",
		Env: []string{"POSTGRES_USER=app", "POSTGRES_DB=app", "POSTGRES_PASSWORD=test-only-password"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.ContainerStart(ctx, c.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	exec := func(ctx context.Context, cmd []string, in io.Reader, out io.Writer) (string, error) {
		return d.ExecIn(ctx, name, cmd, in, out)
	}
	for end := time.Now().Add(60 * time.Second); ; time.Sleep(500 * time.Millisecond) {
		// Ready once it answers on its socket after the first start's restart.
		if _, err := exec(ctx, []string{"psql", "-U", "app", "-d", "app", "-Atc", "select 1"}, nil, io.Discard); err == nil {
			if _, err := exec(ctx, []string{"pg_isready", "-U", "app", "-h", "127.0.0.1"}, nil, io.Discard); err == nil {
				break
			}
		}
		if time.Now().After(end) {
			t.Fatal("PostgreSQL did not start")
		}
	}
	return exec
}

func sql(t *testing.T, exec func(context.Context, []string, io.Reader, io.Writer) (string, error), q string) string {
	t.Helper()
	var out strings.Builder
	if stderr, err := exec(context.Background(), []string{"psql", "-U", "app", "-d", "app", "-v", "ON_ERROR_STOP=1", "-Atc", q}, nil, &out); err != nil {
		t.Fatalf("%s: %v %s", q, err, stderr)
	}
	return strings.TrimSpace(out.String())
}

func TestSnapshot_PartialThenRenameKeepsLastThree(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	exec := postgres(t, d, run)
	sql(t, exec, "create table bookings (id int primary key, guest text); insert into bookings select g, 'guest ' || g from generate_series(1, 2000) g")
	s := &agent.Snapshots{Root: t.TempDir(), Exec: exec}

	var last agent.SnapshotRecord
	for i, dep := range []string{"d1", "d2", "d3", "d4"} {
		snap, err := s.Take(ctx, "db1", dep, "aaaaaaa", 3, 10<<30)
		if err != nil {
			t.Fatalf("snapshot %d: %v", i, err)
		}
		if snap.Path != filepath.Join(s.Root, "db1", dep+".dump") {
			t.Fatalf("path %s", snap.Path)
		}
		b, _ := os.ReadFile(snap.Path)
		h := sha256.Sum256(b)
		if snap.SHA256 != hex.EncodeToString(h[:]) || snap.Size != int64(len(b)) || !strings.HasPrefix(string(b), "PGDMP") || !strings.HasPrefix(snap.PGVersion, "18") {
			t.Fatalf("snapshot %+v: %d bytes", snap, len(b))
		}
		raw, _ := os.ReadFile(filepath.Join(s.Root, "db1", dep+".json"))
		_ = json.Unmarshal(raw, &last)
		if last.SHA256 != snap.SHA256 || last.Commit != "aaaaaaa" || last.TakenAt.IsZero() {
			t.Fatalf("record %s", raw)
		}
		if info, _ := os.Stat(snap.Path); info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", info.Mode())
		}
	}
	entries, _ := os.ReadDir(filepath.Join(s.Root, "db1"))
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	if want := []string{"d2.dump", "d2.json", "d3.dump", "d3.json", "d4.dump", "d4.json"}; !slices.Equal(names, want) {
		t.Fatalf("kept %v, want the last three and no partial file", names)
	}

	// A restore brings the data back.
	sql(t, exec, "delete from bookings where id > 10")
	if _, err := s.Restore(ctx, "db1", filepath.Join(s.Root, "db1", "d4.dump"), last.SHA256); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if n := sql(t, exec, "select count(*) from bookings"); n != "2000" {
		t.Fatalf("after the restore: %s bookings", n)
	}
}

func TestRestore_SingleTransactionFailureChangesNothing(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	exec := postgres(t, d, run)
	sql(t, exec, "create table a (id int primary key); insert into a select generate_series(1, 500); create table z (id int primary key, note text); insert into z select g, repeat('n', 200) from generate_series(1, 3000) g")
	s := &agent.Snapshots{Root: t.TempDir(), Exec: exec}
	snap, err := s.Take(ctx, "db1", "d1", "aaaaaaa", 3, 10<<30)
	if err != nil {
		t.Fatal(err)
	}
	// Changes since the snapshot, then a snapshot damaged near its end (the
	// last table's data): the restore starts, then fails part way.
	sql(t, exec, "insert into a values (9999)")
	b, _ := os.ReadFile(snap.Path)
	for i := len(b) - 600; i < len(b)-200; i++ {
		b[i] ^= 0xff
	}
	damaged := filepath.Join(s.Root, "db1", "d2.dump")
	if err := os.WriteFile(damaged, b, 0o600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	_, err = s.Restore(ctx, "db1", damaged, hex.EncodeToString(h[:]))
	if err == nil || !strings.Contains(err.Error(), "nothing changed") {
		t.Fatalf("a restore that fails: %v", err)
	}
	if n := sql(t, exec, "select count(*) from a where id = 9999"); n != "1" {
		t.Fatal("the failed restore changed the database")
	}
	// A snapshot whose file changed since it was taken is not restored.
	if _, err := s.Restore(ctx, "db1", snap.Path, strings.Repeat("0", 64)); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("a changed file: %v", err)
	}
	// Only files of that database's snapshots are restored.
	if _, err := s.Restore(ctx, "db1", "/etc/passwd", ""); err == nil {
		t.Fatal("restored a file outside the snapshots")
	}
}
