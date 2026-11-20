// Tests for the root one-shot: it trusts nothing the service account wrote.
// It copies the download into a root-only folder, checks the signed manifest
// and every file there, runs the release's own installer, and reports the
// outcome exactly once.
package update_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

type applyWorld struct {
	o     update.ApplyOptions
	priv  ed25519.PrivateKey
	vdir  string
	ran   []string
	out   string
	runFn func(dir string)
}

// newApplyWorld writes a signed download and a request, as Start does.
func newApplyWorld(t *testing.T, files map[string]string) *applyWorld {
	t.Helper()
	root := t.TempDir()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	w := &applyWorld{priv: priv, out: "Upgraded the control server from v0.3.0-rc.1 to v0.3.0-rc.2."}
	w.o = update.ApplyOptions{
		DownloadsDir: filepath.Join(root, "updates"), RequestDir: filepath.Join(root, "requests"),
		RootDir: filepath.Join(root, "root"), ResultPath: filepath.Join(root, "update-result.json"),
		Keys: []ed25519.PublicKey{pub},
		Run: func(_ context.Context, dir string) (string, error) {
			w.ran = append(w.ran, dir)
			if w.runFn != nil {
				w.runFn(dir)
			}
			if strings.Contains(w.out, "was undone") {
				return w.out, os.ErrInvalid
			}
			return w.out, nil
		},
	}
	w.vdir = filepath.Join(w.o.DownloadsDir, "v0.3.0-rc.2")
	_ = os.MkdirAll(w.vdir, 0o750)
	m := update.Manifest{Version: "v0.3.0-rc.2", Channel: "rc"}
	for name, body := range files {
		sum := sha256.Sum256([]byte(body))
		m.Files = append(m.Files, update.File{Name: name, Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])})
		_ = os.WriteFile(filepath.Join(w.vdir, name), []byte(body), 0o640)
	}
	mb, _ := json.Marshal(m)
	_ = os.WriteFile(filepath.Join(w.vdir, "manifest.json"), mb, 0o640)
	_ = os.WriteFile(filepath.Join(w.vdir, "manifest.sig"), ed25519.Sign(priv, mb), 0o640)
	_ = os.MkdirAll(w.o.RequestDir, 0o770)
	req, _ := json.Marshal(update.Request{Version: "v0.3.0-rc.2", From: "v0.3.0-rc.1", Dir: w.vdir, StartedBy: "ada@example.com", At: time.Now()})
	_ = os.WriteFile(filepath.Join(w.o.RequestDir, "request.json"), req, 0o640)
	return w
}

var release = map[string]string{"install-control.sh": "#!/bin/sh\necho upgrade\n", "stackstead-brain-linux-arm64": "new brain"}

func TestApplyRunsAndReportsUpdated(t *testing.T) {
	w := newApplyWorld(t, release)
	r := update.Apply(context.Background(), w.o)
	if r.Outcome != "updated" || r.Version != "v0.3.0-rc.2" || r.From != "v0.3.0-rc.1" || len(w.ran) != 1 {
		t.Fatalf("result = %+v, ran %v", r, w.ran)
	}
	if !strings.HasPrefix(w.ran[0], w.o.RootDir) {
		t.Fatalf("ran from %s, not the root-only copy", w.ran[0])
	}
	got, err := update.ReadResult(w.o.ResultPath)
	if err != nil || got == nil || got.Outcome != "updated" {
		t.Fatalf("result file = %+v, %v", got, err)
	}
}

func TestApplyReportsUndone(t *testing.T) {
	w := newApplyWorld(t, release)
	w.out = "v0.3.0-rc.2 did not start. Going back to v0.3.0-rc.1...\nThe upgrade to v0.3.0-rc.2 was undone and v0.3.0-rc.1 is running again."
	if r := update.Apply(context.Background(), w.o); r.Outcome != "undone" || !strings.Contains(r.Output, "was undone") {
		t.Fatalf("result = %+v", r)
	}
}

