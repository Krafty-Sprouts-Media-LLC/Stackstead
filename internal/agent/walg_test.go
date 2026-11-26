// Tests for sending a database's changes (Phase 9 point-in-time, task 1):
// the key file is memory-only, 0400, and never in a DesiredService or the
// container's environment; it is written again after a restart before the
// database starts; a database no policy covers drops its changes rather
// than filling its disk; a key that cannot be opened removes the file so
// sending fails rather than leaving a gap; WAL-G is used only at its pinned
// checksum.
package agent_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var walgRepo = proto.Repo{URL: "s3:https://s3.example.com/bucket/base/stackstead/ws1", Region: "eu-1", AccessKeyID: "AK", SecretKey: "it's-secret"}

func TestWALGKeyFileIsMemoryOnly0400(t *testing.T) {
	key := bytes.Repeat([]byte{7}, agent.WALGKeySize)
	// Refused on a disk.
	undo := agent.PretendTmpfs(false)
	dir := t.TempDir()
	if err := agent.WriteWALGEnv(dir, key, walgRepo, "stackstead/wal/db1/g1"); err == nil || !strings.Contains(err.Error(), "memory-only") {
		t.Fatalf("written to a disk: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "walg.env")); !os.IsNotExist(err) {
		t.Fatal("a key file is on a disk")
	}
	undo()
	// Written on a tmpfs, 0400.
	shm := "/dev/shm"
	if fi, err := os.Stat(shm); err != nil || !fi.IsDir() {
		t.Skip("no /dev/shm here")
	}
	dir, err := os.MkdirTemp(shm, "walg-test-")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := agent.WriteWALGEnv(dir, key, walgRepo, "stackstead/wal/db1/g1"); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dir, "walg.env"))
	if err != nil || fi.Mode().Perm() != 0o400 {
		t.Fatalf("file %v, %v", fi, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "walg.env"))
	body := string(b)
	for _, want := range []string{
		"export WALG_S3_PREFIX='s3://bucket/base/stackstead/wal/db1/g1'",
		"export AWS_ENDPOINT='https://s3.example.com'",
		"export AWS_REGION='eu-1'",
		`export AWS_SECRET_ACCESS_KEY='it'\''s-secret'`,
		"export WALG_LIBSODIUM_KEY='" + hex.EncodeToString(key) + "'",
		"export WALG_LIBSODIUM_KEY_TRANSFORM='hex'",
		"export WALG_PREVENT_WAL_OVERWRITE='true'",
		"export PATH='" + proto.WALGBinDir + "'",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("file lacks %q:\n%s", want, body)
		}
	}
}

