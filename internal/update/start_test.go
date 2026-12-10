// Tests for starting an update: nothing is stopped until every file is
// downloaded and checked against the signed manifest and Stackstead is
// backed up; then a request is written for the root one-shot.
package update_test

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

// release puts a version with real files and their checksums in the bucket.
func (w *checkWorld) release(t *testing.T, version string, files map[string]string) {
	t.Helper()
	m := update.Manifest{Version: version, Channel: "rc", Date: "2026-11-22", Changelog: "Fixed."}
	for name, body := range files {
		sum := sha256.Sum256([]byte(body))
		m.Files = append(m.Files, update.File{Name: name, Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])})
		w.b.files["releases/"+version+"/"+name] = []byte(body)
	}
	mb, _ := json.Marshal(m)
	w.b.files["releases/"+version+"/manifest.json"] = mb
	w.b.files["releases/"+version+"/manifest.sig"] = ed25519.Sign(w.priv, mb)
	idx, _ := json.Marshal(update.Index{Versions: []update.Entry{{Version: version, Date: m.Date}}})
	w.b.files["channels/rc.json"] = idx
	w.b.files["channels/rc.sig"] = ed25519.Sign(w.priv, idx)
}

type startWorld struct {
	*checkWorld
	s       *update.Starter
	backups int
	backErr error
	recent  bool
}

func newStartWorld(t *testing.T) *startWorld {
	t.Helper()
	w := &startWorld{checkWorld: newCheckWorld(t, "v0.3.0-rc.1")}
	w.setSource(t)
	w.release(t, "v0.3.0-rc.2", map[string]string{"install-control.sh": "#!/bin/sh\n", "stackstead-brain-linux-arm64": "new brain"})
	if _, err := w.c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	w.s = &update.Starter{Checker: w.c, Registry: w.reg, Dir: filepath.Join(dir, "updates"), RequestDir: filepath.Join(dir, "requests"),
		Backup: func(context.Context) error { w.backups++; return w.backErr },
		Recent: func(context.Context) (bool, error) { return w.recent, nil },
		Free:   func(string) (int64, error) { return 1 << 40, nil }}
	return w
}

