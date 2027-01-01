package backups

// A move's switch (#546, the design's steps 7a, 7b and 8). Nothing of the
// app runs on B before the switch is written: B holds only the database
// copies, with no schedule and no ports, so no worker, cron job or queue
// consumer can take a job from B's copy of the queue, or send mail or take
// a payment, while A may still be the app (#1416, must 1). The parts start
// on B only from the switch, from the same volumes the last copy filled.
//
// 7b: A's helper confirms A is still quiet and disarms its lease (from then
// A stays read-only until the control server ends it). B's database copies
// stop, so no two containers ever share a volume. A's helper is asked once
// more, "still quiet?", and the answer is taken only if each Redis-like
// part kept its run_id since the pause began and its last pause renewal,
// plus the round trip, is under proto.MovePauseGap. Then one transaction,
// on the move's row locked (Stop takes the same lock): the environment's
// server becomes B, each part's settings and what it runs name B's
// volumes, a database that sends its changes starts a new timeline, the
// copies' rows go, and the move is "switched". Any failure before that
// transaction puts back: A's helper undoes the quiet time on that word.
//
// After the switch nothing puts back by itself. A's helper is told the
// switch is written, A's new state swaps the parts for forward routes to
// B, the DNS records Stackstead keeps move to B, and the move waits for
// B's parts to run. A step that fails is said and tried again (fix
// forward); the move ends "done" once A acknowledged the commit and every
// part runs on B.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// The switch's steps, as moves.step records them.
const (
	MoveStepDisarm   = "disarm"
	MoveStepSwitched = "switched"
	MoveStepDone     = "done"
)

// MoveForwardFor is how long A forwards the environment's addresses to B
// after the switch, at most (the design's "Addresses": never longer than
// 14 days).
const MoveForwardFor = 14 * 24 * time.Hour

// moveRetry is how long a switched move that needs attention waits before
// its steps are tried again; a test shortens it.
var moveRetry = time.Minute

// beforeSwitch, when set, runs before 7b begins; a test holds a move there.
var beforeSwitch func(ctx context.Context, d *Deps, id uuid.UUID)

// switchMove is 7b up to its transaction. It says why it stopped (the move
// is then put back), or switched once the switch is written.
func (d *Deps) switchMove(ctx context.Context, m *move) (why string, switched bool) {
	if beforeSwitch != nil {
		beforeSwitch(ctx, d, m.id)
	}
	// Written before A's helper is asked, so every way out from here on
	// knows the lease may be disarmed: only the control server's word
	// ends it then, and putting back gives it.
	m.detail.Disarmed = true
	if err := d.saveMove(ctx, *m, MoveStepDisarm); err != nil {
		return sentence(err), false
	}
	res, err := d.quietJob(ctx, m.from, proto.MoveQuietJob{MoveID: m.id.String(), Op: proto.MoveQuietDisarm})
	if why := stillQuiet(m.fromName, res, err, nil, 0); why != "" {
		return why, false
	}
	m.detail.RunIDs = map[string]string{}
	for _, r := range res.MoveQuiet.Redis {
		m.detail.RunIDs[r.ServiceID] = r.RunID
	}
	if err := d.saveMove(ctx, *m, MoveStepDisarm); err != nil {
		return sentence(err), false
	}

	// B's database copies stop first: a part never starts on a volume a
	// copy still has open.
	var copies []uuid.UUID
	if m.detail.Restore != nil {
		x, err := scanRestore(d.Pool.QueryRow(ctx, `select `+restoreCols+` from restores where id = $1`, *m.detail.Restore))
		if err != nil {
			return sentence(err), false
		}
		for _, mb := range x.detail.Members {
			copies = append(copies, mb.Copy)
		}
	}
	if len(copies) > 0 {
		if _, err := d.Pool.Exec(ctx, `update services set running_spec = null where id = any($1) and restore_of is not null`, copies); err != nil {
			return sentence(err), false
		}
		if d.Push != nil {
			if err := d.Push(ctx, m.to); err != nil {
				return "Could not tell " + m.toName + " to stop the copies: " + sentence(err), false
			}
		}
		if !d.waitGone(ctx, m.to, copies) {
			return "The copies on " + m.toName + " did not stop within " + startWait.String() + ".", false
		}
	}

	// The last word from A, just before the transaction.
	sent := time.Now()
	res, err = d.quietJob(ctx, m.from, proto.MoveQuietJob{MoveID: m.id.String(), Op: proto.MoveQuietStill})
	if why := stillQuiet(m.fromName, res, err, m.detail.RunIDs, time.Since(sent)); why != "" {
		return why, false
	}
	switch err := d.commitSwitch(ctx, m); {
	case errors.Is(err, errMoveEnded):
		return "", false // ended meanwhile (Stop): its put back runs there
	case err != nil:
		return "Could not write the switch, so " + m.app + " stays on " + m.fromName + ": " + sentence(err), false
	}
	return "", true
}