func TestApplyCopiesThenVerifiesAsRoot(t *testing.T) {
	w := newApplyWorld(t, release)
	// A file changed in the root copy before the check is refused: the
	// check reads the root copy, not the download.
	w.o.AfterCopy = func(dir string) {
		_ = os.WriteFile(filepath.Join(dir, "stackstead-brain-linux-arm64"), []byte("evil brain"), 0o640)
	}
	if r := update.Apply(context.Background(), w.o); r.Outcome != "refused" || len(w.ran) != 0 {
		t.Fatalf("result = %+v, ran %v", r, w.ran)
	}
	// A change in the download after the copy does not matter.
	w2 := newApplyWorld(t, release)
	w2.o.AfterCopy = func(string) {
		_ = os.WriteFile(filepath.Join(w2.vdir, "stackstead-brain-linux-arm64"), []byte("evil brain"), 0o640)
	}
	if r := update.Apply(context.Background(), w2.o); r.Outcome != "updated" {
		t.Fatalf("result = %+v", r)
	}
}

func TestApplyRefusesUnsignedManifest(t *testing.T) {
	w := newApplyWorld(t, release)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	mb, _ := os.ReadFile(filepath.Join(w.vdir, "manifest.json"))
	_ = os.WriteFile(filepath.Join(w.vdir, "manifest.sig"), ed25519.Sign(other, mb), 0o640)
	if r := update.Apply(context.Background(), w.o); r.Outcome != "refused" || len(w.ran) != 0 {
		t.Fatalf("result = %+v", r)
	}
}

func TestApplyRefusesScriptNotInManifest(t *testing.T) {
	w := newApplyWorld(t, map[string]string{"stackstead-brain-linux-arm64": "new brain"})
	_ = os.WriteFile(filepath.Join(w.vdir, "install-control.sh"), []byte("#!/bin/sh\nrm -rf /\n"), 0o640)
	if r := update.Apply(context.Background(), w.o); r.Outcome != "refused" || len(w.ran) != 0 {
		t.Fatalf("result = %+v", r)
	}
}

func TestApplyRefusesADirOutsideDownloads(t *testing.T) {
	w := newApplyWorld(t, release)
	req, _ := json.Marshal(update.Request{Version: "v0.3.0-rc.2", From: "v0.3.0-rc.1", Dir: "/etc"})
	_ = os.WriteFile(filepath.Join(w.o.RequestDir, "request.json"), req, 0o640)
	if r := update.Apply(context.Background(), w.o); r.Outcome != "refused" || len(w.ran) != 0 {
		t.Fatalf("result = %+v", r)
	}
}

func TestApplyRemovesRequest(t *testing.T) {
	for _, sig := range []bool{true, false} {
		w := newApplyWorld(t, release)
		if !sig {
			_ = os.Remove(filepath.Join(w.vdir, "manifest.sig"))
		}
		update.Apply(context.Background(), w.o)
		for _, p := range []string{filepath.Join(w.o.RequestDir, "request.json"), w.vdir, filepath.Join(w.o.RootDir, "v0.3.0-rc.2")} {
			if _, err := os.Stat(p); err == nil {
				t.Errorf("%s is still there (signed %v)", p, sig)
			}
		}
	}
}

func TestApplyNoRequestDoesNothing(t *testing.T) {
	w := newApplyWorld(t, release)
	_ = os.Remove(filepath.Join(w.o.RequestDir, "request.json"))
	if r := update.Apply(context.Background(), w.o); r.Outcome != "" || len(w.ran) != 0 {
		t.Fatalf("result = %+v", r)
	}
}

func TestReportResultOnce(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "update-result.json")
	write := func(r update.Result) {
		b, _ := json.Marshal(r)
		_ = os.WriteFile(path, b, 0o644)
	}
	write(update.Result{Version: "v0.3.0-rc.2", From: "v0.3.0-rc.1", Outcome: "undone", At: time.Now()})
	for range 2 {
		if err := update.ReportResult(ctx, pool, path); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	var undone string
	_ = pool.QueryRow(ctx, `select count(*) from activity where action = 'platform.update.result'`).Scan(&n)
	_ = pool.QueryRow(ctx, `select update_undone from instance where id = 1`).Scan(&undone)
	if n != 1 || undone != "v0.3.0-rc.2" {
		t.Fatalf("activity %d, undone %q", n, undone)
	}
	write(update.Result{Version: "v0.3.0-rc.3", From: "v0.3.0-rc.1", Outcome: "updated", At: time.Now()})
	_ = update.ReportResult(ctx, pool, path)
	_ = pool.QueryRow(ctx, `select update_undone from instance where id = 1`).Scan(&undone)
	if undone != "" {
		t.Fatalf("an update that worked left undone = %q", undone)
	}
}
