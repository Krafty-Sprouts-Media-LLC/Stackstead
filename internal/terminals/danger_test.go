// Tests for dangerous commands on the control server's side: the Enter of a
// stopped line is held, Run it anyway sends it once and is recorded, Leave
// drops it, who may run it anyway, and the bash hook's asks.
package terminals_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestDangerousWords(t *testing.T) {
	ctx := terminals.DangerContext{AppDir: "/app", Volumes: []terminals.VolumeRef{{Name: "data", Path: "/app/storage", Size: 2_300_000_000}}}
	words, ok := terminals.Dangerous("rm -rf /app/storage", ctx)
	if !ok || words != "This deletes the files in the volume data (/app/storage, 2.3 GB), and nothing undoes it from here." {
		t.Fatalf("words = %q, %v", words, ok)
	}
	if _, ok := terminals.Dangerous("rm -rf /tmp/x", ctx); ok {
		t.Fatal("an ordinary rm was stopped")
	}
	if _, ok := terminals.Dangerous("DELETE FROM users WHERE id=1;", terminals.DangerContext{Client: "psql"}); ok {
		t.Fatal("a DELETE with WHERE was stopped")
	}
}

// stopped waits for the session's stopped event.
func stopped(t *testing.T, s *terminals.Session) terminals.Event {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case e := <-s.Events():
			if e.Type == "stopped" {
				return e
			}
		case <-deadline:
			t.Fatal("no stopped event")
		}
	}
}

func (w *world) sent(s *terminals.Session) string {
	w.hub.mu.Lock()
	defer w.hub.mu.Unlock()
	return string(w.hub.input[s.Stream])
}

