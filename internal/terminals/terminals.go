// Package terminals runs terminal sessions on the control server (Phase 9).
// The browser talks to the control server over a WebSocket; the control
// server carries the bytes to the helper as a stream on the helper's
// existing connection, like a database tunnel. This package keeps who may
// open a terminal, the limits (15 minutes without input, 4 hours, 3 per
// person), and checks again every few seconds that the person still may:
// a session whose right is gone ends within seconds.
//
// Opening is the action terminal.open (developers and up in apps they can
// see; owners only on a server), recorded in Activity. How a session ended
// is recorded as a follow-up of that action.
package terminals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Limits (design section 5.2).
const (
	IdleAfter    = 15 * time.Minute
	MaxFor       = 4 * time.Hour
	PerPerson    = 3
	RecheckEvery = 5 * time.Second
	// openWait is how long the helper has to start the shell.
	openWait = 20 * time.Second
)

// Why a session ended, or could not open. The browser shows Words.
const (
	EndEnd       = "end"        // the person pressed End
	EndIdle      = "idle"       // 15 minutes without input
	EndLimit     = "limit"      // 4 hours
	EndServer    = "server"     // the server is not connected, or went away
	EndOff       = "off"        // terminals are off for the server
	EndAccess    = "access"     // the person may not (or no longer) use it
	EndExited    = "exited"     // the shell exited
	EndNoShell   = "no-shell"   // the image has no shell
	EndStopped   = "stopped"    // the part is not running
	EndFailed    = "failed"     // the helper could not start it
	EndOldHelper = "old-helper" // the server's helper is older than terminals
	EndTooMany   = "too-many"   // 3 open already
	EndPage      = "page"       // the page closed
	EndMoving    = "moving"     // a move locked the database's app (#546)
)

// Hub carries messages and frames to helpers (fleet.Hub).
type Hub interface {
	Send(ctx context.Context, server uuid.UUID, typ string, body any) error
	SendFrame(ctx context.Context, server uuid.UUID, streamID uint32, p []byte) error
	Hello(server uuid.UUID) (proto.Hello, bool)
}

// Target is what to open: a part's running copy, or a server.
type Target struct {
	Kind      string    `json:"kind"` // proto.TermPart or proto.TermServer
	ServiceID uuid.UUID `json:"serviceId,omitzero"`
	ServerID  uuid.UUID `json:"serverId,omitzero"`
	Copy      int       `json:"copy,omitempty"` // from 1; 0 is the first running copy
	Cols      int       `json:"cols,omitempty"`
	Rows      int       `json:"rows,omitempty"`
}

// Info is what was opened, named for people.
type Info struct {
	Kind        string
	WorkspaceID uuid.UUID
	ServiceID   uuid.UUID // a part's service
	ServerID    uuid.UUID
	ServerName  string
	Part        string // the part's name
	App         string // the app's (project's) name
	Environment string
	Production  bool        // the app's production copy
	Engine      string      // postgres or redis for a database part
	Volumes     []VolumeRef // the part's volumes, for the danger check
}

// where names the terminal for Activity: "in web of shop (production) on
// apps-01", or "on the server apps-01".
func (i Info) where() string {
	if i.Kind == proto.TermServer {
		return "on the server " + i.ServerName
	}
	return "in " + i.Part + " of " + i.App + " (" + i.Environment + ") on " + i.ServerName
}

// Refusal is why a terminal cannot open, for the browser.
type Refusal struct {
	Reason string
	Words  string
}

func (r *Refusal) Error() string { return r.Words }

// Event is one message to the browser.
type Event struct {
	Type        string `json:"type"` // output, opened, stopped, closed
	Data        string `json:"data,omitempty"`
	Copy        int    `json:"copy,omitempty"`
	Of          int    `json:"of,omitempty"`
	As          string `json:"as,omitempty"`
	ClosesAfter int    `json:"closesAfter,omitempty"` // seconds without input
	Reason      string `json:"reason,omitempty"`
	Words       string `json:"words,omitempty"`
	// A stopped line's box: whether this person may run it anyway, and
	// why not.
	CanRun *bool  `json:"canRun,omitempty"`
	Why    string `json:"why,omitempty"`
}

