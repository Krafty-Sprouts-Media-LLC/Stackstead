// #546, after the switch: "move end" ran on A, so the owner chooses which
// copy to keep (Keep A or Keep B); and the old copy a move keeps, removed
// only by an owner, never while A still forwards.
package backups_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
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

// archiving makes the world's database send each change off the server,
// on a timeline of its own.
func (m *moveWorld) archiving(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	tl := databases.NewTimeline()
	cmd, _ := json.Marshal(databases.ArchiveCommand(tl))
	for _, col := range []string{"settings", "live_settings"} {
		if _, err := m.pool.Exec(ctx, `update services set `+col+` = jsonb_set(jsonb_set(jsonb_set(coalesce(`+col+`, settings), '{database,archive}', 'true'),
			'{database,timeline}', to_jsonb($2::text)), '{command}', $3::jsonb) where id = $1`, m.db, tl, string(cmd)); err != nil {
			t.Fatal(err)
		}
	}
	ds, err := deploys.RunningOf(ctx, m.pool, m.d.Box, m.db)
	if err != nil || ds == nil {
		t.Fatalf("running = %v %v", ds, err)
	}
	ds.Command = databases.ArchiveCommand(tl)
	if err := deploys.SaveRunning(ctx, m.pool, m.d.Box, m.ws, m.db, *ds); err != nil {
		t.Fatal(err)
	}
}

type moveVolumes struct {
	notes, db []string // running volumes
	setting   string   // notes' settings volume name
	timeline  string   // the database's timeline
	dbCmd     []string // the database's running command
}

func (m *moveWorld) volumes(t *testing.T) moveVolumes {
	t.Helper()
	ctx := context.Background()
	var v moveVolumes
	for _, x := range []struct {
		id  uuid.UUID
		out *[]string
	}{{m.notes, &v.notes}, {m.db, &v.db}} {
		ds, err := deploys.RunningOf(ctx, m.pool, m.d.Box, x.id)
		if err != nil || ds == nil {
			t.Fatalf("running = %v %v", ds, err)
		}
		for _, vol := range ds.Volumes {
			*x.out = append(*x.out, vol.Volume)
		}
		if x.id == m.db {
			v.dbCmd = ds.Command
		}
	}
	_ = m.pool.QueryRow(ctx, `select coalesce(settings->'volumes'->0->>'name', '') from services where id = $1`, m.notes).Scan(&v.setting)
	_ = m.pool.QueryRow(ctx, `select coalesce(live_settings->'database'->>'timeline', '') from services where id = $1`, m.db).Scan(&v.timeline)
	return v
}

