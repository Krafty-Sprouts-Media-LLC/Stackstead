// Tests for snapshots before a release step, against a fake database: a
// full disk or a dump far smaller than the earlier ones fails the
// snapshot, removes what was half written and keeps the earlier ones.
package agent_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
)

// fakePG answers the commands a snapshot runs in a database container.
type fakePG struct {
	dump []byte
	size string
}

func (f *fakePG) exec(_ context.Context, cmd []string, _ io.Reader, out io.Writer) (string, error) {
	switch {
	case cmd[0] == "pg_dump":
		_, err := out.Write(f.dump)
		return "", err
	case strings.Contains(strings.Join(cmd, " "), "pg_database_size"):
		_, _ = io.WriteString(out, f.size+"\n")
	case strings.Contains(strings.Join(cmd, " "), "server_version"):
		_, _ = io.WriteString(out, "18.1\n")
	}
	return "", nil
}

// fullDisk fails every write past its first bytes, as a full disk does.
type fullDisk struct {
	f    *os.File
	left int
}

func (d *fullDisk) Write(p []byte) (int, error) {
	if len(p) > d.left {
		n, _ := d.f.Write(p[:d.left])
		d.left = 0
		return n, &os.PathError{Op: "write", Path: d.f.Name(), Err: syscall.ENOSPC}
	}
	d.left -= len(p)
	return d.f.Write(p)
}

func (d *fullDisk) Close() error { return d.f.Close() }

func files(t *testing.T, dir string) []string {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	slices.Sort(out)
	return out
}

func newSnapshots(t *testing.T, pg *fakePG) (*agent.Snapshots, string) {
	t.Helper()
	root := t.TempDir()
	at := time.Date(2026, 11, 10, 14, 0, 0, 0, time.UTC)
	return &agent.Snapshots{Root: root, Exec: pg.exec, Now: func() time.Time { at = at.Add(time.Minute); return at }}, root
}

func TestSnapshot_FullDiskKeepsEarlierOnes(t *testing.T) {
	ctx := context.Background()
	pg := &fakePG{dump: []byte(strings.Repeat("PGDMP", 2000)), size: "1048576"}
	s, root := newSnapshots(t, pg)
	for _, dep := range []string{"d1", "d2"} {
		if _, err := s.Take(ctx, "db1", dep, "aaaaaaa", 3, 10<<30); err != nil {
			t.Fatal(err)
		}
	}
	before := files(t, filepath.Join(root, "db1"))

	s.Create = func(name string) (io.WriteCloser, error) {
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, err
		}
		return &fullDisk{f: f, left: 100}, nil
	}
	_, err := s.Take(ctx, "db1", "d3", "bbbbbbb", 3, 10<<30)
	if err == nil || !strings.Contains(err.Error(), "disk") || !strings.Contains(err.Error(), "full") {
		t.Fatalf("a full disk: %v", err)
	}
	if after := files(t, filepath.Join(root, "db1")); !slices.Equal(after, before) {
		t.Fatalf("after a full disk: %v, want the earlier %v and no partial file", after, before)
	}
}

func TestSnapshot_TinyDumpCountsAsFailed(t *testing.T) {
	ctx := context.Background()
	pg := &fakePG{dump: []byte(strings.Repeat("x", 20000)), size: "1048576"}
	s, root := newSnapshots(t, pg)
	for _, dep := range []string{"d1", "d2", "d3"} {
		if _, err := s.Take(ctx, "db1", dep, "aaaaaaa", 3, 10<<30); err != nil {
			t.Fatal(err)
		}
	}
	before := files(t, filepath.Join(root, "db1"))
	pg.dump = []byte(strings.Repeat("x", 150)) // under 1% of 20 000 bytes
	_, err := s.Take(ctx, "db1", "d4", "bbbbbbb", 3, 10<<30)
	if err == nil || !strings.Contains(err.Error(), "far smaller") {
		t.Fatalf("a tiny dump: %v", err)
	}
	if after := files(t, filepath.Join(root, "db1")); !slices.Equal(after, before) {
		t.Fatalf("after a tiny dump: %v, want the earlier %v kept", after, before)
	}

	// A database over the limit is not dumped at all.
	pg.size = "11811160064" // 11 GiB
	_, err = s.Take(ctx, "db1", "d5", "bbbbbbb", 3, 10<<30)
	var big *agent.TooBigError
	if !errors.As(err, &big) || big.Size != 11811160064 {
		t.Fatalf("a big database: %v", err)
	}
}