// Manager keeps the open sessions.
type Manager struct {
	Pool *pgxpool.Pool
	Hub  Hub
	// Box opens the app's secret values, to hide them in recorded lines;
	// nil records lines without their text.
	Box     *secrets.Box
	Now     func() time.Time
	Idle    time.Duration // zero means IdleAfter
	Max     time.Duration // zero means MaxFor
	Recheck time.Duration // zero means RecheckEvery
	Logf    func(string, ...any)
	// ControlMachine says whether a server is the machine the control
	// server itself runs on. A shell there reaches the control server's own
	// settings, and with them every workspace's data, so its server terminal
	// needs an instance admin as well as the workspace's owner (#1445).
	// Nil means no server is.
	ControlMachine func(server uuid.UUID) bool

	reg      *actions.Registry
	mu       sync.Mutex
	next     uint32
	sessions map[uint32]*Session
	opening  map[uuid.UUID]int // by person: those being opened, which count too
	watching bool
}

// New returns a manager over pool and hub.
func New(pool *pgxpool.Pool, hub Hub) *Manager {
	return &Manager{Pool: pool, Hub: hub, Now: time.Now, Logf: func(string, ...any) {}, sessions: map[uint32]*Session{}}
}

func (m *Manager) idle() time.Duration { return cmpDur(m.Idle, IdleAfter) }
func (m *Manager) max() time.Duration  { return cmpDur(m.Max, MaxFor) }
func (m *Manager) recheck() time.Duration {
	return cmpDur(m.Recheck, RecheckEvery)
}

func cmpDur(a, b time.Duration) time.Duration {
	if a > 0 {
		return a
	}
	return b
}

// errRefused carries a refusal out of the action's transaction.
type errRefused struct{ r *Refusal }

func (e errRefused) Error() string { return e.r.Words }

// Register adds the actions terminal.open and terminal.run-anyway to reg.
func (m *Manager) Register(reg *actions.Registry) {
	m.reg = reg
	m.registerRunAnyway(reg)
	reg.Register(actions.Definition{
		Name: "terminal.open", Risk: actions.RiskHigh, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var t Target
			if err := c.Decode(&t); err != nil {
				return actions.Result{}, err
			}
			info, err := m.resolve(ctx, tx, c.Actor, c.WorkspaceID, t)
			if err != nil {
				return actions.Result{}, err
			}
			if r := m.refuse(ctx, tx, c.Actor, info); r != nil {
				return actions.Result{}, errRefused{r}
			}
			id := uuid.Must(uuid.NewV7())
			var svc, copyN any
			if info.Kind == proto.TermPart {
				svc, copyN = info.ServiceID, max(t.Copy, 1)
			}
			if _, err := tx.Exec(ctx, `insert into terminal_sessions (id, workspace_id, user_id, kind, service_id, server_id, copy, opened_at)
				values ($1, $2, $3, $4, $5, $6, $7, $8)`, id, c.WorkspaceID, nullID(c.Actor.UserID), info.Kind, svc, info.ServerID, copyN, m.Now()); err != nil {
				return actions.Result{}, err
			}
			summary := "Opened a terminal " + info.where()
			if info.Kind == proto.TermPart {
				summary = "Opened a terminal in " + info.Part + " (copy " + strconv.Itoa(max(t.Copy, 1)) + ") of " + info.App + " (" + info.Environment + ") on " + info.ServerName
			}
			return actions.Result{
				Output:   opened{ID: id, Info: info},
				Activity: activity.Entry{Summary: summary, TargetKind: targetKind(info), TargetID: targetID(info)},
			}, nil
		},
	})
}

type opened struct {
	ID   uuid.UUID
	Info Info
}

func targetKind(i Info) string {
	if i.Kind == proto.TermServer {
		return "server"
	}
	return "service"
}

