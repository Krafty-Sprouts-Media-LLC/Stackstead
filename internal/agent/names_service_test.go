// Tests for the name answerer as its own service (#134): the helper writes
// the names table to a file, and a separate process answers from it, so
// apps keep their addresses while the helper restarts, crashes or updates.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// eventually retries f until it is true or 3 s pass.
func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("%s: still not true after 3 s", what)
}

// set calls f.Set and fails the test on an error.
func set(t *testing.T, f *NamesFile, table map[string][]string) bool {
	t.Helper()
	changed, err := f.Set(table)
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

// The helper's side: each change is written whole (never half a file), and
// Set says whether any answer changed.
func TestNamesFile_WritesTheTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "names", "table.json")
	f := &NamesFile{Path: path}
	a := map[string][]string{"ss-aaaaaaaa.stackstead.internal": {"172.18.0.5", "172.18.0.4"}}
	if !set(t, f, a) {
		t.Fatal("first table: Set = false, want true")
	}
	if set(t, f, map[string][]string{"ss-aaaaaaaa.stackstead.internal": {"172.18.0.4", "172.18.0.5"}}) {
		t.Fatal("same table in another order: Set = true, want false")
	}
	var got map[string][]string
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &got) != nil {
		t.Fatalf("file = %q, %v", b, err)
	}
	if !slices.Equal(got["ss-aaaaaaaa.stackstead.internal"], []string{"172.18.0.4", "172.18.0.5"}) {
		t.Fatalf("file table = %v", got)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.tmp*")); len(left) > 0 {
		t.Fatalf("temporary files left: %v", left)
	}
	// A helper that starts again knows what is already there.
	if set(t, &NamesFile{Path: path}, got) {
		t.Fatal("a new NamesFile with the same table: Set = true, want false")
	}
	if f.Address() != NamesAddr {
		t.Fatalf("Address = %q", f.Address())
	}
}

// The answerer's side: it answers from the file as soon as it starts, picks
// up changes, and keeps its last good table when the file is missing or
// broken.
// A rename that Windows refuses for a moment (a reader has the file open) is
// tried again; elsewhere it is tried once (#324).
func TestRenameRetrying(t *testing.T) {
	denied := errors.New("Access is denied")
	calls := 0
	flaky := func(_, _ string) error {
		calls++
		if calls < 3 {
			return denied
		}
		return nil
	}
	if err := renameRetrying(flaky, "a", "b", true); err != nil || calls != 3 {
		t.Fatalf("with retry: err = %v after %d calls, want success on the 3rd", err, calls)
	}
	calls = 0
	if err := renameRetrying(flaky, "a", "b", false); !errors.Is(err, denied) || calls != 1 {
		t.Fatalf("without retry: err = %v after %d calls, want the error after 1", err, calls)
	}
	always := func(_, _ string) error { return denied }
	if err := renameRetrying(always, "a", "b", true); !errors.Is(err, denied) {
		t.Fatalf("a rename that never works: err = %v, want the last error", err)
	}
}

func TestNames_ServesTheTableFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "table.json")
	f := &NamesFile{Path: path}
	set(t, f, map[string][]string{"ss-aaaaaaaa.stackstead.internal": {"172.18.0.4"}})

	n := &Names{Addr: "127.0.0.1:0"}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := n.Serve(ctx, path, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := lookup(t, n.Address(), "ss-aaaaaaaa.stackstead.internal"); !slices.Equal(got, []string{"172.18.0.4"}) {
		t.Fatalf("at start, answer = %v", got)
	}
	set(t, f, map[string][]string{"ss-aaaaaaaa.stackstead.internal": {"172.18.0.9"}})
	eventually(t, "the switch is answered", func() bool {
		return slices.Equal(lookup(t, n.Address(), "ss-aaaaaaaa.stackstead.internal"), []string{"172.18.0.9"})
	})
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	if got := lookup(t, n.Address(), "ss-aaaaaaaa.stackstead.internal"); !slices.Equal(got, []string{"172.18.0.9"}) {
		t.Fatalf("broken file: answer = %v, want the last good one", got)
	}
	_ = os.Remove(path)
	time.Sleep(60 * time.Millisecond)
	if got := lookup(t, n.Address(), "ss-aaaaaaaa.stackstead.internal"); !slices.Equal(got, []string{"172.18.0.9"}) {
		t.Fatalf("missing file: answer = %v, want the last good one", got)
	}
}

// The helper installs the answerer as its own systemd service, rewrites it
// only when it changed, and restarts it only then.
func TestNamesUnit_Install(t *testing.T) {
	dir := t.TempDir()
	var ran []string
	u := NamesUnit{
		UnitPath: filepath.Join(dir, "stackstead-names.service"),
		Exec:     "/usr/local/bin/stackstead-agent",
		Run: func(_ context.Context, args ...string) error {
			ran = append(ran, strings.Join(args, " "))
			return nil
		},
	}
	if err := u.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(u.UnitPath)
	for _, want := range []string{"ExecStart=/usr/local/bin/stackstead-agent names", "Restart=always", "AmbientCapabilities=CAP_NET_BIND_SERVICE", "DynamicUser=yes"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("unit lacks %q:\n%s", want, b)
		}
	}
	if want := []string{"systemctl daemon-reload", "systemctl enable --now stackstead-names"}; !slices.Equal(ran, want) {
		t.Fatalf("first install ran %q, want %q", ran, want)
	}
	ran = nil
	if err := u.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"systemctl enable --now stackstead-names"}; !slices.Equal(ran, want) {
		t.Fatalf("unchanged unit ran %q, want %q", ran, want)
	}
	ran = nil
	u.Exec = "/opt/stackstead-agent"
	if err := u.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"systemctl daemon-reload", "systemctl enable --now stackstead-names", "systemctl restart stackstead-names"}; !slices.Equal(ran, want) {
		t.Fatalf("changed unit ran %q, want %q", ran, want)
	}
}
