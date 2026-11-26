// Tests for terminal sessions on the control server (Phase 9, task 2): who
// may open one, the limits, ending within seconds when the right is gone,
// an old or missing helper, and the record in Activity. A fake hub plays
// the helper.
package terminals_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeHub is a connected helper that starts every terminal it is asked to.
type fakeHub struct {
	mu        sync.Mutex
	m         *terminals.Manager
	server    uuid.UUID
	connected bool
	caps      bool
	opens     []proto.TermOpen
	closes    []proto.TermClose
	resizes   []proto.TermResize
	answers   []proto.TermAnswer
	input     map[uint32][]byte
	answer    func(o proto.TermOpen) (string, any) // what the helper replies
}

func (h *fakeHub) Send(_ context.Context, server uuid.UUID, typ string, body any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.connected || server != h.server {
		return context.DeadlineExceeded
	}
	switch typ {
	case proto.TypeTermOpen:
		o := body.(proto.TermOpen)
		h.opens = append(h.opens, o)
		typ, reply := proto.TypeTermOpened, any(proto.TermOpened{StreamID: o.StreamID, Copy: 1, Of: 2, As: "root"})
		if h.answer != nil {
			typ, reply = h.answer(o)
		}
		raw, _ := json.Marshal(reply)
		go h.m.Handle(context.Background(), server, proto.Envelope{V: proto.Version, Type: typ, Body: raw})
	case proto.TypeTermClose:
		h.closes = append(h.closes, body.(proto.TermClose))
	case proto.TypeTermResize:
		h.resizes = append(h.resizes, body.(proto.TermResize))
	case proto.TypeTermAnswer:
		h.answers = append(h.answers, body.(proto.TermAnswer))
	}
	return nil
}

func (h *fakeHub) SendFrame(_ context.Context, _ uuid.UUID, id uint32, p []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.input[id] = append(h.input[id], p...)
	return nil
}

func (h *fakeHub) Hello(server uuid.UUID) (proto.Hello, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.connected || server != h.server {
		return proto.Hello{}, false
	}
	hello := proto.Hello{ProtocolLevel: proto.ProtocolLevel}
	if h.caps {
		hello.Caps = &proto.HelperCaps{Terminals: true}
	}
	return hello, true
}

func (h *fakeHub) set(f func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f()
}

type world struct {
	pool   *pgxpool.Pool
	box    *secrets.Box
	env    uuid.UUID
	reg    *actions.Registry
	m      *terminals.Manager
	hub    *fakeHub
	ws     uuid.UUID
	server uuid.UUID
	web    uuid.UUID
	people map[tenancy.Role]actions.Actor
	clock  *clock
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func setup(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	store := tenancy.NewStore(pool)
	ws, _ := store.CreateWorkspace(ctx, pool, "W")
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	w := &world{pool: pool, box: box, reg: actions.NewRegistry(pool), ws: ws.ID, people: map[tenancy.Role]actions.Actor{}, clock: &clock{now: time.Now()}}
	for _, role := range []tenancy.Role{tenancy.RoleOwner, tenancy.RoleAdmin, tenancy.RoleDeveloper, tenancy.RoleViewer} {
		u, err := store.CreateUser(ctx, pool, string(role)+"@example.com", "x", false)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.AddMember(ctx, pool, ws.ID, u.ID, role); err != nil {
			t.Fatal(err)
		}
		w.people[role] = actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: u.Email, Role: role}
	}
	w.server = uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-01')`, w.server, ws.ID); err != nil {
		t.Fatal(err)
	}
	projects.RegisterActions(w.reg)
	services.RegisterActions(w.reg)
	variables.RegisterActions(w.reg, box)
	owner := w.people[tenancy.RoleOwner]
	p := w.must(t, owner, "project.create", map[string]any{"name": "Shop"})
	w.env = w.must(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": w.server})["id"].(uuid.UUID)
	w.web = w.must(t, owner, "service.create", map[string]any{"environmentId": w.env, "name": "web", "image": "app"})["id"].(uuid.UUID)

	w.hub = &fakeHub{server: w.server, connected: true, caps: true, input: map[uint32][]byte{}}
	w.m = terminals.New(pool, w.hub)
	w.m.Box = box
	w.m.Now = w.clock.Now
	w.m.Recheck = time.Hour // the tests call CheckNow themselves
	w.hub.m = w.m
	w.m.Register(w.reg)
	return w
}

