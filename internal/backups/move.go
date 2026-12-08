package backups

// Moving an environment to another server (#546,
// docs/superpowers/specs/2026-12-03-move-an-app-design.md), the copy: step
// 1 backs up every part with data on A while the app runs, step 2 copies
// the images to B, step 3 restores each part into a hidden copy on B
// (restore_of, a restore whose detail.server is B), and step 4 checks the
// copies against step 1's counts, as restore tests do. A step that fails
// puts back: B's copies and their volumes are removed, and A, which none
// of these steps changes, runs on as before. The quiet time, the last copy
// and the switch follow in later pieces; until then a move that finished
// step 4 waits at "copied", holding the environment's lock.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// TriggerMove is the trigger of a move's own backups. They run while the
// environment is locked, follow no policy, and run no retention: the
// lock holds retention back until the move ends.
const TriggerMove = "move"

// The steps of the copy, as moves.step records them.
const (
	MoveStepBackup  = "backup"
	MoveStepImages  = "images"
	MoveStepRestore = "restore"
	MoveStepCopied  = "copied"
	// Steps 5 and 6 (move_quiet.go).
	MoveStepQuiet       = "quiet"
	MoveStepLastBackup  = "last-backup"
	MoveStepLastRestore = "last-restore"
	MoveStepRestored    = "restored"
)

// movePoll is how often a move looks at its backups; a test shortens it.
var movePoll = 2 * time.Second

// moveDetail is what moves.detail holds for the copy.
type moveDetail struct {
	Storage uuid.UUID `json:"storage"`
	// Runs are step 1's backups, "<service>/<part>" -> run.
	Runs map[string]uuid.UUID `json:"runs,omitempty"`
	// Restore holds B's copies (steps 3 and 4); putting back discards it.
	Restore *uuid.UUID `json:"restore,omitempty"`
	Checks  []Check    `json:"checks,omitempty"`
	// QuietMs is the quiet time's estimate the move was started with; the
	// lease's hard limit is twice it, at most proto.MoveLeaseMax.
	QuietMs int64 `json:"quietMs,omitempty"`
	// Armed is set before step 5 asks A's helper for the quiet time, so
	// every way out from then on asks it to undo.
	Armed bool `json:"armed,omitempty"`
	// Undone is set once A's helper said the quiet time is given back,
	// after the move ended: until then Stackstead keeps asking (#1433
	// review).
	Undone bool `json:"undone,omitempty"`
	// ChooseTold is set once A's helper heard the move waits for a choice
	// (proto.MoveQuietChoose), so its own alert says so.
	ChooseTold bool `json:"chooseTold,omitempty"`
	// ChooseSaid is set once both servers were told to stop the app and the
	// owners alerted (sayChoose, #1467 item 4).
	ChooseSaid bool `json:"chooseSaid,omitempty"`
	// LastRuns are step 5's last backups, as Runs.
	LastRuns map[string]uuid.UUID `json:"lastRuns,omitempty"`
	// Disarmed is set before 7b asks A's helper to disarm its lease;
	// RunIDs are the Redis-like parts' run_ids it read then.
	Disarmed bool              `json:"disarmed,omitempty"`
	RunIDs   map[string]string `json:"runIds,omitempty"`
	// SwitchedAt is when 7b's switch was written, and ForwardUntil when A
	// stops forwarding the environment's addresses to B at the latest.
	SwitchedAt   *time.Time `json:"switchedAt,omitempty"`
	ForwardUntil *time.Time `json:"forwardUntil,omitempty"`
	// Committed is set once A's helper acknowledged the switch.
	Committed bool `json:"committed,omitempty"`
	// Renames are the switch's volume names, A's -> B's, and Adopted the
	// ones of A's that were adopted: kept for Keep A (#1470).
	Renames map[string]string `json:"renames,omitempty"`
	Adopted []string          `json:"adopted,omitempty"`
	// ByHand is when "move end" ran on A after the switch: the owner then
	// keeps the copy on B (Kept is "B"; Keep A is not offered yet, #1470).
	ByHand   *time.Time `json:"byHand,omitempty"`
	Kept     string     `json:"kept,omitempty"`
	ChosenAt *time.Time `json:"chosenAt,omitempty"`
	// The old copy: OldVolumes on server OldOn, kept since OldSince until
	// an owner removes it (OldRemoved). OldBytes is its size, measured
	// OldMeasured.
	OldOn       *uuid.UUID `json:"oldOn,omitempty"`
	OldVolumes  []string   `json:"oldVolumes,omitempty"`
	OldSince    *time.Time `json:"oldSince,omitempty"`
	OldBytes    int64      `json:"oldBytes,omitempty"`
	OldMeasured *time.Time `json:"oldMeasured,omitempty"`
	OldRemoving bool       `json:"oldRemoving,omitempty"`
	OldRemoved  *time.Time `json:"oldRemoved,omitempty"`
	OldError    string     `json:"oldError,omitempty"`
	// ForwardEnded: A no longer forwards (endForwards).
	ForwardEnded bool `json:"forwardEnded,omitempty"`
}

