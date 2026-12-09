// #546, after the switch: A's quiet time ended ("move end", none held, a
// Redis pause that lapsed), so the move waits for an owner to keep the
// copy on B. Keep A is not offered yet (#1470).
package backups_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// waitState ticks until the move is in state.
func (m *moveWorld) waitState(t *testing.T, id uuid.UUID, state string) moveRow {
	t.Helper()
	for range 1000 {
		m.tick(t, m.getNow())
		if r := m.row(t, id); r.state == state {
			return r
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the move did not reach %s: %+v", state, m.row(t, id))
	return moveRow{}
}

func (m *moveWorld) app(t *testing.T) string {
	t.Helper()
	var app string
	if err := m.pool.QueryRow(context.Background(), `select p.name from environments e join projects p on p.id = e.project_id where e.id = $1`, m.env).Scan(&app); err != nil {
		t.Fatal(err)
	}
	return app
}

// endedByHand makes A answer, from the commit on, that "move end" ran on it
// at byHand, before it heard of the switch.
func (m *moveWorld) endedByHand(byHand time.Time) {
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet == nil || (j.MoveQuiet.Op != proto.MoveQuietCommit && j.MoveQuiet.Op != proto.MoveQuietRenew) {
			return proto.JobResult{}, false
		}
		var switched bool
		_ = m.pool.QueryRow(context.Background(), `select exists (select 1 from moves where state <> 'running')`).Scan(&switched)
		if !switched {
			return proto.JobResult{}, false
		}
		why := "Ended on main-01 by hand."
		res := proto.JobResult{ID: j.ID, OK: j.MoveQuiet.Op == proto.MoveQuietRenew, MoveQuiet: &proto.MoveQuietResult{NotQuiet: why, EndedByHand: &byHand}}
		if !res.OK {
			res.Message = why
		}
		return res, true
	})
}

// keepRefusedChangesNothing asks for Keep A, which is refused with the
// reason before anything changes: the move still waits, the environment
// stays on B, and A is told nothing.
func (m *moveWorld) keepRefusedChangesNothing(t *testing.T, id uuid.UUID) {
	t.Helper()
	undos := func() int {
		n := 0
		for _, op := range m.quietOps() {
			if op == proto.MoveQuietUndo || op == proto.MoveQuietCommit {
				n++
			}
		}
		return n
	}
	ops := undos()
	_, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": m.server, "name": m.app(t)})
	if err == nil || !strings.Contains(err.Error(), "Keep the copy on apps-02. main-01's database was read-only during the move") ||
		!strings.Contains(err.Error(), "Staying on main-01 after an interrupted switch is not offered yet.") {
		t.Fatalf("Keep A: %v", err)
	}
	m.d.WaitRestores()
	if r := m.row(t, id); r.state != "choose" {
		t.Fatalf("move after Keep A = %+v", r)
	}
	if s := m.serverOf(t); s != m.to {
		t.Fatal("Keep A moved the environment")
	}
	if undos() != ops {
		t.Fatalf("Keep A told A to undo or commit: %v", m.quietOps())
	}
}