// stillQuiet reads A's answer to disarm or still: "" when A is quiet and
// disarmed, with no Redis pause lapsed. runIDs, when set, are the run_ids
// disarm read, and rtt the round trip measured for this answer.
func stillQuiet(from string, res proto.JobResult, err error, runIDs map[string]string, rtt time.Duration) string {
	switch {
	case err != nil:
		return "Could not reach " + from + " to confirm it is still quiet: " + sentence(err)
	case !res.OK:
		return "Could not confirm " + from + " is still quiet: " + res.Message
	case res.MoveQuiet == nil:
		return "Could not confirm " + from + " is still quiet: it did not say."
	case !res.MoveQuiet.Quiet:
		why := res.MoveQuiet.NotQuiet
		if why == "" {
			why = "it did not say why"
		}
		return "The quiet time on " + from + " ended before the switch, so writes may have reached it: " + why
	case !res.MoveQuiet.Disarmed:
		return "The quiet time on " + from + " was not disarmed, so the switch did not begin."
	}
	for _, r := range res.MoveQuiet.Redis {
		switch {
		case r.RunID == "" || r.RunID != r.ArmRunID:
			return "A Redis part on " + from + " restarted during the quiet time, so writes may have reached it."
		case runIDs != nil && runIDs[r.ServiceID] != r.RunID:
			return "A Redis part on " + from + " restarted after the disarm, so writes may have reached it."
		case time.Duration(r.AgeMs)*time.Millisecond+rtt > proto.MovePauseGap:
			return "A Redis part on " + from + " was not paused again in time, so writes may have reached it."
		}
	}
	for svc := range runIDs {
		if !slices.ContainsFunc(res.MoveQuiet.Redis, func(r proto.MoveQuietRedis) bool { return r.ServiceID == svc }) {
			return "A Redis part on " + from + " is no longer paused, so writes may have reached it."
		}
	}
	return ""
}

// errChoose is commitOnA's answer when the move now waits for an owner to
// keep the copy on B.
var errChoose = errors.New("waiting for a choice")

// errMoveEnded is a switch whose move ended (was stopped) before its
// transaction took the row.
var errMoveEnded = errors.New("the move ended")

