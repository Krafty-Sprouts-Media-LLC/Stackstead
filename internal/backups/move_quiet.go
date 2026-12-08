package backups

// A move's steps 5 and 6 (#546, the design's "Quiet time"): A's helper
// holds the environment quiet as a lease the control server renews every
// 30 seconds, a last backup of every part with data is taken on A, and it
// is restored over B's copies: each database into a fresh copy, each
// volume over the copy step 3 made (restic writes what changed and removes
// what the point lacks). Every copy is checked again against its last
// backup. Any failure puts back: A's helper undoes the quiet time, and B's
// copies go.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// moveRenewEvery is how often the lease is renewed; a test shortens it.
var moveRenewEvery = 30 * time.Second

// quietTimeout is how long one quiet-time job may take on A's helper.
const quietTimeout = 2 * time.Minute

// leaseKeeper renews one move's lease until stopped.
type leaseKeeper struct {
	stop context.CancelFunc
	done chan struct{}
}

// quietJob sends one JobMoveQuiet to A's helper.
func (d *Deps) quietJob(ctx context.Context, server uuid.UUID, q proto.MoveQuietJob) (proto.JobResult, error) {
	return d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobMoveQuiet, Timeout: quietTimeout, MoveQuiet: &q}, nil)
}

// quietArm is the arm job: the environment's databases with their parts'
// own users, its Redis-like parts, the parts with a volume to stop, every
// part, the hard limit, and the owners' Telegram channels.
func (d *Deps) quietArm(ctx context.Context, m *move) (proto.MoveQuietJob, error) {
	q := proto.MoveQuietJob{MoveID: m.id.String(), Op: proto.MoveQuietArm, App: m.app, To: m.toName, From: m.fromName}
	limit := 2 * time.Duration(m.detail.QuietMs) * time.Millisecond
	if limit <= 0 || limit > proto.MoveLeaseMax {
		limit = proto.MoveLeaseMax
	}
	q.ForMs = limit.Milliseconds()
	rows, err := d.Pool.Query(ctx, `select id, kind, coalesce(jsonb_array_length(settings->'volumes'), 0)
		from services where environment_id = $1 and restore_of is null order by name, id`, m.env)
	if err != nil {
		return q, err
	}
	type svc struct {
		id      uuid.UUID
		kind    string
		volumes int
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (svc, error) {
		var s svc
		return s, r.Scan(&s.id, &s.kind, &s.volumes)
	})
	if err != nil {
		return q, err
	}
	for _, s := range list {
		q.Services = append(q.Services, s.id.String())
		if s.kind != "database" {
			if s.volumes > 0 {
				q.Stop = append(q.Stop, s.id.String())
			}
			continue
		}
		ds, err := databaseSettings(ctx, d.Pool, s.id)
		if err != nil {
			return q, err
		}
		ref := databases.Ref(s.id.String(), ds)
		switch {
		case ds.Engine == databases.Postgres:
			urows, err := d.Pool.Query(ctx, `select name from database_users where database_id = $1 and active
				and made_at is not null and unlinked_at is null order by name`, s.id)
			if err != nil {
				return q, err
			}
			users, err := pgx.CollectRows(urows, pgx.RowTo[string])
			if err != nil {
				return q, err
			}
			q.Postgres = append(q.Postgres, proto.MoveCheckPG{Database: *ref, Users: users})
		case databases.RedisLike(ds.Engine):
			q.Redis = append(q.Redis, *ref)
		}
	}
	if d.Box != nil {
		chats, err := notify.TelegramChannels(ctx, d.Pool, d.Box, m.ws)
		if err != nil {
			return q, err
		}
		for _, c := range chats {
			q.Telegram = append(q.Telegram, proto.MoveTelegram{Token: c.Token, ChatID: c.ChatID})
		}
	}
	return q, nil
}