func targetID(i Info) string {
	if i.Kind == proto.TermServer {
		return i.ServerID.String()
	}
	return i.ServiceID.String()
}

func nullID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

// resolve finds what t names in the workspace, as the actor may see it.
func (m *Manager) resolve(ctx context.Context, q db.Querier, a actions.Actor, ws uuid.UUID, t Target) (Info, error) {
	info := Info{Kind: t.Kind, WorkspaceID: ws}
	switch t.Kind {
	case proto.TermServer:
		err := q.QueryRow(ctx, `select id, name from servers where workspace_id = $1 and id = $2 and removed_at is null`, ws, t.ServerID).
			Scan(&info.ServerID, &info.ServerName)
		if errors.Is(err, pgx.ErrNoRows) {
			return info, ErrNotFound
		}
		return info, err
	case proto.TermPart:
		s, err := services.Get(ctx, q, a, ws, t.ServiceID)
		if err != nil {
			return info, err
		}
		info.ServiceID, info.Part = s.ID, s.Name
		set := s.Settings
		if s.LiveSettings != nil {
			set = *s.LiveSettings
		}
		for _, v := range set.Volumes {
			info.Volumes = append(info.Volumes, VolumeRef{Name: v.Name, Path: v.Path})
		}
		if s.Kind == "database" {
			if d, err := databases.Of(s); err == nil {
				info.Engine = d.Engine
			}
		}
		var server *uuid.UUID
		var serverName *string
		err = q.QueryRow(ctx, `select p.name, e.name, e.server_id, srv.name,
				e.id is not distinct from p.production_env_id
			from environments e join projects p on p.id = e.project_id
			left join servers srv on srv.id = e.server_id and srv.removed_at is null
			where e.id = $1`, s.EnvironmentID).Scan(&info.App, &info.Environment, &server, &serverName, &info.Production)
		if err != nil {
			return info, err
		}
		if server == nil || serverName == nil {
			return info, &Refusal{Reason: EndServer, Words: info.Part + " has no server to run on, so there is nothing to open a shell in."}
		}
		info.ServerID, info.ServerName = *server, *serverName
		return info, nil
	}
	return info, actions.Invalid("Choose a part or a server to open a terminal in.")
}

// ErrNotFound means the server or part does not exist in the workspace.
var ErrNotFound = errors.New("not found")

// refuse says why the actor may not open (or keep) a terminal on info, or
// nil when they may. It is checked when one opens and every few seconds
// while it is open.
func (m *Manager) refuse(ctx context.Context, q db.Querier, a actions.Actor, info Info) *Refusal {
	if info.Kind == proto.TermServer && a.Role != tenancy.RoleOwner {
		return &Refusal{Reason: EndAccess, Words: "Only owners can open a terminal on a server. Your role is " + string(a.Role) + "."}
	}
	if info.Kind == proto.TermServer && !a.InstanceAdmin && m.ControlMachine != nil && m.ControlMachine(info.ServerID) {
		return &Refusal{Reason: EndAccess, Words: info.ServerName + " also runs the control server, so only an instance admin can open a terminal on it. Terminals in its apps are not affected."}
	}
	if !a.Role.AtLeast(tenancy.RoleDeveloper) {
		return &Refusal{Reason: EndAccess, Words: "Opening a terminal in an app needs the developer role or higher. Your role is " + string(a.Role) + "."}
	}
	// A database terminal runs as the database's main user, which a move's
	// quiet time cannot stop: what it wrote would be lost (#546). The
	// recheck ends one that is open when the move starts.
	if info.Kind == proto.TermPart && info.Engine != "" {
		l, err := moves.OfServices(ctx, q, info.ServiceID)
		if err != nil {
			return &Refusal{Reason: EndFailed, Words: "Could not check " + info.Part + " just now. Try again in a moment."}
		}
		if l != nil {
			return &Refusal{Reason: EndMoving, Words: l.Say("The database terminal opens again when the move ends.")}
		}
	}
	var on bool
	var by *string
	var at *time.Time
	err := q.QueryRow(ctx, `select s.terminals_on, u.email, s.terminals_changed_at from servers s
		left join users u on u.id = s.terminals_changed_by
		where s.id = $1 and s.workspace_id = $2 and s.removed_at is null`, info.ServerID, info.WorkspaceID).Scan(&on, &by, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return &Refusal{Reason: EndServer, Words: info.ServerName + " was removed, so there is no terminal to open on it."}
	}
	if err != nil {
		return &Refusal{Reason: EndFailed, Words: "Could not check " + info.ServerName + " just now. Try again in a moment."}
	}
	if !on {
		return &Refusal{Reason: EndOff, Words: offWords(info.ServerName, by, at)}
	}
	hello, ok := m.Hub.Hello(info.ServerID)
	if !ok {
		return &Refusal{Reason: EndServer, Words: info.ServerName + " is not connected. Nothing changed on it. Check it in Servers, then open a new terminal."}
	}
	if !hello.SupportsTerminals() {
		return &Refusal{Reason: EndOldHelper, Words: "Update this server's helper to use terminals. " + info.ServerName + " runs a helper from before terminals."}
	}
	return nil
}