// commitSwitch is 7b's one transaction.
func (d *Deps) commitSwitch(ctx context.Context, m *move) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var state string
	if err := tx.QueryRow(ctx, `select state from moves where id = $1 for update`, m.id).Scan(&state); err != nil {
		return err
	}
	if state != moves.StateRunning {
		return errMoveEnded
	}
	// Still allowed onto B, asked again in the transaction that switches
	// (#1462 review): the quiet copy takes minutes, and an instance admin may
	// have taken apps off that machine since lastCopy asked. The row is held
	// for share, so the switch can't change until this commits.
	if d.MayDeployServer != nil {
		if _, err := tx.Exec(ctx, `select 1 from servers where id = $1 for share`, m.to); err != nil {
			return err
		}
		if err := d.MayDeployServer(ctx, tx, m.to); err != nil {
			return err
		}
	}
	renames := map[string]string{}
	var copies []uuid.UUID
	var restore *Restore
	if m.detail.Restore != nil {
		x, err := scanRestore(tx.QueryRow(ctx, `select `+restoreCols+` from restores where id = $1`, *m.detail.Restore))
		if err != nil {
			return err
		}
		restore = &x
		renames = x.renames()
		for _, mb := range x.detail.Members {
			copies = append(copies, mb.Copy)
		}
	}
	if _, err := tx.Exec(ctx, `update environments set server_id = $2 where id = $1`, m.env, m.to); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select id, settings, live_settings from services where environment_id = $1 and restore_of is null order by id`, m.env)
	if err != nil {
		return err
	}
	type svc struct {
		id       uuid.UUID
		st, live []byte
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (svc, error) {
		var s svc
		return s, r.Scan(&s.id, &s.st, &s.live)
	})
	if err != nil {
		return err
	}
	for _, s := range list {
		timeline := databases.NewTimeline()
		st, err := moveSettings(s.st, m.env, renames, timeline)
		if err != nil {
			return err
		}
		live := s.live
		if live != nil {
			if live, err = moveSettings(s.live, m.env, renames, timeline); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update services set settings = $2, live_settings = $3 where id = $1`, s.id, st, live); err != nil {
			return err
		}
		ds, err := deploys.RunningOf(ctx, tx, d.Box, s.id)
		if err != nil {
			return err
		}
		if ds == nil {
			continue
		}
		for i, v := range ds.Volumes {
			if to, ok := renames[v.Volume]; ok {
				if v.Adopted && !slices.Contains(m.detail.Adopted, v.Volume) {
					m.detail.Adopted = append(m.detail.Adopted, v.Volume)
				}
				ds.Volumes[i].Volume, ds.Volumes[i].Adopted = to, false
			}
		}
		if old, now := timelineOf(s.live), timelineOf(live); old != "" && now != old && slices.Equal(ds.Command, databases.ArchiveCommand(old)) {
			ds.Command = databases.ArchiveCommand(now)
		}
		if err := deploys.SaveRunning(ctx, tx, d.Box, m.ws, s.id, *ds); err != nil {
			return err
		}
	}
	if len(copies) > 0 {
		if _, err := tx.Exec(ctx, `delete from services where id = any($1) and restore_of is not null`, copies); err != nil {
			return err
		}
	}
	if restore != nil {
		// Its copies are the parts now: nothing discards it, and its
		// volumes are the parts' own.
		if _, err := tx.Exec(ctx, `update restores set state = $2, updated_at = $3 where id = $1`, restore.ID, RestoreApplied, d.now()); err != nil {
			return err
		}
	}
	now := d.now()
	m.detail.SwitchedAt = &now
	until := now.Add(MoveForwardFor)
	m.detail.ForwardUntil = &until
	// A's volumes are the old copy from here, kept until an owner removes
	// it.
	m.detail.Renames = renames
	from := m.from
	m.detail.OldOn, m.detail.OldSince = &from, &now
	m.detail.OldVolumes = slices.Sorted(maps.Keys(renames))
	raw, _ := json.Marshal(m.detail)
	if _, err := tx.Exec(ctx, `update moves set state = $2, step = $3, detail = $4, updated_at = $5 where id = $1`,
		m.id, moves.StateSwitched, MoveStepSwitched, raw, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// moveSettings is a part's settings on B: its volumes named as the last
// copy made them on B, and a database that sends its changes on a new
// timeline.
func moveSettings(raw []byte, env uuid.UUID, renames map[string]string, timeline string) ([]byte, error) {
	out, _, err := renameVolumes(raw, env, renames)
	if err != nil {
		return nil, err
	}
	out, _, err = databases.NewTimelineIn(out, timeline)
	return out, err
}

// timelineOf is the timeline a database's settings send their changes to.
func timelineOf(raw []byte) string {
	var st struct {
		Database struct {
			Timeline string `json:"timeline"`
		} `json:"database"`
	}
	if raw == nil || json.Unmarshal(raw, &st) != nil {
		return ""
	}
	return st.Database.Timeline
}

// finishMove carries a switched move on: A is told the switch is written,
// both servers get their new state, the DNS records follow, and B's parts
// are waited for. It never puts back; what fails is said on the move and
// tried again on the scheduler's next round. The move is done once A
// acknowledged the commit and every part runs on B.
func (d *Deps) finishMove(ctx context.Context, id uuid.UUID) {
	m, err := d.loadMove(ctx, id)
	if err != nil {
		d.logf("backups: move %s: %v", id, err)
		return
	}
	var problems []string
	if !m.detail.Committed {
		why := d.commitOnA(ctx, &m)
		if why == errChoose.Error() {
			return // waits for an owner to choose a copy
		}
		if why != "" {
			problems = append(problems, why)
		}
	}
	for _, s := range []uuid.UUID{m.from, m.to} {
		if d.Push == nil {
			break
		}
		if err := d.Push(ctx, s); err != nil {
			name := m.toName
			if s == m.from {
				name = m.fromName
			}
			problems = append(problems, "Could not send "+name+" its new state: "+sentence(err))
		}
	}
	if d.SyncDNS != nil {
		d.SyncDNS(ctx)
	}
	if why := d.partsOnB(ctx, m); why != "" {
		problems = append(problems, why)
	}
	now := d.now()
	if len(problems) > 0 {
		msg := m.app + " moved to " + m.toName + ", but it needs attention: " + strings.Join(problems, " ") + " Stackstead keeps trying."
		_, _ = d.Pool.Exec(ctx, `update moves set error = $2, updated_at = $3 where id = $1 and state = $4`, id, msg, now, moves.StateSwitched)
		return
	}
	tag, err := d.Pool.Exec(ctx, `update moves set state = $2, step = $3, error = '', ended_at = $4, updated_at = $4 where id = $1 and state = $5`,
		id, moves.StateDone, MoveStepDone, now, moves.StateSwitched)
	if err != nil || tag.RowsAffected() == 0 {
		return
	}
	d.stopLease(id)
	d.moving.Delete(id)
	ws := m.ws
	_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "move.done",
		TargetKind: "environment", TargetID: m.env.String(),
		Summary: "Moved " + m.app + " to " + m.toName + ". The old copy on " + m.fromName + " is kept until you remove it; " +
			m.fromName + " forwards its addresses to " + m.toName + " meanwhile."})
}

