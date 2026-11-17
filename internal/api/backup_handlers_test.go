// Tests for the backups API: storages are listed without their secret key,
// only admins save them, and the key's state is readable.
package api_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
)

func newBackupEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, func(d *api.Deps) {
		d.Backups = &backups.Deps{Pool: d.Pool, Box: d.Box, Online: func(uuid.UUID) bool { return false }, Logf: t.Logf}
	})
}

func TestBackupStoragesListedWithoutSecret(t *testing.T) {
	e := newBackupEnv(t)
	c, ws := e.admin()
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/backups/storages", map[string]any{"name": "B2", "endpoint": "s3.example.com",
		"bucket": "shop-backups", "accessKeyId": "AK1", "secretKey": "very-secret-key"})
	if code != 200 || out["id"] == nil {
		t.Fatalf("save = %d %v", code, out)
	}
	raw := e.raw(c, "/api/v1/workspaces/"+ws+"/backups/storages")
	if strings.Contains(raw, "very-secret-key") || strings.Contains(strings.ToLower(raw), "secret") {
		t.Fatalf("list carries the secret: %s", raw)
	}
	var list struct {
		Storages []map[string]any `json:"storages"`
	}
	_ = json.Unmarshal([]byte(raw), &list)
	if len(list.Storages) != 1 || list.Storages[0]["name"] != "B2" || list.Storages[0]["ready"] != false {
		t.Fatalf("list = %s", raw)
	}
}

func TestBackupStorageSaveNeedsAdmin(t *testing.T) {
	e := newBackupEnv(t)
	c, ws := e.admin()
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	code, _ := e.do(dev, "POST", "/api/v1/workspaces/"+ws+"/backups/storages", map[string]any{"name": "B2", "endpoint": "s3.example.com",
		"bucket": "shop-backups", "accessKeyId": "AK1", "secretKey": "k"})
	if code != 403 {
		t.Fatalf("developer save = %d, want 403", code)
	}
	if code, _ := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/backups/storages", nil); code != 200 {
		t.Fatalf("developer list = %d, want 200", code)
	}
}

func TestBackupKeyStateBeforeAnyStorage(t *testing.T) {
	e := newBackupEnv(t)
	c, ws := e.admin()
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/backups/key", nil)
	if code != 200 || out["made"] != false {
		t.Fatalf("key = %d %v", code, out)
	}
}

func TestBackupCoverageAndBackUpNowWithoutPolicy(t *testing.T) {
	e := newBackupEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/backups/coverage", nil)
	list, _ := out["services"].([]any)
	// The instance admin sees Stackstead's own backup first, then the service.
	if code != 200 || len(list) != 2 || list[0].(map[string]any)["name"] != "Stackstead itself" ||
		list[1].(map[string]any)["serviceId"] != svc || list[1].(map[string]any)["state"] != "none" {
		t.Fatalf("coverage = %d %v", code, out)
	}
	code, out = e.do(c, "POST", "/api/v1/workspaces/"+ws+"/services/"+svc+"/backup/run", map[string]any{})
	if code != 422 || !strings.Contains(errMessage(out), "follows no backup policy") {
		t.Fatalf("back up now = %d %v", code, out)
	}
	if code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/backups/runs?service="+svc, nil); code != 200 || out["runs"] == nil {
		t.Fatalf("runs = %d %v", code, out)
	}
}
