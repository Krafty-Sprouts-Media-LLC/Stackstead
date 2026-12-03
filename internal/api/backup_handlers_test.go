// Tests for the backups API: storages are listed without their secret key,
// only admins save them, and the key's state is readable.
package api_test

import (
	"context"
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

// A deleted app's backups (#1031): the dialog's preview, the delete that
// keeps them, the list on Backups, and who may restore.
func TestDeletedAppBackupsAPI(t *testing.T) {
	e := newBackupEnv(t)
	c, ws := e.admin()
	project, _, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	code, st := e.do(c, "POST", base+"/backups/storages", map[string]any{"name": "B2", "endpoint": "s3.example.com",
		"bucket": "shop-backups", "accessKeyId": "AK1", "secretKey": "k"})
	if code != 200 {
		t.Fatalf("storage = %d %v", code, st)
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `insert into backup_runs (id, workspace_id, service_id, storage_id, part, status, snapshot_id, bytes, finished_at)
		values ($1, $2, $3, $4, 'settings', 'succeeded', 'abcdef0123456789', 2048, now())`, uuid.New(), ws, svc, st["id"]); err != nil {
		t.Fatal(err)
	}
	code, pre := e.do(c, "GET", base+"/projects/"+project+"/backups-on-delete", nil)
	if code != 200 || pre["points"] != float64(1) || pre["keepUntil"] == nil {
		t.Fatalf("on delete = %d %v", code, pre)
	}
	code, out := e.do(c, "DELETE", base+"/projects/"+project, map[string]any{"withParts": true})
	if code != 200 || out["backupsKeptUntil"] == nil {
		t.Fatalf("delete = %d %v", code, out)
	}
	var list struct {
		Apps []map[string]any `json:"apps"`
	}
	_ = json.Unmarshal([]byte(e.raw(c, base+"/backups/deleted")), &list)
	if len(list.Apps) != 1 || list.Apps[0]["name"] != "Booking" || list.Apps[0]["state"] != "kept" {
		t.Fatalf("deleted = %+v", list.Apps)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	id := list.Apps[0]["id"].(string)
	if code, _ := e.do(dev, "POST", base+"/backups/deleted/"+id+"/restore", map[string]any{"name": "Booking"}); code != 403 {
		t.Fatalf("developer restore = %d, want 403", code)
	}
	if code, _ := e.do(c, "POST", base+"/backups/deleted/"+uuid.NewString()+"/restore", map[string]any{"name": "Booking"}); code != 404 {
		t.Fatalf("unknown restore = %d, want 404", code)
	}
}

// The screen asks before a save that lowers a keep: the API says whether
// it does, and about how many points go (#1271).
func TestBackupPolicyLowering(t *testing.T) {
	e := newBackupEnv(t)
	c, ws := e.admin()
	p := backups.Policy{WorkspaceID: uuid.MustParse(ws), Name: "Long", Every: "day", At: "03:00", KeepDaily: 7, KeepMonthly: 24}
	if err := backups.SavePolicy(context.Background(), e.deps.Pool, &p); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + ws + "/backups/policies/" + p.ID.String() + "/lowering"
	code, out := e.do(c, "POST", path, map[string]any{"keepDaily": 7, "keepMonthly": 6})
	if code != 200 || out["lowers"] != true || out["removes"] != float64(0) || !strings.Contains(out["words"].(string), "fewer") {
		t.Fatalf("lowering = %d %v", code, out)
	}
	code, out = e.do(c, "POST", path, map[string]any{"keepDaily": 14, "keepMonthly": 24})
	if code != 200 || out["lowers"] != false {
		t.Fatalf("raising = %d %v", code, out)
	}
	// Only those who may save a policy are told what a save would remove
	// (#1290).
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "POST", path, map[string]any{"keepDaily": 7, "keepMonthly": 6}); code != 403 {
		t.Fatalf("developer lowering = %d, want 403", code)
	}
}
