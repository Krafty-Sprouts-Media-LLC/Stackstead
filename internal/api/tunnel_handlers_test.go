// Tests for database tunnels through the API: who may open one, the bytes
// going both ways, and the record in Activity.
package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func (e *env) dialTunnel(token, ws, db string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(e.srv.URL, "http") + "/api/v1/workspaces/" + ws + "/databases/" + db + "/tunnel"
	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}})
}

func (e *env) personalToken(t *testing.T, c *http.Client, ws string) string {
	t.Helper()
	_, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	return out["token"].(string)
}

func TestTunnel_DeveloperRefusedUnlessAllowed(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, _, _ := e.project(t, owner, ws)
	_, d := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/databases", map[string]any{"name": "orders-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	devTok := e.personalToken(t, dev, ws)
	_, res, err := e.dialTunnel(devTok, ws, db)
	if err == nil || res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("developer without permission = %v %v", res, err)
	}
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	if _, res, err := e.dialTunnel(e.personalToken(t, viewer, ws), ws, db); err == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer = %v %v", res, err)
	}
	e.do(owner, "PUT", "/api/v1/workspaces/"+ws+"/databases/"+db+"/tunnel-access", map[string]any{"allow": true})
	c, _, err := e.dialTunnel(devTok, ws, db)
	if err != nil {
		t.Fatalf("developer after an admin allowed it = %v", err)
	}
	_ = c.Close(websocket.StatusNormalClosure, "")
}

func TestTunnel_BytesAndActivity(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, _, _ := e.project(t, owner, ws)
	_, d := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/databases", map[string]any{"name": "orders-db", "engine": "postgres", "version": "18"})
	c, _, err := e.dialTunnel(e.personalToken(t, owner, ws), ws, d["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageBinary, []byte("SELECT 1;")); err != nil {
		t.Fatal(err)
	}
	typ, got, err := c.Read(ctx)
	if err != nil || typ != websocket.MessageBinary || string(got) != "SELECT 1;" {
		t.Fatalf("read = %v %q %v", typ, got, err)
	}
	_ = c.Close(websocket.StatusNormalClosure, "done")
	deadline := time.Now().Add(3 * time.Second)
	for {
		raw := e.raw(owner, "/api/v1/workspaces/"+ws+"/activity")
		if strings.Contains(raw, "Opened a database tunnel to orders-db") && strings.Contains(raw, "Closed the database tunnel to orders-db") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("activity = %s", raw)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
