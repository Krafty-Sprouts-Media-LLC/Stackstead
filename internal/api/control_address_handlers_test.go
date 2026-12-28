// Tests for the dashboard address routes: instance admins see the address and
// switch to their own domain; DNS that points elsewhere gets a plain message.
package api_test

import (
	"context"
	"net"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/control"
)

type dns map[string]string

func (d dns) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if ip, ok := d[host]; ok {
		return []net.IPAddr{{IP: net.ParseIP(ip)}}, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func newControlEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.srv.Close()
	addr, err := control.Load(context.Background(), e.deps.Pool, "https://49-12-188-31.sslip.io")
	if err != nil {
		t.Fatal(err)
	}
	addr.SetHelper("https://49-12-188-31.sslip.io:7443", false)
	e.deps.Control, e.deps.TLSMode = addr, "auto"
	e.deps.Actions = actions.NewRegistry(e.deps.Pool) // NewRouter registers the workspace actions again
	control.RegisterActions(e.deps.Actions, control.Deps{
		Address:  addr,
		Resolver: dns{"elsewhere.example.com": "203.0.113.9", "panel.example.com": "49.12.188.31"},
		OurIPs:   func(context.Context) ([]net.IP, error) { return []net.IP{net.ParseIP("49.12.188.31")}, nil },
		Obtain:   func(context.Context, string) error { return nil },
	})
	e.srv = httptest.NewServer(api.NewRouter(e.deps))
	t.Cleanup(e.srv.Close)
	return e
}

func TestControlAddress_AdminSeesAndChanges(t *testing.T) {
	e := newControlEnv(t)
	c, _ := e.admin()
	code, out := e.do(c, "GET", "/api/v1/admin/control", nil)
	if code != 200 || out["primary"] != "49-12-188-31.sslip.io" || out["publicUrl"] != "https://49-12-188-31.sslip.io" || out["tls"] != "auto" {
		t.Fatalf("control = %d %v", code, out)
	}
	if older, _ := out["helperOlderUrls"].([]any); out["helperUrl"] != "https://49-12-188-31.sslip.io:7443" || len(older) != 0 {
		t.Fatalf("helper addresses = %v %v", out["helperUrl"], out["helperOlderUrls"])
	}

	code, out = e.do(c, "POST", "/api/v1/admin/control/address", map[string]any{"host": "elsewhere.example.com"})
	if code != 422 || !strings.Contains(errMessage(out), "points to 203.0.113.9, not this server (49.12.188.31)") {
		t.Fatalf("wrong DNS = %d %v", code, out)
	}

	code, out = e.do(c, "POST", "/api/v1/admin/control/address", map[string]any{"host": "panel.example.com"})
	if code != 200 || out["publicUrl"] != "https://panel.example.com" {
		t.Fatalf("change = %d %v", code, out)
	}
	_, out = e.do(c, "GET", "/api/v1/admin/control", nil)
	if hosts, _ := out["hosts"].([]any); out["primary"] != "panel.example.com" || len(hosts) != 2 {
		t.Fatalf("after change = %v", out)
	}
	// The helper address moved with it, and the old one is still listed (issue 882).
	if older, _ := out["helperOlderUrls"].([]any); out["helperUrl"] != "https://panel.example.com:7443" || len(older) != 1 || older[0] != "https://49-12-188-31.sslip.io:7443" {
		t.Fatalf("helper addresses after change = %v %v", out["helperUrl"], out["helperOlderUrls"])
	}
}

func TestControlAddress_InstanceAdminsOnly(t *testing.T) {
	e := newControlEnv(t)
	adminC, _ := e.admin()
	_, out := e.do(adminC, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	token := out["inviteUrl"].(string)[strings.LastIndex(out["inviteUrl"].(string), "/")+1:]
	chidi := e.client()
	e.do(chidi, "POST", "/api/v1/invites/accept", map[string]any{"token": token, "password": "chidi long password"})
	if code, _ := e.do(chidi, "GET", "/api/v1/admin/control", nil); code != 403 {
		t.Fatalf("non-admin read = %d", code)
	}
	if code, _ := e.do(chidi, "POST", "/api/v1/admin/control/address", map[string]any{"host": "panel.example.com"}); code != 403 {
		t.Fatalf("non-admin change = %d", code)
	}
}

// Links follow the address: an invite created after the change uses the new one.
func TestControlAddress_InviteLinksFollowNewAddress(t *testing.T) {
	e := newControlEnv(t)
	e.srv.Close()
	e.deps.PublicURLFunc = e.deps.Control.PublicURL
	e.deps.Actions = actions.NewRegistry(e.deps.Pool)
	control.RegisterActions(e.deps.Actions, control.Deps{
		Address: e.deps.Control, Resolver: dns{"panel.example.com": "49.12.188.31"},
		OurIPs: func(context.Context) ([]net.IP, error) { return []net.IP{net.ParseIP("49.12.188.31")}, nil },
		Obtain: func(context.Context, string) error { return nil },
	})
	e.srv = httptest.NewServer(api.NewRouter(e.deps))
	c, ws := e.admin()
	e.do(c, "POST", "/api/v1/admin/control/address", map[string]any{"host": "panel.example.com"})
	_, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "ada@example.com", "role": "developer"})
	if u, _ := out["inviteUrl"].(string); !strings.HasPrefix(u, "https://panel.example.com/invite/") {
		t.Fatalf("invite link = %v", out)
	}
}

// Renaming the control server (#2515): every member sees the new name at
// once, only an instance admin sets it, and its Activity lists it.
func TestControlRename(t *testing.T) {
	e := newControlEnv(t)
	c, ws := e.admin()
	owner, _ := e.join(c, ws, "owner2@example.com", "owner")
	if code, _ := e.do(owner, "PATCH", "/api/v1/control", map[string]any{"name": "mine"}); code != 403 {
		t.Fatalf("workspace owner = %d, want 403", code)
	}
	if code, out := e.do(c, "PATCH", "/api/v1/control", map[string]any{"name": "no spaces"}); code != 422 {
		t.Fatalf("bad name = %d %v", code, out)
	}
	if code, out := e.do(c, "PATCH", "/api/v1/control", map[string]any{"name": "hub"}); code != 200 {
		t.Fatalf("rename = %d %v", code, out)
	}
	if code, out := e.do(owner, "GET", "/api/v1/control", nil); code != 200 || out["name"] != "hub" {
		t.Fatalf("control = %d %v", code, out)
	}
	_, out := e.do(c, "GET", "/api/v1/admin/activity?kind=settings", nil)
	items, _ := out["items"].([]any)
	if len(items) == 0 || items[0].(map[string]any)["action"] != "control.rename" {
		t.Fatalf("settings activity = %v", items)
	}
}
