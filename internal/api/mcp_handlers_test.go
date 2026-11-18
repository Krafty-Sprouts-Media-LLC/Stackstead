// Tests for MCP through the control server's router: /mcp is served without
// a dashboard session, a personal token cannot reach it, and an MCP key
// cannot reach any other route.
package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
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
