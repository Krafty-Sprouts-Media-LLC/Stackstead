// Tests for the Updates API (design 2026-11-20-control-server-updates):
// instance admins only, never the bucket key, and an update that answers
// at once while it downloads, checks and backs up behind.
package api_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

// releaseBucket is a fake release bucket holding one signed rc.
type releaseBucket map[string][]byte

func (b releaseBucket) Get(_ context.Context, p string) ([]byte, error) {
	if f, ok := b[p]; ok {
		return f, nil
	}
	return nil, errors.New("not found")
}

func signedBucket(priv ed25519.PrivateKey, version string) releaseBucket {
	b := releaseBucket{}
	body := "#!/bin/sh\n"
	sum := sha256.Sum256([]byte(body))
	m, _ := json.Marshal(update.Manifest{Version: version, Channel: "rc", Date: "2026-11-22", Changelog: "Fixed one thing.",
		Files: []update.File{{Name: "install-control.sh", Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])}}})
	b["releases/"+version+"/install-control.sh"] = []byte(body)
	b["releases/"+version+"/manifest.json"] = m
	b["releases/"+version+"/manifest.sig"] = ed25519.Sign(priv, m)
	idx, _ := json.Marshal(update.Index{Versions: []update.Entry{{Version: version}}})
	b["channels/rc.json"] = idx
	b["channels/rc.sig"] = ed25519.Sign(priv, idx)
	return b
}

// newUpdatesEnv is a control server running v0.3.0-rc.1 with a release
// bucket offering v0.3.0-rc.2.
func newUpdatesEnv(t *testing.T) (*env, string) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	reqDir := filepath.Join(t.TempDir(), "requests")
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		c := &update.Checker{Pool: d.Pool, Box: d.Box, Running: "v0.3.0-rc.1", Keys: []ed25519.PublicKey{pub}, Now: time.Now,
			NewSource: func(string, string, string, string) update.Source { return signedBucket(priv, "v0.3.0-rc.2") }}
		d.Updates = c
		d.Updater = &update.Starter{Checker: c, Registry: d.Actions, Dir: filepath.Join(t.TempDir(), "updates"), RequestDir: reqDir,
			Backup: func(context.Context) error { return nil }, Recent: func(context.Context) (bool, error) { return false, nil },
			Free: func(string) (int64, error) { return 1 << 40, nil }}
		d.UpdateBackupSet = func(context.Context) (bool, error) { return true, nil }
	})
	return e, reqDir
}

func TestUpdatesAdminOnly(t *testing.T) {
	e, _ := newUpdatesEnv(t)
	c, ws := e.admin()
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	for _, call := range [][2]string{{"GET", "/api/v1/admin/updates"}, {"POST", "/api/v1/admin/updates/check"},
		{"POST", "/api/v1/admin/updates/apply"}, {"PUT", "/api/v1/admin/updates/settings"}, {"PUT", "/api/v1/admin/updates/source"}, {"DELETE", "/api/v1/admin/updates/source"}} {
		if code, _ := e.do(dev, call[0], call[1], map[string]any{}); code != 403 {
			t.Errorf("%s %s by a member = %d, want 403", call[0], call[1], code)
		}
	}
}

func TestUpdatesStateHasNoSecret(t *testing.T) {
	e, _ := newUpdatesEnv(t)
	c, _ := e.admin()
	if code, out := e.do(c, "PUT", "/api/v1/admin/updates/source", map[string]any{"endpoint": "https://r2.example", "bucket": "releases", "keyId": "id1", "secret": "the-read-only-secret"}); code != 200 {
		t.Fatalf("set source = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", "/api/v1/admin/updates/check", nil); code != 200 || out["offer"] == nil {
		t.Fatalf("check = %d %v", code, out)
	}
	code, out := e.do(c, "GET", "/api/v1/admin/updates", nil)
	raw, _ := json.Marshal(out)
	if code != 200 || strings.Contains(string(raw), "the-read-only-secret") || out["ownStorage"] != true || out["running"] != "v0.3.0-rc.1" || out["backupSet"] != true {
		t.Fatalf("state = %d %s", code, raw)
	}
	if offer := out["offer"].(map[string]any); offer["version"] != "v0.3.0-rc.2" || offer["changelog"] != "Fixed one thing." {
		t.Fatalf("offer = %v", offer)
	}
}

func TestApplyAnswers202AndRequests(t *testing.T) {
	e, reqDir := newUpdatesEnv(t)
	c, _ := e.admin()
	e.do(c, "PUT", "/api/v1/admin/updates/source", map[string]any{"endpoint": "https://r2.example", "bucket": "releases", "keyId": "id1", "secret": "s"})
	e.do(c, "POST", "/api/v1/admin/updates/check", nil)
	if code, out := e.do(c, "POST", "/api/v1/admin/updates/apply", map[string]any{"version": "v0.3.0-rc.2"}); code != 202 {
		t.Fatalf("apply = %d %v", code, out)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(reqDir, "request.json")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_, out := e.do(c, "GET", "/api/v1/admin/updates", nil)
			t.Fatalf("no request written; state %v", out)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, out := e.do(c, "GET", "/api/v1/admin/updates", nil); out["progress"].(map[string]any)["step"] != "updating" {
		t.Fatalf("progress = %v", out["progress"])
	}
}

// Any member may read the control server's name and running version, and
// learns only that a newer version is ready, never the offer itself.
func TestControlInfoForMembers(t *testing.T) {
	e, _ := newUpdatesEnv(t)
	c, ws := e.admin()
	e.do(c, "PUT", "/api/v1/admin/updates/source", map[string]any{"endpoint": "https://r2.example", "bucket": "releases", "keyId": "id1", "secret": "s"})
	e.do(c, "POST", "/api/v1/admin/updates/check", nil)
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	code, out := e.do(dev, "GET", "/api/v1/control", nil)
	if code != 200 || out["name"] != "control-01" || out["running"] != "v0.3.0-rc.1" || out["newerReady"] != true {
		t.Fatalf("member control info = %d %v", code, out)
	}
	if _, ok := out["offer"]; ok {
		t.Fatalf("member saw the offer: %v", out)
	}
}

// A member learns whether an update is running, so the control server reads
// Updating then rather than a state nobody checked (#1778).
func TestControlInfoSaysUpdating(t *testing.T) {
	e, _ := newUpdatesEnv(t)
	c, ws := e.admin()
	dev, _ := e.join(c, ws, "dev2@example.com", "developer")
	if _, out := e.do(dev, "GET", "/api/v1/control", nil); out["updating"] != false {
		t.Fatalf("idle: %v", out)
	}
	e.do(c, "PUT", "/api/v1/admin/updates/source", map[string]any{"endpoint": "https://r2.example", "bucket": "releases", "keyId": "id1", "secret": "s"})
	e.do(c, "POST", "/api/v1/admin/updates/check", nil)
	if code, out := e.do(c, "POST", "/api/v1/admin/updates/apply", map[string]any{"version": "v0.3.0-rc.2"}); code != 202 {
		t.Fatalf("apply = %d %v", code, out)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, out := e.do(dev, "GET", "/api/v1/control", nil)
		if out["updating"] == true {
			if _, ok := out["progress"]; ok {
				t.Fatalf("member saw the progress: %v", out)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("never updating: %v", out)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
