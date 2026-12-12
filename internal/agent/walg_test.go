// Tests for sending a database's changes (Phase 9 point-in-time, task 1,
// with the owner's spool decision): no key and no storage secret is ever in
// the database's container, its DesiredService or its spool; spool folders
// are made before the database starts, again after a restart, 0700 for
// postgres alone; a spooled file is removed only after WAL-G sent it; a key
// that cannot open leaves files waiting; a database no policy covers has
// its spooled files removed; each timeline sends to its own place; WAL-G is
// used only at its pinned checksum.
package agent_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var walgRepo = proto.Repo{URL: "s3:https://s3.example.com/bucket/base/stackstead/ws1", Region: "eu-1", AccessKeyID: "AK", SecretKey: "it's-secret"}

func TestWALGEnv(t *testing.T) {
	key := bytes.Repeat([]byte{7}, agent.WALGKeySize)
	env, err := agent.WALGEnv(key, walgRepo, "stackstead/wal/db1/0a1", "/home/x")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"WALG_S3_PREFIX=s3://bucket/base/stackstead/wal/db1/0a1",
		"AWS_ENDPOINT=https://s3.example.com",
		"AWS_REGION=eu-1",
		"AWS_ACCESS_KEY_ID=AK",
		envVar("AWS_SECRET_ACCESS_KEY", walgRepo.SecretKey),
		"WALG_LIBSODIUM_KEY=" + hex.EncodeToString(key),
		"WALG_LIBSODIUM_KEY_TRANSFORM=hex",
		"WALG_PREVENT_WAL_OVERWRITE=true",
		"WALG_UPLOAD_CONCURRENCY=1",
		"HOME=/home/x",
	} {
		if !slices.Contains(env, want) {
			t.Errorf("env lacks %q: %q", want, env)
		}
	}
	if _, err := agent.WALGEnv(key[:5], walgRepo, "p", "/h"); err == nil {
		t.Fatal("a short key was taken")
	}
}

// envVar is one NAME=value entry of an environment.
func envVar(name, value string) string { return name + "=" + value }