func (w *startWorld) request(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(w.s.RequestDir, "request.json"))
	if err != nil {
		return nil
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

func TestStartDownloadsVerifiesThenRequests(t *testing.T) {
	w := newStartWorld(t)
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(w.s.Dir, "v0.3.0-rc.2", "stackstead-brain-linux-arm64"))
	if err != nil || string(got) != "new brain" {
		t.Fatalf("download = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(w.s.Dir, "v0.3.0-rc.2", "manifest.sig")); err != nil {
		t.Fatal("the signed manifest was not kept for the root side")
	}
	req := w.request(t)
	if w.backups != 1 || req == nil || req["version"] != "v0.3.0-rc.2" || req["from"] != "v0.3.0-rc.1" || req["startedBy"] != "ada@example.com" {
		t.Fatalf("backups %d, request %v", w.backups, req)
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from activity where action = 'platform.update' and summary like 'Started updating the control server from v0.3.0-rc.1 to v0.3.0-rc.2%'`).Scan(&n)
	if n != 1 {
		t.Fatalf("activity = %d", n)
	}
}

func TestStartBadChecksumStopsBeforeBackup(t *testing.T) {
	w := newStartWorld(t)
	w.b.files["releases/v0.3.0-rc.2/stackstead-brain-linux-arm64"] = []byte("someone else's brain")
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); !errors.Is(err, update.ErrBadFile) {
		t.Fatalf("err = %v", err)
	}
	if w.backups != 0 || w.request(t) != nil {
		t.Fatalf("backups %d, request %v", w.backups, w.request(t))
	}
}

func TestStartBackupFailsNoRequest(t *testing.T) {
	w := newStartWorld(t)
	w.backErr = errors.New("Access Denied")
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); !errors.Is(err, update.ErrBackupFailed) {
		t.Fatalf("err = %v", err)
	}
	if w.request(t) != nil {
		t.Fatal("a request was written after the backup failed")
	}
}

func TestStartNoBackupNeedsConfirm(t *testing.T) {
	w := newStartWorld(t)
	w.backErr = update.ErrNoBackup
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); !errors.Is(err, update.ErrNoBackup) {
		t.Fatalf("err = %v", err)
	}
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", true); err != nil {
		t.Fatalf("confirmed = %v", err)
	}
	if w.request(t) == nil {
		t.Fatal("no request after confirming")
	}
}

func TestStartRecentBackupCounts(t *testing.T) {
	w := newStartWorld(t)
	w.recent = true
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); err != nil {
		t.Fatal(err)
	}
	if w.backups != 0 {
		t.Fatalf("backed up again: %d", w.backups)
	}
}

func TestStartTwiceOneRequest(t *testing.T) {
	w := newStartWorld(t)
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); err != nil {
		t.Fatal(err)
	}
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); !errors.Is(err, update.ErrUpdateRunning) {
		t.Fatalf("second = %v", err)
	}
}

func TestStartRefusesOlderOrNotOffered(t *testing.T) {
	w := newStartWorld(t)
	for _, v := range []string{"v0.2.0", "v0.3.0-rc.1", "v9.0.0"} {
		if err := w.s.Start(context.Background(), admin, v, false); !errors.Is(err, update.ErrNotOffered) {
			t.Errorf("%s = %v", v, err)
		}
	}
}

func TestStartInstanceAdminsOnly(t *testing.T) {
	w := newStartWorld(t)
	person := admin
	person.InstanceAdmin = false
	if err := w.s.Start(context.Background(), person, "v0.3.0-rc.2", false); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("err = %v", err)
	}
	if w.backups != 0 {
		t.Fatal("work was done before the permission check")
	}
}

// While the one-shot runs (it has taken the request), a second start is
// still refused (final review 5).
func TestStartWhileUpdatingRefused(t *testing.T) {
	w := newStartWorld(t)
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(w.s.RequestDir, "request.json")) // the one-shot took it
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); !errors.Is(err, update.ErrUpdateRunning) {
		t.Fatalf("second start during the switch = %v", err)
	}
}

// #1741: an update restarts the control server, which cuts a running deploy
// short and fails it. While deploys are queued or running, Update says how
// many and waits for them, with nothing downloaded or backed up.
func TestStartWaitsForRunningDeploys(t *testing.T) {
	w := newStartWorld(t)
	busy := 2
	w.s.Deploying = func(context.Context) (int, error) { return busy, nil }
	err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false)
	if err == nil || !strings.Contains(err.Error(), "2 deploys are running") {
		t.Fatalf("err = %v; want it to say 2 deploys are running", err)
	}
	if w.backups != 0 || w.request(t) != nil {
		t.Fatalf("started anyway: backups %d, request %v", w.backups, w.request(t))
	}
	busy = 0
	if err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false); err != nil {
		t.Fatalf("with no deploy running: %v", err)
	}
}

// A deploy that starts while the update downloads and backs up stops it too:
// the count is read again just before the request is written (#1753).
func TestStartCountsDeploysAgainBeforeTheRequest(t *testing.T) {
	w := newStartWorld(t)
	busy := 0
	w.s.Deploying = func(context.Context) (int, error) { return busy, nil }
	backup := w.s.Backup
	w.s.Backup = func(ctx context.Context) error { busy = 1; return backup(ctx) }
	err := w.s.Start(context.Background(), admin, "v0.3.0-rc.2", false)
	if err == nil || !strings.Contains(err.Error(), "1 deploy is running") {
		t.Fatalf("err = %v; want it to say 1 deploy is running", err)
	}
	if w.request(t) != nil {
		t.Fatalf("wrote the request anyway: %v", w.request(t))
	}
}