// lastCopy is steps 5 and 6; it says why it stopped, or "".
func (d *Deps) lastCopy(ctx context.Context, m *move) string {
	// Still allowed onto B? An instance admin may have taken apps off that
	// machine since the move started; this is the last step before anything
	// goes quiet, so the move is put back as when it is stopped (#1462).
	if d.MayDeployServer != nil {
		if err := d.MayDeployServer(ctx, d.Pool, m.to); err != nil {
			return sentence(err)
		}
	}
	// Armed is written before the helper is asked, so a control server
	// that stops in between still asks it to undo.
	m.detail.Armed = true
	if err := d.saveMove(ctx, *m, MoveStepQuiet); err != nil {
		return sentence(err)
	}
	q, err := d.quietArm(ctx, m)
	if err != nil {
		return sentence(err)
	}
	res, err := d.quietJob(ctx, m.from, q)
	switch {
	case err != nil:
		return "Could not reach " + m.fromName + " to begin the quiet time: " + sentence(err)
	case res.MoveQuiet != nil && len(res.MoveQuiet.Owned) > 0:
		return ownedWords(res.MoveQuiet.Owned)
	case !res.OK:
		return "The quiet time on " + m.fromName + " could not begin: " + res.Message
	case res.MoveQuiet == nil || !res.MoveQuiet.Quiet:
		why := "it did not say why"
		if res.MoveQuiet != nil && res.MoveQuiet.NotQuiet != "" {
			why = res.MoveQuiet.NotQuiet
		}
		return "The quiet time on " + m.fromName + " could not begin: " + why
	}
	if ctx.Err() != nil {
		return "The move ended while the quiet time began." // its put back undoes it
	}
	d.keepLease(*m)

	parts, err := d.moveParts(ctx, m.env)
	if err != nil {
		return sentence(err)
	}
	runs, why := d.moveBackups(ctx, m, parts, true)
	if why != "" {
		return why
	}
	if err := d.saveMove(ctx, *m, MoveStepLastRestore); err != nil {
		return sentence(err)
	}
	if why := d.lastRestore(ctx, m, runs); why != "" {
		return why
	}
	if why := d.usersOnCopy(ctx, m); why != "" {
		return why
	}
	if err := d.saveMove(ctx, *m, MoveStepRestored); err != nil {
		return sentence(err)
	}
	return ""
}

// ownedWords are arm's refusal when a part's own user owns something: the
// move check's words, found again after the writes were taken away.
func ownedWords(owned []proto.MoveOwned) string {
	byUser := map[string][]string{}
	var users []string
	for _, o := range owned {
		if _, ok := byUser[o.User]; !ok {
			users = append(users, o.User)
		}
		byUser[o.User] = append(byUser[o.User], o.Object)
	}
	out := ""
	for _, u := range users {
		objs := byUser[u]
		more := ""
		if len(objs) > 5 {
			more = fmt.Sprintf(" and %d more", len(objs)-5)
			objs = objs[:5]
		}
		out += fmt.Sprintf("%s owns %s%s. ", u, joinComma(objs), more)
	}
	return out + "Give them to the data role first."
}

func joinComma(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += ", "
		}
		out += x
	}
	return out
}

// keepLease renews the lease every moveRenewEvery until stopLease. It goes
// on after a disarm too: only a renewal tells A's helper the control
// server is still there (#1408). An answer that A is no longer quiet (the
// lease ran out, a Redis pause lapsed, or it ended: an ended lease is
// never taken for one still held) puts the move back.
func (d *Deps) keepLease(m move) {
	ctx, stop := context.WithCancel(context.Background())
	k := &leaseKeeper{stop: stop, done: make(chan struct{})}
	if old, loaded := d.keepers.Swap(m.id, k); loaded {
		old.(*leaseKeeper).stop()
		<-old.(*leaseKeeper).done
	}
	d.goRestore(func(context.Context) {
		defer close(k.done)
		t := time.NewTicker(moveRenewEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			// Only a move still under way is renewed: one that ended is
			// put back, and its lease must end (#1429 review).
			var state string
			if err := d.Pool.QueryRow(ctx, `select state from moves where id = $1`, m.id).Scan(&state); err == nil &&
				state != moves.StateRunning && state != moves.StateSwitched {
				return
			}
			res, err := d.quietJob(ctx, m.from, proto.MoveQuietJob{MoveID: m.id.String(), Op: proto.MoveQuietRenew})
			if ctx.Err() != nil {
				return
			}
			if err == nil && !res.OK && res.MoveQuiet != nil && res.MoveQuiet.NotQuiet != "" {
				// A answered and refused the renewal because it is not quiet
				// for this move (a damaged record, its lease ended): that is
				// not "unreachable", and the move is put back at once rather
				// than copying on until Still stops it (#1527 item 2).
				res.OK, res.MoveQuiet.Quiet = true, false
			}
			if err != nil || !res.OK || res.MoveQuiet == nil {
				// A that can't be reached ends the lease by itself when a
				// renewal is late; its next answer then says so.
				d.logf("backups: move %s: renewing the quiet time on %s: %v %s", m.id, m.fromName, err, res.Message)
				continue
			}
			if !res.MoveQuiet.Quiet {
				// A's quiet time is over: before the switch the move is put
				// back, after it an owner keeps the copy on B.
				why := res.MoveQuiet.NotQuiet
				if why == "" {
					why = "it did not say why"
				}
				id, at := m.id, res.MoveQuiet.EndedByHand
				put := "The quiet time on " + m.fromName + " ended: " + why
				if at != nil {
					put = "The quiet time on " + m.fromName + " was ended by hand at " + hhmm(*at) + "."
				}
				d.goRestore(func(ctx context.Context) {
					if !d.chooseMove(ctx, id, at, why) {
						d.PutBackMove(ctx, id, put)
					}
				})
				return
			}
		}
	})
}