// archive_command only copies into the spool: it names no key, no storage
// and no WAL-G.
func TestArchiveCommandOnlySpools(t *testing.T) {
	flags := strings.Join(proto.ArchiveFlags("0a1"), " ")
	if !strings.Contains(flags, "cp -p %p "+proto.WALSpoolPath("0a1")+"/.%f.part") ||
		!strings.Contains(flags, "mv -f "+proto.WALSpoolPath("0a1")+"/.%f.part "+proto.WALSpoolPath("0a1")+"/%f") ||
		!strings.Contains(flags, "sync "+proto.WALSpoolPath("0a1")+"/.%f.part") {
		t.Fatalf("flags %s", flags)
	}
	for _, leak := range []string{"wal-g", "walg", "AWS", "WALG", "/run/"} {
		if strings.Contains(flags, leak) {
			t.Fatalf("archive_command names %q: %s", leak, flags)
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
// service's spool folder was there.
type startWatch struct {
	*fakeDocker
	dir   func(id string) string
	found map[string]bool
}

func (s *startWatch) Start(ctx context.Context, ds proto.DesiredService, name string) (string, error) {
	fi, err := os.Stat(s.dir(ds.ID))
	s.found[name] = err == nil && fi.IsDir() && fi.Mode().Perm() == 0o700
	return s.fakeDocker.Start(ctx, ds, name)
}

// pushes records what the fake WAL-G was asked to send.
type pushes struct {
	files []string
	envs  [][]string
	fail  map[string]error
}

func (p *pushes) push(_ context.Context, env []string, file string) error {
	if err := p.fail[filepath.Base(file)]; err != nil {
		return err
	}
	p.files = append(p.files, file)
	p.envs = append(p.envs, env)
	return nil
}

func archiveWorld(t *testing.T) (state, spool string, w *startWatch, desired proto.Desired, key []byte) {
	t.Helper()
	state, spool = t.TempDir(), filepath.Join(t.TempDir(), "walspool")
	priv, err := agent.LoadOrCreateBackupKey(state)
	if err != nil {
		t.Fatal(err)
	}
	key = bytes.Repeat([]byte{0x42}, 32)
	wrapped, _ := keywrap.Wrap(priv.PublicKey(), key)
	db := proto.DesiredService{ID: "db1", Name: "db", Image: "postgres:18", Replicas: 1, OneCopyAtATime: true,
		Command: append([]string{"postgres"}, proto.ArchiveFlags("0a1")...), Env: map[string]string{"POSTGRES_USER": "app"}}
	desired = proto.Desired{Revision: 1, Services: []proto.DesiredService{db},
		Archives: []proto.Archive{{ServiceID: "db1", Timeline: "0a1", Repo: walgRepo, Prefix: "stackstead/wal/db1/0a1", Wrapped: wrapped}}}
	w = &startWatch{fakeDocker: newFakeDocker(), found: map[string]bool{}, dir: func(id string) string { return filepath.Join(spool, id, "0a1") }}
	return state, spool, w, desired, key
}

func newArchiver(t *testing.T, w *startWatch, state, spool string) (*agent.Reconciler, *pushes) {
	t.Helper()
	r, err := agent.NewReconciler(w, state)
	if err != nil {
		t.Fatal(err)
	}
	p := &pushes{fail: map[string]error{}}
	r.WALSpoolRoot, r.WALPush = spool, p.push
	return r, p
}

// spoolFile puts a finished WAL file where archive_command would.
func spoolFile(t *testing.T, dir, name string) string {
	t.Helper()
	f := filepath.Join(dir, name)
	if err := os.WriteFile(f, []byte("wal "+name), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestNoSecretInContainerServiceOrSpool(t *testing.T) {
	state, spool, w, desired, key := archiveWorld(t)
	r, p := newArchiver(t, w, state, spool)
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	spoolFile(t, filepath.Join(spool, "db1", "0a1"), "000000010000000000000001")
	if errs := r.SendSpooled(context.Background()); len(errs) > 0 {
		t.Fatal(errs)
	}
	walgKey, _ := agent.WALGKey(key, "db1")
	hexKey := hex.EncodeToString(walgKey)
	// WAL-G got the key and the storage's secret, in its environment only.
	if len(p.envs) != 1 || !slices.Contains(p.envs[0], "WALG_LIBSODIUM_KEY="+hexKey) || !slices.Contains(p.envs[0], envVar("AWS_SECRET_ACCESS_KEY", walgRepo.SecretKey)) {
		t.Fatalf("WAL-G env %q", p.envs)
	}
	leaks := []string{hexKey, hex.EncodeToString(key), walgRepo.SecretKey, walgRepo.AccessKeyID + "="}
	for _, s := range desired.Services {
		raw, _ := json.Marshal(s)
		mounts, _ := json.Marshal(docker.ArchiveMounts(s, spool))
		for _, leak := range leaks {
			if strings.Contains(string(raw), leak) || strings.Contains(string(mounts), leak) {
				t.Fatalf("the service or its mounts carry a secret: %s %s", raw, mounts)
			}
		}
		for k, v := range s.Env {
			if strings.Contains(k, "WALG") || strings.Contains(k, "AWS") || strings.Contains(v, hexKey) {
				t.Fatalf("environment %s=%s", k, v)
			}
		}
	}
	// Nothing at all is left in the spool (what the container sees).
	_ = filepath.WalkDir(spool, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			t.Errorf("the spool holds %s", path)
		}
		return nil
	})
	// The saved desired state has no plain key either (only the wrap).
	saved, _ := os.ReadFile(filepath.Join(state, "desired.json"))
	if strings.Contains(string(saved), hexKey) || bytes.Contains(saved, key) {
		t.Fatal("the saved desired state holds the plain key")
	}
}

func TestSpoolMadeBeforeStartAndAfterRestart(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, _ := newArchiver(t, w, state, spool)
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(spool); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("root %v %v", fi, err)
	}
	// The server restarts with the spool gone, the database stopped.
	if err := os.RemoveAll(spool); err != nil {
		t.Fatal(err)
	}
	for _, c := range w.containers {
		c.State = "exited"
	}
	w.found = map[string]bool{}
	r2, _ := newArchiver(t, w, state, spool) // from the saved desired state alone
	if err := r2.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(w.found) != 1 {
		t.Fatalf("starts %v", w.found)
	}
	for name, ok := range w.found {
		if !ok {
			t.Fatalf("%s started before its spool folder was made", name)
		}
	}
}

func TestSpooledFileRemovedOnlyAfterSent(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, p := newArchiver(t, w, state, spool)
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(spool, "db1", "0a1")
	one := spoolFile(t, dir, "000000010000000000000001")
	two := spoolFile(t, dir, "000000010000000000000002")
	three := spoolFile(t, dir, "000000010000000000000003")
	part := spoolFile(t, dir, ".000000010000000000000004.part")
	p.fail["000000010000000000000002"] = errors.New("storage away")
	if errs := r.SendSpooled(context.Background()); len(errs) != 1 || !strings.Contains(errs[0].Error(), "storage away") {
		t.Fatalf("errs %v", errs)
	}
	if !slices.Equal(p.files, []string{one}) {
		t.Fatalf("sent %v", p.files)
	}
	for f, want := range map[string]bool{one: false, two: true, three: true, part: true} {
		if _, err := os.Stat(f); (err == nil) != want {
			t.Fatalf("%s there=%v", f, err == nil)
		}
	}
	// The storage is back: the rest go, in order; a copy in progress stays.
	delete(p.fail, "000000010000000000000002")
	if errs := r.SendSpooled(context.Background()); len(errs) != 0 {
		t.Fatal(errs)
	}
	if !slices.Equal(p.files, []string{one, two, three}) {
		t.Fatalf("sent %v", p.files)
	}
	if _, err := os.Stat(part); err != nil {
		t.Fatal("a copy still being made was touched")
	}
}

func TestKeyThatCannotOpenLeavesFilesWaiting(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, p := newArchiver(t, w, state, spool)
	desired.Archives[0].Wrapped = []byte("not a wrap")
	if err := r.Apply(context.Background(), desired); err == nil || !strings.Contains(err.Error(), "send its changes") {
		t.Fatalf("err = %v", err)
	}
	f := spoolFile(t, filepath.Join(spool, "db1", "0a1"), "000000010000000000000001")
	if errs := r.SendSpooled(context.Background()); len(errs) != 1 || !strings.Contains(errs[0].Error(), "wait") {
		t.Fatalf("errs %v", errs)
	}
	if len(p.files) != 0 {
		t.Fatal("sent without a key")
	}
	if _, err := os.Stat(f); err != nil {
		t.Fatal("a file that could not be sent was dropped")
	}
}

func TestNoPolicyRemovesSpooledFiles(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	desired.Archives[0] = proto.Archive{ServiceID: "db1", Timeline: "0a1", Off: true}
	r, p := newArchiver(t, w, state, spool)
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	f := spoolFile(t, filepath.Join(spool, "db1", "0a1"), "000000010000000000000001")
	if errs := r.SendSpooled(context.Background()); len(errs) != 0 {
		t.Fatal(errs)
	}
	if _, err := os.Stat(f); !os.IsNotExist(err) || len(p.files) != 0 {
		t.Fatalf("kept or sent: %v %v", err, p.files)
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
// the new data spools into its own timeline's folder, which sends to its
// own place; the old timeline's folder goes once it is no longer listed.
func TestTimelinesSendToTheirOwnPlace(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, p := newArchiver(t, w, state, spool)
	desired.Revision = 2
	old := desired.Archives[0]
	nw := old
	nw.Timeline, nw.Prefix = "0b2", "stackstead/wal/db1/0b2"
	desired.Archives = []proto.Archive{old, nw}
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	spoolFile(t, filepath.Join(spool, "db1", "0a1"), "000000010000000000000009")
	spoolFile(t, filepath.Join(spool, "db1", "0b2"), "000000020000000000000001")
	if errs := r.SendSpooled(context.Background()); len(errs) != 0 {
		t.Fatal(errs)
	}
	got := map[string]string{}
	for i, f := range p.files {
		for _, e := range p.envs[i] {
			if strings.HasPrefix(e, "WALG_S3_PREFIX=") {
				got[filepath.Base(filepath.Dir(f))] = e
			}
		}
	}
	if !strings.HasSuffix(got["0a1"], "/wal/db1/0a1") || !strings.HasSuffix(got["0b2"], "/wal/db1/0b2") {
		t.Fatalf("prefixes %v", got)
	}
	desired.Revision = 3
	desired.Archives = []proto.Archive{nw}
	// The database now writes to 0b2, as it does once it moved there.
	desired.Services[0].Command = append([]string{"postgres"}, proto.ArchiveFlags("0b2")...)
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(spool, "db1", "0a1")); !os.IsNotExist(err) {
		t.Fatal("the old timeline's folder stayed")
	}
	if _, err := os.Stat(filepath.Join(spool, "db1", "0b2")); err != nil {
		t.Fatal("the new timeline's folder went")
	}
}

// A passing error on the control server goes on sending as before; a
// removed database's folder goes.
func TestKeepAndRemovedFolders(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, p := newArchiver(t, w, state, spool)
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	desired.Revision = 2
	desired.Archives = []proto.Archive{{ServiceID: "db1", Timeline: "0a1", Keep: true}}
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	spoolFile(t, filepath.Join(spool, "db1", "0a1"), "000000010000000000000001")
	if errs := r.SendSpooled(context.Background()); len(errs) != 0 || len(p.files) != 1 {
		t.Fatalf("a passing error stopped sending: %v %v", errs, p.files)
	}
	// Archiving turned off on purpose: the database runs without keeping its
	// changes, so its folder goes.
	desired.Revision = 3
	desired.Archives = nil
	desired.Services[0].Command = []string{"postgres"}
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(spool, "db1")); !os.IsNotExist(err) {
		t.Fatal("a database that no longer keeps its changes kept its folder")
	}
}

// #941: a database that still keeps its changes but is missing from the
// list of where to send them (a partial or late list) keeps its folder and
// its unsent changes; they are sent once it is listed again.
func TestMissingFromTheListKeepsUnsentChanges(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, p := newArchiver(t, w, state, spool)
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	listed := desired.Archives
	f := spoolFile(t, filepath.Join(spool, "db1", "0a1"), "000000010000000000000007")
	desired.Revision = 2
	desired.Archives = nil // the database still runs and keeps its changes
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err != nil {
		t.Fatalf("an unsent change was deleted when the database was missing from the list: %v", err)
	}
	desired.Revision = 3
	desired.Archives = listed
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if errs := r.SendSpooled(context.Background()); len(errs) != 0 || len(p.files) != 1 {
		t.Fatalf("the kept change was not sent once listed again: %v %v", errs, p.files)
	}
}

// #941: a database removed from this server takes its folder with it.
func TestRemovedDatabaseLosesItsFolder(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, _ := newArchiver(t, w, state, spool)
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	spoolFile(t, filepath.Join(spool, "db1", "0a1"), "000000010000000000000008")
	desired.Revision = 2
	desired.Services, desired.Archives = nil, nil
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(spool, "db1")); !os.IsNotExist(err) {
		t.Fatal("a database no longer on this server kept its folder")
	}
}

// #941: a timeline no longer listed keeps its folder while it holds a
// change not sent yet, and loses it once empty.
func TestOldTimelineKeptWhileItHoldsUnsentChanges(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, _ := newArchiver(t, w, state, spool)
	desired.Archives = append(desired.Archives, proto.Archive{ServiceID: "db1", Timeline: "0a0", Keep: true})
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	f := spoolFile(t, filepath.Join(spool, "db1", "0a0"), "000000010000000000000009")
	desired.Revision = 2
	desired.Archives = desired.Archives[:1] // 0a0 no longer listed
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err != nil {
		t.Fatalf("an unsent change of an old timeline was deleted: %v", err)
	}
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	desired.Revision = 3
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(spool, "db1", "0a0")); !os.IsNotExist(err) {
		t.Fatal("an old timeline with nothing left to send kept its folder")
	}
}