func (w *world) must(t *testing.T, a actions.Actor, name string, in any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: w.ws, Input: raw})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	m, _ := out.(map[string]any)
	return m
}

func (w *world) open(role tenancy.Role, t terminals.Target) (*terminals.Session, error) {
	return w.m.Open(context.Background(), w.reg, actions.Call{Actor: w.people[role], WorkspaceID: w.ws}, t)
}

func (w *world) part() terminals.Target {
	return terminals.Target{Kind: proto.TermPart, ServiceID: w.web, Cols: 80, Rows: 24}
}

func (w *world) srv() terminals.Target {
	return terminals.Target{Kind: proto.TermServer, ServerID: w.server, Cols: 80, Rows: 24}
}

func refusal(t *testing.T, err error) *terminals.Refusal {
	t.Helper()
	r, ok := err.(*terminals.Refusal)
	if !ok {
		t.Fatalf("err = %v, want a refusal", err)
	}
	return r
}

func (w *world) activity(t *testing.T) string {
	t.Helper()
	rows, err := w.pool.Query(context.Background(), `select action || ': ' || summary || ' ' || detail::text from activity order by id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func waitDone(t *testing.T, s *terminals.Session) {
	t.Helper()
	select {
	case <-s.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("the session did not end")
	}
}

func TestViewerCannotOpenApp(t *testing.T) {
	w := setup(t)
	_, err := w.open(tenancy.RoleViewer, w.part())
	if r := refusal(t, err); r.Reason != terminals.EndAccess || !strings.Contains(r.Words, "developer role") {
		t.Fatalf("refusal = %+v", r)
	}
	if len(w.hub.opens) != 0 {
		t.Fatal("the helper was asked anyway")
	}
	s, err := w.open(tenancy.RoleDeveloper, w.part())
	if err != nil || s.Opened().Type != "opened" {
		t.Fatalf("developer: %v %+v", err, s)
	}
}

func TestDeveloperCannotOpenServer(t *testing.T) {
	w := setup(t)
	for _, role := range []tenancy.Role{tenancy.RoleDeveloper, tenancy.RoleAdmin} {
		_, err := w.open(role, w.srv())
		if r := refusal(t, err); r.Reason != terminals.EndAccess || !strings.Contains(r.Words, "Only owners") {
			t.Fatalf("%s: refusal = %+v", role, r)
		}
	}
	if s, err := w.open(tenancy.RoleOwner, w.srv()); err != nil || s.Opened().As != "root" {
		t.Fatalf("owner: %v", err)
	}
	if o := w.hub.opens[0]; o.Kind != proto.TermServer || o.StreamID < proto.TermStreamBase || o.StreamID >= proto.CopyStreamBase {
		t.Fatalf("open = %+v", o)
	}
}

// Access tokens and AI clients never open terminals.
func TestTokenCannotOpen(t *testing.T) {
	w := setup(t)
	owner := w.people[tenancy.RoleOwner]
	_, err := w.m.Open(context.Background(), w.reg, actions.Call{Actor: owner, WorkspaceID: w.ws, Scope: &actions.Scope{}}, w.part())
	if r := refusal(t, err); r.Reason != terminals.EndAccess {
		t.Fatalf("with a key: %+v", r)
	}
	mcp := owner
	mcp.Kind = actions.ActorMCP
	if _, err := w.m.Open(context.Background(), w.reg, actions.Call{Actor: mcp, WorkspaceID: w.ws}, w.part()); refusal(t, err).Reason != terminals.EndAccess {
		t.Fatal("an MCP client opened a terminal")
	}
}

func TestIdleClosesAfter15Minutes(t *testing.T) {
	w := setup(t)
	s, err := w.open(tenancy.RoleDeveloper, w.part())
	if err != nil {
		t.Fatal(err)
	}
	if s.Opened().ClosesAfter != 900 {
		t.Fatalf("opened = %+v", s.Opened())
	}
	w.clock.add(14 * time.Minute)
	_ = s.Input(context.Background(), "ls\r")
	w.clock.add(14 * time.Minute)
	w.m.CheckNow(context.Background())
	select {
	case <-s.Done():
		t.Fatal("input did not keep it open")
	default:
	}
	w.clock.add(time.Minute + time.Second)
	w.m.CheckNow(context.Background())
	waitDone(t, s)
	if c := s.Closed(); c.Reason != terminals.EndIdle || !strings.Contains(c.Words, "15 minutes without input") {
		t.Fatalf("closed = %+v", c)
	}
	if len(w.hub.closes) != 1 {
		t.Fatal("the helper was not told")
	}
	if string(w.hub.input[s.Stream]) != "ls\r" {
		t.Fatalf("input = %q", w.hub.input[s.Stream])
	}
}

func TestFourHoursAtMost(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	for range 17 {
		w.clock.add(14 * time.Minute)
		_ = s.Input(context.Background(), "x")
		w.m.CheckNow(context.Background())
	}
	w.clock.add(10 * time.Minute)
	_ = s.Input(context.Background(), "x")
	w.m.CheckNow(context.Background())
	waitDone(t, s)
	if s.Closed().Reason != terminals.EndLimit {
		t.Fatalf("closed = %+v", s.Closed())
	}
}

func TestThreeAtOncePerPerson(t *testing.T) {
	w := setup(t)
	var open []*terminals.Session
	for range 3 {
		s, err := w.open(tenancy.RoleDeveloper, w.part())
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, s)
	}
	_, err := w.open(tenancy.RoleDeveloper, w.part())
	if r := refusal(t, err); r.Reason != terminals.EndTooMany || !strings.Contains(r.Words, "3 terminals open") {
		t.Fatalf("fourth = %+v", r)
	}
	// Someone else still may.
	if _, err := w.open(tenancy.RoleAdmin, w.part()); err != nil {
		t.Fatal(err)
	}
	open[0].End(terminals.EndEnd)
	if _, err := w.open(tenancy.RoleDeveloper, w.part()); err != nil {
		t.Fatalf("after ending one: %v", err)
	}
}

// Review Focus 1: a person whose role is lowered, or who is removed, loses
// the session at the next check (every 5 seconds).
func TestRoleLoweredEnds(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	srv, _ := w.open(tenancy.RoleOwner, w.srv())
	ctx := context.Background()
	_, _ = w.pool.Exec(ctx, `update memberships set role = 'viewer' where user_id = $1`, w.people[tenancy.RoleDeveloper].UserID)
	_, _ = w.pool.Exec(ctx, `update memberships set role = 'admin' where user_id = $1`, w.people[tenancy.RoleOwner].UserID)
	w.m.CheckNow(ctx)
	waitDone(t, s)
	waitDone(t, srv)
	for _, x := range []*terminals.Session{s, srv} {
		if c := x.Closed(); c.Reason != terminals.EndAccess || !strings.Contains(c.Words, "access changed") {
			t.Fatalf("closed = %+v", c)
		}
	}
}

func TestRemovedEnds(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	_, _ = w.pool.Exec(context.Background(), `delete from memberships where user_id = $1`, w.people[tenancy.RoleDeveloper].UserID)
	w.m.CheckNow(context.Background())
	waitDone(t, s)
	if s.Closed().Reason != terminals.EndAccess {
		t.Fatalf("closed = %+v", s.Closed())
	}
}

// The checks run by themselves, every Recheck.
func TestRightsCheckedOnTheirOwn(t *testing.T) {
	w := setup(t)
	w.m.Recheck = 20 * time.Millisecond
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	_, _ = w.pool.Exec(context.Background(), `delete from memberships where user_id = $1`, w.people[tenancy.RoleDeveloper].UserID)
	waitDone(t, s)
}

func TestServerOffRefusedAndEnds(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleOwner, w.srv())
	ctx := context.Background()
	_, _ = w.pool.Exec(ctx, `update servers set terminals_on = false, terminals_changed_by = $2, terminals_changed_at = now() where id = $1`, w.server, w.people[tenancy.RoleOwner].UserID)
	w.m.CheckNow(ctx)
	waitDone(t, s)
	if c := s.Closed(); c.Reason != terminals.EndOff || !strings.Contains(c.Words, "switched off for apps-01") {
		t.Fatalf("closed = %+v", c)
	}
	_, err := w.open(tenancy.RoleOwner, w.part())
	if r := refusal(t, err); r.Reason != terminals.EndOff || !strings.Contains(r.Words, "Terminals are off for apps-01 (owner@example.com, ") {
		t.Fatalf("refusal = %+v", r)
	}
}

// Review Focus 5: an older helper says so at once, never a hang.
func TestOldHelperSaysUpdate(t *testing.T) {
	w := setup(t)
	w.hub.set(func() { w.hub.caps = false })
	_, err := w.open(tenancy.RoleDeveloper, w.part())
	if r := refusal(t, err); r.Reason != terminals.EndOldHelper || !strings.HasPrefix(r.Words, "Update this server's helper to use terminals.") {
		t.Fatalf("refusal = %+v", r)
	}
	if strings.Contains(w.activity(t), "terminal.open") {
		t.Fatal("a refused open was recorded as opened")
	}
}

func TestDisconnectedServerSaysSo(t *testing.T) {
	w := setup(t)
	w.hub.set(func() { w.hub.connected = false })
	_, err := w.open(tenancy.RoleDeveloper, w.part())
	if r := refusal(t, err); r.Reason != terminals.EndServer || !strings.Contains(r.Words, "apps-01 is not connected") {
		t.Fatalf("refusal = %+v", r)
	}
}

// Review Focus 4: the helper dropping ends the sessions on its server.
func TestServerGoneEnds(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.m.ServerGone(w.server)
	waitDone(t, s)
	if c := s.Closed(); c.Reason != terminals.EndServer || !strings.Contains(c.Words, "apps-01 went away") {
		t.Fatalf("closed = %+v", c)
	}
}

// Switching terminals off ends the sessions on that server, owners' too.
func TestServerOffEnds(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleOwner, w.part())
	w.m.ServerOff(w.server)
	waitDone(t, s)
	if c := s.Closed(); c.Reason != terminals.EndOff || c.Words != "Terminals were switched off for apps-01, so the session ended." {
		t.Fatalf("closed = %+v", c)
	}
}

// What the helper says it could not do comes back as the design's sentence.
func TestHelperReasonsBecomeWords(t *testing.T) {
	for reason, want := range map[string]string{
		proto.TermEndNoShell:    "This image has no shell (common for small images). Logs and Explain still work.",
		proto.TermEndNotRunning: "Nothing is running, so there is nothing to open a shell in.",
	} {
		w := setup(t)
		w.hub.answer = func(o proto.TermOpen) (string, any) {
			return proto.TypeTermClose, proto.TermClose{StreamID: o.StreamID, Reason: reason}
		}
		s, err := w.open(tenancy.RoleDeveloper, w.part())
		if err != nil {
			t.Fatal(err)
		}
		waitDone(t, s)
		if c := s.Closed(); c.Words != want {
			t.Fatalf("%s: closed = %+v", reason, c)
		}
	}
}

func TestOpenAndCloseInActivity(t *testing.T) {
	w := setup(t)
	s, err := w.open(tenancy.RoleDeveloper, terminals.Target{Kind: proto.TermPart, ServiceID: w.web, Copy: 2})
	if err != nil {
		t.Fatal(err)
	}
	if o := w.hub.opens[0]; o.ServiceID != w.web.String() || o.Copy != 2 || o.Client != proto.TermShell {
		t.Fatalf("open = %+v", o)
	}
	w.clock.add(3 * time.Minute)
	s.End(terminals.EndEnd)
	act := w.activity(t)
	if !strings.Contains(act, "terminal.open: Opened a terminal in web (copy 2) of Shop (production) on apps-01") {
		t.Fatalf("activity = %s", act)
	}
	if !strings.Contains(act, "terminal.close: Closed the terminal in web of Shop (production) on apps-01 after 3 minutes (ended with End)") ||
		!strings.Contains(act, `"session": "`+s.ID.String()) {
		t.Fatalf("activity = %s", act)
	}
	var reason string
	_ = w.pool.QueryRow(context.Background(), `select end_reason from terminal_sessions where id = $1 and ended_at is not null`, s.ID).Scan(&reason)
	if reason != terminals.EndEnd {
		t.Fatalf("end_reason = %q", reason)
	}
}

// Output reaches the browser whole: a character split across frames waits
// for its other half.
func TestOutputKeepsCharactersWhole(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	euro := []byte("€")
	go func() {
		w.m.Frame(w.server, s.Stream, append([]byte("price "), euro[:1]...))
		w.m.Frame(w.server, s.Stream, append(euro[1:], '\n'))
	}()
	var got string
	for !strings.Contains(got, "\n") {
		select {
		case e := <-s.Events():
			got += e.Data
		case <-time.After(2 * time.Second):
			t.Fatalf("output = %q", got)
		}
	}
	if got != "price €\n" {
		t.Fatalf("output = %q", got)
	}
	// Frames from another server for the same stream are not this session's.
	w.m.Frame(uuid.New(), s.Stream, []byte("intruder"))
	select {
	case e := <-s.Events():
		t.Fatalf("took %+v from another server", e)
	case <-time.After(50 * time.Millisecond):
	}
}