// "move end" on A after the switch: nothing puts back by itself, both
// servers stop the app, and the move waits for an owner to choose. Keep B
// leaves A's volumes as the old copy; Keep A names A's volumes again with
// a new backup timeline, stops the forward, and keeps B's volumes.
func TestMoveEndedByHandAfterTheSwitchWaitsForAChoice(t *testing.T) {
	for _, keepA := range []bool{false, true} {
		t.Run(map[bool]string{false: "keep B", true: "keep A"}[keepA], func(t *testing.T) {
			m := newMoveWorld(t)
			ctx := context.Background()
			m.archiving(t)
			before := m.volumes(t)
			byHand := at(3, 5)
			m.endedByHand(byHand)
			id := m.start(t)
			m.letSwitch()
			got := m.waitState(t, id, "choose")
			app := m.app(t)
			if !strings.Contains(got.err, app+" may have writes on both servers since") || !strings.Contains(got.err, "ended by hand at 03:05 UTC") ||
				!strings.Contains(got.err, "Choose which copy to keep") {
				t.Fatalf("move = %+v", got)
			}
			if s := m.serverOf(t); s != m.to {
				t.Fatal("the switch was undone by itself")
			}
			if ops := m.quietOps(); slices.Contains(ops, proto.MoveQuietUndo) {
				t.Fatalf("A was told to undo after the switch: %v", ops)
			}
			// Still locked, and nothing chooses by itself.
			for range 3 {
				m.tick(t, m.getNow())
			}
			if r := m.row(t, id); r.state != "choose" {
				t.Fatalf("move = %+v", r)
			}
			onB := m.volumes(t)
			// Owners only, the name typed, one of the two servers.
			if _, err := m.exec(t, admin, "move.keep", map[string]any{"moveId": id, "server": m.to, "name": app}); err == nil {
				t.Fatal("an admin chose a copy")
			}
			if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": m.to, "name": "wrong"}); err == nil {
				t.Fatal("a copy was chosen with the wrong name")
			}
			if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": uuid.New(), "name": app}); err == nil {
				t.Fatal("a third server was chosen")
			}
			keep := m.to
			if keepA {
				keep = m.server
			}
			m.mu.Lock()
			m.pushed = nil
			m.mu.Unlock()
			if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": keep, "name": app}); err != nil {
				t.Fatal(err)
			}
			m.d.WaitRestores()
			if r := m.row(t, id); r.state != "done" {
				t.Fatalf("move = %+v", r)
			}
			var v struct {
				kept, oldOn string
				fwdEnded    bool
			}
			if err := m.pool.QueryRow(ctx, `select detail->>'kept', detail->>'oldOn', coalesce((detail->>'forwardEnded')::boolean, false)
				from moves where id = $1`, id).Scan(&v.kept, &v.oldOn, &v.fwdEnded); err != nil {
				t.Fatal(err)
			}
			now := m.volumes(t)
			if !keepA {
				if s := m.serverOf(t); s != m.to || v.kept != "B" || v.oldOn != m.server.String() || !slices.Equal(now.notes, onB.notes) {
					t.Fatalf("keep B: server %s, move %+v", s, v)
				}
				return
			}
			if s := m.serverOf(t); s != m.server || v.kept != "A" || v.oldOn != m.to.String() || !v.fwdEnded {
				t.Fatalf("keep A: server %s, move %+v", s, v)
			}
			if !slices.Equal(now.notes, before.notes) || !slices.Equal(now.db, before.db) || now.setting != before.setting {
				t.Fatalf("keep A runs %+v, before the move %+v", now, before)
			}
			if before.timeline == "" || onB.timeline == before.timeline || now.timeline == before.timeline || now.timeline == onB.timeline || !strings.Contains(strings.Join(now.dbCmd, " "), now.timeline) {
				// Point-in-time history after the choice never mixes with B's.
				t.Fatalf("timelines: before %s, on B %s, after Keep A %s", before.timeline, onB.timeline, now.timeline)
			}
			var old []string
			_ = m.pool.QueryRow(ctx, `select array(select jsonb_array_elements_text(detail->'oldVolumes')) from moves where id = $1`, id).Scan(&old)
			for _, b := range append(slices.Clone(onB.notes), onB.db...) {
				if !slices.Contains(old, b) {
					t.Fatalf("B's volume %s is not the kept copy %v", b, old)
				}
			}
			m.mu.Lock()
			pushed := slices.Clone(m.pushed)
			m.mu.Unlock()
			if !slices.Contains(pushed, m.server) || !slices.Contains(pushed, m.to) {
				t.Fatalf("pushed = %v", pushed)
			}
			var n int
			_ = m.pool.QueryRow(ctx, `select count(*) from activity where summary like 'Kept % on main-01.%Jobs your workers took on apps-02%'`).Scan(&n)
			if n != 1 {
				t.Fatal("the activity does not say what Keep A means for jobs")
			}
		})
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

