package backups

// Applying a restore (design, section 8, step 4), undoing it, and replacing
// a service directly.
//
// Apply, in this order, so a step that fails leaves nothing half changed:
//  1. an undo point of every part being restored (nothing changes if it fails);
//  2. the restored settings are read, when chosen;
//  3. the copies stop: a copy and its live service must never run on the
//     same data volume at once;
//  4. each live service, and any other service sharing a replaced volume,
//     switches to the restored volumes through a normal deploy (Docker
//     volumes can't be renamed, so the switch is which volume a setting
//     names);
//  5. then the restored settings are put back as changes waiting to deploy,
//     for people to review.
//
// The replaced volumes stay 7 days for Undo, then are removed.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// replacedKeep is how long replaced volumes stay for Undo.
const replacedKeep = 7 * 24 * time.Hour

// RestoreUndone is a restore whose apply was undone.
const RestoreUndone = "undone"

// putBack are the members an apply puts back: all of them, less any
// unticked at Apply (#866).
func (x Restore) putBack() []member {
	var out []member
	for _, m := range x.detail.Members {
		if !slices.Contains(x.detail.Skip, m.Live) {
			out = append(out, m)
		}
	}
	return out
}

// switching are the members whose live service moves to restored volumes:
// an app whose files were restored, and a database whose data was. One of
// which only the settings were restored keeps its data where it is (#2270):
// its copy's volume is empty.
func (x Restore) switching() []member {
	var out []member
	for _, m := range x.putBack() {
		if m.Kind == "database" && (m.Points[PartDatabase] != "" || m.PITR != nil) || m.Points[PartVolumes] != "" {
			out = append(out, m)
		}
	}
	return out
}

// renames maps each replaced Docker volume to its restored one.
func (x Restore) renames() map[string]string {
	out := map[string]string{}
	for _, m := range x.switching() {
		for from, to := range m.Volumes {
			out[from] = to
		}
	}
	return out
}

// renameVolumes renames a service's settings volumes whose Docker volume is
// replaced; changed is false when none is.
func renameVolumes(raw []byte, env uuid.UUID, renames map[string]string) (out []byte, changed bool, err error) {
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, false, err
	}
	vols, _ := st["volumes"].([]any)
	for _, v := range vols {
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		adopted, _ := m["adopted"].(bool)
		if to, ok := renames[deploys.PartVolume(env, services.Volume{Name: name, Adopted: adopted})]; ok {
			// The setting names the volume without the environment's prefix;
			// a restored volume is Stackstead's own, no longer adopted (#227).
			m["name"] = strings.TrimPrefix(to, deploys.VolumeName(env, ""))
			delete(m, "adopted")
			changed = true
		}
	}
	if !changed {
		return raw, false, nil
	}
	out, err = json.Marshal(st)
	return out, true, err
}

// planned is one live service an apply changes.
type planned struct {
	id       uuid.UUID
	name     string
	env      uuid.UUID
	old, new []byte
}

// plan lists the live services an apply switches: the restore's own, then
// any other service sharing a replaced volume.
func plan(ctx context.Context, q db.Querier, x Restore) ([]planned, error) {
	renames := x.renames()
	if len(renames) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `select s.id, s.name, s.environment_id, s.settings from services s
		where s.workspace_id = $1 and s.restore_of is null
		and s.environment_id = (select environment_id from services where id = $2)
		order by s.created_at, s.id`, x.WorkspaceID, x.ServiceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := map[uuid.UUID]bool{}
	for _, m := range x.switching() {
		members[m.Live] = true
	}
	var own, others []planned
	for rows.Next() {
		var p planned
		if err := rows.Scan(&p.id, &p.name, &p.env, &p.old); err != nil {
			return nil, err
		}
		nw, changed, err := renameVolumes(p.old, p.env, renames)
		if err != nil || !changed {
			continue
		}
		p.new = nw
		if members[p.id] {
			own = append(own, p)
		} else {
			others = append(others, p)
		}
	}
	return append(own, others...), rows.Err()
}

// alsoAffected names the services, besides the restore's own, that use a
// volume an apply replaces.
func alsoAffected(ctx context.Context, q db.Querier, x Restore) ([]string, error) {
	out := []string{}
	if x.State != RestoreReady && x.State != RestoreChecking && x.State != RestorePreparing {
		return out, nil
	}
	ps, err := plan(ctx, q, x)
	if err != nil {
		return out, err
	}
	members := map[uuid.UUID]bool{}
	for _, m := range x.detail.Members {
		members[m.Live] = true
	}
	for _, p := range ps {
		if !members[p.id] {
			out = append(out, p.name)
		}
	}
	return out, nil
}

