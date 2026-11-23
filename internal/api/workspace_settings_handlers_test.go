// Tests for a workspace's own settings (v6 Settings, General): its name and
// the address new apps get, read in one call; renaming it.
package api_test

import (
	"context"
	"testing"
)

func TestWorkspaceSettingsReadAndRename(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base := "/api/v1/workspaces/" + ws

	code, out := e.do(c, "GET", base+"/settings", nil)
	if code != 200 || out["name"] == "" || out["appDomain"] != "" {
		t.Fatalf("settings = %d %v", code, out)
	}
	_, _ = e.deps.Pool.Exec(context.Background(), `update workspaces set app_domain = 'apps.example.com' where id = $1`, ws)
	if _, out = e.do(c, "GET", base+"/settings", nil); out["appDomain"] != "apps.example.com" {
		t.Fatalf("appDomain = %v", out["appDomain"])
	}

	if code, out = e.do(c, "PUT", base+"/name", map[string]any{"name": "  Krafty Sprouts  "}); code != 200 {
		t.Fatalf("rename = %d %v", code, out)
	}
	if _, out = e.do(c, "GET", base+"/settings", nil); out["name"] != "Krafty Sprouts" {
		t.Fatalf("name after rename = %v", out["name"])
	}
	var n int
	_ = e.deps.Pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and summary like 'Renamed the workspace%'`, ws).Scan(&n)
	if n != 1 {
		t.Fatalf("activity rows = %d", n)
	}

	if code, _ = e.do(c, "PUT", base+"/name", map[string]any{"name": "   "}); code != 422 {
		t.Fatalf("empty name = %d, want 422", code)
	}
}

func TestWorkspaceRenameNeedsAnAdmin(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	base := "/api/v1/workspaces/" + ws
	if code, _ := e.do(dev, "GET", base+"/settings", nil); code != 200 {
		t.Fatalf("a developer reads the settings: %d", code)
	}
	if code, _ := e.do(dev, "PUT", base+"/name", map[string]any{"name": "Mine now"}); code == 200 {
		t.Fatal("a developer renamed the workspace")
	}
	outsider := e.client()
	if code, _ := e.do(outsider, "GET", base+"/settings", nil); code != 401 && code != 404 {
		t.Fatalf("an outsider = %d", code)
	}
}
