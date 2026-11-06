// Tests for API tokens: shown once and stored hashed, personal tokens act with
// the person's role, deploy tokens reach nothing but deploys, revoked tokens
// stop working, and tokens cannot manage tokens.
package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// bearer sends a request with an API token instead of a session.
func (e *env) bearer(token, method, path string, body string) int {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	if body != "" || method != "GET" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

func (e *env) project(t *testing.T, c *http.Client, ws string) (projectID, envID, svcID, groupID string) {
	t.Helper()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(c, "POST", base+"/projects", map[string]any{"name": "Booking"})
	_, env := e.do(c, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc := e.do(c, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx"})
	_, g := e.do(c, "POST", base+"/environments/"+env["id"].(string)+"/groups", map[string]any{"name": "booking"})
	return p["id"].(string), env["id"].(string), svc["id"].(string), g["id"].(string)
}

func TestToken_ShownOnceStoredHashed(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	tok, _ := out["token"].(string)
	if code != 200 || !strings.HasPrefix(tok, "ss_p_") || len(tok) < 40 {
		t.Fatalf("create = %d %v", code, out)
	}
	var stored []byte
	_ = e.deps.Pool.QueryRow(context.Background(), `select hash from api_tokens where id = $1`, out["id"]).Scan(&stored)
	if len(stored) != 32 || bytes.Contains(stored, []byte(tok)) {
		t.Fatalf("stored = %x", stored)
	}
	if raw := e.raw(owner, "/api/v1/workspaces/"+ws+"/tokens"); strings.Contains(raw, tok) || !strings.Contains(raw, "laptop") {
		t.Fatalf("list = %s", raw)
	}
	if code := e.bearer(tok, "GET", "/api/v1/workspaces/"+ws+"/projects", ""); code != 200 {
		t.Fatalf("token GET projects = %d", code)
	}
	// A token cannot make more tokens, or anything else that needs a person at a browser.
	if code := e.bearer(tok, "POST", "/api/v1/workspaces/"+ws+"/tokens", `{"name":"x","scope":"personal"}`); code != 401 {
		t.Fatalf("token creating a token = %d, want 401", code)
	}
	if code := e.bearer(tok, "GET", "/api/v1/me", ""); code != 401 {
		t.Fatalf("token on /me = %d, want 401", code)
	}
	if code := e.bearer("ss_p_notarealtoken", "GET", "/api/v1/workspaces/"+ws+"/projects", ""); code != 401 {
		t.Fatalf("made-up token = %d, want 401", code)
	}
}

func TestPersonalToken_ActsWithUserRole(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	e.project(t, owner, ws)
	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	_, out := e.do(dev, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "cursor", "scope": "personal"})
	tok := out["token"].(string)
	if code := e.bearer(tok, "GET", "/api/v1/workspaces/"+ws+"/projects", ""); code != 200 {
		t.Fatalf("developer token reading = %d", code)
	}
	if code := e.bearer(tok, "POST", "/api/v1/workspaces/"+ws+"/projects", `{"name":"New"}`); code != 403 {
		t.Fatalf("developer token creating a project = %d, want 403 (admins only)", code)
	}
	// A token works only in its own workspace, even one its owner belongs to.
	_, ownerTok := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	_, created := e.do(owner, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Elsewhere", "ownerEmail": "k@example.com"})
	other := created["workspace"].(map[string]any)["id"].(string)
	if code, out := e.do(owner, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(created)}); code != 200 {
		t.Fatalf("owner joining the second workspace = %d %v", code, out)
	}
	if code, _ := e.do(owner, "GET", "/api/v1/workspaces/"+other+"/projects", nil); code != 200 {
		t.Fatalf("owner's session in the second workspace = %d", code)
	}
	if code := e.bearer(ownerTok["token"].(string), "GET", "/api/v1/workspaces/"+other+"/projects", ""); code != 404 {
		t.Fatalf("token in another workspace = %d, want 404", code)
	}
}

func TestDeployToken_OnlyDeploysItsTarget(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, _, svc, group := e.project(t, owner, ws)
	code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "github", "scope": "deploy", "targetId": group})
	tok, _ := out["token"].(string)
	if code != 200 || !strings.HasPrefix(tok, "ss_d_") {
		t.Fatalf("create deploy token = %d %v", code, out)
	}
	for _, path := range []string{"/projects", "/services/" + svc, "/servers"} {
		if code := e.bearer(tok, "GET", "/api/v1/workspaces/"+ws+path, ""); code != 404 && code != 401 {
			t.Fatalf("deploy token on %s = %d, want refused", path, code)
		}
	}
	if code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "x", "scope": "deploy"}); code != 422 {
		t.Fatalf("deploy token without a target = %d %v", code, out)
	}
}

func TestRevokedTokenRejected(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	tok := out["token"].(string)
	if code, _ := e.do(owner, "DELETE", "/api/v1/workspaces/"+ws+"/tokens/"+out["id"].(string), nil); code != 200 {
		t.Fatalf("revoke = %d", code)
	}
	if code := e.bearer(tok, "GET", "/api/v1/workspaces/"+ws+"/projects", ""); code != 401 {
		t.Fatalf("revoked token = %d, want 401", code)
	}
	// Rotating gives a new secret and the old one stops working.
	_, out = e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "ci", "scope": "personal"})
	old := out["token"].(string)
	code, rot := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens/"+out["id"].(string)+"/rotate", nil)
	if code != 200 || rot["token"] == old {
		t.Fatalf("rotate = %d %v", code, rot)
	}
	if e.bearer(old, "GET", "/api/v1/workspaces/"+ws+"/projects", "") != 401 || e.bearer(rot["token"].(string), "GET", "/api/v1/workspaces/"+ws+"/projects", "") != 200 {
		t.Fatal("after rotating, the old token still works or the new one does not")
	}
}

func TestWhoami_TellsATokensWorkspace(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/api/v1/whoami", nil)
	req.Header.Set("Authorization", "Bearer "+out["token"].(string))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var who map[string]any
	_ = json.NewDecoder(res.Body).Decode(&who)
	if res.StatusCode != 200 || who["workspaceId"] != ws || who["email"] != "k@example.com" || who["scope"] != "personal" {
		t.Fatalf("whoami = %d %v", res.StatusCode, who)
	}
}

// Only a token's owner may rotate it: rotating returns the new secret, so an
// admin rotating someone else's token could act as them (issue #88).
func TestToken_AdminCannotRotateSomeoneElses(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	admin, _ := e.join(owner, ws, "admin@example.com", "admin")
	_, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	if code, _ := e.do(admin, "POST", "/api/v1/workspaces/"+ws+"/tokens/"+out["id"].(string)+"/rotate", nil); code != 404 {
		t.Fatalf("admin rotating the owner's token = %d, want 404", code)
	}
	if code := e.bearer(out["token"].(string), "GET", "/api/v1/workspaces/"+ws+"/projects", ""); code != 200 {
		t.Fatalf("the owner's token stopped working: %d", code)
	}
	// An admin may still revoke it.
	if code, _ := e.do(admin, "DELETE", "/api/v1/workspaces/"+ws+"/tokens/"+out["id"].(string), nil); code != 200 {
		t.Fatalf("admin revoking = %d", code)
	}
}