// stopLease stops renewing a move's lease and waits for the renewer. It
// never runs from the renewer itself.
func (d *Deps) stopLease(id uuid.UUID) {
	if v, ok := d.keepers.LoadAndDelete(id); ok {
		k := v.(*leaseKeeper)
		k.stop()
		<-k.done
	}
}

// undoQuiet asks A's helper to end the quiet time, a few times; it says
// what is left when A could not be reached or is not done. Once A says it
// is done, the move records it; until then undoLeft asks again, round after
// round, and when A's helper connects (#1433 review): a disarmed quiet
// time never ends by itself.
func (d *Deps) undoQuiet(ctx context.Context, m move, why string) string {
	for try := range 3 {
		res, err := d.quietJob(ctx, m.from, proto.MoveQuietJob{MoveID: m.id.String(), Op: proto.MoveQuietUndo, Why: why})
		if err == nil && res.OK && res.MoveQuiet != nil && res.MoveQuiet.Undone {
			d.markUndone(ctx, m.id)
			return ""
		}
		if err == nil && res.OK {
			return m.fromName + " is giving the writes back; Stackstead asks again until it says it is done."
		}
		if q := res.MoveQuiet; err == nil && !res.OK && res.Message != "" && q != nil && (q.NotQuiet != "" || q.Committed || q.EndedByHand != nil) {
			// A answered and refused, with its reason (a damaged record, a
			// committed move): that is said, never "did not answer"
			// (#1527 item 1); a committed move has nothing to give back,
			// so asking again changes nothing. Only A's helper answers with
			// its quiet-time state; "not connected" and the like come without,
			// and a passing disk error has no reason set, so it is tried again.
			if q.Committed {
				return m.fromName + " says the move was committed: the app runs on " + m.toName + ", so nothing there is given back."
			}
			return m.fromName + " refused to end the quiet time: " + strings.TrimSuffix(res.Message, ".") + ". Stackstead asks again until it does."
		}
		d.logf("backups: move %s: ending the quiet time on %s: %v %s", m.id, m.fromName, err, res.Message)
		if try < 2 {
			select {
			case <-ctx.Done():
			case <-time.After(movePoll):
			}
		}
	}
	return m.fromName + " did not answer; Stackstead keeps asking it to end the quiet time until it does."
}

// markUndone records that A gave the writes back.
func (d *Deps) markUndone(ctx context.Context, id uuid.UUID) {
	// A move kept on A said it waits for this; nothing else is cleared.
	if _, err := d.Pool.Exec(ctx, `update moves set detail = jsonb_set(detail, '{undone}', 'true'),
		error = case when state = $2 then '' else error end where id = $1`, id, moves.StateDone); err != nil {
		d.logf("backups: move %s: %v", id, err)
	}
}