// WAL-G gets the key in a settings file only root can read, for that one
// run, never in its environment, where a process listing shows it (#251).
func TestWALGKeyOnlyInASettingsFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "wal-g"), []byte("#!/bin/sh\nenv\necho \"ARGS $*\"\necho \"MODE $(stat -c %a \"$2\")\"\ncat \"$2\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	w := &agent.WALG{Dir: dir}
	key := bytes.Repeat([]byte{7}, agent.WALGKeySize)
	env, err := agent.WALGEnv(key, walgRepo, "stackstead/wal/db1/0a1", dir)
	if err != nil {
		t.Fatal(err)
	}
	out, err := w.Run(context.Background(), env, "backup-list")
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	envPart, rest, _ := strings.Cut(text, "ARGS ")
	if strings.Contains(envPart, hex.EncodeToString(key)) || strings.Contains(envPart, walgRepo.SecretKey) {
		t.Fatalf("a secret reached WAL-G's environment:\n%s", envPart)
	}
	if !strings.HasPrefix(rest, "--config ") || !strings.Contains(rest, " backup-list") || !strings.Contains(rest, "MODE 600") {
		t.Fatalf("WAL-G was run as %q", rest)
	}
	if !strings.Contains(rest, hex.EncodeToString(key)) {
		t.Fatal("the settings file lacks the key")
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".walg-*.json"))
	if len(left) != 0 {
		t.Fatalf("settings files left behind: %v", left)
	}
}