// waiting refuses an apply while a service it deploys has other changes
// waiting to deploy: they would go live with the restore. The restore page
// lists them before Apply (Restore.Deploys); the refusal names them too.
func (d *Deps) waiting(ctx context.Context, q db.Querier, x Restore, ps []planned) error {
	if len(ps) == 0 {
		return nil
	}
	pending, err := deploys.Pending(ctx, q, d.Box, x.WorkspaceID, ps[0].env)
	if err != nil {
		return err
	}
	count := func(n int) string {
		return fmt.Sprintf("%d change%s", n, map[bool]string{true: "", false: "s"}[n == 1])
	}
	for _, p := range ps {
		var names []string
		for _, c := range pending {
			if c.ServiceID != nil && *c.ServiceID == p.id {
				names = append(names, c.Target)
			}
		}
		if len(names) > 0 {
			// Named, so the refusal says what to look at (#1099).
			return actions.Invalid(p.name + " has " + count(len(names)) + " waiting to deploy (" + strings.Join(names, ", ") +
				"). Deploy or discard them first, so they do not go live with the restore.")
		}
	}
	// A shared variable's change goes live with any deploy in its
	// environment (ApplyStaged with variables.Refs), the restore's included
	// (#1141). One limited to other parts would not, but is listed too, to
	// keep the rule simple: nothing waiting goes along unseen.
	var shared []string
	for _, c := range pending {
		if c.ServiceID == nil && c.Kind == deploys.KindVariable {
			shared = append(shared, c.Target)
		}
	}
	if len(shared) > 0 {
		return actions.Invalid("The shared variables have " + count(len(shared)) + " waiting to deploy (" + strings.Join(shared, ", ") +
			"). Deploy or discard them first, so they do not go live with the restore.")
	}
	return nil
}

func (d *Deps) saveDetail(ctx context.Context, q db.Querier, id uuid.UUID, detail restoreDetail) error {
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `update restores set detail = $2, updated_at = $3 where id = $1`, id, raw, d.now())
	return err
}

// undoPoints backs up every part a restore replaces, as undo points.
func (d *Deps) undoPoints(ctx context.Context, x Restore) ([]uuid.UUID, error) {
	s := &Scheduler{d: d}
	var ids []uuid.UUID
	for _, m := range x.putBack() { // a part left unticked changes nothing, so needs no undo point
		for _, part := range m.Parts {
			r := Run{WorkspaceID: x.WorkspaceID, ServiceID: m.Live, StorageID: x.StorageID, ServerID: x.detail.Server, Part: part,
				Trigger: "undo", Status: RunRunning, QueuedAt: d.now()}
			if _, err := QueueRun(ctx, d.Pool, &r); err != nil {
				return ids, err
			}
			ids = append(ids, r.ID)
			j, _, err := s.job(ctx, r)
			if err == nil {
				j.Backup.Keep = nil // undo points are not part of retention
				// An undo point is whatever is there now, and never stops a
				// restore: a database too damaged to dump, or whose password
				// changed, is exactly what a restore is for (#1428 review).
				j.Backup.Dump = nil
				j.Backup.Tags = append(j.Backup.Tags, "undo")
				res, rerr := d.Jobs.RunJob(ctx, r.ServerID, j, nil)
				switch {
				case rerr != nil:
					err = rerr
				case !res.OK || res.Backup == nil || !snapshotName.MatchString(res.Backup.SnapshotIDs[part]):
					err = errors.New(res.Message)
				default:
					if ferr := FinishRunAt(ctx, d.Pool, r.ID, RunSucceeded, "", res.Backup.SnapshotIDs[part], res.Backup.Bytes, d.now()); ferr != nil {
						return ids, ferr
					}
					// A move's check may read this point as the last backup (review of #1608).
					_ = SetSourceBytes(ctx, d.Pool, r.ID, res.Backup.SourceBytes)
					if res.Backup.Saved != nil {
						which, n := savedField(part, j.Backup, *res.Backup.Saved)
						if which != "" {
							_ = SetSaved(ctx, d.Pool, r.ID, which, n)
						}
						if res.Backup.Saved.Objects != nil {
							_ = SetSavedObjects(ctx, d.Pool, r.ID, res.Backup.Saved.Objects)
						}
						if res.Backup.Saved.Rows != nil {
							_ = SetSavedRows(ctx, d.Pool, r.ID, res.Backup.Saved.Rows)
						}
					}
					continue
				}
			}
			_ = FinishRunAt(ctx, d.Pool, r.ID, RunFailed, sentence(err), "", 0, d.now())
			return ids, fmt.Errorf("the %s of %s: %s", part, m.Name, sentence(err))
		}
	}
	return ids, nil
}

