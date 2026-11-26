// Tests for terminals through the API (Phase 9, task 2): only a signed-in
// person opens one (never a token), the page must be the dashboard's own,
// a refusal still answers with words, and bytes go both ways.
package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// termHelper is a connected helper whose shell repeats what is typed.
type termHelper struct {
	m *terminals.Manager
}

func (h *termHelper) Send(_ context.Context, server uuid.UUID, typ string, body any) error {
	if typ == proto.TypeTermOpen {
		o := body.(proto.TermOpen)
		raw, _ := json.Marshal(proto.TermOpened{StreamID: o.StreamID, Copy: 1, Of: 1, As: "root"})
		go h.m.Handle(context.Background(), server, proto.Envelope{V: proto.Version, Type: proto.TypeTermOpened, Body: raw})
	}
	return nil
}

func (h *termHelper) SendFrame(_ context.Context, server uuid.UUID, id uint32, p []byte) error {
	back := append([]byte(nil), p...)
	go h.m.Frame(server, id, back)
	return nil
}

func (h *termHelper) Hello(uuid.UUID) (proto.Hello, bool) {
	return proto.Hello{Caps: &proto.HelperCaps{Terminals: true}}, true
}

func newTerminalEnv(t *testing.T) *env {
	t.Helper()
	h := &termHelper{}
	return newServerEnvChange(t, &healthyServer{}, func(d *api.Deps) {
		h.m = terminals.New(d.Pool, h)
		h.m.Box = d.Box
		h.m.Register(d.Actions)
		d.Terminals = h.m
	})
}

func (e *env) dialTerminal(c *http.Client, ws, query string, header http.Header) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(e.srv.URL, "http") + "/api/v1/workspaces/" + ws + "/terminals?" + query
	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: c, HTTPHeader: header})
}

func readEvent(t *testing.T, c *websocket.Conn) terminals.Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var ev terminals.Event
	_ = json.Unmarshal(b, &ev)
	return ev
}

func TestTerminal_OpensAndRelays(t *testing.T) {
	e := newTerminalEnv(t)
	owner, ws := e.admin()
	p, env, _, _ := e.project(t, owner, ws)
	c, _, err := e.dialTerminal(owner, ws, "app="+p+"&env="+env+"&part=web&cols=80&rows=24", nil)
	if err != nil {
		t.Fatal(err)
	}
	if ev := readEvent(t, c); ev.Type != "opened" || ev.As != "root" || ev.ClosesAfter != 900 {
		t.Fatalf("first = %+v", ev)
	}
	ctx := context.Background()
	_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"input","data":"ls\r"}`))
	if ev := readEvent(t, c); ev.Type != "output" || ev.Data != "ls\r" {
		t.Fatalf("output = %+v", ev)
	}
	_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"end"}`))
	if ev := readEvent(t, c); ev.Type != "closed" || ev.Reason != "end" {
		t.Fatalf("closed = %+v", ev)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		raw := e.raw(owner, "/api/v1/workspaces/"+ws+"/activity")
		if strings.Contains(raw, "Opened a terminal in web (copy 1) of Booking (production) on main-01") && strings.Contains(raw, "Closed the terminal in web of Booking") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("activity = %s", raw)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// A viewer's terminal is refused, with words the page can show.
func TestTerminal_ViewerRefusedWithWords(t *testing.T) {
	e := newTerminalEnv(t)
	owner, ws := e.admin()
	p, env, _, _ := e.project(t, owner, ws)
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	c, _, err := e.dialTerminal(viewer, ws, "app="+p+"&env="+env+"&part=web", nil)
	if err != nil {
		t.Fatal(err)
	}
	if ev := readEvent(t, c); ev.Type != "closed" || ev.Reason != "access" || !strings.Contains(ev.Words, "developer role") {
		t.Fatalf("viewer = %+v", ev)
	}
}

// Access tokens never open terminals, even a personal token of an owner.
func TestTerminal_TokenCannotOpen(t *testing.T) {
	e := newTerminalEnv(t)
	owner, ws := e.admin()
	p, env, _, _ := e.project(t, owner, ws)
	tok := e.personalToken(t, owner, ws)
	_, res, err := e.dialTerminal(http.DefaultClient, ws, "app="+p+"&env="+env+"&part=web", http.Header{"Authorization": {"Bearer " + tok}})
	if err == nil || res == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token = %v %v", res, err)
	}
}

// A page on another site cannot open a terminal with the person's cookie.
func TestTerminal_OriginChecked(t *testing.T) {
	e := newTerminalEnv(t)
	owner, ws := e.admin()
	p, env, _, _ := e.project(t, owner, ws)
	_, res, err := e.dialTerminal(owner, ws, "app="+p+"&env="+env+"&part=web", http.Header{"Origin": {"https://evil.example"}})
	if err == nil || res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("other origin = %v %v", res, err)
	}
	c, _, err := e.dialTerminal(owner, ws, "app="+p+"&env="+env+"&part=web", http.Header{"Origin": {e.srv.URL}})
	if err != nil {
		t.Fatalf("own origin: %v", err)
	}
	if ev := readEvent(t, c); ev.Type != "opened" {
		t.Fatalf("own origin = %+v", ev)
	}
}