// offWords is the sentence for a server whose terminals are off.
func offWords(server string, by *string, at *time.Time) string {
	w := "Terminals are off for " + server
	switch {
	case by != nil && at != nil:
		w += " (" + *by + ", " + at.UTC().Format("2 Jan 2006 15:04") + " UTC)"
	case at != nil:
		w += " (" + at.UTC().Format("2 Jan 2006 15:04") + " UTC)"
	}
	return w + ". An owner can switch them on in the server's Settings."
}

// takePlace holds one of a person's places while a terminal opens, so several
// asked for at once cannot pass the limit together. release gives it back,
// once however often it is called.
func (m *Manager) takePlace(user uuid.UUID) (took bool, release func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.count(user)+m.opening[user] >= PerPerson {
		return false, func() {}
	}
	if m.opening == nil {
		m.opening = map[uuid.UUID]int{}
	}
	m.opening[user]++
	return true, sync.OnceFunc(func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.opening[user]--; m.opening[user] <= 0 {
			delete(m.opening, user)
		}
	})
}

// Count is how many sessions a person has open.
func (m *Manager) Count(user uuid.UUID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.count(user)
}

// count is Count for a caller that holds the lock.
func (m *Manager) count(user uuid.UUID) int {
	n := 0
	for _, s := range m.sessions {
		if s.call.Actor.UserID == user {
			n++
		}
	}
	return n
}

// Open opens a terminal for the person in call. A refusal comes back as a
// *Refusal; a session the helper could not start comes back already ended,
// with its reason.
func (m *Manager) Open(ctx context.Context, reg *actions.Registry, call actions.Call, t Target) (*Session, error) {
	// Access tokens and AI clients never open terminals: a person, signed
	// in to the dashboard, does.
	if call.Actor.Kind != actions.ActorPerson || call.Scope != nil {
		return nil, &Refusal{Reason: EndAccess, Words: "A terminal opens only in the dashboard, signed in as yourself."}
	}
	took, release := m.takePlace(call.Actor.UserID)
	defer release()
	if !took {
		return nil, &Refusal{Reason: EndTooMany, Words: "You already have 3 terminals open. End one, then open this one."}
	}
	raw, _ := json.Marshal(t)
	call.Input = raw
	out, err := reg.Execute(ctx, "terminal.open", call)
	var refused errRefused
	var r *Refusal
	switch {
	case errors.As(err, &refused):
		return nil, refused.r
	case errors.As(err, &r):
		return nil, r
	case errors.Is(err, actions.ErrForbidden):
		words := "Opening a terminal in an app needs the developer role or higher. Your role is " + string(call.Actor.Role) + "."
		return nil, &Refusal{Reason: EndAccess, Words: words}
	case err != nil:
		return nil, err
	}
	o := out.(opened)
	s := m.start(call, o)
	release() // the session counts by itself now
	s.rec.setClean(m.cleanerFor(ctx, o.Info))
	s.rec.setCheck(checkFor(o.Info))
	if err := m.Hub.Send(ctx, o.Info.ServerID, proto.TypeTermOpen, s.openMessage(t)); err != nil {
		s.end(EndServer, o.Info.ServerName+" is not connected. Nothing changed on it. Check it in Servers, then open a new terminal.", false)
		return s, nil
	}
	select {
	case <-s.ready:
	case <-s.done:
	case <-time.After(openWait):
		s.end(EndFailed, "The terminal did not start on "+o.Info.ServerName+" within 20 seconds. Nothing ran. Try again.", true)
	case <-ctx.Done():
		s.end(EndPage, pageWords, true)
	}
	return s, nil
}

