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

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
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

// waitClosed reads c until the tunnel closes, and returns why.
func waitClosed(t *testing.T, c *websocket.Conn, within time.Duration) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	for {
		if _, _, err := c.Read(ctx); err != nil {
			if ctx.Err() != nil {
				t.Fatal("the tunnel stayed open after its access ended")
			}
			return err.Error()
		}
	}
}

// #101: an open tunnel closes when the token it was opened with is revoked,
// and when developers' access to the database is turned off.
func TestTunnel_ClosesWhenAccessEnds(t *testing.T) {
	old := api.TunnelRecheckEvery
	api.TunnelRecheckEvery = 100 * time.Millisecond
	defer func() { api.TunnelRecheckEvery = old }()
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, _, _ := e.project(t, owner, ws)
	_, d := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/databases", map[string]any{"name": "orders-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)

	tok := e.personalToken(t, owner, ws)
	c, _, err := e.dialTunnel(tok, ws, db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `update api_tokens set revoked_at = now()`); err != nil {
		t.Fatal(err)
	}
	if why := waitClosed(t, c, 3*time.Second); !strings.Contains(why, "token") {
		t.Fatalf("closed with %q, want it to name the revoked token", why)
	}

	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	e.do(owner, "PUT", "/api/v1/workspaces/"+ws+"/databases/"+db+"/tunnel-access", map[string]any{"allow": true})
	c2, _, err := e.dialTunnel(e.personalToken(t, dev, ws), ws, db)
	if err != nil {
		t.Fatal(err)
	}
	e.do(owner, "PUT", "/api/v1/workspaces/"+ws+"/databases/"+db+"/tunnel-access", map[string]any{"allow": false})
	if why := waitClosed(t, c2, 3*time.Second); !strings.Contains(why, "access to this database's tunnel") {
		t.Fatalf("closed with %q, want it to say access ended", why)
	}
}

// #116: whether a person may open a tunnel is read without opening one or
// recording anything, and the open tunnels are listed: all of them for
// owners and admins, a person's own for anyone else.
func TestTunnel_CheckAndOpenList(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, _, _ := e.project(t, owner, ws)
	_, d := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/databases", map[string]any{"name": "orders-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	base := "/api/v1/workspaces/" + ws + "/databases/" + db
	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	activityBefore := e.raw(owner, "/api/v1/workspaces/"+ws+"/activity")

	check := func(c *http.Client) map[string]any {
		t.Helper()
		code, out := e.do(c, "GET", base+"/tunnel-check", nil)
		if code != http.StatusOK {
			t.Fatalf("check = %d %v", code, out)
		}
		return out
	}
	if out := check(owner); out["publicUrl"] == nil || out["publicUrl"] == "" {
		t.Fatalf("check gives no public address: %v", out)
	}
	if out := check(owner); out["allowed"] != true || out["open"] != float64(0) || out["max"] != float64(4) {
		t.Fatalf("owner = %v", out)
	}
	for who, c := range map[string]*http.Client{"developer": dev, "viewer": viewer} {
		if out := check(c); out["allowed"] != false || !strings.Contains(out["reason"].(string), "Only owners and admins") {
			t.Fatalf("%s = %v", who, out)
		}
	}
	if after := e.raw(owner, "/api/v1/workspaces/"+ws+"/activity"); after != activityBefore {
		t.Fatalf("a check recorded Activity:\n%s", after)
	}

	list := func(c *http.Client) []any {
		t.Helper()
		code, out := e.do(c, "GET", base+"/tunnels", nil)
		if code != http.StatusOK {
			t.Fatalf("list = %d %v", code, out)
		}
		return out["tunnels"].([]any)
	}
	if got := list(owner); len(got) != 0 {
		t.Fatalf("open before any = %v", got)
	}
	oc, _, err := e.dialTunnel(e.personalToken(t, owner, ws), ws, db)
	if err != nil {
		t.Fatal(err)
	}
	e.do(owner, "PUT", base+"/tunnel-access", map[string]any{"allow": true})
	if out := check(dev); out["allowed"] != true {
		t.Fatalf("developer once allowed = %v", out)
	}
	if got := list(dev); len(got) != 0 {
		t.Fatalf("a developer sees another person's tunnel: %v", got)
	}
	dc, _, err := e.dialTunnel(e.personalToken(t, dev, ws), ws, db)
	if err != nil {
		t.Fatal(err)
	}
	mine := list(dev)
	if len(mine) != 1 || !strings.Contains(mine[0].(map[string]any)["by"].(string), "dev@example.com") {
		t.Fatalf("developer's list = %v", mine)
	}
	all := list(owner)
	if len(all) != 2 || all[0].(map[string]any)["from"] == "" {
		t.Fatalf("owner's list = %v", all)
	}
	if out := check(owner); out["open"] != float64(1) {
		t.Fatalf("owner's count = %v", out)
	}
	_ = oc.Close(websocket.StatusNormalClosure, "")
	_ = dc.Close(websocket.StatusNormalClosure, "")
	deadline := time.Now().Add(3 * time.Second)
	for len(list(owner)) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("closed tunnels still listed: %v", list(owner))
		}
		time.Sleep(50 * time.Millisecond)
	}
}