// undoLeft asks again, on each server (or only on server, when set), for
// the quiet time of every move that ended without A saying it gave the
// writes back: A missed the tries, or the control server restarted between
// ending the move and the undo. A server that is gone is not asked.
func (d *Deps) undoLeft(ctx context.Context, now time.Time, server *uuid.UUID) error {
	rows, err := d.Pool.Query(ctx, `select m.id from moves m join servers s on s.id = m.from_server and s.removed_at is null
		where (m.state in ($1, $2) or (m.state = $5 and coalesce(m.detail->>'kept', '') <> ''))
		and coalesce((m.detail->>'armed')::boolean, false) and not coalesce((m.detail->>'undone')::boolean, false)
		and not coalesce((m.detail->>'committed')::boolean, false)
		and ($3::uuid is null or m.from_server = $3) and ($3::uuid is not null or m.updated_at <= $4) order by m.created_at`,
		moves.StateFailed, moves.StatePutBack, server, now.Add(-moveRetry), moves.StateDone)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	// The undos first: telling A about a choice is a courtesy, and its
	// failure must not leave a quiet time unended (#1467 item 18).
	defer func() {
		if err := d.tellChoose(ctx, server); err != nil {
			d.logf("backups: could not tell a server about the moves waiting for a choice: %v", err)
		}
	}()
	for _, id := range ids {
		if _, busy := d.undoing.LoadOrStore(id, true); busy {
			continue
		}
		if _, putting := d.moving.Load(id); putting {
			d.undoing.Delete(id) // its put back asks A itself
			continue
		}
		d.goRestore(func(ctx context.Context) {
			defer d.undoing.Delete(id)
			d.undoAgain(ctx, id)
		})
	}
	return nil
}

// tellChoose tells A's helper, for each move that waits for a choice and
// whose A has not heard it yet, that the move waits for an owner: its own
// alert then says so instead of asking for "move end" (#1433 review 3).
func (d *Deps) tellChoose(ctx context.Context, server *uuid.UUID) error {
	rows, err := d.Pool.Query(ctx, `select m.id from moves m join servers s on s.id = m.from_server and s.removed_at is null
		where m.state = $1 and coalesce((m.detail->>'armed')::boolean, false) and not coalesce((m.detail->>'chooseTold')::boolean, false)
		and ($2::uuid is null or m.from_server = $2)`, moves.StateChoose, server)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, busy := d.undoing.LoadOrStore(id, true); busy {
			continue
		}
		d.goRestore(func(ctx context.Context) {
			defer d.undoing.Delete(id)
			d.tellChooseOne(ctx, id)
		})
	}
	return nil
}

// tellChooseOne sends one move's choose to A's helper.
func (d *Deps) tellChooseOne(ctx context.Context, id uuid.UUID) {
	m, err := d.loadMove(ctx, id)
	if err != nil {
		d.logf("backups: move %s: %v", id, err)
		return
	}
	res, err := d.quietJob(ctx, m.from, proto.MoveQuietJob{MoveID: id.String(), Op: proto.MoveQuietChoose})
	if err != nil || !res.OK {
		d.logf("backups: move %s: telling %s the move waits for a choice: %v %s", id, m.fromName, err, res.Message)
		return
	}
	_, _ = d.Pool.Exec(ctx, `update moves set detail = jsonb_set(detail, '{chooseTold}', 'true') where id = $1 and state = $2`, id, moves.StateChoose)
}