// #598: a snapshot that would fill the database's disk is not taken.
func TestSnapshot_RefusedWithoutRoom(t *testing.T) {
	pg := &fakePG{size: fmt.Sprint(int64(5 << 30)), dump: []byte("PGDMP")}
	s, root := newSnapshots(t, pg)
	s.Disk = func(string) (uint64, uint64, error) { return 3 << 30, 40 << 30, nil }
	_, err := s.Take(context.Background(), "db1", "dep1", "abc", 3, 0)
	if err == nil || !strings.Contains(err.Error(), "Not enough room for a snapshot") {
		t.Fatalf("Take = %v", err)
	}
	if got := files(t, filepath.Join(root, "db1")); len(got) != 0 {
		t.Fatalf("files written: %v", got)
	}
}

// rolesPG is a database for going back to a snapshot whose schema names
// owner1, which the database does not have (#1268).
type rolesPG struct {
	loadErr error
	execs   []string
}

func (f *rolesPG) exec(_ context.Context, cmd []string, stdin io.Reader, out io.Writer) (string, error) {
	line := strings.Join(cmd, " ")
	if stdin != nil {
		raw, _ := io.ReadAll(stdin)
		line += " <<" + string(raw)
	}
	f.execs = append(f.execs, line)
	switch {
	case slices.Contains(cmd, "--schema-only"):
		_, _ = io.WriteString(out, "ALTER TABLE public.items OWNER TO owner1;\n")
	case slices.Contains(cmd, "select rolname from pg_roles"):
		_, _ = io.WriteString(out, "app\n")
	case cmd[0] == "pg_restore" && f.loadErr != nil:
		return f.loadErr.Error(), f.loadErr
	}
	return "", nil
}

func (f *rolesPG) ran(word string) bool {
	return slices.ContainsFunc(f.execs, func(l string) bool { return strings.Contains(l, word) })
}

// Going back to a snapshot that fails leaves no role behind it made
// (#1268): "nothing changed" stays true.
func TestSnapshotRestoreThatFailsRemovesTheRolesItMade(t *testing.T) {
	pg := &rolesPG{loadErr: errors.New("pg_restore: error: could not execute query: ERROR:  out of memory")}
	s, root := newSnapshotsExec(t, pg.exec)
	path := writeSnapshot(t, root, "db1", "dep1", "PGDMP")
	_, err := s.Restore(context.Background(), "db1", path, sumOf("PGDMP"))
	if err == nil {
		t.Fatal("restore did not fail")
	}
	if !pg.ran(`CREATE ROLE "owner1" NOLOGIN`) || !pg.ran(`DROP ROLE IF EXISTS "owner1"`) {
		t.Fatalf("execs = %q, want owner1 made, then removed", pg.execs)
	}
}

// Going back to a snapshot says which roles it made without a login.
func TestSnapshotRestoreSaysRolesMadeWithoutALogin(t *testing.T) {
	pg := &rolesPG{}
	s, root := newSnapshotsExec(t, pg.exec)
	path := writeSnapshot(t, root, "db1", "dep1", "PGDMP")
	note, err := s.Restore(context.Background(), "db1", path, sumOf("PGDMP"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "without a login") || !strings.Contains(note, "owner1") || pg.ran("DROP ROLE") {
		t.Fatalf("note = %q, execs = %q", note, pg.execs)
	}
}

func newSnapshotsExec(t *testing.T, exec agent.DBExec) (*agent.Snapshots, string) {
	t.Helper()
	root := t.TempDir()
	return &agent.Snapshots{Root: root, Exec: exec, Now: time.Now}, root
}

func writeSnapshot(t *testing.T, root, db, name, body string) string {
	t.Helper()
	dir := filepath.Join(root, db)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".dump")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func sumOf(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