// "move end" on A after the switch: nothing puts back by itself, both
// servers stop the app, and the move waits for an owner to keep the copy
// on B. A hears that the move waits (its own alert then says so). Keep A
// is refused; Keep B keeps A's volumes as the old copy and ends A's lease.
func TestMoveEndedByHandAfterTheSwitchWaitsForAChoice(t *testing.T) {
	m := newMoveWorld(t)
	byHand := at(3, 5)
	m.endedByHand(byHand)
	id := m.start(t)
	m.letSwitch()
	got := m.waitState(t, id, "choose")
	app := m.app(t)
	if !strings.Contains(got.err, app+" may have writes on both servers since") || !strings.Contains(got.err, "ended by hand at 03:05 UTC") ||
		!strings.Contains(got.err, "It runs on neither until an owner keeps the copy on apps-02; the copy on main-01 is kept, not deleted.") {
		t.Fatalf("move = %+v", got)
	}
	if s := m.serverOf(t); s != m.to {
		t.Fatal("the switch was undone by itself")
	}
	// The state is written before A is told (#1491): wait for the telling.
	ops := m.quietOps()
	for i := 0; i < 500 && !slices.Contains(ops, proto.MoveQuietChoose); i++ {
		time.Sleep(10 * time.Millisecond)
		ops = m.quietOps()
	}
	if slices.Contains(ops, proto.MoveQuietUndo) || !slices.Contains(ops, proto.MoveQuietChoose) {
		t.Fatalf("quiet ops while the owner chooses: %v", ops)
	}
	// Still locked, and nothing chooses by itself.
	for range 3 {
		m.tick(t, m.getNow())
	}
	if r := m.row(t, id); r.state != "choose" || !m.detailFlag(t, id, "chooseTold") {
		t.Fatalf("move = %+v", r)
	}
	// Owners only, the name typed, the new server's copy.
	if _, err := m.exec(t, admin, "move.keep", map[string]any{"moveId": id, "server": m.to, "name": app}); err == nil {
		t.Fatal("an admin kept a copy")
	}
	if !strings.Contains(got.err, "missing from the app") {
		t.Fatalf("the alert's words do not say writes on the copy not kept are lost: %q", got.err)
	}
	// Stop while the owner chooses says what is true: nothing waits to be
	// removed, the choice is the way out (#1467 item 8), and nothing ends.
	if _, err := m.exec(t, owner, "move.stop", map[string]any{"moveId": id}); err == nil ||
		strings.Contains(err.Error(), "removes the old") || !strings.Contains(err.Error(), "Keep the copy on apps-02") {
		t.Fatalf("Stop while the owner chooses: %v", err)
	}
	if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": m.to, "name": "wrong"}); err == nil ||
		!strings.Contains(err.Error(), "missing from "+app) {
		t.Fatalf("a copy was kept with the wrong name, or its words say nothing of lost writes: %v", err)
	}
	if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": uuid.New(), "name": app}); err == nil {
		t.Fatal("a third server was chosen")
	}
	m.keepRefusedChangesNothing(t, id)
	if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": m.to, "name": app}); err != nil {
		t.Fatal(err)
	}
	m.d.WaitRestores()
	var kept, oldOn string
	if err := m.pool.QueryRow(context.Background(), `select detail->>'kept', detail->>'oldOn' from moves where id = $1`, id).Scan(&kept, &oldOn); err != nil {
		t.Fatal(err)
	}
	if r := m.row(t, id); r.state != "done" || kept != "B" || oldOn != m.server.String() || !m.detailFlag(t, id, "undone") {
		t.Fatalf("Keep B: move %+v, kept %s on %s", r, kept, oldOn)
	}
	if s := m.serverOf(t); s != m.to {
		t.Fatal("Keep B left B")
	}
}

// "End the quiet time on A" is Stop once A is disarmed: the app's name is
// typed, and once the switch is written it is refused with the design's
// words.
func TestMoveEndTheQuietTimeAsksForTheName(t *testing.T) {
	m := newMoveWorld(t)
	stopped := make(chan error, 2)
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet == nil || j.MoveQuiet.Op != proto.MoveQuietStill {
			return proto.JobResult{}, false
		}
		var id uuid.UUID
		_ = m.pool.QueryRow(context.Background(), `select id from moves`).Scan(&id)
		_, err := m.exec(t, owner, "move.stop", map[string]any{"moveId": id})
		stopped <- err
		_, err = m.exec(t, owner, "move.stop", map[string]any{"moveId": id, "name": m.app(t)})
		stopped <- err
		return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: &proto.MoveQuietResult{Quiet: true, Disarmed: true}}, true
	})
	id := m.start(t)
	m.letSwitch()
	got := m.waitEnd(t, id, false)
	if err := <-stopped; err == nil || !strings.Contains(err.Error(), "Type "+m.app(t)+" to end the quiet time on main-01") {
		t.Fatalf("without the name: %v", err)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if got.state != "failed" || !strings.HasPrefix(got.err, "The quiet time on main-01 was ended by ") {
		t.Fatalf("move = %+v", got)
	}
	if s := m.serverOf(t); s != m.server {
		t.Fatal("the environment left A")
	}
}