// commitOnA tells A's helper the switch is written; it says what is left,
// or "", or errChoose's words once the move waits for an owner's choice.
// The renewals stop once A acknowledges. A helper whose quiet time for the
// move is over (ended by hand, or none held) may have taken writes since
// the switch: that is never read as a put back (#1397), and never carried
// on either; an owner keeps the copy on B (#1433 review).
func (d *Deps) commitOnA(ctx context.Context, m *move) string {
	// Read again just before it is sent: a move that waits for a choice
	// is never committed (#1433 review 2).
	var state string
	if err := d.Pool.QueryRow(ctx, `select state from moves where id = $1`, m.id).Scan(&state); err != nil {
		return sentence(err)
	}
	if state != moves.StateSwitched {
		return errChoose.Error()
	}
	res, err := d.quietJob(ctx, m.from, proto.MoveQuietJob{MoveID: m.id.String(), Op: proto.MoveQuietCommit})
	switch {
	case err != nil:
		return "Could not reach " + m.fromName + " to tell it the switch is written: " + sentence(err) + "."
	case !res.OK && res.MoveQuiet != nil && (res.MoveQuiet.EndedByHand != nil || res.MoveQuiet.NotQuiet != ""):
		// A's quiet time is over ("move end" ran there, or it holds none
		// for the move): A may have taken writes while B did too. Nothing
		// carries on: both servers stop the app and an owner keeps the
		// copy on B (#1433 review).
		if d.chooseMove(ctx, m.id, res.MoveQuiet.EndedByHand, cmp.Or(res.MoveQuiet.NotQuiet, res.Message)) {
			return errChoose.Error()
		}
		return m.fromName + " did not take the switch: " + strings.TrimSuffix(res.Message, ".") + "."
	case !res.OK:
		// A refusal that says nothing of the quiet time (the helper could
		// not keep it on disk, say): tried again on the next round.
		d.logf("backups: move %s: %s did not take the commit: %s", m.id, m.fromName, res.Message)
		return m.fromName + " did not take the switch: " + strings.TrimSuffix(res.Message, ".") + "."
	case res.MoveQuiet == nil || !res.MoveQuiet.Committed:
		return m.fromName + " did not confirm the switch."
	}
	m.detail.Committed = true
	// Only the mark is written, and only on a move still switched: what
	// chooseMove saved is never overwritten.
	tag, err := d.Pool.Exec(ctx, `update moves set detail = jsonb_set(detail, '{committed}', 'true'), updated_at = $2 where id = $1 and state = $3`,
		m.id, d.now(), moves.StateSwitched)
	if err != nil {
		return sentence(err)
	}
	if tag.RowsAffected() == 0 {
		// An answer that came after the move began waiting for a choice:
		// A committed all the same, and the mark says so (#1470); nothing
		// else changes.
		d.logf("backups: move %s: %s took the commit after the move began waiting for a choice", m.id, m.fromName)
		_, _ = d.Pool.Exec(ctx, `update moves set detail = jsonb_set(detail, '{committed}', 'true') where id = $1`, m.id)
		return errChoose.Error()
	}
	d.stopLease(m.id)
	return ""
}

// partsOnB waits for every part that should run to run on B; it says which
// does not, or "".
func (d *Deps) partsOnB(ctx context.Context, m move) string {
	rows, err := d.Pool.Query(ctx, `select id, name from services where environment_id = $1 and restore_of is null
		and running_spec is not null and not coalesce((live_settings->>'paused')::boolean, false) order by name, id`, m.env)
	if err != nil {
		return sentence(err)
	}
	type part struct {
		id   uuid.UUID
		name string
	}
	parts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (part, error) {
		var p part
		return p, r.Scan(&p.id, &p.name)
	})
	if err != nil {
		return sentence(err)
	}
	var out []string
	for _, p := range parts {
		if why := d.waitRunning(ctx, m.to, p.id); why != "" {
			out = append(out, fmt.Sprintf("%s does not run on %s yet: %s", p.name, m.toName, why))
		}
	}
	return strings.Join(out, " ")
}