const pageWords = "The session ended when the page closed. Open a new one."

// start registers a new session.
func (m *Manager) start(call actions.Call, o opened) *Session {
	now := m.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	if m.next >= proto.CopyStreamBase-proto.TermStreamBase {
		m.next = 1
	}
	s := &Session{m: m, ID: o.ID, Stream: proto.TermStreamBase + m.next, Info: o.Info, call: call,
		events: make(chan Event, 256), ready: make(chan struct{}), done: make(chan struct{}),
		opened: now, lastInput: now}
	s.rec = m.newRecorder(s)
	m.sessions[s.Stream] = s
	if !m.watching {
		m.watching = true
		go m.watch()
	}
	return s
}

// Session is one open terminal.
type Session struct {
	m      *Manager
	ID     uuid.UUID
	Stream uint32
	Info   Info
	call   actions.Call
	rec    *recorder

	events chan Event
	ready  chan struct{}
	done   chan struct{}
	once   sync.Once

	mu        sync.Mutex
	opened    time.Time
	lastInput time.Time
	readyOnce sync.Once
	first     Event // the opened event
	pending   []byte
	reason    string
	words     string
	// A line stopped by the danger list, until the person answers; the
	// last line run anyway, so the hook does not ask about it again.
	stop       *stop
	approved   string
	approvedAt time.Time
}

// openMessage is the helper's TermOpen for this session.
func (s *Session) openMessage(t Target) proto.TermOpen {
	o := proto.TermOpen{StreamID: s.Stream, Kind: s.Info.Kind, Copy: t.Copy, Cols: t.Cols, Rows: t.Rows,
		Hold: true, Protect: protectFor(checkFor(s.Info))}
	if s.Info.Kind == proto.TermPart {
		o.ServiceID = s.Info.ServiceID.String()
		switch s.Info.Engine {
		case databases.Postgres:
			o.Client = proto.TermPsql
		case databases.Redis, databases.Valkey:
			o.Client = proto.TermRedis
		case databases.MariaDB, databases.MySQL:
			o.Client = proto.TermMySQL
			o.Database = &proto.DBRef{ServiceID: o.ServiceID, Engine: s.Info.Engine}
		case databases.ClickHouse:
			o.Client = proto.TermClickHouse
			o.Database = &proto.DBRef{ServiceID: o.ServiceID, Engine: s.Info.Engine}
		default:
			o.Client = proto.TermShell
		}
	}
	return o
}

// Events are the messages for the browser: output, then closed is sent by
// whoever reads Done.
func (s *Session) Events() <-chan Event { return s.events }

// Opened is the opened event, once the helper started the shell.
func (s *Session) Opened() Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.first
}

// Done is closed when the session ends.
func (s *Session) Done() <-chan struct{} { return s.done }

// Closed is the closed event, once the session has ended.
func (s *Session) Closed() Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Event{Type: "closed", Reason: s.reason, Words: s.words}
}

