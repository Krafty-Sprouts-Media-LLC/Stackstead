// Dangerous commands are stopped first (Phase 9, task 4; design 5.5). The
// list itself is internal/danger, shared with the helper. Here the control
// server holds a stopped line until the person answers the box in the
// terminal: Run it anyway runs it once, Leave it drops it.
//
// Two ways a line is held:
//   - In bash with the hook holding, the hook holds the command after the
//     Enter and the helper asks (TermAsk); the answer goes back (TermAnswer).
//     This also catches a line recalled with the arrow keys.
//   - Elsewhere (sh, psql, redis-cli, or bash whose hook is off) the control
//     server holds the Enter of a typed line that matches, with whatever was
//     typed after it.
//
// Who may press Run it anyway (owner, 2026-11-26): on a production copy,
// owners and admins only; on any other copy, whoever opened the terminal;
// on a server, its owner (the only role that opens one). Each run anyway is
// the action terminal.run-anyway, so it is in Activity.
package terminals

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/danger"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// DangerContext is what a line is checked against: the client (shell, psql,
// redis), the part's volumes, and the app's folder.
type DangerContext = danger.Context

// VolumeRef is a protected folder: a volume's name, path and size.
type VolumeRef = danger.Path

// Dangerous reports whether line is on the danger list, with the words of
// the box: what it would do, and that nothing undoes it from here.
func Dangerous(line string, ctx DangerContext) (words string, ok bool) {
	what, ok := danger.Check(line, ctx)
	if !ok {
		return "", false
	}
	return wordsOf(what), true
}

func wordsOf(what string) string { return what + ", and nothing undoes it from here." }

// ProductionWords is the box's sentence for a developer on production.
const ProductionWords = "Only an owner or admin can run this on production."

// hookAgain is how long a line run anyway is not asked about again, when
// both the control server and the hook stopped it.
const hookAgain = 30 * time.Second

// serverProtect are the server's own folders a server terminal must not
// delete whole.
var serverProtect = []VolumeRef{
	{Name: "Docker's data, with every app's volumes", Path: "/var/lib/docker"},
	{Name: "Stackstead's data on this server", Path: "/var/lib/stackstead"},
	{Name: "Stackstead's settings on this server", Path: "/etc/stackstead"},
}

// stop is a line held until the person answers.
type stop struct {
	h      *held
	hook   bool   // the hook holds it; the answer goes to the helper
	rest   []byte // the Enter and what was typed after it (not hook)
	canRun bool
}

// hold stops a line: it is recorded as stopped, the browser gets the box,
// and input waits until the person answers.
func (s *Session) hold(ctx context.Context, h *held, hook bool, rest []byte) {
	canRun := s.mayRunAnyway(ctx) == nil
	s.mu.Lock()
	s.stop = &stop{h: h, hook: hook, rest: rest, canRun: canRun}
	s.mu.Unlock()
	s.rec.stopped(h.line)
	e := Event{Type: "stopped", Words: wordsOf(h.what), CanRun: &canRun}
	if !canRun {
		e.Why = ProductionWords
	}
	select {
	case s.events <- e:
	case <-s.done:
	}
}

// mayRunAnyway says why the person may not run a stopped line anyway, or
// nil when they may. Their role is read as it is now.
func (s *Session) mayRunAnyway(ctx context.Context) *Refusal {
	if s.Info.Kind != proto.TermPart || !s.Info.Production {
		return nil // the opener, on a copy that is not production, or a server's owner
	}
	role := s.call.Actor.Role
	var now string
	if err := s.m.Pool.QueryRow(ctx, `select role from memberships where workspace_id = $1 and user_id = $2`,
		s.Info.WorkspaceID, s.call.Actor.UserID).Scan(&now); err == nil {
		role = tenancy.Role(now)
	}
	if role.AtLeast(tenancy.RoleAdmin) {
		return nil
	}
	return &Refusal{Reason: EndAccess, Words: ProductionWords}
}

// RunAnyway runs the stopped line once, as the action terminal.run-anyway.
// A person who may not gets a *Refusal and the line stays held.
func (s *Session) RunAnyway(ctx context.Context) error {
	s.mu.Lock()
	st := s.stop
	s.mu.Unlock()
	if st == nil {
		return nil
	}
	call := s.call
	raw, _ := json.Marshal(runAnyway{Session: s.ID, Line: s.rec.cleaned(st.h.line)})
	call.Input = raw
	if _, err := s.m.reg.Execute(ctx, "terminal.run-anyway", call); err != nil {
		var refused errRefused
		if errors.As(err, &refused) {
			return refused.r
		}
		if errors.Is(err, actions.ErrForbidden) {
			return &Refusal{Reason: EndAccess, Words: ProductionWords}
		}
		return err
	}
	s.mu.Lock()
	if s.stop != st { // answered meanwhile
		s.mu.Unlock()
		return nil
	}
	s.stop = nil
	s.approved, s.approvedAt = st.h.line, s.m.Now()
	s.mu.Unlock()
	if st.hook {
		return s.m.Hub.Send(ctx, s.Info.ServerID, proto.TypeTermAnswer, proto.TermAnswer{StreamID: s.Stream, Run: true})
	}
	if err := s.m.Hub.SendFrame(ctx, s.Info.ServerID, s.Stream, st.rest[:1]); err != nil {
		return err
	}
	return s.feed(ctx, st.rest[1:])
}