// finishSwitched carries on the switched moves no process holds: the
// control server restarted after the switch, or a step failed and is
// tried again (fix forward).
func (d *Deps) finishSwitched(ctx context.Context, now time.Time) error {
	rows, err := d.Pool.Query(ctx, `select id from moves where state = $1 and updated_at <= $2`, moves.StateSwitched, now.Add(-moveRetry))
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, held := d.moving.LoadOrStore(id, true); held {
			continue
		}
		d.goRestore(func(ctx context.Context) {
			defer d.letGoSwitched(id)
			d.finishMove(ctx, id)
		})
	}
	return nil
}

// letGoSwitched lets a switched move that is not done be taken again on the
// next round.
func (d *Deps) letGoSwitched(id uuid.UUID) {
	var state string
	if d.Pool.QueryRow(context.Background(), `select state from moves where id = $1`, id).Scan(&state) == nil && state == moves.StateSwitched {
		d.moving.Delete(id)
	}
}

// endForwards ends the forwards whose time is up: both servers get their
// state again, so A stops forwarding and B stops answering under its move
// name, and the move records it.
func (d *Deps) endForwards(ctx context.Context, now time.Time) error {
	rows, err := d.Pool.Query(ctx, `select id, from_server, to_server from moves where state in ('switched', 'done')
		and (detail->>'forwardUntil')::timestamptz <= $1 and not coalesce((detail->>'forwardEnded')::boolean, false)`, now)
	if err != nil {
		return err
	}
	type fwd struct{ id, from, to uuid.UUID }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (fwd, error) {
		var f fwd
		return f, r.Scan(&f.id, &f.from, &f.to)
	})
	if err != nil {
		return err
	}
	for _, f := range list {
		if d.Push != nil {
			if err := d.Push(ctx, f.from); err != nil {
				d.logf("backups: move %s: ending the forward: %v", f.id, err)
				continue // tried again next round
			}
			_ = d.Push(ctx, f.to)
		}
		if _, err := d.Pool.Exec(ctx, `update moves set detail = detail || '{"forwardEnded": true}', updated_at = $2 where id = $1`, f.id, now); err != nil {
			return err
		}
	}
	return nil
}

// OldCopyAfter is how long after a move its old copy is mentioned again.
const OldCopyAfter = 30 * 24 * time.Hour

// remindOldCopies says once, 30 days after a move, that its old copy still
// takes room on the server the app left (#1434 item 1): in Activity, and to
// whoever hears about the app. Nothing is removed by itself. An app back on
// that server, or a server that is gone, has no old copy to mention.
func (d *Deps) remindOldCopies(ctx context.Context, now time.Time) error {
	rows, err := d.Pool.Query(ctx, `update moves mv set detail = detail || '{"oldReminded": true}' from environments e, projects p, servers sf, servers st
		where e.id = mv.environment_id and p.id = e.project_id and sf.id = mv.from_server and st.id = mv.to_server
			and mv.state = 'done' and not coalesce((mv.detail->>'oldReminded')::boolean, false)
			and jsonb_array_length(case when jsonb_typeof(mv.detail->'oldVolumes') = 'array' then mv.detail->'oldVolumes' else '[]' end) > 0
			and (mv.detail->>'oldSince')::timestamptz <= $1 and e.server_id <> mv.from_server and sf.removed_at is null
		returning mv.workspace_id, mv.environment_id, mv.from_server, p.name, sf.name, st.name`, now.Add(-OldCopyAfter))
	if err != nil {
		return err
	}
	type old struct {
		ws, env, from         uuid.UUID
		app, fromName, toName string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (old, error) {
		var o old
		return o, r.Scan(&o.ws, &o.env, &o.from, &o.app, &o.fromName, &o.toName)
	})
	if err != nil {
		return err
	}
	for _, o := range list {
		words := o.app + " moved to " + o.toName + " 30 days ago. If its old copy on " + o.fromName + " was not removed yet, it still takes disk space there."
		ws := o.ws
		_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "move.old_copy",
			TargetKind: "environment", TargetID: o.env.String(), Summary: words})
		if n, ok := d.Notify.(MoveNotifier); ok {
			n.MoveOldCopy(ctx, o.ws, o.from, o.app, o.fromName, words)
		}
	}
	return nil
}