// undoAgain is one more ask for an ended move's quiet time.
func (d *Deps) undoAgain(ctx context.Context, id uuid.UUID) {
	m, err := d.loadMove(ctx, id)
	if err != nil {
		d.logf("backups: move %s: %v", id, err)
		return
	}
	var why string
	_ = d.Pool.QueryRow(ctx, `select error from moves where id = $1`, id).Scan(&why)
	if m.detail.Kept != "" {
		on := m.toName
		if m.detail.Kept == "A" {
			on = m.fromName
		}
		why = "The copy on " + on + " was kept."
	}
	// Why the move ended, without what putBack added about A.
	for _, left := range []string{" " + m.fromName + " did not answer;", " " + m.fromName + " is giving the writes back;",
		" " + m.fromName + " refused to end the quiet time:", " " + m.fromName + " says the move was committed:"} {
		why, _, _ = strings.Cut(why, left)
	}
	res, err := d.quietJob(ctx, m.from, proto.MoveQuietJob{MoveID: id.String(), Op: proto.MoveQuietUndo, Why: why})
	if err == nil && res.OK && res.MoveQuiet != nil && res.MoveQuiet.Undone {
		d.markUndone(ctx, id)
		ws := m.ws
		_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "move.undone",
			TargetKind: "environment", TargetID: m.env.String(), Summary: m.app + " is writable on " + m.fromName + " again: its quiet time there ended."})
		return
	}
	if err == nil && !res.OK && res.MoveQuiet != nil && !res.MoveQuiet.Committed && res.MoveQuiet.EndedByHand != nil {
		// A's record of the move was damaged and a person ended it there
		// by hand: nothing more is given back, and the database rights the
		// move took were not, so it is never said "writable again"
		// (review of #1526).
		d.markUndone(ctx, id)
		ws := m.ws
		_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "move.undone",
			TargetKind: "environment", TargetID: m.env.String(), Summary: m.app + "'s quiet time on " + m.fromName +
				" was ended by hand after its record there was damaged. Stackstead could not give back the database rights the move took: check that " +
				m.app + " can write to its databases on " + m.fromName + "."})
		return
	}
	if err == nil && !res.OK && res.MoveQuiet != nil && res.MoveQuiet.Committed {
		// A took the switch: its quiet time ends when its parts are gone,
		// and is never given back.
		_, _ = d.Pool.Exec(ctx, `update moves set detail = jsonb_set(detail, '{committed}', 'true') where id = $1`, id)
		return
	}
	d.logf("backups: move %s: asking %s again to end the quiet time: %v %s", id, m.fromName, err, res.Message)
	_, _ = d.Pool.Exec(ctx, `update moves set updated_at = $2 where id = $1`, id, d.now())
}

// HelperBack is told when a server's helper connects: the quiet times it
// may still hold for moves that ended are asked for again at once.
func (d *Deps) HelperBack(server uuid.UUID) {
	d.goRestore(func(ctx context.Context) {
		s := server
		if err := d.undoLeft(ctx, d.now(), &s); err != nil {
			d.logf("backups: asking %s again to end quiet times: %v", server, err)
		}
	})
}

// lastRestore is step 6: the last backups over B's copies, checked again.
// A database gets a fresh copy: its copy is stopped, its volume removed,
// and it is restored and started again from the last point. Volumes are
// restored over their step 3 copy.
func (d *Deps) lastRestore(ctx context.Context, m *move, runs map[string]Run) string {
	if m.detail.Restore == nil {
		return "" // nothing with data
	}
	x, err := scanRestore(d.Pool.QueryRow(ctx, `select `+restoreCols+` from restores where id = $1`, *m.detail.Restore))
	if err != nil {
		return sentence(err)
	}
	m.detail.Checks = nil
	for i, mb := range x.detail.Members {
		part := mb.Parts[0]
		r, ok := runs[runKey(mb.Live, part)]
		if !ok {
			return mb.Name + " has no last backup."
		}
		mb.Points[part] = r.SnapshotID
		over := x
		if part == PartVolumes {
			var vols []string
			if err := d.Pool.QueryRow(ctx, `select volumes from backup_runs where id = $1`, r.ID).Scan(&vols); err != nil {
				return sentence(err)
			}
			if mb.Stored, err = storedVolumes(m.env, vols, mb.Volumes); err != nil {
				return mb.Name + " can't be copied: " + sentence(err)
			}
			over.over = true
		} else if why := d.freshCopy(ctx, x, mb); why != "" {
			return why
		}
		x.detail.Members[i] = mb
		raw, _ := json.Marshal(x.detail)
		if _, err := d.Pool.Exec(ctx, `update restores set detail = $2, updated_at = $3 where id = $1`, x.ID, raw, d.now()); err != nil {
			return sentence(err)
		}
		expected, known, err := SavedOf(ctx, d.Pool, r.ID)
		if err != nil {
			return sentence(err)
		}
		var exp *proto.BackupSaved
		if known {
			exp = &expected
		}
		at := r.QueuedAt
		if r.FinishedAt != nil {
			at = *r.FinishedAt
		}
		var note string
		_, reason, noRoom, err := d.checkTestCopy(ctx, over, mb, part, exp, at, &note)
		name := mb.Name + "'s " + part
		switch {
		case err != nil:
			return "Copying " + name + " to " + m.toName + " again failed: " + sentence(err)
		case noRoom:
			return reason
		case reason != "":
			return "The last copy of " + name + " on " + m.toName + " differs from its backup: " + reason + "."
		}
		detail := "As last backed up."
		if note != "" {
			detail = note
		}
		m.detail.Checks = append(m.detail.Checks, Check{Name: name, OK: true, Detail: detail})
		if err := d.saveMove(ctx, *m, MoveStepLastRestore); err != nil {
			return sentence(err)
		}
	}
	return ""
}

