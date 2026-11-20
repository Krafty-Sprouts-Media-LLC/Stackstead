// Tests for MCP through the control server's router: /mcp is served without
// a dashboard session, a personal token cannot reach it, and an MCP key
// cannot reach any other route.
package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestMCPKeyRefusedOnAPI(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	if _, err := e.deps.Pool.Exec(context.Background(), `update workspaces set mcp_enabled = true where id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "claude", "scope": "mcp", "allProjects": true})
	if code != 200 {
		t.Fatalf("make a key = %d %v", code, out)
	}
	key := out["token"].(string)
	if !strings.HasPrefix(key, "ss_m_") {
		t.Fatalf("key = %q", key)
	}
	if code := e.bearer(key, "GET", "/api/v1/workspaces/"+ws+"/projects", ""); code == 200 {
		t.Fatal("an MCP key reached the API")
	}
}

func TestPersonalTokenRefusedOnMCPRoute(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "cli", "scope": "personal"})
	req, _ := http.NewRequest("POST", e.srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	req.Header.Set("Authorization", "Bearer "+out["token"].(string))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a personal token on /mcp = %d, want 401", res.StatusCode)
	}
}

func TestMCPStateAndSwitch(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base := "/api/v1/workspaces/" + ws + "/mcp"
	code, out := e.do(c, "GET", base, nil)
	if code != 200 || out["enabled"] != false || out["installationEnabled"] != true || !strings.HasSuffix(out["address"].(string), "/mcp") {
		t.Fatalf("state = %d %v", code, out)
	}
	if code, out := e.do(c, "PUT", base, map[string]any{"enabled": true}); code != 200 {
		t.Fatalf("turn on = %d %v", code, out)
	}
	if _, out := e.do(c, "GET", base, nil); out["enabled"] != true {
		t.Fatalf("after turning on = %v", out)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "PUT", base, map[string]any{"enabled": false}); code != 403 {
		t.Fatalf("a developer switched MCP: %d", code)
	}
	if code, _ := e.do(c, "PUT", "/api/v1/platform/mcp", map[string]any{"enabled": false}); code != 200 {
		t.Fatalf("the instance admin turning the installation off = %d", code)
	}
	if _, out := e.do(c, "GET", base, nil); out["installationEnabled"] != false {
		t.Fatalf("after turning the installation off = %v", out)
	}
}

func TestMadeKeyHasClaudeCodeLine(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/mcp", map[string]any{"enabled": true})
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "claude", "scope": "mcp", "allProjects": true, "expiresInDays": 90})
	if code != 200 {
		t.Fatalf("make = %d %v", code, out)
	}
	line, _ := out["claudeCode"].(string)
	if !strings.HasPrefix(line, "claude mcp add --transport http stackstead ") || !strings.Contains(line, "/mcp") || !strings.Contains(line, out["token"].(string)) {
		t.Fatalf("line = %q", line)
	}
}

func (e *env) callRow(t *testing.T, ws, user, tool string) {
	t.Helper()
	var u any
	if user != "" {
		u = user
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `insert into mcp_calls (id, workspace_id, user_id, tool, result) values (gen_random_uuid(), $1, $2, $3, 'answered')`,
		ws, u, tool); err != nil {
		t.Fatal(err)
	}
}

func TestCallsOwnVersusAll(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	var me string
	_ = e.deps.Pool.QueryRow(context.Background(), `select id::text from users where email = 'k@example.com'`).Scan(&me)
	e.callRow(t, ws, me, "list_services")
	e.callRow(t, ws, devID, "search_logs")
	base := "/api/v1/workspaces/" + ws + "/mcp/calls"
	_, out := e.do(c, "GET", base, nil)
	if n := len(out["calls"].([]any)); n != 2 {
		t.Fatalf("the owner sees %d calls, want 2", n)
	}
	_, out = e.do(c, "GET", base+"?mine=1", nil)
	if n := len(out["calls"].([]any)); n != 1 {
		t.Fatalf("the owner's own = %d", n)
	}
	_, out = e.do(dev, "GET", base, nil)
	calls := out["calls"].([]any)
	if len(calls) != 1 || calls[0].(map[string]any)["tool"] != "search_logs" {
		t.Fatalf("a developer sees %v", calls)
	}
}

func TestOtherWorkspaceCallsNotShown(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	other, err := tenancy.NewStore(e.deps.Pool).CreateWorkspace(context.Background(), e.deps.Pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	e.callRow(t, other.ID.String(), "", "list_services")
	_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/mcp/calls", nil)
	if n := len(out["calls"].([]any)); n != 0 {
		t.Fatalf("another workspace's calls shown: %d", n)
	}
}

// An MCP key only looks: it cannot deploy through the CI routes, and it
// is not answered by whoami (mid-review Critical 1).
func TestMCPKeyCannotDeployOrWhoami(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/mcp", map[string]any{"enabled": true})
	_, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "claude", "scope": "mcp", "allProjects": true})
	key := out["token"].(string)
	if code, out := e.ci(t, key, "/api/v1/deploy?wait=false", `{"target":"`+svc+`","tag":"x"}`); code == 200 || code == 202 {
		t.Fatalf("an MCP key started a deploy: %d %v", code, out)
	}
	if code, out := e.ci(t, "", "/hooks/deploy/"+svc+"?t="+key, `{"tag":"x"}`); code == 200 || code == 202 {
		t.Fatalf("an MCP key started a deploy through the hook: %d %v", code, out)
	}
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/api/v1/whoami", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode == 200 {
		t.Fatal("whoami answered an MCP key")
	}
}

// Behind Stackstead's proxy the control server listens on 127.0.0.1 and
// the request keeps its public Host: /mcp must still answer (final review
// Critical 1: the SDK's DNS-rebinding guard refused it).
func TestMCPBehindTheProxy(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/mcp", map[string]any{"enabled": true})
	_, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "claude", "scope": "mcp", "allProjects": true})
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	req, _ := http.NewRequest("POST", e.srv.URL+"/mcp", strings.NewReader(body))
	req.Host = "panel.example.com"
	req.Header.Set("Authorization", "Bearer "+out["token"].(string))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("initialize behind the proxy = %d, want 200", res.StatusCode)
	}
}
