// Terminals in the dashboard (Phase 9): a WebSocket from the browser to the
// control server, relayed over the server's helper connection to a shell in
// a part's running copy or on the server itself. Nothing opens on the
// server. Only a person signed in to the dashboard opens one (never an
// access token); opening is the action terminal.open, and the terminals
// package checks the person's right again every few seconds.
//
// The browser sends {"type":"input","data":...}, {"type":"resize",...},
// {"type":"end"}, and for a stopped line {"type":"runAnyway"} or
// {"type":"leave"}; it gets {"type":"opened",...}, {"type":"output",...},
// {"type":"stopped","words":...,"canRun":...,"why":...} for a line the
// danger list held, and last {"type":"closed","reason":...,"words":...}. A terminal that cannot
// open still upgrades and answers closed, so the browser can show why.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func (s *server) mountTerminals(h func(string, http.HandlerFunc)) {
	// A session, never a token: requireSession ignores Authorization.
	h("GET /api/v1/workspaces/{ws}/terminals", s.requireSession(false, s.requireWorkspace(s.openTerminal)))
}

// terminalIn is one message from the browser.
type terminalIn struct {
	Type string `json:"type"`
	Data string `json:"data"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

func (s *server) openTerminal(w http.ResponseWriter, r *http.Request) {
	t, err := s.terminalTarget(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// The default options check that the page asking is this dashboard's
	// own (its Origin names this host).
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	c.SetReadLimit(1 << 20)
	ctx := context.WithoutCancel(r.Context())
	write := func(e terminals.Event) error {
		wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		b, _ := json.Marshal(e)
		return c.Write(wctx, websocket.MessageText, b)
	}
	closeWith := func(e terminals.Event) {
		_ = write(e)
		_ = c.Close(websocket.StatusNormalClosure, e.Reason)
	}

	// Nothing is read from the browser until the shell has started: a
	// WebSocket read that is given up closes the connection. A page that
	// went away meanwhile is noticed at the first write.
	sess, err := s.Terminals.Open(ctx, s.Actions, callFor(r, nil), t)
	var refused *terminals.Refusal
	switch {
	case errors.As(err, &refused):
		closeWith(terminals.Event{Type: "closed", Reason: refused.Reason, Words: refused.Words})
		return
	case errors.Is(err, projects.ErrNotFound) || errors.Is(err, terminals.ErrNotFound):
		closeWith(terminals.Event{Type: "closed", Reason: terminals.EndAccess, Words: "That part or server is not in this workspace, or you cannot see it."})
		return
	case err != nil:
		s.Logf("terminal: could not open: %v", err)
		closeWith(terminals.Event{Type: "closed", Reason: terminals.EndFailed, Words: "The terminal could not open just now. Nothing ran. Try again in a moment."})
		return
	}
	select {
	case <-sess.Done():
		closeWith(sess.Closed())
		return
	default:
	}
	if err := write(sess.Opened()); err != nil {
		sess.End(terminals.EndPage)
		return
	}

	// Shell -> browser, until the session ends.
	go func() {
		for {
			select {
			case e := <-sess.Events():
				if err := write(e); err != nil {
					sess.End(terminals.EndPage)
					return
				}
			case <-sess.Done():
				// Output already queued goes first.
			drain:
				for {
					select {
					case e := <-sess.Events():
						_ = write(e)
					default:
						break drain
					}
				}
				closeWith(sess.Closed())
				return
			}
		}
	}()
	// Browser -> shell.
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			sess.End(terminals.EndPage)
			return
		}
		var in terminalIn
		if json.Unmarshal(b, &in) != nil {
			continue
		}
		switch in.Type {
		case "input":
			_ = sess.Input(ctx, in.Data)
		case "resize":
			sess.Resize(ctx, in.Cols, in.Rows)
		case "end":
			sess.End(terminals.EndEnd)
		case "runAnyway":
			var refused *terminals.Refusal
			if err := sess.RunAnyway(ctx); errors.As(err, &refused) {
				f := false
				_ = write(terminals.Event{Type: "refused", Words: refused.Words, CanRun: &f})
			}
		case "leave":
			_ = sess.Leave(ctx)
		}
		select {
		case <-sess.Done():
			<-time.After(50 * time.Millisecond) // let the writer send closed
			return
		default:
		}
	}
}

// terminalTarget reads what to open from the address: ?server={id}, or
// ?app={project}&env={environment}&part={name}, with &copy=, &cols=, &rows=.
func (s *server) terminalTarget(r *http.Request) (terminals.Target, error) {
	q := r.URL.Query()
	t := terminals.Target{Copy: atoi(q.Get("copy")), Cols: atoi(q.Get("cols")), Rows: atoi(q.Get("rows"))}
	if v := q.Get("server"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return t, errNotFound
		}
		t.Kind, t.ServerID = proto.TermServer, id
		return t, nil
	}
	app, err1 := uuid.Parse(q.Get("app"))
	env, err2 := uuid.Parse(q.Get("env"))
	part := q.Get("part")
	if err1 != nil || err2 != nil || part == "" {
		return t, &Error{Status: 400, Code: "bad_request", Message: "Say which part to open: app, env and part, or a server."}
	}
	err := s.Pool.QueryRow(r.Context(), `select s.id from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and e.project_id = $2 and s.environment_id = $3 and s.name = $4 and s.restore_of is null`,
		workspaceFrom(r), app, env, part).Scan(&t.ServiceID)
	if err != nil {
		return t, errNotFound
	}
	t.Kind = proto.TermPart
	return t, nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