func TestWALGS3Address(t *testing.T) {
	for _, c := range []struct{ url, endpoint, prefix string }{
		{"s3:https://s3.example.com/b/stackstead/ws", "https://s3.example.com", "s3://b/stackstead/wal/d/g"},
		{"s3:http://10.0.0.1:9000/b/x/y/stackstead/ws", "http://10.0.0.1:9000", "s3://b/x/y/stackstead/wal/d/g"},
	} {
		ep, p, err := agent.WALGS3(proto.Repo{URL: c.url}, "stackstead/wal/d/g")
		if err != nil || ep != c.endpoint || p != c.prefix {
			t.Errorf("%s: %s %s %v", c.url, ep, p, err)
		}
	}
	for _, bad := range []string{"", "https://x/b/stackstead/ws", "s3:ftp://x/b/stackstead/ws", "s3:https://x/b/other/ws"} {
		if _, _, err := agent.WALGS3(proto.Repo{URL: bad}, "stackstead/wal/d/g"); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, _, err := agent.WALGS3(proto.Repo{URL: "s3:https://x/b/stackstead/ws"}, "../../etc"); err == nil {
		t.Error("a prefix with .. accepted")
	}
}

func TestWALGKeyPerDatabase(t *testing.T) {
	wk := bytes.Repeat([]byte{1}, 32)
	a, _ := agent.WALGKey(wk, "db-a")
	b, _ := agent.WALGKey(wk, "db-b")
	a2, _ := agent.WALGKey(wk, "db-a")
	if len(a) != 32 || bytes.Equal(a, b) || !bytes.Equal(a, a2) || bytes.Equal(a, wk) {
		t.Fatalf("keys %x %x %x", a, b, a2)
	}
}

// startWatch is a fake Docker that records, at each start, whether the
// service's key file was there.
type startWatch struct {
	*fakeDocker
	dir   func(id string) string
	found map[string]bool
}

func (s *startWatch) Start(ctx context.Context, ds proto.DesiredService, name string) (string, error) {
	_, err := os.Stat(filepath.Join(s.dir(ds.ID), "walg.env"))
	s.found[name] = err == nil
	return s.fakeDocker.Start(ctx, ds, name)
}

func archiveWorld(t *testing.T) (state, run string, w *startWatch, desired proto.Desired, key []byte) {
	t.Helper()
	t.Cleanup(agent.PretendTmpfs(true))
	state, run = t.TempDir(), t.TempDir()
	priv, err := agent.LoadOrCreateBackupKey(state)
	if err != nil {
		t.Fatal(err)
	}
	key = bytes.Repeat([]byte{0x42}, 32)
	wrapped, _ := keywrap.Wrap(priv.PublicKey(), key)
	db := proto.DesiredService{ID: "db1", Name: "db", Image: "postgres:18", Replicas: 1, OneCopyAtATime: true,
		Command: append([]string{"postgres"}, proto.ArchiveFlags("0a1")...), Env: map[string]string{"POSTGRES_USER": "app"}}
	desired = proto.Desired{Revision: 1, Services: []proto.DesiredService{db},
		Archives: []proto.Archive{{ServiceID: "db1", Timeline: "0a1", Repo: walgRepo, Prefix: "stackstead/wal/db1/g1", Wrapped: wrapped}}}
	w = &startWatch{fakeDocker: newFakeDocker(), found: map[string]bool{}, dir: func(id string) string { return filepath.Join(run, id, "0a1") }}
	return state, run, w, desired, key
}

func TestKeyNotInServiceOrEnv(t *testing.T) {
	state, run, w, desired, key := archiveWorld(t)
	r, err := agent.NewReconciler(w, state)
	if err != nil {
		t.Fatal(err)
	}
	r.WALGRunRoot = run
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	walgKey, _ := agent.WALGKey(key, "db1")
	hexKey := hex.EncodeToString(walgKey)
	b, _ := os.ReadFile(filepath.Join(run, "db1", "0a1", "walg.env"))
	if !strings.Contains(string(b), hexKey) {
		t.Fatal("the key file lacks the key")
	}
	for _, s := range desired.Services {
		raw, _ := json.Marshal(s)
		for _, leak := range []string{hexKey, hex.EncodeToString(key), walgRepo.SecretKey} {
			if strings.Contains(string(raw), leak) {
				t.Fatalf("the service carries a secret: %s", raw)
			}
		}
		for k, v := range s.Env {
			if strings.Contains(k, "WALG") || strings.Contains(k, "AWS") || strings.Contains(v, hexKey) {
				t.Fatalf("environment %s=%s", k, v)
			}
		}
	}
	// The saved desired state has no plain key either (only the wrap).
	saved, _ := os.ReadFile(filepath.Join(state, "desired.json"))
	if strings.Contains(string(saved), hexKey) || bytes.Contains(saved, key) {
		t.Fatal("the saved desired state holds the plain key")
	}
}

func TestKeyRewrittenAfterRestart(t *testing.T) {
	state, run, w, desired, _ := archiveWorld(t)
	r, err := agent.NewReconciler(w, state)
	if err != nil {
		t.Fatal(err)
	}
	r.WALGRunRoot = run
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	// The server restarts: the memory-only folder is empty, the database stopped.
	if err := os.RemoveAll(filepath.Join(run, "db1")); err != nil {
		t.Fatal(err)
	}
	for _, c := range w.containers {
		c.State = "exited"
	}
	w.found = map[string]bool{}
	r2, err := agent.NewReconciler(w, state) // from the saved desired state alone
	if err != nil {
		t.Fatal(err)
	}
	r2.WALGRunRoot = run
	if err := r2.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(w.found) != 1 {
		t.Fatalf("starts %v", w.found)
	}
	for name, ok := range w.found {
		if !ok {
			t.Fatalf("%s started before its key file was written again", name)
		}
	}
}

func TestKeyThatCannotOpenRemovesFile(t *testing.T) {
	state, run, w, desired, _ := archiveWorld(t)
	r, _ := agent.NewReconciler(w, state)
	r.WALGRunRoot = run
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	// The next push carries a wrap this helper cannot open.
	desired.Revision = 2
	desired.Archives[0].Wrapped = []byte("not a wrap")
	if err := r.Apply(context.Background(), desired); err == nil || !strings.Contains(err.Error(), "sends its changes") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(run, "db1", "0a1", "walg.env")); !os.IsNotExist(err) {
		t.Fatal("an out-of-date key file was left in place")
	}
}

func TestNoPolicyDropsChanges(t *testing.T) {
	state, run, w, desired, _ := archiveWorld(t)
	desired.Archives[0] = proto.Archive{ServiceID: "db1", Timeline: "0a1", Off: true}
	r, _ := agent.NewReconciler(w, state)
	r.WALGRunRoot = run
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(run, "db1", "0a1", "walg.env"))
	if err != nil || !strings.Contains(string(b), "exit 0") || strings.Contains(string(b), "AWS") {
		t.Fatalf("file %q %v", b, err)
	}
}