// #1433 review 2: a Redis pause on A lapsed between "still" and the commit,
// so A refuses the commit. The move waits for a choice, A's lease is left
// alone meanwhile (no undo while A's parts are gone), and the choice ends
// it: Keep A asks A to give the writes back once its parts are back on A,
// and says so until A has; Keep B asks too, so A holds no lease and another
// move from A starts.
func TestMoveLapseBeforeTheCommitEndsWithAChoice(t *testing.T) {
	for _, keepA := range []bool{false, true} {
		t.Run(map[bool]string{false: "keep B", true: "keep A"}[keepA], func(t *testing.T) {
			m := newMoveWorld(t)
			ctx := context.Background()
			lapse := "A Redis part restarted during the quiet time, so writes may have reached it."
			var mu sync.Mutex
			aBack := false // A's database runs again (after Keep A)
			var undoOnA []bool
			m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
				if j.MoveQuiet == nil {
					return proto.JobResult{}, false
				}
				switch j.MoveQuiet.Op {
				case proto.MoveQuietCommit:
					return proto.JobResult{ID: j.ID, OK: false, Message: lapse, MoveQuiet: &proto.MoveQuietResult{NotQuiet: lapse, Disarmed: true}}, true
				case proto.MoveQuietUndo:
					var onA bool
					_ = m.pool.QueryRow(ctx, `select server_id = $2 from environments where id = $1`, m.env, m.server).Scan(&onA)
					mu.Lock()
					defer mu.Unlock()
					undoOnA = append(undoOnA, onA)
					if keepA && !aBack {
						// The database is not running yet: A goes on by itself.
						return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: &proto.MoveQuietResult{}}, true
					}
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
			mu.Lock()
			early := len(undoOnA)
			mu.Unlock()
			if early != 0 {
				t.Fatal("A was told to undo while its parts are gone, so its database would stay read-only")
			}
			keep := m.to
			if keepA {
				keep = m.server
			}
			if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": keep, "name": m.app(t)}); err != nil {
				t.Fatal(err)
			}
			m.d.WaitRestores()
			if keepA {
				mu.Lock()
				if len(undoOnA) == 0 || !undoOnA[0] {
					mu.Unlock()
					t.Fatalf("Keep A did not ask A to undo once the app is back on A: %v", undoOnA)
				}
				mu.Unlock()
				if r := m.row(t, id); r.state != "done" || !strings.Contains(r.err, "can write on main-01 once main-01 gives the writes back") || m.detailFlag(t, id, "undone") {
					t.Fatalf("Keep A before A gave the writes back: %+v", r)
				}
				mu.Lock()
				aBack = true
				mu.Unlock()
				m.tick(t, m.getNow())
				m.d.WaitRestores()
			}
			if r := m.row(t, id); r.state != "done" || r.err != "" || !m.detailFlag(t, id, "undone") {
				t.Fatalf("after the choice: %+v, undone %v", r, m.detailFlag(t, id, "undone"))
			}
			if keepA {
				return
			}
			// A holds no lease: another move from A starts.
			if _, err := m.pool.Exec(ctx, `update environments set server_id = $2 where id = $1`, m.env, m.server); err != nil {
				t.Fatal(err)
			}
			if _, err := m.d.StartMove(ctx, backups.MoveInput{WorkspaceID: m.ws, EnvID: m.env, To: m.to, StorageID: m.st}); err != nil {
				t.Fatalf("a second move from A: %v", err)
			}
		})
	}
}

// #1433 review 2: a commit answer that comes after the move began waiting
// for a choice changes nothing: the move still waits, what chooseMove saved
// stays, and Keep A is refused with the reason, since A took the switch.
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
	_, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": m.server, "name": m.app(t)})
	if err == nil || !strings.Contains(err.Error(), "main-01 took the switch before the choice") {
		t.Fatalf("Keep A after A committed: %v", err)
	}
	if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": m.to, "name": m.app(t)}); err != nil {
		t.Fatal(err)
	}
	m.d.WaitRestores()
	if r := m.row(t, id); r.state != "done" {
		t.Fatalf("move = %+v", r)
	}
}