// MoveInput starts a move.
type MoveInput struct {
	WorkspaceID uuid.UUID
	EnvID       uuid.UUID
	To          uuid.UUID
	// StorageID is the storage the data travels through: one movecheck
	// found not on A.
	StorageID uuid.UUID
	By        *uuid.UUID
	// Quiet is the quiet time's estimate (movecheck's Report.Quiet).
	Quiet time.Duration
}

// ErrMoveOpen is a second move of an environment with one open.
var ErrMoveOpen = errors.New("this environment is already moving")

// StartMove records a move as running and starts its copy in the
// background. The checks before it (movecheck) are the caller's, but the
// storage is checked again here: the move uses only one the check gave
// and that still passes (#1416).
func (d *Deps) StartMove(ctx context.Context, in MoveInput) (uuid.UUID, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := d.startMove(ctx, tx, in)
	if err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		d.moving.Delete(id)
		return uuid.Nil, err
	}
	d.goRestore(func(ctx context.Context) { d.runMove(ctx, id) })
	return id, nil
}

// startMove writes the move's row through q; the caller starts runMove
// once q commits.
func (d *Deps) startMove(ctx context.Context, q db.Querier, in MoveInput) (uuid.UUID, error) {
	var from *uuid.UUID
	err := q.QueryRow(ctx, `select server_id from environments where workspace_id = $1 and id = $2`, in.WorkspaceID, in.EnvID).Scan(&from)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if from == nil || *from == in.To {
		return uuid.Nil, actions.Invalid("It runs there already, or on no server yet.")
	}
	// Not onto the control server's own machine unless an instance admin
	// allowed apps there: a move must not be a way round that (#1462).
	if d.MayDeployServer == nil {
		return uuid.Nil, errors.New("moves are not set up on this control server")
	}
	if err := d.MayDeployServer(ctx, q, in.To); err != nil {
		return uuid.Nil, err
	}
	if in.StorageID == uuid.Nil {
		return uuid.Nil, actions.Invalid("The move has no backup storage to travel through. Check the move again.")
	}
	if d.MoveStorageOK == nil {
		return uuid.Nil, errors.New("moves are not set up on this control server")
	}
	if err := d.MoveStorageOK(ctx, in.WorkspaceID, *from, in.StorageID); err != nil {
		return uuid.Nil, actions.Invalid("The move did not start: " + sentence(err))
	}
	// The environment's row (for no key update: rows that only point at
	// it, a new deployment's, are still written), then its deploys again, in this
	// transaction: the check before (movecheck) ran outside it, and a
	// deploy goes running only under a share lock on this row
	// (deploys.Engine.claim), so none slips in between (#1546). A queued
	// one would wait for the move; it is refused here as the check does.
	if _, err := q.Exec(ctx, `select 1 from environments where id = $1 for no key update`, in.EnvID); err != nil {
		return uuid.Nil, err
	}
	var deploying string
	if err := q.QueryRow(ctx, `select coalesce(string_agg(distinct s.name, ', '), '') from deployments d
		join services s on s.id = d.service_id or s.id = any(d.service_ids)
		where d.environment_id = $1 and d.status in ('queued', 'running', 'waiting')`, in.EnvID).Scan(&deploying); err != nil {
		return uuid.Nil, err
	}
	if deploying != "" {
		return uuid.Nil, actions.Invalid("The move did not start: " + deploying + " is being deployed. Wait for the deploy to end.")
	}
	id := uuid.Must(uuid.NewV7())
	// Held before the row exists, so the put back of moves a restart cut
	// short never takes this one for such a move.
	d.moving.Store(id, true)
	detail, _ := json.Marshal(moveDetail{Storage: in.StorageID, QuietMs: in.Quiet.Milliseconds()})
	now := d.now()
	if _, err := q.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state, step, detail, created_by, created_at, updated_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`,
		id, in.WorkspaceID, in.EnvID, *from, in.To, moves.StateRunning, MoveStepBackup, detail, in.By, now); err != nil {
		d.moving.Delete(id)
		var pe interface{ SQLState() string }
		if errors.As(err, &pe) && pe.SQLState() == "23505" {
			return uuid.Nil, ErrMoveOpen
		}
		return uuid.Nil, err
	}
	return id, nil
}

// move is one move as the copy reads it.
type move struct {
	id, ws, env, from, to uuid.UUID
	app, toName, fromName string
	detail                moveDetail
}

func (d *Deps) loadMove(ctx context.Context, id uuid.UUID) (move, error) {
	return loadMoveIn(ctx, d.Pool, id)
}

// loadMoveIn reads a move through q.
func loadMoveIn(ctx context.Context, q db.Querier, id uuid.UUID) (move, error) {
	var m move
	var raw []byte
	err := q.QueryRow(ctx, `select mv.id, mv.workspace_id, mv.environment_id, mv.from_server, mv.to_server, mv.detail,
			p.name, coalesce(sv.name, ''), coalesce(sf.name, '')
		from moves mv join environments e on e.id = mv.environment_id join projects p on p.id = e.project_id
		left join servers sv on sv.id = mv.to_server left join servers sf on sf.id = mv.from_server where mv.id = $1`, id).
		Scan(&m.id, &m.ws, &m.env, &m.from, &m.to, &raw, &m.app, &m.toName, &m.fromName)
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(raw, &m.detail)
	return m, err
}

// saveMove records the step reached and the detail, while the move runs.
func (d *Deps) saveMove(ctx context.Context, m move, step string) error {
	raw, _ := json.Marshal(m.detail)
	tag, err := d.Pool.Exec(ctx, `update moves set step = $2, detail = $3, updated_at = $4 where id = $1 and state = $5`,
		m.id, step, raw, d.now(), moves.StateRunning)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("the move is no longer running")
	}
	return nil
}

// movePart is one part with data and the part of it a backup copies.
type movePart struct {
	id   uuid.UUID
	name string
	part string
}

// moveParts are the environment's parts with data: each database, and
// each other part with a volume.
func (d *Deps) moveParts(ctx context.Context, env uuid.UUID) ([]movePart, error) {
	rows, err := d.Pool.Query(ctx, `select id, name, kind, coalesce(jsonb_array_length(settings->'volumes'), 0),
			coalesce((settings->>'paused')::boolean, false)
		from services where environment_id = $1 and restore_of is null order by name, id`, env)
	if err != nil {
		return nil, err
	}
	type row struct {
		id         uuid.UUID
		name, kind string
		volumes    int
		paused     bool
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.id, &x.name, &x.kind, &x.volumes, &x.paused)
	})
	if err != nil {
		return nil, err
	}
	var out []movePart
	for _, x := range list {
		switch {
		case x.kind == "database" && x.paused:
			return nil, fmt.Errorf("%s is stopped, so its data can't be copied while it runs. Start it again first", x.name)
		case x.kind == "database":
			out = append(out, movePart{x.id, x.name, PartDatabase})
		case x.volumes > 0:
			out = append(out, movePart{x.id, x.name, PartVolumes})
		}
	}
	return out, nil
}

func runKey(svc uuid.UUID, part string) string { return svc.String() + "/" + part }

// moveRun is one move's steps running in this process.
type moveRun struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// runMove runs the move's steps and puts back on the first failure before
// the switch. A put back from elsewhere (Stop, the lease ending) cancels
// it and waits for it to end before it undoes anything, so no step of it
// runs after: no arm after the undo, no copy made again after the discard.
func (d *Deps) runMove(parent context.Context, id uuid.UUID) {
	ctx, cancel := context.WithCancel(parent)
	run := &moveRun{cancel: cancel, done: make(chan struct{})}
	d.moveRuns.Store(id, run)
	finished := false
	finish := func() {
		if !finished {
			finished = true
			d.moveRuns.CompareAndDelete(id, run)
			cancel()
			close(run.done)
		}
	}
	defer finish()
	m, err := d.loadMove(ctx, id)
	if err != nil {
		// Let go, so the next tick puts it back (#1416).
		d.logf("backups: move %s: %v", id, err)
		d.moving.Delete(id)
		return
	}
	why := d.copyMove(ctx, &m)
	if why == "" {
		why = d.lastCopy(ctx, &m)
	}
	switched := false
	if why == "" {
		why, switched = d.switchMove(ctx, &m)
	}
	switch {
	case switched:
		defer d.letGoSwitched(id)
		d.finishMove(ctx, id)
	case why != "":
		finish()
		d.PutBackMove(parent, id, why)
	default:
		d.moving.Delete(id) // ended meanwhile
	}
}

// endRun cancels a move's steps running in this process and waits for
// them to end. It never runs from the steps themselves.
func (d *Deps) endRun(id uuid.UUID) {
	if v, ok := d.moveRuns.Load(id); ok {
		r := v.(*moveRun)
		r.cancel()
		<-r.done
	}
}

// copyMove is steps 1 to 4; it says why it stopped, or "".
func (d *Deps) copyMove(ctx context.Context, m *move) string {
	parts, err := d.moveParts(ctx, m.env)
	if err != nil {
		return sentence(err)
	}
	runs, why := d.moveBackups(ctx, m, parts, false)
	if why != "" {
		return why
	}
	if err := d.saveMove(ctx, *m, MoveStepImages); err != nil {
		return sentence(err)
	}
	if why := d.moveImages(ctx, m); why != "" {
		return why
	}
	if err := d.saveMove(ctx, *m, MoveStepRestore); err != nil {
		return sentence(err)
	}
	if why := d.moveRestore(ctx, m, parts, runs); why != "" {
		return why
	}
	if err := d.saveMove(ctx, *m, MoveStepCopied); err != nil {
		return sentence(err)
	}
	return ""
}

// moveBackups is step 1 (and, with last, step 5's last backup): a backup of
// each part with data, on A, through the move's storage, waited for. A
// backup of the same part already queued or running is never taken for
// the move's: it may have begun before now (before the quiet time, for the
// last one) and it runs retention. The move waits for it to end, then
// queues its own.
func (d *Deps) moveBackups(ctx context.Context, m *move, parts []movePart, last bool) (map[string]Run, string) {
	runs, step := map[string]uuid.UUID{}, MoveStepBackup
	if last {
		step = MoveStepLastBackup
	}
	for _, p := range parts {
		for {
			r := Run{WorkspaceID: m.ws, ServiceID: p.id, StorageID: m.detail.Storage, ServerID: m.from, Part: p.part,
				Trigger: TriggerMove, QueuedAt: d.now()}
			created, err := QueueRun(ctx, d.Pool, &r)
			if err != nil {
				return nil, sentence(err)
			}
			if created {
				runs[runKey(p.id, p.part)] = r.ID
				break
			}
			d.kickScheduler()
			select {
			case <-ctx.Done():
				return nil, sentence(ctx.Err())
			case <-time.After(movePoll):
			}
		}
	}
	if last {
		m.detail.LastRuns = runs
	} else {
		m.detail.Runs = runs
	}
	if err := d.saveMove(ctx, *m, step); err != nil {
		return nil, sentence(err)
	}
	d.kickScheduler()
	out := map[string]Run{}
	for len(out) < len(parts) {
		for _, p := range parts {
			k := runKey(p.id, p.part)
			if _, ok := out[k]; ok {
				continue
			}
			r, err := scanRun(d.Pool.QueryRow(ctx, `select `+runCols+` from backup_runs where id = $1`, runs[k]))
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Sprintf("The backup of %s's %s was removed before it finished.", p.name, p.part)
			}
			if err != nil {
				return nil, sentence(err)
			}
			switch r.Status {
			case RunSucceeded:
				out[k] = r
			case RunFailed, RunSkipped:
				reason := r.Reason
				if reason == "" {
					reason = "It did not say why."
				}
				return nil, fmt.Sprintf("The backup of %s's %s %s: %s", p.name, p.part, r.Status, reason)
			}
		}
		if len(out) == len(parts) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, sentence(ctx.Err())
		case <-time.After(movePoll):
		}
	}
	return out, ""
}

// moveImages is step 2: every image the environment runs, copied from A to
// B (only the layers B lacks travel).
func (d *Deps) moveImages(ctx context.Context, m *move) string {
	rows, err := d.Pool.Query(ctx, `select id, name from services where environment_id = $1 and restore_of is null order by name, id`, m.env)
	if err != nil {
		return sentence(err)
	}
	type svc struct {
		id   uuid.UUID
		name string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (svc, error) {
		var s svc
		return s, r.Scan(&s.id, &s.name)
	})
	if err != nil {
		return sentence(err)
	}
	var done []string
	for _, s := range list {
		ds, err := deploys.RunningOf(ctx, d.Pool, d.Box, s.id)
		if err != nil {
			return sentence(err)
		}
		if ds == nil || ds.Image == "" || slices.Contains(done, ds.Image) {
			continue // never deployed: nothing runs to copy
		}
		if d.CopyImage == nil {
			return "Copying images between servers is not available on this control server."
		}
		if err := d.CopyImage(ctx, ds.Image, m.from, m.to); err != nil {
			return fmt.Sprintf("Could not copy %s's image to %s: %s", s.name, m.toName, sentence(err))
		}
		done = append(done, ds.Image)
	}
	return ""
}

// moveRestore is steps 3 and 4: each part restored from its step 1 backup
// into a hidden copy on B, and checked against what that backup counted.
func (d *Deps) moveRestore(ctx context.Context, m *move, parts []movePart, runs map[string]Run) string {
	if len(parts) == 0 {
		return "" // nothing with data: the parts start on B from their images
	}
	suffix := randomWord(6, "abcdefghijklmnopqrstuvwxyz")
	call := actions.Call{Actor: actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead"}, WorkspaceID: m.ws}
	var members []member
	copies := map[string]string{}
	var all []string
	for _, p := range parts {
		r := runs[runKey(p.id, p.part)]
		mb, err := d.newMember(ctx, d.Pool, call, p.id, []string{p.part},
			&restoreInput{ServiceID: p.id, StorageID: m.detail.Storage, At: d.now(), Parts: []string{p.part}}, suffix)
		if err != nil {
			return sentence(err)
		}
		// Exactly step 1's point, whatever else the storage holds.
		mb.Points[p.part] = r.SnapshotID
		if p.part == PartVolumes {
			var vols []string
			if err := d.Pool.QueryRow(ctx, `select volumes from backup_runs where id = $1`, r.ID).Scan(&vols); err != nil {
				return sentence(err)
			}
			if mb.Stored, err = storedVolumes(m.env, vols, mb.Volumes); err != nil {
				return p.name + " can't be copied: " + sentence(err)
			}
		}
		members = append(members, mb)
		copies[mb.Live.String()] = mb.Copy.String()
		if !slices.Contains(all, p.part) {
			all = append(all, p.part)
		}
	}
	restoreID := uuid.Must(uuid.NewV7())
	rd := restoreDetail{Suffix: suffix, Server: m.to, Members: members, Move: &m.id}
	detailJSON, _ := json.Marshal(rd)
	copiesJSON, _ := json.Marshal(copies)
	now := d.now()
	m.detail.Restore = &restoreID
	moveJSON, _ := json.Marshal(m.detail)
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		for _, mb := range members {
			if _, err := tx.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
				select $1, workspace_id, environment_id, kind, $2, image, tag, settings, id from services where id = $3`,
				mb.Copy, mb.Name+"-restore-"+suffix, mb.Live); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, detail,
				username, created_at, updated_at, test)
			values ($1, $2, $3, $4, $5, $6, 'preparing', $7, $8, '', $9, $9, true)`,
			restoreID, m.ws, members[0].Live, m.detail.Storage, now, all, copiesJSON, detailJSON, now); err != nil {
			return err
		}
		// The move names its copies in the same transaction, so putting
		// back always finds them.
		tag, err := tx.Exec(ctx, `update moves set detail = $2, updated_at = $3 where id = $1 and state = $4`, m.id, moveJSON, now, moves.StateRunning)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errors.New("the move is no longer running")
		}
		return nil
	})
	if err != nil {
		m.detail.Restore = nil
		return sentence(err)
	}
	x := Restore{ID: restoreID, WorkspaceID: m.ws, ServiceID: members[0].Live, StorageID: m.detail.Storage, PointAt: now, Parts: all, detail: rd}
	for _, mb := range members {
		part := mb.Parts[0]
		r := runs[runKey(mb.Live, part)]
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
		_, reason, noRoom, err := d.checkTestCopy(ctx, x, mb, part, exp, at, &note)
		name := mb.Name + "'s " + part
		switch {
		case err != nil:
			return "Copying " + name + " to " + m.toName + " failed: " + sentence(err)
		case noRoom:
			return reason
		case reason != "":
			return "The copy of " + name + " on " + m.toName + " differs from its backup: " + reason + "."
		}
		detail := "As backed up."
		if note != "" {
			detail = note
		}
		m.detail.Checks = append(m.detail.Checks, Check{Name: name, OK: true, Detail: detail})
		if err := d.saveMove(ctx, *m, MoveStepRestore); err != nil {
			return sentence(err)
		}
	}
	if _, err := d.Pool.Exec(ctx, `update restores set state = $2, updated_at = $3 where id = $1`, restoreID, RestoreReady, d.now()); err != nil {
		return sentence(err)
	}
	return ""
}

// PutBackMove ends a running move before its switch: A's quiet time, if
// it began, is undone by A's helper (and ends by itself once renewals stop,
// if A can't be reached), the move's backups still queued on A are
// skipped, and B's copies and their volumes are removed. The move is
// recorded as failed, with why.
func (d *Deps) PutBackMove(ctx context.Context, id uuid.UUID, why string) {
	ended, err := endMove(ctx, d.Pool, id, why, d.now())
	if err != nil {
		d.logf("backups: putting back move %s: %v", id, err)
		return
	}
	if !ended {
		// Ended meanwhile, or switched: nothing puts back by itself then.
		// A lease a renewer still keeps for an ended move stops (#1429
		// review); a switched one goes on until A takes the commit.
		var state string
		if d.Pool.QueryRow(ctx, `select state from moves where id = $1`, id).Scan(&state) == nil && state != moves.StateRunning && state != moves.StateSwitched {
			d.stopLease(id)
		}
		return
	}
	d.putBack(ctx, id, why)
}

// endMove records a running move as failed, with why, through q; false
// when it was no longer running (ended, or its switch written). The
// switch's transaction takes the same row, so the two never both win.
func endMove(ctx context.Context, q db.Querier, id uuid.UUID, why string, now time.Time) (bool, error) {
	tag, err := q.Exec(ctx, `update moves set state = $2, error = $3, ended_at = $4, updated_at = $4 where id = $1 and state = $5`,
		id, moves.StateFailed, why, now, moves.StateRunning)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// putBack is the put back of a move endMove ended.
func (d *Deps) putBack(ctx context.Context, id uuid.UUID, why string) {
	defer d.moving.Delete(id)
	// The steps end first, so the move read below is the last they wrote
	// and none of them sends anything after this.
	d.endRun(id)
	m, err := d.loadMove(ctx, id)
	if err != nil {
		d.logf("backups: putting back move %s: %v", id, err)
		return
	}
	d.stopLease(id)
	if m.detail.Armed {
		if left := d.undoQuiet(ctx, m, why); left != "" {
			why += " " + left
			_, _ = d.Pool.Exec(ctx, `update moves set error = $2 where id = $1`, id, why)
		}
	}
	_, _ = d.Pool.Exec(ctx, `update backup_runs set status = 'skipped', reason = 'Skipped: the move it was for ended.', finished_at = $2
		where trigger = 'move' and status = 'queued' and service_id in (select id from services where environment_id = $1)`, m.env, d.now())
	if r := m.detail.Restore; r != nil {
		_, _ = d.Pool.Exec(ctx, `update restores set state = $2, updated_at = $3 where id = $1`, *r, RestoreDiscarded, d.now())
		d.discard(ctx, *r)
	}
	ws := m.ws
	to := m.toName
	if to == "" {
		to = "the other server"
	}
	_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "move.failed",
		TargetKind: "environment", TargetID: m.env.String(),
		Summary: "Moving " + m.app + " to " + to + " stopped: " + why + " Nothing changed where it runs."})
}

// putBackCutShort puts back the running moves no copy in this process
// holds: the control server restarted part way (the design's "If the
// control server stops part way", before step 7a).
func (d *Deps) putBackCutShort(ctx context.Context, _ time.Time) error {
	rows, err := d.Pool.Query(ctx, `select id from moves where state = $1`, moves.StateRunning)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, held := d.moving.Load(id); held {
			continue
		}
		d.goRestore(func(ctx context.Context) {
			d.PutBackMove(ctx, id, "The control server restarted part way, so the move was put back.")
		})
	}
	return nil
}