// staging adds a staging copy of the app, on the same server.
func (w *world) staging(t *testing.T) terminals.Target {
	t.Helper()
	owner := w.people[tenancy.RoleOwner]
	var project uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select project_id from environments where id = $1`, w.env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	env := w.must(t, owner, "environment.create", map[string]any{"projectId": project, "name": "staging", "serverId": w.server})["id"]
	web := w.must(t, owner, "service.create", map[string]any{"environmentId": env, "name": "web", "image": "app"})["id"].(uuid.UUID)
	return terminals.Target{Kind: proto.TermPart, ServiceID: web, Cols: 80, Rows: 24}
}

func TestHeldEnterNotForwarded(t *testing.T) {
	w := setup(t)
	s, err := w.open(tenancy.RoleOwner, w.part())
	if err != nil {
		t.Fatal(err)
	}
	w.typeIn(s, "ls\r", "rm -rf /\r", "echo more\r")
	e := stopped(t, s)
	if e.Words != "This deletes every file in this copy, with its volumes, and nothing undoes it from here." || e.CanRun == nil || !*e.CanRun {
		t.Fatalf("stopped = %+v", e)
	}
	if got := w.sent(s); got != "ls\rrm -rf /" {
		t.Fatalf("sent %q; the Enter of a stopped line must wait", got)
	}
	// While the box is up, keys go nowhere.
	w.typeIn(s, "x")
	if got := w.sent(s); got != "ls\rrm -rf /" {
		t.Fatalf("sent %q while stopped", got)
	}
	if err := s.Leave(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := w.sent(s); got != "ls\rrm -rf /\x15" {
		t.Fatalf("Leave sent %q; it clears the line and drops what followed", got)
	}
	w.typeIn(s, "pwd\r")
	if got := w.sent(s); !strings.HasSuffix(got, "\x15pwd\r") {
		t.Fatalf("typing after Leave: %q", got)
	}
	got := w.settled(t, s, 4)
	equal(t, got, "typed: ls", "typed: rm -rf /", "stopped: rm -rf /", "typed: pwd")
}

func TestRunAnywayForwardsOnceAndRecords(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleOwner, w.part())
	w.typeIn(s, "rm -rf /\recho after\r")
	stopped(t, s)
	if err := s.RunAnyway(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := w.sent(s); got != "rm -rf /\recho after\r" {
		t.Fatalf("sent %q", got)
	}
	if err := s.RunAnyway(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := w.sent(s); got != "rm -rf /\recho after\r" {
		t.Fatalf("a second Run it anyway sent more: %q", got)
	}
	w.settled(t, s, 3)
	a := w.activity(t)
	if !strings.Contains(a, "terminal.run-anyway: Ran after a warning in the terminal in web of Shop (production) on apps-01: rm -rf /") {
		t.Fatal(a)
	}
	if strings.Count(a, "terminal.run-anyway") != 1 {
		t.Fatalf("run anyway recorded more than once:\n%s", a)
	}
}

func TestDeveloperCannotRunAnywayOnProduction(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.typeIn(s, "rm -r /\r")
	e := stopped(t, s)
	if e.CanRun == nil || *e.CanRun || e.Why != "Only an owner or admin can run this on production." {
		t.Fatalf("stopped = %+v", e)
	}
	err := s.RunAnyway(context.Background())
	if r := refusal(t, err); r.Words != "Only an owner or admin can run this on production." {
		t.Fatalf("refusal = %+v", r)
	}
	if got := w.sent(s); got != "rm -r /" {
		t.Fatalf("sent %q", got)
	}
	if strings.Contains(w.activity(t), "terminal.run-anyway") {
		t.Fatal("a refused run anyway was recorded as run")
	}
	// The admin may.
	s2, _ := w.open(tenancy.RoleAdmin, w.part())
	w.typeIn(s2, "rm -r /\r")
	if e := stopped(t, s2); e.CanRun == nil || !*e.CanRun {
		t.Fatalf("admin stopped = %+v", e)
	}
}

func TestDeveloperCanRunAnywayOnStaging(t *testing.T) {
	w := setup(t)
	s, err := w.open(tenancy.RoleDeveloper, w.staging(t))
	if err != nil {
		t.Fatal(err)
	}
	w.typeIn(s, "rm -r /\r")
	if e := stopped(t, s); e.CanRun == nil || !*e.CanRun || e.Why != "" {
		t.Fatalf("stopped = %+v", e)
	}
	if err := s.RunAnyway(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := w.sent(s); got != "rm -r /\r" {
		t.Fatalf("sent %q", got)
	}
}

// In bash with the hook holding, the Enter goes through and the hook asks;
// the answer goes back to the helper.
func TestHookAskAnswered(t *testing.T) {
	w := setup(t)
	w.hub.answer = func(o proto.TermOpen) (string, any) {
		if !o.Hold {
			t.Error("the control server did not ask the hook to hold")
		}
		return proto.TypeTermOpened, proto.TermOpened{StreamID: o.StreamID, Copy: 1, Of: 1, As: "root", Bash: true, Hold: true, Dir: "/app"}
	}
	s, _ := w.open(tenancy.RoleOwner, w.part())
	w.typeIn(s, "rm -r /app\r")
	if got := w.sent(s); got != "rm -r /app\r" {
		t.Fatalf("sent %q; the hook holds, not the control server", got)
	}
	w.helperSays(s, proto.TypeTermCommand, proto.TermCommand{StreamID: s.Stream, Line: "ls"})
	w.helperSays(s, proto.TypeTermAsk, proto.TermAsk{StreamID: s.Stream, Line: "rm -r /app"})
	e := stopped(t, s)
	if !strings.Contains(e.Words, "the app's folder (/app)") {
		t.Fatalf("stopped = %+v", e)
	}
	if err := s.RunAnyway(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.hub.mu.Lock()
	answers := append([]proto.TermAnswer(nil), w.hub.answers...)
	w.hub.mu.Unlock()
	if len(answers) != 1 || !answers[0].Run || answers[0].StreamID != s.Stream {
		t.Fatalf("answers = %+v", answers)
	}
}

// A line run anyway after the control server stopped it is not asked about
// again when the hook sees it.
func TestHookNotAskedTwice(t *testing.T) {
	w := setup(t)
	w.hub.answer = func(o proto.TermOpen) (string, any) {
		return proto.TypeTermOpened, proto.TermOpened{StreamID: o.StreamID, Copy: 1, Of: 1, As: "root", Bash: true, Hold: true}
	}
	s, _ := w.open(tenancy.RoleOwner, w.part())
	// No command came back for the first line: the hook may be off, so the
	// control server checks the next one itself.
	w.typeIn(s, "true\r", "rm -rf /\r")
	stopped(t, s)
	if err := s.RunAnyway(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.helperSays(s, proto.TypeTermAsk, proto.TermAsk{StreamID: s.Stream, Line: "rm -rf /"})
	deadline := time.Now().Add(time.Second)
	for {
		w.hub.mu.Lock()
		n := len(w.hub.answers)
		w.hub.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the hook was not answered")
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case e := <-s.Events():
		if e.Type == "stopped" {
			t.Fatal("asked twice")
		}
	case <-time.After(50 * time.Millisecond):
	}
}

// In psql a statement runs at its ";": one split over lines is checked
// whole, and its record shows every line as typed (Review Focus 3).
func TestPsqlSplitStatementHeld(t *testing.T) {
	w := setup(t)
	databases.RegisterActions(w.reg, w.box)
	pg := w.must(t, w.people[tenancy.RoleOwner], "database.create", map[string]any{"environmentId": w.env, "name": "orders-db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
	s, err := w.open(tenancy.RoleOwner, terminals.Target{Kind: proto.TermPart, ServiceID: pg, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	w.typeIn(s, "DELETE FROM users\r", "WHERE id = 1;\r", "delete from orders\r", ";\r")
	e := stopped(t, s)
	if e.Words != "This deletes every row in orders, and nothing undoes it from here." {
		t.Fatalf("stopped = %+v", e)
	}
	if got := w.sent(s); got != "DELETE FROM users\rWHERE id = 1;\rdelete from orders\r;" {
		t.Fatalf("sent %q", got)
	}
	// Leave keeps psql's statement in mind: a second ";" is stopped again.
	if err := s.Leave(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.typeIn(s, ";\r")
	stopped(t, s)
	got := w.settled(t, s, 7)
	equal(t, got, "typed: DELETE FROM users", "typed: WHERE id = 1;", "typed: delete from orders", "typed: ;",
		"stopped: delete from orders\n;", "typed: ;", "stopped: delete from orders\n;")
}
