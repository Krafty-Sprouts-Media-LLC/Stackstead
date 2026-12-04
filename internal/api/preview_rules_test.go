// An app's preview rules over the API (#1306, decision 0014): anyone in the
// workspace reads them; only admins change them or read the password.
package api_test

import (
	"context"
	"testing"
)

func TestPreviewRules_ReadByAllChangedByAdmins(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	pid, env, _, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws + "/projects/" + pid + "/previews"
	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	code, r := e.do(dev, "GET", base, nil)
	if code != 200 || r["on"] != false || r["maxOpen"] != float64(3) || r["outside"] != "ask" || r["password"] != true || r["fromEnvironmentId"] != env {
		t.Fatalf("rules = %d %v", code, r)
	}
	if code, _ := e.do(dev, "PUT", base, map[string]any{"maxOpen": 2}); code != 403 {
		t.Fatalf("developer change = %d, want 403", code)
	}
	if code, _ := e.do(dev, "POST", base+"/password", nil); code != 403 {
		t.Fatalf("developer password = %d, want 403", code)
	}
	code, out := e.do(owner, "PUT", base, map[string]any{"maxOpen": 2, "outside": "never"})
	if code != 200 || out["password"] == nil {
		t.Fatalf("admin change = %d %v, want the new password shown once", code, out)
	}
	if code, got := e.do(owner, "POST", base+"/password", nil); code != 200 || got["password"] != out["password"] {
		t.Fatalf("reveal = %d %v", code, got)
	}
	if _, r := e.do(dev, "GET", base, nil); r["maxOpen"] != float64(2) || r["outside"] != "never" || r["hasPassword"] != true {
		t.Fatalf("after = %v", r)
	}
	// "In previews" is never on production's secrets.
	var varID string
	code, v := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/variables", map[string]any{"name": "STRIPE_KEY", "value": "live-abcdefgh12345", "secret": true})
	if code != 200 {
		t.Fatalf("set = %d %v", code, v)
	}
	varID, _ = v["id"].(string)
	if code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/variables/"+varID+"/in-previews", map[string]any{"on": true}); code != 422 {
		t.Fatalf("production secret in previews = %d %v, want 422", code, out)
	}
	var in bool
	_ = e.deps.Pool.QueryRow(context.Background(), `select in_previews from variables where id = $1`, varID).Scan(&in)
	if in {
		t.Fatal("marked")
	}
}

// #1306 step 3: everyone in the workspace sees the app's previews; only
// admins allow or decline an outside pull request's commit.
func TestPreviews_ListedForAllAllowedByAdmins(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	pid, _, _, _ := e.project(t, owner, ws)
	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	id := "0193a5c0-0000-7000-8000-000000000061"
	// Previews are on, under an app domain (set as switching on would).
	if _, err := e.deps.Pool.Exec(context.Background(), `update workspaces set app_domain = 'shop.app' where id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `insert into preview_rules (project_id, workspace_id, enabled) values ($1, $2, true)`, pid, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `insert into previews (id, workspace_id, project_id, installation_id, repo_id, repo, number, title, head_sha, outside, outside_reason, state, asked_at)
		values ($1, $2, $3, 42, 7, 'acme/shop', 61, 'Fix typo', 'bbbbbbb1', true, 'from a fork', 'waiting_approval', now())`, id, ws, pid); err != nil {
		t.Fatal(err)
	}
	code, r := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/projects/"+pid+"/previews/list", nil)
	list, _ := r["previews"].([]any)
	if code != 200 || len(list) != 1 || list[0].(map[string]any)["state"] != "waiting_approval" {
		t.Fatalf("list = %d %v", code, r)
	}
	allow := "/api/v1/workspaces/" + ws + "/previews/" + id + "/allow"
	if code, _ := e.do(dev, "POST", allow, map[string]any{"sha": "bbbbbbb1"}); code != 403 {
		t.Fatalf("developer allow = %d, want 403", code)
	}
	if code, out := e.do(owner, "POST", allow, map[string]any{"sha": "bbbbbbb0"}); code != 422 {
		t.Fatalf("allow of another commit = %d %v, want 422", code, out)
	}
	if code, out := e.do(owner, "POST", allow, map[string]any{"sha": "bbbbbbb1"}); code != 200 || out["state"] != "ready" {
		t.Fatalf("allow = %d %v", code, out)
	}
}