func tarGz(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

func TestWALGOnlyAtPinnedChecksum(t *testing.T) {
	ctx := context.Background()
	raw := tarGz(t, "wal-g-pg-22.04-aarch64", []byte("#!/bin/sh\necho wal-g\n"))
	sum := sha256.Sum256(raw)
	var asked string
	get := func(_ context.Context, url string) (io.ReadCloser, error) {
		asked = url
		return io.NopCloser(bytes.NewReader(raw)), nil
	}
	// Not pinned: not downloaded.
	w := &agent.WALG{Dir: t.TempDir(), Arch: "arm64", Get: get, Sums: map[string]string{}}
	if err := w.Ensure(ctx); err == nil || !strings.Contains(err.Error(), "not pinned") || asked != "" {
		t.Fatalf("unpinned: %v, asked %q", err, asked)
	}
	// The wrong checksum: refused, nothing kept.
	w.Sums = map[string]string{"arm64": strings.Repeat("0", 64)}
	if err := w.Ensure(ctx); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("wrong sum: %v", err)
	}
	if _, err := os.Stat(w.Bin()); !os.IsNotExist(err) {
		t.Fatal("a download that did not match was kept")
	}
	// The pinned archive with another binary inside: refused.
	w.Sums = map[string]string{"arm64": hex.EncodeToString(sum[:])}
	w.BinSums = map[string]string{"arm64": strings.Repeat("1", 64)}
	if err := w.Ensure(ctx); err == nil || !strings.Contains(err.Error(), "binary") {
		t.Fatalf("wrong binary: %v", err)
	}
	// The pinned one: unpacked, runnable.
	binSum := sha256.Sum256([]byte("#!/bin/sh\necho wal-g\n"))
	w.BinSums = map[string]string{"arm64": hex.EncodeToString(binSum[:])}
	if err := w.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(asked, "/v"+agent.WALGVersion+"/wal-g-pg-22.04-aarch64.tar.gz") {
		t.Fatalf("downloaded %s", asked)
	}
	fi, err := os.Stat(w.Bin())
	if err != nil || fi.Mode().Perm()&0o111 == 0 {
		t.Fatalf("binary %v %v", fi, err)
	}
	// Kept and whole: not fetched again.
	asked = ""
	if err := w.Ensure(ctx); err != nil || asked != "" {
		t.Fatalf("fetched again: %v %q", err, asked)
	}
	// Cut short: fetched again.
	if err := os.WriteFile(w.Bin(), []byte("#!/bin/"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.Ensure(ctx); err != nil || asked == "" {
		t.Fatalf("a cut-short binary was kept: %v %q", err, asked)
	}
	if b, _ := os.ReadFile(w.Bin()); string(b) != "#!/bin/sh\necho wal-g\n" {
		t.Fatalf("binary %q", b)
	}
}

func TestWALGDownloadFailsOnNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Not Found", http.StatusNotFound)
	}))
	defer srv.Close()
	if body, err := agent.HTTPGet(context.Background(), srv.URL+"/wal-g.tar.gz"); err == nil {
		_ = body.Close()
		t.Fatal("a 404 page was taken as the download")
	}
	// Through Ensure: nothing hashed, nothing kept.
	w := &agent.WALG{Dir: t.TempDir(), Arch: "amd64", Get: func(ctx context.Context, _ string) (io.ReadCloser, error) {
		return agent.HTTPGet(ctx, srv.URL+"/missing")
	}}
	if err := w.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(w.Bin()); !os.IsNotExist(err) {
		t.Fatal("something was kept")
	}
}

// A database's data was replaced (a restore, Undo, an upgrade): the copy on
// the new data reads its own timeline's file; the old timeline's file goes
// once it is no longer listed, so nothing on the old data sends into a place
// it no longer owns.
func TestTimelinesKeepTheirOwnFiles(t *testing.T) {
	state, run, w, desired, _ := archiveWorld(t)
	r, _ := agent.NewReconciler(w, state)
	r.WALGRunRoot = run
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	desired.Revision = 2
	old := desired.Archives[0]
	nw := old
	nw.Timeline, nw.Prefix = "0b2", "stackstead/wal/db1/g2"
	desired.Archives = []proto.Archive{old, nw}
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	read := func(tl string) string {
		b, _ := os.ReadFile(filepath.Join(run, "db1", tl, "walg.env"))
		return string(b)
	}
	if !strings.Contains(read("0a1"), "/wal/db1/g1'") || !strings.Contains(read("0b2"), "/wal/db1/g2'") {
		t.Fatalf("t1 %q\nt2 %q", read("0a1"), read("0b2"))
	}
	desired.Revision = 3
	desired.Archives = []proto.Archive{nw}
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if read("0a1") != "" || read("0b2") == "" {
		t.Fatal("the old timeline's file stayed, or the new one went")
	}
}

// A passing error on the control server keeps a working file; a removed
// database's folder goes; only root may look into the folders.
func TestKeepAndRemovedFolders(t *testing.T) {
	state, run, w, desired, _ := archiveWorld(t)
	r, _ := agent.NewReconciler(w, state)
	r.WALGRunRoot = run
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(run, "db1", "0a1", "walg.env")
	before, _ := os.ReadFile(file)
	desired.Revision = 2
	desired.Archives = []proto.Archive{{ServiceID: "db1", Timeline: "0a1", Keep: true}}
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(file); len(before) == 0 || string(after) != string(before) {
		t.Fatal("a passing error changed or removed a working file")
	}
	if fi, err := os.Stat(run); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("root folder %v %v", fi, err)
	}
	desired.Revision = 3
	desired.Archives = nil
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(run, "db1")); !os.IsNotExist(err) {
		t.Fatal("a database that no longer sends kept its folder")
	}
}