// Input passes what the person typed to the shell. While a stopped line
// waits for its answer, keys go nowhere.
func (s *Session) Input(ctx context.Context, data string) error {
	select {
	case <-s.done:
		return errClosed
	default:
	}
	s.mu.Lock()
	s.lastInput = s.m.Now()
	stopped := s.stop != nil
	s.mu.Unlock()
	if stopped {
		return nil
	}
	return s.feed(ctx, []byte(data))
}

// feed records keys and sends them, up to the Enter of a stopped line.
func (s *Session) feed(ctx context.Context, p []byte) error {
	if len(p) == 0 {
		return nil
	}
	n, h := s.rec.keys(p)
	if n > 0 {
		if err := s.m.Hub.SendFrame(ctx, s.Info.ServerID, s.Stream, p[:n]); err != nil {
			return err
		}
	}
	if h != nil {
		s.hold(ctx, h, false, append([]byte(nil), p[n:]...))
	}
	return nil
}

var errClosed = errors.New("the terminal is closed")

// Resize sets the terminal's size.
func (s *Session) Resize(ctx context.Context, cols, rows int) {
	if cols < 1 || rows < 1 || cols > 1000 || rows > 1000 {
		return
	}
	_ = s.m.Hub.Send(ctx, s.Info.ServerID, proto.TypeTermResize, proto.TermResize{StreamID: s.Stream, Cols: cols, Rows: rows})
}

// End ends the session from the control server's side.
func (s *Session) End(reason string) {
	s.end(reason, s.m.wordsFor(s.Info, reason, ""), true)
}

// end ends the session once: tells the helper (unless it ended it), keeps
// how it ended, records it in Activity, and wakes whoever waits.
func (s *Session) end(reason, words string, tell bool) {
	s.once.Do(func() {
		s.mu.Lock()
		s.reason, s.words = reason, words
		opened := s.opened
		s.mu.Unlock()
		m := s.m
		m.mu.Lock()
		delete(m.sessions, s.Stream)
		m.mu.Unlock()
		if tell {
			_ = m.Hub.Send(context.Background(), s.Info.ServerID, proto.TypeTermClose, proto.TermClose{StreamID: s.Stream, Reason: proto.TermEndClosed})
		}
		close(s.done)
		m.record(s, reason, m.Now().Sub(opened))
	})
}

// record keeps how a session ended, in its row and in Activity.
func (m *Manager) record(s *Session, reason string, length time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := m.Pool.Exec(ctx, `update terminal_sessions set ended_at = $2, end_reason = $3 where id = $1`, s.ID, m.Now(), reason); err != nil {
		m.Logf("terminals: could not keep how session %s ended: %v", s.ID, err)
	}
	e := actions.Followup("terminal.close", s.call, activity.Entry{
		Summary:    "Closed the terminal " + s.Info.where() + " after " + minutes(length) + " (" + endPhrase(reason) + ")",
		TargetKind: targetKind(s.Info), TargetID: targetID(s.Info),
		Detail: map[string]any{"session": s.ID.String(), "reason": reason, "seconds": int(length.Seconds())},
	})
	if err := activity.Insert(ctx, m.Pool, e); err != nil {
		m.Logf("terminals: could not record the end of session %s: %v", s.ID, err)
	}
}

// minutes says a session's length for people.
func minutes(d time.Duration) string {
	n := int(d.Round(time.Minute) / time.Minute)
	switch {
	case d < time.Minute:
		return "less than a minute"
	case n == 1:
		return "1 minute"
	}
	return strconv.Itoa(n) + " minutes"
}

// endPhrase is how a session ended, in a few words for Activity.
func endPhrase(reason string) string {
	switch reason {
	case EndEnd:
		return "ended with End"
	case EndIdle:
		return "15 minutes without input"
	case EndLimit:
		return "open for 4 hours"
	case EndServer:
		return "the server went away"
	case EndOff:
		return "terminals switched off"
	case EndAccess:
		return "access changed"
	case EndExited:
		return "the shell exited"
	case EndNoShell:
		return "the image has no shell"
	case EndStopped:
		return "nothing was running"
	case EndPage:
		return "the page closed"
	case EndMoving:
		return "the app started moving"
	}
	return "it could not start"
}