// Leave drops the stopped line: the hook skips it, or the typed line is
// cleared (Ctrl+U) and what was typed after it is dropped.
func (s *Session) Leave(ctx context.Context) error {
	s.mu.Lock()
	st := s.stop
	s.stop = nil
	s.mu.Unlock()
	if st == nil {
		return nil
	}
	if st.hook {
		return s.m.Hub.Send(ctx, s.Info.ServerID, proto.TypeTermAnswer, proto.TermAnswer{StreamID: s.Stream, Run: false})
	}
	s.rec.left(st.h)
	return s.m.Hub.SendFrame(ctx, s.Info.ServerID, s.Stream, []byte{0x15})
}

// ask takes the hook's TermAsk: bash holds a command until the person
// answers. A line just run anyway from the control server's own box is not
// asked about twice.
func (s *Session) ask(ctx context.Context, a proto.TermAsk) {
	line := strings.TrimSpace(a.Line)
	s.mu.Lock()
	again := s.approved != "" && s.approved == line && s.m.Now().Sub(s.approvedAt) < hookAgain
	if again {
		s.approved = ""
	}
	busy := s.stop != nil
	s.mu.Unlock()
	if again {
		_ = s.m.Hub.Send(ctx, s.Info.ServerID, proto.TypeTermAnswer, proto.TermAnswer{StreamID: s.Stream, Run: true})
		return
	}
	if busy {
		_ = s.m.Hub.Send(ctx, s.Info.ServerID, proto.TypeTermAnswer, proto.TermAnswer{StreamID: s.Stream, Run: false})
		return
	}
	what, bad := danger.Check(line, s.rec.checkContext())
	if !bad {
		// This control server's list does not stop it; the helper's does.
		what = strings.TrimSpace(a.Words)
		if what == "" {
			what = "This is on the helper's list of commands that cannot be undone"
		}
	}
	s.hold(ctx, &held{line: line, what: what}, true, nil)
}

// runAnyway is terminal.run-anyway's input.
type runAnyway struct {
	Session uuid.UUID `json:"session"`
	Line    string    `json:"line"`
}

// registerRunAnyway adds the action terminal.run-anyway.
func (m *Manager) registerRunAnyway(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "terminal.run-anyway", Risk: actions.RiskHigh, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, _ pgx.Tx, c actions.Call) (actions.Result, error) {
			var in runAnyway
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s := m.byID(in.Session)
			if s == nil || s.Info.WorkspaceID != c.WorkspaceID || s.call.Actor.UserID != c.Actor.UserID {
				return actions.Result{}, actions.Invalid("That terminal is not open.")
			}
			if r := s.mayRunAnyway(ctx); r != nil {
				return actions.Result{}, errRefused{r}
			}
			return actions.Result{
				Output: map[string]any{"session": s.ID},
				Activity: activity.Entry{
					Summary:    "Ran after a warning in the terminal " + s.Info.where() + ": " + in.Line,
					TargetKind: targetKind(s.Info), TargetID: targetID(s.Info),
					Detail: map[string]any{"session": s.ID.String(), "line": in.Line},
				},
			}, nil
		},
	})
}

// byID finds an open session.
func (m *Manager) byID(id uuid.UUID) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// checkFor is what a session's lines are checked against, before the
// helper says more (the app's folder).
func checkFor(i Info) DangerContext {
	switch {
	case i.Kind == proto.TermServer:
		return DangerContext{Client: danger.ClientShell, Server: true, Volumes: serverProtect}
	case i.Engine == databases.Postgres:
		return DangerContext{Client: danger.ClientPsql}
	case databases.RedisLike(i.Engine):
		return DangerContext{Client: danger.ClientRedis}
	case databases.MySQLLike(i.Engine):
		return DangerContext{Client: danger.ClientMySQL}
	case i.Engine == databases.ClickHouse:
		return DangerContext{Client: danger.ClientClickHouse}
	}
	return DangerContext{Client: danger.ClientShell, Volumes: i.Volumes}
}

// protectFor is the TermOpen's list of protected folders.
func protectFor(c DangerContext) []proto.TermPath {
	var out []proto.TermPath
	for _, v := range c.Volumes {
		out = append(out, proto.TermPath{Name: v.Name, Path: v.Path, Size: v.Size})
	}
	return out
}