// freshCopy stops a database's copy on B and removes its volumes, so the
// last point is restored into an empty one, as step 3's was.
func (d *Deps) freshCopy(ctx context.Context, x Restore, mb member) string {
	if _, err := d.Pool.Exec(ctx, `update services set running_spec = null where id = $1 and restore_of is not null`, mb.Copy); err != nil {
		return sentence(err)
	}
	if d.Push != nil {
		if err := d.Push(ctx, x.detail.Server); err != nil {
			return "Could not tell the server to stop the copy of " + mb.Name + ": " + sentence(err)
		}
	}
	if !d.waitGone(ctx, x.detail.Server, []uuid.UUID{mb.Copy}) {
		return "The copy of " + mb.Name + " did not stop within " + startWait.String() + "."
	}
	var vols []string
	for _, v := range mb.Volumes {
		vols = append(vols, v)
	}
	slices.Sort(vols)
	if len(vols) == 0 {
		return ""
	}
	res, err := d.Jobs.RunJob(ctx, x.detail.Server, proto.Job{ID: uuid.NewString(), Kind: proto.JobVolumeRemove, Timeout: time.Minute,
		Backup: &proto.BackupJob{Volumes: vols}}, nil)
	switch {
	case err != nil:
		return "Could not remove the copy of " + mb.Name + "'s data: " + sentence(err)
	case !res.OK:
		return "Could not remove the copy of " + mb.Name + "'s data: " + res.Message
	}
	return ""
}

// usersOnCopy makes each PostgreSQL part's own users on B's copy (a dump
// holds no logins) and proves each signs in and writes there, from the
// copy's network (step 6, the design's "Part users on B"). Nothing goes to
// A, and A's database_users rows are left as they are: the results are
// the move's checks.
func (d *Deps) usersOnCopy(ctx context.Context, m *move) string {
	if m.detail.Restore == nil {
		return ""
	}
	x, err := scanRestore(d.Pool.QueryRow(ctx, `select `+restoreCols+` from restores where id = $1`, *m.detail.Restore))
	if err != nil {
		return sentence(err)
	}
	for _, mb := range x.detail.Members {
		if mb.Engine != databases.Postgres || mb.Kind != "database" {
			continue
		}
		ds, err := databaseSettings(ctx, d.Pool, mb.Live)
		if err != nil {
			return sentence(err)
		}
		users, err := databases.PartUsers(ctx, d.Pool, d.Box, mb.Live)
		if err != nil {
			return sentence(err)
		}
		ref := databases.Ref(mb.Copy.String(), ds) // the copy, with the live database's names
		for _, u := range users {
			for _, op := range []string{proto.DBUserEnsure, proto.DBUserProveCopy} {
				j := proto.DBUserJob{Database: *ref, Op: op, User: u.Name, Password: u.Password, Host: mb.Name}
				res, err := d.Jobs.RunJob(ctx, m.to, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBUser, DBUser: &j, Timeout: userJobTimeout}, nil)
				msg := ""
				switch {
				case err != nil:
					msg = "the server did not answer"
				case !res.OK:
					msg = res.Message
					if res.DBUser != nil && res.DBUser.Error != "" {
						msg = res.DBUser.Error
					}
				}
				if msg != "" {
					msg = strings.TrimSuffix(strings.ReplaceAll(msg, u.Password, "…"), ".")
					return u.Name + " could not sign in to " + mb.Name + " on " + m.toName + ": " + msg + "."
				}
			}
			m.detail.Checks = append(m.detail.Checks, Check{Name: u.Name + " on " + m.toName, OK: true, Detail: "Signs in to " + mb.Name + " and writes."})
		}
	}
	if err := d.saveMove(ctx, *m, MoveStepLastRestore); err != nil {
		return sentence(err)
	}
	return ""
}

// userJobTimeout is how long a part user's job may take on B.
const userJobTimeout = 2 * time.Minute