// #1939 (and #1750): a new database's first deploy starts it with a start
// job before the switch lists it, so every state pushed or healed in
// between lacks it. Its folder must stay while the deploy holds it: the
// running container is bound to that folder, and a removed folder is never
// seen again from inside.
func TestNewDatabaseKeepsItsFolderUntilItsDeploySwitches(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, _ := newArchiver(t, w, state, spool)
	db := desired.Services[0]
	folder := filepath.Join(spool, "db1", "0a1")
	// The start job made the folder; the database is not listed yet.
	if err := agent.MakeSpoolDir(folder); err != nil {
		t.Fatal(err)
	}
	r.Hold(db, agent.DeployHold)
	other := proto.DesiredService{ID: "web1", Name: "web", Image: "nginx", Replicas: 1}
	for rev := int64(1); rev <= 2; rev++ {
		st := proto.Desired{Revision: rev, Services: []proto.DesiredService{other}}
		if err := r.Apply(context.Background(), st); err != nil {
			t.Fatal(err)
		}
		if fi, err := os.Stat(folder); err != nil || !fi.IsDir() {
			t.Fatalf("revision %d removed the folder of a database its deploy still holds: %v", rev, err)
		}
	}
	// The switch lists it with its place: the folder is the same one.
	desired.Revision = 3
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); err != nil {
		t.Fatalf("the folder went at the switch: %v", err)
	}
	// Without the hold, a database that is not listed still loses its folder.
	r.Release("db1")
	desired.Revision, desired.Services, desired.Archives = 4, nil, nil
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(spool, "db1")); !os.IsNotExist(err) {
		t.Fatal("a database no longer held or listed kept its folder")
	}
}