// detailFlag reads one true/false mark of the move's detail.
func (m *moveWorld) detailFlag(t *testing.T, id uuid.UUID, key string) bool {
	t.Helper()
	var v bool
	if err := m.pool.QueryRow(context.Background(), `select coalesce((detail->>$2)::boolean, false) from moves where id = $1`, id, key).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// #1433 review 2 and 3: a Redis pause on A lapsed between "still" and the
// commit, so A refuses the commit. The move waits for a choice, A's lease
// is left alone meanwhile (no undo while A's parts are gone), Keep A is
// refused and changes nothing, and Keep B ends A's lease, so another move
// from A starts.
func TestMoveLapseBeforeTheCommitEndsWithAChoice(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	lapse := "A Redis part restarted during the quiet time, so writes may have reached it."
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet != nil && j.MoveQuiet.Op == proto.MoveQuietCommit {
			return proto.JobResult{ID: j.ID, OK: false, Message: lapse, MoveQuiet: &proto.MoveQuietResult{NotQuiet: lapse, Disarmed: true}}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	m.letSwitch()
	got := m.waitState(t, id, "choose")
	if !strings.Contains(got.err, "restarted during the quiet time") || m.detailFlag(t, id, "committed") {
		t.Fatalf("move = %+v", got)
	}
	for range 3 {
		m.tick(t, m.getNow())
		time.Sleep(10 * time.Millisecond)
	}
	m.d.WaitRestores()
	if ops := m.quietOps(); slices.Contains(ops, proto.MoveQuietUndo) {
		t.Fatalf("A was told to undo while its parts are gone, so its database would stay read-only: %v", ops)
	}
	m.keepRefusedChangesNothing(t, id)
	if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": m.to, "name": m.app(t)}); err != nil {
		t.Fatal(err)
	}
	m.d.WaitRestores()
	if ops := m.quietOps(); ops[len(ops)-1] != proto.MoveQuietUndo {
		t.Fatalf("Keep B did not end A's lease: %v", ops)
	}
	if r := m.row(t, id); r.state != "done" || r.err != "" || !m.detailFlag(t, id, "undone") {
		t.Fatalf("after Keep B: %+v, undone %v", r, m.detailFlag(t, id, "undone"))
	}
	// A holds no lease: another move from A starts.
	if _, err := m.pool.Exec(ctx, `update environments set server_id = $2 where id = $1`, m.env, m.server); err != nil {
		t.Fatal(err)
	}
	if _, err := m.d.StartMove(ctx, backups.MoveInput{WorkspaceID: m.ws, EnvID: m.env, To: m.to, StorageID: m.st}); err != nil {
		t.Fatalf("a second move from A: %v", err)
	}
}

// #1433 review 2: a commit answer that comes after the move began waiting
// for a choice changes nothing: the move still waits, what chooseMove saved
// stays, and Keep A stays refused.
func TestMoveLateCommitAfterTheChoiceChangesNothing(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	byHand := at(3, 5)
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet == nil || j.MoveQuiet.Op != proto.MoveQuietCommit {
			return proto.JobResult{}, false
		}
		// While the commit is on its way, A's renewal says "move end" ran
		// there (as keepLease hears it); the commit is answered after.
		var id uuid.UUID
		_ = m.pool.QueryRow(ctx, `select id from moves`).Scan(&id)
		go m.d.ChooseMove(context.WithoutCancel(ctx), id, byHand)
		for range 500 {
			var state string
			_ = m.pool.QueryRow(ctx, `select state from moves`).Scan(&state)
			if state == "choose" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: &proto.MoveQuietResult{Quiet: true, Disarmed: true, Committed: true}}, true
	})
	id := m.start(t)
	m.letSwitch()
	m.waitState(t, id, "choose")
	// Rounds go by after the late answer.
	for range 5 {
		m.tick(t, m.getNow())
		time.Sleep(10 * time.Millisecond)
	}
	m.d.WaitRestores()
	var hand *time.Time
	_ = m.pool.QueryRow(ctx, `select (detail->>'byHand')::timestamptz from moves where id = $1`, id).Scan(&hand)
	if r := m.row(t, id); r.state != "choose" || hand == nil || !hand.Equal(byHand) || !m.detailFlag(t, id, "committed") {
		t.Fatalf("move = %+v, by hand %v, committed %v", r, hand, m.detailFlag(t, id, "committed"))
	}
	if s := m.serverOf(t); s != m.to {
		t.Fatal("the environment moved")
	}
	m.keepRefusedChangesNothing(t, id)
	if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": m.to, "name": m.app(t)}); err != nil {
		t.Fatal(err)
	}
	m.d.WaitRestores()
	if r := m.row(t, id); r.state != "done" {
		t.Fatalf("move = %+v", r)
	}
}