// switchSettings saves what Undo needs and the services' new settings in one
// transaction.
func (d *Deps) switchSettings(ctx context.Context, id uuid.UUID, detail restoreDetail, ps []planned) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := d.saveDetail(ctx, tx, id, detail); err != nil {
		return err
	}
	for _, p := range ps {
		// A database that keeps every change starts a new timeline on the
		// restored data (generations.go).
		nw, _, err := databases.NewTimelineIn(p.new, databases.NewTimeline())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update services set settings = $2 where id = $1`, p.id, nw); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// waitGone waits for a server to stop running the copies.
func (d *Deps) waitGone(ctx context.Context, server uuid.UUID, copies []uuid.UUID) bool {
	deadline := time.Now().Add(startWait)
	for {
		running := false
		if d.Actual != nil {
			if a, ok := d.Actual(server); ok {
				for _, s := range a.Services {
					for _, c := range copies {
						if s.ID == c.String() && len(s.Containers) > 0 {
							running = true
						}
					}
				}
			}
		}
		if !running {
			return true
		}
		if !time.Now().Before(deadline) || ctx.Err() != nil {
			return false
		}
		time.Sleep(2 * time.Second)
	}
}

// apply swaps a ready restore in. It runs in the background.
func (d *Deps) apply(ctx context.Context, id uuid.UUID, actor actions.Actor) {
	x, err := scanRestore(d.Pool.QueryRow(ctx, `select `+restoreCols+` from restores where id = $1`, id))
	if err != nil {
		d.logf("backups: restore %s: %v", id, err)
		return
	}
	back := func(msg string) { d.setState(ctx, id, RestoreReady, msg) }

	// 1. Undo points.
	undo, err := d.undoPoints(ctx, x)
	x.detail.UndoRuns = undo
	if err != nil {
		back("Could not make the undo point, so nothing live changed: " + err.Error())
		return
	}
	// 2. The restored settings, read before anything changes.
	var restored json.RawMessage
	main := x.detail.Members[0]
	// The restored settings are the main member's: they come back only when it is put back.
	if snap := main.Points[PartSettings]; snap != "" && !slices.Contains(x.detail.Skip, main.Live) {
		res, err := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: snap, Parts: []string{PartSettings}})
		if err != nil {
			back("Could not read the restored settings, so nothing live changed: " + sentence(err))
			return
		}
		var part struct {
			Settings json.RawMessage `json:"settings"`
		}
		if json.Unmarshal(res.Backup.Settings, &part) == nil {
			restored = part.Settings
		}
	}
	ps, err := plan(ctx, d.Pool, x)
	if err != nil {
		back(sentence(err))
		return
	}
	// Changes made since Apply was pressed (the undo points can take
	// minutes) would go live with the restore: look again while nothing
	// live has changed (#1149).
	if err := d.waiting(ctx, d.Pool, x, ps); err != nil {
		back(sentence(err) + " Nothing live changed; apply again when ready.")
		return
	}
	// Databases the restore point does not hold keep their data: each is
	// closed on the live part (a write after this is refused, not lost),
	// and its data goes into the copy just before it is switched in (#733
	// review). Every way out before the switch opens them again.
	frozen := false
	for _, m := range x.detail.Members {
		if len(m.Kept) == 0 || slices.Contains(x.detail.Skip, m.Live) {
			continue
		}
		if !frozen {
			// Written before anything closes: a restart from here on opens
			// them again at start-up (#733 review 4).
			if _, err := d.Pool.Exec(ctx, `update restores set detail = jsonb_set(detail, '{closed}', 'true') where id = $1`, id); err != nil {
				back(sentence(err))
				return
			}
			x.detail.Closed = true
		}
		frozen = true
		if _, err := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase], Carry: m.Kept, Freeze: true,
			Database: m.liveRef(), Into: &proto.RestoreTarget{Database: m.ref()}}); err != nil {
			// The helper may have closed them though its answer was lost.
			// Still closed, the restore fails rather than going back to
			// ready, so the scheduler opens them once the helper answers
			// (#733 review 5).
			msg := "Could not bring the live data of " + strings.Join(m.Kept, ", ") + " into " + m.Name + "'s copy, so nothing live changed: " + sentence(err)
			if !d.reopenKept(ctx, x) {
				d.setState(ctx, id, RestoreFailed, msg+stillClosed)
				return
			}
			back(msg)
			return
		}
	}
	// failed ends the apply before the switch, opening those again.
	failed := func(state, msg string) {
		if frozen && !d.reopenKept(ctx, x) {
			state, msg = RestoreFailed, msg+stillClosed
		}
		d.setState(ctx, id, state, msg)
	}
	// 3. The copies stop first.
	var copies []uuid.UUID
	for _, m := range x.detail.Members {
		copies = append(copies, m.Copy)
	}
	if _, err := d.Pool.Exec(ctx, `delete from services where id = any($1) and restore_of is not null`, copies); err != nil {
		failed(RestoreReady, sentence(err))
		return
	}
	if d.Push != nil {
		if err := d.Push(ctx, x.detail.Server); err != nil {
			failed(RestoreFailed, "Could not tell the server to stop the copies: "+sentence(err))
			return
		}
	}
	if !d.waitGone(ctx, x.detail.Server, copies) {
		failed(RestoreFailed, "The copies did not stop, so the live services were left as they were. Discard this restore and try again.")
		return
	}
	// 4. The live services switch volumes through a deploy.
	x.detail.Previous = map[string][]byte{}
	var ids []uuid.UUID
	for _, p := range ps {
		x.detail.Previous[p.id.String()] = p.old
		ids = append(ids, p.id)
	}
	for from := range x.renames() {
		x.detail.Replaced = append(x.detail.Replaced, from)
	}
	slices.Sort(x.detail.Replaced)
	// All or nothing: the switch and what Undo needs are saved together.
	if err := d.switchSettings(ctx, id, x.detail, ps); err != nil {
		failed(RestoreFailed, "Could not switch the services, so nothing live changed: "+sentence(err))
		return
	}
	if len(ids) > 0 && d.Deploy != nil {
		if err := d.Deploy(ctx, x.WorkspaceID, actor, ids); err != nil {
			d.setState(ctx, id, RestoreFailed, "The deploy that switches to the restored data did not finish: "+sentence(err)+" Undo puts the services back."+closedWords(x))
			return
		}
	}
	// The restored volumes of a part left unticked, or whose data was not
	// restored, are never used: they go now, so they don't fill the disk
	// (never one a put-back part uses).
	using := map[string]bool{}
	for _, to := range x.renames() {
		using[to] = true
	}
	var unused []string
	for _, m := range x.detail.Members {
		for _, v := range m.Volumes {
			if !using[v] {
				unused = append(unused, v)
			}
		}
	}
	slices.Sort(unused)
	d.removeVolumes(ctx, x.WorkspaceID, x.detail.Server, slices.Compact(unused))
	// 5. Restored settings come back as changes waiting to deploy.
	if restored != nil {
		var env uuid.UUID
		err := d.Pool.QueryRow(ctx, `select environment_id from services where id = $1`, main.Live).Scan(&env)
		var renamed []byte
		if err == nil {
			renamed, _, err = renameVolumes(restored, env, x.renames())
		}
		if err == nil {
			var today []byte
			if err = d.Pool.QueryRow(ctx, `select settings from services where id = $1`, main.Live).Scan(&today); err == nil && main.Kind == "database" {
				renamed, err = keepData(renamed, today)
			}
		}
		if err == nil {
			_, err = d.Pool.Exec(ctx, `update services set settings = $2 where id = $1`, main.Live, renamed)
		}
		if err != nil {
			d.logf("backups: restore %s: could not put the settings back: %v", id, err)
		}
	}
	d.setState(ctx, id, RestoreApplied, "")
	replaced := "The data it replaced is kept 7 days for Undo."
	if len(x.detail.Replaced) == 0 {
		replaced = "Its data was left as it is; the restored settings wait for the next deploy."
	}
	_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &x.WorkspaceID, ActorKind: string(actor.Kind), ActorID: actorID(actor),
		ActorLabel: actor.Label, Action: "backup.restore.apply", TargetKind: "service", TargetID: x.ServiceID.String(),
		Summary: fmt.Sprintf("Restored %s from %s. %s", strings.Join(memberNames(x), " and "),
			x.PointAt.UTC().Format("2 Jan 15:04 UTC"), replaced)})
}

// mayDeploy refuses an apply or an undo whose deploy would be refused out
// of hand, before anything live is closed or replaced (#1448): refused
// halfway, the databases it had closed would stay closed.
func (d *Deps) mayDeploy(ctx context.Context, q db.Querier, x Restore) error {
	if d.MayDeploy == nil || x.EnvironmentID == uuid.Nil {
		return nil
	}
	return d.MayDeploy(ctx, q, x.EnvironmentID)
}

// reopenKept lets connections into the live databases a restore's last
// copy closed (#733 review): an Apply that failed before its switch, an
// Undo that put the old data back, a Discard, or a restore a restarted
// control server found applying. A failure is logged and said in Activity:
// the scheduler tries again each round while the restore is marked closed.
func (d *Deps) reopenKept(ctx context.Context, x Restore) bool {
	return d.reopenKeptSay(ctx, x, true)
}

// closedWords says what happens to the live databases a restore's last copy
// closed, for a restore that stopped (#733 review 6). Before the switch
// the scheduler opens them; after it (settings switched, the deploy cut
// short or failed) nothing opens them by itself: Undo puts the old data
// back and opens them, and a deploy that finishes runs on the copy, where
// they are open.
func closedWords(x Restore) string {
	if !x.detail.Closed {
		return ""
	}
	if len(x.detail.Previous) == 0 {
		return " The live databases it closed for its last copy open again as soon as the server answers."
	}
	var names []string
	n := 0
	for _, m := range x.detail.Members {
		if len(m.Kept) > 0 && !slices.Contains(x.detail.Skip, m.Live) {
			names = append(names, strings.Join(m.Kept, ", ")+" in "+m.Name)
			n += len(m.Kept)
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return " " + names[0] + " stays closed until you Undo or deploy again."
	}
	return " " + strings.Join(names, "; ") + " stay closed until you Undo or deploy again."
}

// stillClosed ends the message of an Apply whose kept databases could not
// be opened again.
const stillClosed = " Its databases closed for the last copy could not be opened yet; Stackstead opens them as soon as the server answers."

func (d *Deps) reopenKeptSay(ctx context.Context, x Restore, say bool) bool {
	ctx = context.WithoutCancel(ctx)
	ok := true
	for _, m := range x.detail.Members {
		if len(m.Kept) == 0 || slices.Contains(x.detail.Skip, m.Live) {
			continue
		}
		// A live part deleted since has nothing left to open (#733 review 5).
		var there bool
		if err := d.Pool.QueryRow(ctx, `select exists(select 1 from services where id = $1)`, m.Live).Scan(&there); err != nil {
			ok = false
			continue
		}
		if !there {
			ws := x.WorkspaceID
			_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Backups",
				Action: "backup.restore.reopen", TargetKind: "service", TargetID: m.Live.String(),
				Summary: m.Name + " was deleted, so " + strings.Join(m.Kept, ", ") + map[bool]string{true: " no longer needs", false: " no longer need"}[len(m.Kept) == 1] +
					" opening again after its restore."})
			continue
		}
		if _, err := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase], Reopen: m.Kept, Database: m.liveRef()}); err != nil {
			ok = false
			d.logf("backups: restore %s: could not open %v again: %v", x.ID, m.Kept, err)
			if !say {
				continue
			}
			ws := x.WorkspaceID
			_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Backups",
				Action: "backup.restore.reopen", TargetKind: "service", TargetID: m.Live.String(),
				Summary: "Could not let the parts connect to " + strings.Join(m.Kept, ", ") + " in " + m.Name + " again: " + sentence(err) +
					" Stackstead tries again every few minutes; ALTER DATABASE … ALLOW_CONNECTIONS true in its terminal opens it now."})
		}
	}
	if ok {
		if _, err := d.Pool.Exec(ctx, `update restores set detail = detail - 'closed' where id = $1`, x.ID); err != nil {
			d.logf("backups: restore %s: %v", x.ID, err)
		}
	}
	return ok
}

// liveThere says whether any live part a restore closed databases in is
// still there; when none is, there is nothing to wait for.
func (d *Deps) liveThere(ctx context.Context, x Restore) bool {
	var ids []uuid.UUID
	for _, m := range x.detail.Members {
		if len(m.Kept) > 0 && !slices.Contains(x.detail.Skip, m.Live) {
			ids = append(ids, m.Live)
		}
	}
	var there bool
	if err := d.Pool.QueryRow(ctx, `select exists(select 1 from services where id = any($1))`, ids).Scan(&there); err != nil {
		return true
	}
	return there
}

// reopenClosed opens again the kept databases of restores that stopped
// between Apply's last copy and its switch: a control server restart there
// marks the restore failed with them still closed (#733 review 4), and an
// Undo or Discard whose opening failed. Restores that switched and were not
// undone leave them to Undo.
func (d *Deps) reopenClosed(ctx context.Context, _ time.Time) error {
	rows, err := d.Pool.Query(ctx, `select `+restoreCols+` from restores
		where (detail->>'closed')::boolean and (state = 'undone' or (state in ('failed', 'discarded')
		and coalesce(detail->'previous', 'null'::jsonb) in ('null'::jsonb, '{}'::jsonb)))`)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Restore, error) { return scanRestore(r) })
	if err != nil {
		return err
	}
	for _, x := range list {
		if d.Online != nil && !d.Online(x.detail.Server) && d.liveThere(ctx, x) {
			continue // tried again once its helper is back
		}
		// One try at a time per restore; a slow helper does not hold the round.
		if _, busy := d.reopening.LoadOrStore(x.ID, true); busy {
			continue
		}
		d.goRestore(func(ctx context.Context) {
			defer d.reopening.Delete(x.ID)
			d.reopenKeptSay(ctx, x, false)
		})
	}
	return nil
}

func memberNames(x Restore) []string {
	var out []string
	for _, m := range x.putBack() {
		out = append(out, m.Name)
	}
	return out
}

func actorID(a actions.Actor) *uuid.UUID {
	if a.UserID == uuid.Nil {
		return nil
	}
	id := a.UserID
	return &id
}

// undo puts the replaced volumes back.
func (d *Deps) undo(ctx context.Context, id uuid.UUID, actor actions.Actor) {
	x, err := scanRestore(d.Pool.QueryRow(ctx, `select `+restoreCols+` from restores where id = $1`, id))
	if err != nil {
		return
	}
	var ids []uuid.UUID
	for sid, old := range x.detail.Previous {
		u := uuid.MustParse(sid)
		// The old data is a new timeline too: the restored data sent
		// after it left off.
		old, _, err := databases.NewTimelineIn(old, databases.NewTimeline())
		if err != nil {
			d.setState(ctx, id, x.State, sentence(err))
			return
		}
		if _, err := d.Pool.Exec(ctx, `update services set settings = $2 where id = $1`, u, old); err != nil {
			d.setState(ctx, id, x.State, sentence(err))
			return
		}
		ids = append(ids, u)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	if len(ids) > 0 && d.Deploy != nil {
		if err := d.Deploy(ctx, x.WorkspaceID, actor, ids); err != nil {
			d.setState(ctx, id, x.State, "The deploy that puts the old data back did not finish: "+sentence(err))
			return
		}
	}
	// The old data's databases a restore kept were closed for its last
	// copy: open again (#733 review). Still closed, the scheduler tries again.
	x.detail.Closed = !d.reopenKept(ctx, x)
	// The restored volumes are the ones left over now.
	var restored []string
	for _, to := range x.renames() {
		restored = append(restored, to)
	}
	slices.Sort(restored)
	x.detail.Replaced, x.detail.Previous = restored, nil
	_ = d.saveDetail(ctx, d.Pool, id, x.detail)
	d.setState(ctx, id, RestoreUndone, "")
	_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &x.WorkspaceID, ActorKind: string(actor.Kind), ActorID: actorID(actor),
		ActorLabel: actor.Label, Action: "backup.undo", TargetKind: "service", TargetID: x.ServiceID.String(),
		Summary: "Undid the restore of " + strings.Join(memberNames(x), " and ") + ": the data from before it is back"})
}

// removeReplaced removes volumes replaced (or put back) over 7 days ago.
func (d *Deps) removeReplaced(ctx context.Context, now time.Time) error {
	rows, err := d.Pool.Query(ctx, `select `+restoreCols+` from restores where state in ('applied', 'undone', 'failed')
		and updated_at < $1 and jsonb_array_length(coalesce(detail->'replaced', '[]')) > 0`, now.Add(-replacedKeep))
	if err != nil {
		return err
	}
	var list []Restore
	for rows.Next() {
		x, err := scanRestore(rows)
		if err != nil {
			rows.Close()
			return err
		}
		list = append(list, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range list {
		vols, ws, server := x.detail.Replaced, x.WorkspaceID, x.detail.Server
		// A part still names or runs on it: the switching deploy failed and it
		// runs on its old data (#2269), or its settings were put back by hand
		// (#602). Both volumes stay, and Undo with them, until none does.
		unused, err := d.unusedVolumes(ctx, ws, server, vols)
		if err != nil {
			return err
		}
		if len(unused) < len(vols) {
			continue
		}
		x.detail.Replaced = nil
		x.detail.Previous = nil // Undo is no longer possible
		// A failed one whose parts were deployed since: the restored data is
		// theirs now, never a test copy to clean up (#2269).
		x.detail.InUse = x.State == RestoreFailed
		if _, err := d.Pool.Exec(ctx, `update restores set detail = $2 where id = $1`, x.ID, mustJSON(x.detail)); err != nil {
			return err
		}
		vols, err = d.notNamed(ctx, ws, vols)
		if err != nil {
			return err
		}
		d.goRestore(func(ctx context.Context) { d.removeVolumes(ctx, ws, server, vols) })
	}
	return nil
}

// notNamed leaves out volumes a service's settings still name: settings
// put back to an old volume, with the service stopped, would otherwise lose
// its data (#602). Any mention counts, a database's or a mount's alike.
func (d *Deps) notNamed(ctx context.Context, ws uuid.UUID, vols []string) ([]string, error) {
	var out []string
	for _, v := range vols {
		var named bool
		if err := d.Pool.QueryRow(ctx, `select exists (select 1 from services where workspace_id = $1 and position($2 in settings::text) > 0)`,
			ws, string(mustJSON(v))).Scan(&named); err != nil {
			return nil, err
		}
		if named {
			d.logf("backups: kept volume %s: a service's settings still name it", v)
			continue
		}
		out = append(out, v)
	}
	return out, nil
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func registerApplyActions(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "backup.restore.apply", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID `json:"id"`
				// Parts are the live ids of the members to put back; none
				// given puts back every one (#866).
				Parts *[]uuid.UUID `json:"parts"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			x, err := GetRestore(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			name, _, err := serviceOf(ctx, tx, c, x.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := refuseStopped(ctx, tx, c.WorkspaceID, restoreServices(x)); err != nil {
				return actions.Result{}, err
			}
			if err := moves.Refuse(ctx, tx, "Restores wait until the move ends.", restoreServices(x)...); err != nil {
				return actions.Result{}, err
			}
			if err := refuseConverting(ctx, tx, restoreServices(x)...); err != nil {
				return actions.Result{}, err
			}
			// Not into a database moving to a new version (#1507 review).
			if err := deploys.RefuseUpgrading(ctx, tx, c.WorkspaceID, restoreServices(x)); err != nil {
				return actions.Result{}, err
			}
			if x.State != RestoreReady {
				return actions.Result{}, actions.Invalid("This restore can't be applied now: it is " + x.State + ".")
			}
			x.detail.Skip = nil
			if in.Parts != nil {
				// Sent: at least one, all of this restore (an empty list never
				// means "all": that is not sending it).
				if len(*in.Parts) == 0 {
					return actions.Result{}, actions.Invalid("Tick at least one part to put back.")
				}
				for _, p := range *in.Parts {
					if !slices.ContainsFunc(x.detail.Members, func(m member) bool { return m.Live == p }) {
						return actions.Result{}, actions.Invalid("A part to put back is not part of this restore.")
					}
				}
				for _, m := range x.detail.Members {
					if !slices.Contains(*in.Parts, m.Live) {
						x.detail.Skip = append(x.detail.Skip, m.Live)
					}
				}
			}
			skip, _ := json.Marshal(x.detail.Skip)
			if x.detail.Skip == nil {
				skip = []byte("[]")
			}
			if _, err := tx.Exec(ctx, `update restores set detail = jsonb_set(detail, '{skip}', $2::jsonb) where id = $1`, x.ID, string(skip)); err != nil {
				return actions.Result{}, err
			}
			ps, err := plan(ctx, tx, x)
			if err != nil {
				return actions.Result{}, err
			}
			// A part left unticked that shares a volume with one put back would
			// be switched with it: data on one volume moves together, so say so.
			for _, p := range ps {
				if slices.Contains(x.detail.Skip, p.id) {
					return actions.Result{}, actions.Invalid(p.name + " shares its data with a part you ticked, so they are put back together. Tick " + p.name + " too, or untick both.")
				}
			}
			if err := d.waiting(ctx, tx, x, ps); err != nil {
				return actions.Result{}, err
			}
			if err := d.mayDeploy(ctx, tx, x); err != nil {
				return actions.Result{}, err
			}
			ok, err := claim(ctx, tx, x.ID, RestoreApplying, d.now(), RestoreReady)
			if err != nil {
				return actions.Result{}, err
			}
			if !ok {
				return actions.Result{}, actions.Invalid("This restore is already being applied.")
			}
			actor := c.Actor
			return actions.Result{Output: map[string]any{"ok": true},
				Activity:    activity.Entry{Summary: "Started applying the restore of " + name, TargetKind: "service", TargetID: x.ServiceID.String()},
				AfterCommit: func() { d.goRestore(func(ctx context.Context) { d.apply(ctx, x.ID, actor) }) }}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "backup.undo", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID `json:"id"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			x, err := GetRestore(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			name, _, err := serviceOf(ctx, tx, c, x.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := refuseStopped(ctx, tx, c.WorkspaceID, restoreServices(x)); err != nil {
				return actions.Result{}, err
			}
			if err := moves.Refuse(ctx, tx, "Undo waits until the move ends.", restoreServices(x)...); err != nil {
				return actions.Result{}, err
			}
			// Not into a database moving to a new version (#1507 review).
			if err := deploys.RefuseUpgrading(ctx, tx, c.WorkspaceID, restoreServices(x)); err != nil {
				return actions.Result{}, err
			}
			if err := d.mayDeploy(ctx, tx, x); err != nil {
				return actions.Result{}, err
			}
			if (x.State != RestoreApplied && x.State != RestoreFailed) || len(x.detail.Previous) == 0 {
				return actions.Result{}, actions.Invalid("This restore can't be undone: the data from before it is gone, or it was never applied.")
			}
			actor := c.Actor
			return actions.Result{Output: map[string]any{"ok": true},
				Activity:    activity.Entry{Summary: "Started undoing the restore of " + name, TargetKind: "service", TargetID: x.ServiceID.String()},
				AfterCommit: func() { d.goRestore(func(ctx context.Context) { d.undo(ctx, x.ID, actor) }) }}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "backup.restore.replace", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				restoreInput
				ConfirmName string `json:"confirmName"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			name, _, err := serviceOf(ctx, tx, c, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			linked, err := linkedDatabases(ctx, tx, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := refuseStopped(ctx, tx, c.WorkspaceID, append(linked, in.ServiceID)); err != nil {
				return actions.Result{}, err
			}
			if err := deploys.RefuseUpgrading(ctx, tx, c.WorkspaceID, append(linked, in.ServiceID)); err != nil {
				return actions.Result{}, err
			}
			if strings.TrimSpace(in.ConfirmName) != name {
				return actions.Result{}, actions.Invalid("Type the service's name, " + name + ", to replace its live data.")
			}
			id, _, err := d.startRestore(ctx, tx, c, &in.restoreInput)
			if err != nil {
				return actions.Result{}, err
			}
			actor := c.Actor
			return actions.Result{Output: map[string]any{"id": id},
				Activity: activity.Entry{Summary: fmt.Sprintf("Started replacing %s with its backup from %s", name, in.At.UTC().Format("2 Jan 15:04 UTC")),
					TargetKind: "service", TargetID: in.ServiceID.String()},
				AfterCommit: func() {
					d.goRestore(func(ctx context.Context) {
						d.prepare(ctx, id)
						x, err := GetRestore(ctx, d.Pool, c.WorkspaceID, id)
						if err != nil || x.State != RestoreReady {
							return
						}
						for _, ch := range x.Checks {
							if !ch.OK {
								d.setStateIf(ctx, id, RestoreReady, "A check did not pass, so nothing live was replaced: "+ch.Name+". "+ch.Detail+
									" Look at the test copy, then apply or discard it.", RestoreReady)
								return
							}
						}
						ps, err := plan(ctx, d.Pool, x)
						if err == nil {
							err = d.waiting(ctx, d.Pool, x, ps)
						}
						if err == nil {
							err = d.mayDeploy(ctx, d.Pool, x)
						}
						if err != nil {
							d.setStateIf(ctx, id, RestoreReady, sentence(err), RestoreReady)
							return
						}
						// Checked again here, with the parts' locks held to the
						// claim: an upgrade may have started while the copy was
						// made (#1507 review).
						ok, err := claimUnlessUpgrading(ctx, d, x, id)
						if err != nil {
							d.setStateIf(ctx, id, RestoreReady, sentence(err), RestoreReady)
							return
						}
						if !ok {
							return
						}
						d.apply(ctx, id, actor)
					})
				}}, nil
		},
	})
}

// claimUnlessUpgrading claims a ready restore for applying, in one
// transaction with the check that none of its parts is moving to a new
// version (deploys.RefuseUpgrading takes their locks until it commits).
func claimUnlessUpgrading(ctx context.Context, d *Deps, x Restore, id uuid.UUID) (bool, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := deploys.RefuseUpgrading(ctx, tx, x.WorkspaceID, restoreServices(x)); err != nil {
		return false, err
	}
	ok, err := claim(ctx, tx, id, RestoreApplying, d.now(), RestoreReady)
	if err != nil || !ok {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// refuseStopped refuses to put data into a database held stopped (#1034):
// a restore loads it into the running database, and checks it there. ids
// are every service the restore changes (an app's restore takes its linked
// databases along).
func refuseStopped(ctx context.Context, q db.Querier, ws uuid.UUID, ids []uuid.UUID) error {
	var names []string
	if err := q.QueryRow(ctx, `select coalesce(array_agg(name order by name), '{}') from services
		where workspace_id = $1 and id = any($2) and kind = 'database' and coalesce((settings->>'paused')::boolean, false)`, ws, ids).Scan(&names); err != nil {
		return err
	}
	switch len(names) {
	case 0:
		// A part that became a managed database is kept stopped for its
		// restore points and never runs again (#1558 review): putting its
		// data back in place would start it, under its old name.
		kept, err := deploys.KeptConverted(ctx, q, ids)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if became, ok := kept[id]; ok {
				var name string
				if err := q.QueryRow(ctx, `select name from services where id = $1 and workspace_id = $2`, id, ws).Scan(&name); err != nil {
					return err
				}
				return actions.Invalid(name + " became the managed database " + became + " and is kept stopped for its backups, " +
					"so a restore does not put data back into it. Its restore points can still be opened on a test copy.")
			}
		}
		return nil
	case 1:
		return actions.Invalid(names[0] + " is stopped. Start it again on its Settings first: a restore puts its data into the running database.")
	}
	return actions.Invalid(strings.Join(names, ", ") + " are stopped. Start them again on their Settings first: a restore puts their data into the running databases.")
}

// restoreServices are the live services a restore changes.
func restoreServices(x Restore) []uuid.UUID {
	ids := []uuid.UUID{x.ServiceID}
	for _, m := range x.detail.Members {
		ids = append(ids, m.Live)
	}
	return ids
}

// keepData returns a database's restored settings with what belongs to the
// data it has now, which they never change: its volumes (the backup may name
// one an earlier restore or upgrade replaced, #2270), its version, its user
// and first database, and its history's name. Its list of other databases
// never shrinks, since its volume holds every one it has now (#733).
func keepData(settings, today []byte) ([]byte, error) {
	var out, now map[string]json.RawMessage
	if err := json.Unmarshal(settings, &out); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(today, &now); err != nil {
		return nil, err
	}
	keep := func(to, from map[string]json.RawMessage, names ...string) {
		for _, n := range names {
			if v, ok := from[n]; ok {
				to[n] = v
			} else {
				delete(to, n)
			}
		}
	}
	keep(out, now, "volumes")
	if len(out["database"]) == 0 || len(now["database"]) == 0 {
		keep(out, now, "database")
		return json.Marshal(out)
	}
	var db, dbNow map[string]json.RawMessage
	if err := json.Unmarshal(out["database"], &db); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(now["database"], &dbNow); err != nil {
		return nil, err
	}
	keep(db, dbNow, "engine", "version", "base", "user", "dbName", "timeline")
	var list, listNow []string
	_ = json.Unmarshal(db["databases"], &list)
	_ = json.Unmarshal(dbNow["databases"], &listNow)
	for _, n := range listNow {
		if !slices.Contains(list, n) {
			list = append(list, n)
		}
	}
	if len(list) > 0 {
		db["databases"], _ = json.Marshal(list)
	}
	var err error
	if out["database"], err = json.Marshal(db); err != nil {
		return nil, err
	}
	return json.Marshal(out)
}