// wordsFor is the sentence the browser shows when a session ends.
func (m *Manager) wordsFor(i Info, reason, detail string) string {
	switch reason {
	case EndEnd:
		return "You ended the session. Open a new one to keep going."
	case EndIdle:
		return "The session closed after 15 minutes without input. Open a new one to keep going."
	case EndLimit:
		return "The session closed after 4 hours, the longest one stays open. Open a new one to keep going."
	case EndServer:
		return i.ServerName + " went away (its helper disconnected), so the session ended. Nothing typed after that ran."
	case EndOff:
		return "Terminals were switched off for " + i.ServerName + ", so the session ended."
	case EndAccess:
		return "Your access changed, so the session ended."
	case EndExited:
		return "The shell exited, so the session ended. Open a new one to keep going."
	case EndNoShell:
		return "This image has no shell (common for small images). Logs and Explain still work."
	case EndStopped:
		return "Nothing is running, so there is nothing to open a shell in."
	case EndPage:
		return pageWords
	case EndMoving:
		return detail
	}
	w := "The terminal could not start on " + i.ServerName + "."
	if detail != "" {
		w += " " + detail
	}
	return w
}

// Frame takes output a helper sent for a session (the Hub's OnFrame).
func (m *Manager) Frame(server uuid.UUID, stream uint32, p []byte) {
	if stream < proto.TermStreamBase || stream >= proto.CopyStreamBase {
		return
	}
	m.mu.Lock()
	s := m.sessions[stream]
	m.mu.Unlock()
	if s == nil || s.Info.ServerID != server {
		return
	}
	s.rec.output(p)
	s.mu.Lock()
	b := append(s.pending, p...)
	cut := completeUTF8(b)
	s.pending = append([]byte(nil), b[cut:]...)
	s.mu.Unlock()
	if cut == 0 {
		return
	}
	select {
	case s.events <- Event{Type: "output", Data: string(b[:cut])}:
	case <-s.done:
	}
}

// completeUTF8 is how much of b ends on a whole character: a character
// split across frames waits for its other half.
func completeUTF8(b []byte) int {
	for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
		if utf8.RuneStart(b[i]) {
			if utf8.FullRune(b[i:]) {
				return len(b)
			}
			return i
		}
	}
	return len(b)
}

// Handle takes terminal messages from helpers.
func (m *Manager) Handle(_ context.Context, server uuid.UUID, env proto.Envelope) {
	var id struct {
		StreamID uint32 `json:"streamId"`
	}
	switch env.Type {
	case proto.TypeTermOpened, proto.TypeTermClose, proto.TypeTermEcho, proto.TypeTermCommand, proto.TypeTermAsk:
	default:
		return
	}
	if json.Unmarshal(env.Body, &id) != nil {
		return
	}
	m.mu.Lock()
	s := m.sessions[id.StreamID]
	m.mu.Unlock()
	if s == nil || s.Info.ServerID != server {
		return
	}
	switch env.Type {
	case proto.TypeTermOpened:
		var o proto.TermOpened
		if json.Unmarshal(env.Body, &o) != nil {
			return
		}
		s.rec.opened(o)
		s.readyOnce.Do(func() {
			s.mu.Lock()
			s.first = Event{Type: "opened", Copy: o.Copy, Of: o.Of, As: o.As, ClosesAfter: int(m.idle() / time.Second)}
			s.mu.Unlock()
			close(s.ready)
		})
	case proto.TypeTermClose:
		var c proto.TermClose
		if json.Unmarshal(env.Body, &c) != nil {
			return
		}
		reason := map[string]string{proto.TermEndExited: EndExited, proto.TermEndNoShell: EndNoShell, proto.TermEndNotRunning: EndStopped}[c.Reason]
		if reason == "" {
			reason = EndFailed
		}
		s.end(reason, m.wordsFor(s.Info, reason, c.Detail), false)
	case proto.TypeTermEcho:
		var e proto.TermEcho
		if json.Unmarshal(env.Body, &e) == nil {
			s.rec.setEcho(e.On)
		}
	case proto.TypeTermCommand:
		var c proto.TermCommand
		if json.Unmarshal(env.Body, &c) == nil && strings.TrimSpace(c.Line) != "" {
			s.rec.ran(strings.TrimSpace(c.Line))
		}
	case proto.TypeTermAsk:
		var a proto.TermAsk
		if json.Unmarshal(env.Body, &a) == nil {
			go s.ask(context.Background(), a)
		}
	}
}

// EndWhere ends every open session that match says, with reason: a server's
// terminals switched off, a server gone.
func (m *Manager) EndWhere(match func(*Session) bool, reason string) {
	m.mu.Lock()
	var hit []*Session
	for _, s := range m.sessions {
		if match(s) {
			hit = append(hit, s)
		}
	}
	m.mu.Unlock()
	for _, s := range hit {
		s.End(reason)
	}
}

// ServerOff ends every session on a server whose terminals were just
// switched off: its own terminal and each app's, for everyone, owners too.
func (m *Manager) ServerOff(server uuid.UUID) {
	m.EndWhere(func(s *Session) bool { return s.Info.ServerID == server }, EndOff)
}

// ServerGone ends the sessions on a server whose helper disconnected: the
// helper ended its shells when its connection dropped.
func (m *Manager) ServerGone(server uuid.UUID) {
	m.EndWhere(func(s *Session) bool { return s.Info.ServerID == server }, EndServer)
}

// watch checks every open session every Recheck: input, age, and whether
// the person still may use it.
func (m *Manager) watch() {
	t := time.NewTicker(m.recheck())
	defer t.Stop()
	for range t.C {
		m.CheckNow(context.Background())
	}
}

// CheckNow checks every open session once.
func (m *Manager) CheckNow(ctx context.Context) {
	m.mu.Lock()
	open := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		open = append(open, s)
	}
	m.mu.Unlock()
	now := m.Now()
	for _, s := range open {
		select {
		case <-s.ready:
		default:
			continue // still starting; Open's own wait covers it
		}
		s.mu.Lock()
		quiet, age := now.Sub(s.lastInput), now.Sub(s.opened)
		s.mu.Unlock()
		switch {
		case quiet >= m.idle():
			s.End(EndIdle)
			continue
		case age >= m.max():
			s.End(EndLimit)
			continue
		}
		if r := m.stillAllowed(ctx, s); r != nil {
			detail := ""
			if r.Reason == EndMoving {
				detail = r.Words // the move's own words
			}
			s.end(r.Reason, m.wordsFor(s.Info, r.Reason, detail), true)
		}
	}
}

// stillAllowed checks the person's right again, as it is now.
func (m *Manager) stillAllowed(ctx context.Context, s *Session) *Refusal {
	a := s.call.Actor
	var role string
	err := m.Pool.QueryRow(ctx, `select m.role, u.is_instance_admin from memberships m join users u on u.id = m.user_id
		where m.workspace_id = $1 and m.user_id = $2`, s.Info.WorkspaceID, a.UserID).Scan(&role, &a.InstanceAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return &Refusal{Reason: EndAccess}
	}
	if err != nil {
		return nil // the database is busy; check again next time
	}
	a.Role = tenancy.Role(role)
	if s.Info.Kind == proto.TermPart {
		_, err := services.Get(ctx, m.Pool, a, s.Info.WorkspaceID, s.Info.ServiceID)
		switch {
		case errors.Is(err, projects.ErrNotFound):
			return &Refusal{Reason: EndAccess} // removed, or no longer theirs to see
		case err != nil:
			return nil
		}
	}
	if r := m.refuse(ctx, m.Pool, a, s.Info); r != nil && r.Reason != EndFailed {
		return r
	}
	return nil
}

// String names the session, for logs.
func (s *Session) String() string { return fmt.Sprintf("terminal %s (%s)", s.ID, s.Info.where()) }
