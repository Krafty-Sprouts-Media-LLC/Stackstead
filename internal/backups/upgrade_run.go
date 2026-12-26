package backups

// The real upgrade of a PostgreSQL database to a new major version, and
// going back (Phase 9 database tools, task 11, design 5.5). See
// internal/databases/upgrade_run.go for the steps. This side does the work
// on the server: it stops and starts the parts, takes the snapshot, runs the
// new version on a new volume as a hidden copy, moves the data into it,
// checks both, and switches the database. The old volume is never written
// to, so every failure ends with the database back on it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Upgrade waits.
const (
	moveJobTimeout     = 6 * time.Hour
	upgradeSnapshotMax = 2 * time.Hour
	stopWait           = 2 * time.Minute
)

// upgradeWork is one upgrade under way.
type upgradeWork struct {
	d       *Deps
	ws, id  uuid.UUID
	run     uuid.UUID
	name    string
	env     uuid.UUID
	ref     proto.DBRef
	live    proto.DesiredService
	det     databases.UpgradeDetail
	copyID  uuid.UUID
	paused  bool
	swapped bool
	// dbStopped says the database itself is held stopped (a MariaDB move
	// copies its files).
	dbStopped bool
	// cleanStopped says the helper holds a MariaDB database stopped after
	// its clean stop: the undo lets it go (#1510 item 4).
	cleanStopped bool
	done         func(step int, detail databases.UpgradeDetail)
	// noLogin says the roles the move made without a login (#1290).
	noLogin string
	// passed is the result once the parts started on the new version.
	passed databases.UpgradeResult
}

// UpgradeDatabase moves a database to the version to and says how it went.
func (d *Deps) UpgradeDatabase(ctx context.Context, ws, id uuid.UUID, to databases.Target, run uuid.UUID, users databases.UserMaker, done func(step int, detail databases.UpgradeDetail)) databases.UpgradeResult {
	if done == nil {
		done = func(int, databases.UpgradeDetail) {}
	}
	w := &upgradeWork{d: d, ws: ws, id: id, run: run, done: done}
	res, err := w.do(ctx, to, users)
	if err != nil {
		res = w.fail(ctx, res.Step, sentence(err))
	}
	res.Detail = w.det
	return res
}

func (w *upgradeWork) save(ctx context.Context) {
	raw, _ := json.Marshal(w.det)
	if _, err := w.d.Pool.Exec(ctx, `update database_upgrade_runs set detail = $2 where id = $1`, w.run, raw); err != nil {
		w.d.logf("backups: could not record an upgrade's detail: %v", err)
	}
}

func (w *upgradeWork) do(ctx context.Context, to databases.Target, users databases.UserMaker) (databases.UpgradeResult, error) {
	d := w.d
	var server uuid.UUID
	var err error
	if w.name, server, err = d.serviceNameServer(ctx, w.id); err != nil {
		return databases.UpgradeResult{}, err
	}
	if err := d.Pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.id).Scan(&w.env); err != nil {
		return databases.UpgradeResult{}, err
	}
	ds, err := databaseSettings(ctx, d.Pool, w.id)
	if err != nil {
		return databases.UpgradeResult{}, err
	}
	w.ref = *databases.Ref(w.id.String(), ds)
	live, err := deploys.RunningOf(ctx, d.Pool, d.Box, w.id)
	if err != nil {
		return databases.UpgradeResult{}, err
	}
	if live == nil || len(live.Volumes) != 1 {
		return databases.UpgradeResult{State: databases.RunSkipped, Reason: w.name + " is not running with its one volume, so it was not upgraded."}, nil
	}
	w.live = *live
	var oldVolume string
	if err := d.Pool.QueryRow(ctx, `select settings->'volumes'->0->>'name' from services where id = $1`, w.id).Scan(&oldVolume); err != nil {
		return databases.UpgradeResult{}, err
	}
	if databases.MySQLLike(ds.Engine) {
		return w.moveMariaDB(ctx, to, users, server, oldVolume, ds)
	}
	newVolume := oldVolume + "-pg" + to.Version + "-" + proto.ShortID(w.run.String(), 6)
	w.det = databases.UpgradeDetail{Server: server, OldImage: live.Image, OldVersion: ds.Version, OldPath: live.Volumes[0].Path,
		OldVolume: oldVolume, OldOnServer: live.Volumes[0].Volume, NewImage: to.Image, NewVersion: to.Version, NewPath: to.DataPath,
		NewVolume: newVolume, NewOnServer: deploys.VolumeName(w.env, newVolume), Apps: []uuid.UUID{}, AppNames: []string{}}

	// Room first, before anything stops.
	if msg, err := w.moveJob(ctx, &proto.DBMoveJob{From: w.ref, RoomOnly: true}); err != nil {
		return databases.UpgradeResult{}, err
	} else if msg != "" {
		reason := msg
		if isNoRoom(msg) {
			reason = noRoomReason(ctx, d, server, msg)
		}
		return databases.UpgradeResult{State: databases.RunSkipped, Reason: reason}, nil
	}

	// 1. The parts stop; the snapshot.
	if err := w.stopParts(ctx, server); err != nil {
		return databases.UpgradeResult{Step: 1}, err
	}
	if msg := d.waitStopped(ctx, server, w.det.Apps); msg != "" {
		return w.fail(ctx, 1, msg), nil
	}
	if msg, err := w.snapshot(ctx); err != nil {
		return databases.UpgradeResult{Step: 1}, err
	} else if msg != "" {
		return w.fail(ctx, 1, msg), nil
	}
	w.save(ctx)
	w.done(1, w.det)

	// 2. The new version, on a new volume, as a hidden copy.
	w.copyID = uuid.Must(uuid.NewV7())
	copyName := w.name + "-upgrade-" + proto.ShortID(w.run.String(), 6)
	if _, err := d.Pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
			select $1, workspace_id, environment_id, kind, $2, image, tag, settings, id from services where id = $3`,
		w.copyID, copyName, w.id); err != nil {
		return databases.UpgradeResult{Step: 2}, err
	}
	c := deploys.TestCopy(w.live, w.copyID.String(), copyName, w.run, map[string]string{w.det.OldOnServer: w.det.NewOnServer})
	c.Image = to.Image
	c.Volumes[0].Path = to.DataPath
	if err := deploys.SaveRunning(ctx, d.Pool, d.Box, w.ws, w.copyID, c); err != nil {
		return databases.UpgradeResult{Step: 2}, err
	}
	if err := d.push(ctx, server); err != nil {
		return databases.UpgradeResult{Step: 2}, err
	}
	if msg := d.waitRunning(ctx, server, w.copyID); msg != "" {
		return w.fail(ctx, 2, "PostgreSQL "+to.Version+" did not start: "+msg), nil
	}
	w.done(2, w.det)

	// 3. The move.
	into := w.ref
	into.ServiceID = w.copyID.String()
	start := time.Now()
	msg, err := w.moveJob(ctx, &proto.DBMoveJob{From: w.ref, Into: into})
	took := time.Since(start)
	if err != nil {
		return databases.UpgradeResult{Step: 3}, err
	}
	if msg != "" {
		return w.fail(ctx, 3, msg), nil
	}
	w.done(3, w.det)

	// 4. The checks, on both.
	before, err := d.checkDB(ctx, server, w.ref)
	if err != nil {
		return w.fail(ctx, 4, "could not check "+w.name+" on PostgreSQL "+w.det.OldVersion+": "+err.Error()), nil
	}
	after, err := d.checkDB(ctx, server, into)
	if err != nil {
		return w.fail(ctx, 4, "could not check it on PostgreSQL "+to.Version+": "+err.Error()), nil
	}
	if rowsOK, answersOK, diffs := databases.CompareChecks(before, after); !rowsOK || !answersOK {
		r := w.fail(ctx, 4, "")
		r.Differences = diffs
		return r, nil
	}
	w.done(4, w.det)

	// 5. The switch: the copy goes (its volume stays), the database runs the
	// new version on it, the users are made, the parts start, the proof.
	if _, err := d.Pool.Exec(ctx, `delete from services where id = $1 and restore_of is not null`, w.copyID); err != nil {
		return databases.UpgradeResult{Step: 5}, err
	}
	if err := d.push(ctx, server); err != nil {
		return databases.UpgradeResult{Step: 5}, err
	}
	if msg := d.waitStopped(ctx, server, []uuid.UUID{w.copyID}); msg != "" {
		return w.fail(ctx, 5, msg), nil
	}
	w.copyID = uuid.Nil
	w.swapped = true
	if err := d.switchDatabase(ctx, w.ws, w.id, w.det, true); err != nil {
		return databases.UpgradeResult{Step: 5}, err
	}
	if err := d.push(ctx, server); err != nil {
		return databases.UpgradeResult{Step: 5}, err
	}
	if msg := d.waitImage(ctx, server, w.id, to.Image); msg != "" {
		return w.fail(ctx, 5, "PostgreSQL "+to.Version+" did not start on the moved data: "+msg), nil
	}
	if err := users.RemakeUsers(ctx, w.ws, w.id); err != nil {
		return w.fail(ctx, 5, err.Error()), nil
	}
	return w.startParts(ctx, server, users, databases.UpgradeResult{State: databases.RunPassed, TookMs: took.Milliseconds(), Tables: len(before.Tables), Reason: w.noLogin}), nil
}

// startParts lets the parts run on the new version and proves their
// sign-in; passed is the upgrade's result. From here the move stands: the
// parts may write to the new volume, so a failure after this does not go
// back or remove that volume. It is said with the result, and Go back stays
// the owner's (#1507 review). The mark is saved first, so a restart of the
// control server keeps the move too.
func (w *upgradeWork) startParts(ctx context.Context, server uuid.UUID, users databases.UserMaker, passed databases.UpgradeResult) databases.UpgradeResult {
	det := w.det
	det.Started = true
	raw, _ := json.Marshal(det)
	if _, err := w.d.Pool.Exec(ctx, `update database_upgrade_runs set detail = $2 where id = $1`, w.run, raw); err != nil {
		return w.fail(ctx, 5, "could not record the switch: "+err.Error())
	}
	w.det, w.passed = det, passed
	if err := w.d.setPaused(ctx, w.det.Apps, false); err != nil {
		return w.fail(ctx, 5, "its parts could not be started: "+err.Error())
	}
	w.paused = false
	if err := w.d.push(ctx, server); err != nil {
		return w.fail(ctx, 5, "its parts may not have started: "+err.Error())
	}
	if err := users.ProveUsers(ctx, w.ws, w.id); err != nil {
		return w.fail(ctx, 5, err.Error())
	}
	return w.passed
}

// StartParts lets parts run again on a server.
func (d *Deps) StartParts(ctx context.Context, server uuid.UUID, apps []uuid.UUID) error {
	if err := d.setPaused(ctx, apps, false); err != nil {
		return err
	}
	return d.push(ctx, server)
}

// runningApps are the parts that use a database and are not held stopped: all
// of them or an error, since one left out would go on writing while the
// database is copied, and lose what it writes (#2328).
func runningApps(ctx context.Context, q db.Querier, database uuid.UUID) (ids []uuid.UUID, names []string, err error) {
	rows, err := q.Query(ctx, `select s.id, s.name from database_links l join services s on s.id = l.service_id
		where l.database_id = $1 and s.live_settings is not null and not coalesce((s.live_settings->>'paused')::boolean, false)
		order by s.name`, database)
	if err != nil {
		return nil, nil, err
	}
	var id uuid.UUID
	var name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		ids, names = append(ids, id), append(names, name)
		return nil
	})
	return ids, names, err
}

// stopParts holds the parts that use the database stopped, and records
// them, so a failure or going back starts them again.
func (w *upgradeWork) stopParts(ctx context.Context, server uuid.UUID) error {
	d := w.d
	apps, names, err := runningApps(ctx, d.Pool, w.id)
	if err != nil {
		return err
	}
	w.det.Apps, w.det.AppNames = append(w.det.Apps, apps...), append(w.det.AppNames, names...)
	w.save(ctx)
	if err := d.setPaused(ctx, w.det.Apps, true); err != nil {
		return err
	}
	w.paused = true
	return d.push(ctx, server)
}

// fail puts everything back as it was: the copy gone with its volume, the
// database on its old volume and version, the parts started. step is the
// step that failed.
func (w *upgradeWork) fail(ctx context.Context, step int, reason string) databases.UpgradeResult {
	if w.det.Started {
		// The parts ran on the new version: the move stands (startParts).
		r := w.passed
		r.Warning = strings.TrimSuffix(reason, ".")
		return r
	}
	d := w.d
	bg := context.WithoutCancel(ctx)
	var notes []string
	server := w.det.Server
	if w.paused && w.swapped {
		// The parts started on the new version: stop them again first.
		_ = d.setPaused(bg, w.det.Apps, true)
		_ = d.push(bg, server)
		d.waitStopped(bg, server, w.det.Apps)
	}
	if w.copyID != uuid.Nil {
		if _, err := d.Pool.Exec(bg, `delete from services where id = $1 and restore_of is not null`, w.copyID); err != nil {
			notes = append(notes, "the new version's copy could not be removed: "+err.Error())
		}
		_ = d.push(bg, server)
		d.waitStopped(bg, server, []uuid.UUID{w.copyID})
	}
	if w.swapped {
		if err := d.switchDatabase(bg, w.ws, w.id, w.det, false); err != nil {
			notes = append(notes, "switching back failed: "+err.Error())
		}
	}
	if w.dbStopped {
		// A MariaDB move stopped the database to copy its files: it starts
		// again on its old volume, which the copy only read.
		if err := d.setPaused(bg, []uuid.UUID{w.id}, false); err != nil {
			notes = append(notes, "the database could not be started again: "+err.Error())
		}
	}
	if w.cleanStopped {
		// The hold from the clean stop: without it let go, the database
		// would stay stopped though it is wanted again.
		if msg := d.releaseMoveHold(bg, server, w.ref); msg != "" {
			notes = append(notes, "the database could not be let run again: "+msg)
		}
	}
	if w.swapped || w.dbStopped || w.cleanStopped {
		_ = d.push(bg, server)
		if msg := d.waitImage(bg, server, w.id, w.det.OldImage); msg != "" {
			notes = append(notes, "the old version did not start again: "+msg)
		}
	}
	// The new volume goes only once nothing can still use it: a database
	// that could not be put back keeps it, with its data.
	if len(notes) == 0 && w.det.NewOnServer != "" && server != uuid.Nil {
		d.removeVolumes(bg, w.ws, server, []string{w.det.NewOnServer})
	}
	if len(w.det.Apps) > 0 {
		if err := d.setPaused(bg, w.det.Apps, false); err != nil {
			notes = append(notes, "its parts could not be started: "+err.Error())
		}
		_ = d.push(bg, server)
	}
	if len(notes) > 0 {
		reason = strings.TrimSuffix(reason, ".") + ". Also, " + strings.Join(notes, "; ")
	}
	return databases.UpgradeResult{State: databases.RunFailed, Step: step, Reason: reason}
}

// GoBack switches a database back to the volume and version it had before
// an upgrade, with its parts stopped while it does, and its users made.
func (d *Deps) GoBack(ctx context.Context, ws, id uuid.UUID, det databases.UpgradeDetail, users databases.UserMaker) error {
	server := det.Server
	// A copy an upgrade left (the control server stopped mid-upgrade).
	if _, err := d.Pool.Exec(ctx, `delete from services where restore_of = $1 and name like '%-upgrade-%'`, id); err != nil {
		return err
	}
	if err := d.setPaused(ctx, det.Apps, true); err != nil {
		return err
	}
	if err := d.push(ctx, server); err != nil {
		return err
	}
	var errs []error
	if msg := d.waitStopped(ctx, server, det.Apps); msg != "" {
		errs = append(errs, errors.New(msg))
	}
	if err := d.switchDatabase(ctx, ws, id, det, false); err != nil {
		errs = append(errs, err)
	} else {
		if databases.MySQLLike(det.Engine) {
			// A MariaDB move left mid-copy holds the database itself stopped.
			if err := d.setPaused(ctx, []uuid.UUID{id}, false); err != nil {
				errs = append(errs, err)
			}
			// And its helper may hold it after its clean stop, the control
			// server having stopped before it paused it (review of #1557).
			if msg := d.releaseMoveHold(ctx, server, proto.DBRef{ServiceID: id.String(), Engine: det.Engine}); msg != "" {
				errs = append(errs, errors.New(msg))
			}
		}
		_ = d.push(ctx, server)
		word := "PostgreSQL"
		if databases.MySQLLike(det.Engine) {
			word = databases.EngineName(det.Engine)
		}
		if msg := d.waitImage(ctx, server, id, det.OldImage); msg != "" {
			errs = append(errs, errors.New(word+" "+det.OldVersion+" did not start: "+msg))
		} else if databases.MySQLLike(det.Engine) {
			// The old files hold the users as they were at the upgrade.
		} else if err := users.RemakeUsers(ctx, ws, id); err != nil {
			errs = append(errs, err)
		}
	}
	if err := d.setPaused(ctx, det.Apps, false); err != nil {
		errs = append(errs, err)
	}
	_ = d.push(ctx, server)
	if len(errs) == 0 {
		if err := users.ProveUsers(ctx, ws, id); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// RemoveVolume removes one volume on a server, now nothing uses it.
func (d *Deps) RemoveVolume(ctx context.Context, _, server uuid.UUID, volume string) error {
	res, err := d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobVolumeRemove, Timeout: time.Minute,
		Backup: &proto.BackupJob{Volumes: []string{volume}}}, nil)
	if err != nil {
		return fmt.Errorf("could not reach the server: %w", err)
	}
	if !res.OK {
		return errors.New(res.Message)
	}
	return nil
}

// switchDatabase points a database at the new volume and version (toNew) or
// back at the old: what its server runs, and its settings, so a later
// deploy keeps it.
func (d *Deps) switchDatabase(ctx context.Context, ws, id uuid.UUID, det databases.UpgradeDetail, toNew bool) error {
	image, version, path, volume, onServer := det.OldImage, det.OldVersion, det.OldPath, det.OldVolume, det.OldOnServer
	if toNew {
		image, version, path, volume, onServer = det.NewImage, det.NewVersion, det.NewPath, det.NewVolume, det.NewOnServer
	}
	ds, err := deploys.RunningOf(ctx, d.Pool, d.Box, id)
	if err != nil {
		return err
	}
	if ds == nil || len(ds.Volumes) != 1 {
		return errors.New("the database has no running settings to switch")
	}
	ds.Image = image
	ds.Volumes[0] = proto.Mount{Volume: onServer, Path: path}
	if databases.MySQLLike(det.Engine) {
		// The server's options are its line's (a line drops or adds some).
		ds.Command = databases.MySQLCommand(det.Engine, version, ds.MemoryBytes)
	}
	// A database that keeps every change starts a new timeline on the data
	// it switches to (generations.go).
	settings, live, err := newTimeline(ctx, d.Pool, ws, id, ds)
	if err != nil {
		return err
	}
	if err := deploys.SaveRunning(ctx, d.Pool, d.Box, ws, id, *ds); err != nil {
		return err
	}
	name, tag, _ := strings.Cut(image, ":")
	vols, _ := json.Marshal([]map[string]string{{"name": volume, "path": path}})
	_, err = d.Pool.Exec(ctx, `update services set image = $2, tag = $3, live_image = $2, live_tag = $3,
		settings = jsonb_set(jsonb_set($7::jsonb, '{volumes}', $4::jsonb), '{database,version}', to_jsonb($5::text)),
		live_settings = case when $8::jsonb is null then null
			else jsonb_set(jsonb_set($8::jsonb, '{volumes}', $4::jsonb), '{database,version}', to_jsonb($5::text)) end
		where id = $1 and workspace_id = $6`, id, name, tag, vols, version, ws, settings, live)
	return err
}

// setPaused holds parts stopped, or lets them run again, as they were
// deployed; their staged settings are left as they are.
func (d *Deps) setPaused(ctx context.Context, ids []uuid.UUID, paused bool) error {
	if len(ids) == 0 {
		return nil
	}
	q := `update services set live_settings = live_settings || '{"paused": true}' where id = any($1) and live_settings is not null`
	if !paused {
		q = `update services set live_settings = live_settings - 'paused' where id = any($1) and live_settings is not null`
	}
	_, err := d.Pool.Exec(ctx, q, ids)
	return err
}

func (d *Deps) push(ctx context.Context, server uuid.UUID) error {
	if d.Push == nil {
		return nil
	}
	if err := d.Push(ctx, server); err != nil {
		return fmt.Errorf("could not tell the server: %w", err)
	}
	return nil
}

// waitStopped waits for services to have no running copies; it is the reason
// they still do, or "".
func (d *Deps) waitStopped(ctx context.Context, server uuid.UUID, ids []uuid.UUID) string {
	if d.Actual == nil || len(ids) == 0 {
		return ""
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id.String()] = true
	}
	deadline := time.Now().Add(stopWait)
	for {
		left := ""
		if a, ok := d.Actual(server); ok {
			for _, s := range a.Services {
				if !want[s.ID] {
					continue
				}
				for _, c := range s.Containers {
					if c.State == "running" || c.State == "restarting" {
						left = c.Name
					}
				}
			}
		}
		if left == "" {
			return ""
		}
		if !time.Now().Before(deadline) || ctx.Err() != nil {
			return "it still runs after " + stopWait.String() + " (" + left + ")"
		}
		time.Sleep(2 * time.Second)
	}
}

// waitImage waits for a service to run image and be healthy; it is the
// reason it did not, or "".
func (d *Deps) waitImage(ctx context.Context, server, id uuid.UUID, image string) string {
	if d.Actual == nil {
		return ""
	}
	deadline := time.Now().Add(startWait)
	last := "it did not start."
	for {
		if a, ok := d.Actual(server); ok {
			for _, s := range a.Services {
				if s.ID != id.String() {
					continue
				}
				for _, c := range s.Containers {
					switch {
					case c.Image != image:
						last = "it still runs " + c.Image + "."
					case c.State == "running" && c.Health != "unhealthy" && c.Health != "starting":
						return ""
					case c.Health == "unhealthy":
						last = "it runs, but its health check fails."
					case c.State != "":
						last = "it is " + c.State + "."
					}
				}
			}
		}
		if !time.Now().Before(deadline) || ctx.Err() != nil {
			return strings.TrimSuffix(last, ".") + " after " + startWait.String() + "."
		}
		time.Sleep(2 * time.Second)
	}
}

// snapshot takes the safety snapshot with the parts stopped; over the
// snapshot limit it names the newest backup instead. It is the reason it
// failed, or "".
func (w *upgradeWork) snapshot(ctx context.Context) (string, error) {
	d := w.d
	ref := w.ref
	res, err := d.Jobs.RunJob(ctx, w.det.Server, proto.Job{ID: uuid.NewString(), Kind: proto.JobSnapshot, Timeout: upgradeSnapshotMax,
		Service: proto.DesiredService{ID: w.id.String(), Name: w.name},
		Snapshot: &proto.SnapshotJob{DeploymentID: "upgrade-" + w.run.String(), Keep: databases.KeepSnapshots,
			MaxBytes: databases.SnapshotMaxBytes, Database: &ref}}, nil)
	switch {
	case err != nil:
		return "", fmt.Errorf("could not reach the server: %w", err)
	case res.TooBig:
		at, err := databases.NewestBackupAt(ctx, d.Pool, w.ws, w.id)
		if err != nil {
			return "", err
		}
		if at == nil {
			return w.name + " is over the snapshot limit and has no backup, so it was not upgraded. Back it up first.", nil
		}
		w.det.Safety = "the backup from " + at.UTC().Format("2 January 15:04") + " UTC (it is over the snapshot limit)"
		return "", nil
	case !res.OK || res.Snapshot == nil:
		return "the snapshot failed: " + strings.TrimSuffix(res.Message, "."), nil
	}
	snap := res.Snapshot
	if _, err := databases.RecordSnapshot(ctx, d.Pool, databases.Snapshot{WorkspaceID: w.ws, DatabaseID: w.id, ServerID: w.det.Server,
		Path: snap.Path, Size: snap.Size, SHA256: snap.SHA256, PGVersion: snap.PGVersion, TakenAt: snap.TakenAt}); err != nil {
		return "", err
	}
	if err := databases.SnapshotsRemoved(ctx, d.Pool, w.det.Server, snap.Removed); err != nil {
		return "", err
	}
	w.det.Safety = "a snapshot taken at " + snap.TakenAt.UTC().Format("15:04") + " UTC"
	return "", nil
}

// moveJob runs a JobDBMove; msg is why it did not move, err that the
// server could not be reached.
func (w *upgradeWork) moveJob(ctx context.Context, m *proto.DBMoveJob) (msg string, err error) {
	res, err := w.d.Jobs.RunJob(ctx, w.det.Server, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBMove, Timeout: moveJobTimeout, DBMove: m}, nil)
	if err != nil {
		return "", fmt.Errorf("could not reach the server: %w", err)
	}
	if !res.OK {
		return strings.TrimSuffix(res.Message, ".") + ".", nil
	}
	// Tables without the app's own owners: the app may fail on them once
	// switched, so the upgrade stops here, nothing live changed (#1268).
	if !m.RoomOnly && res.Backup != nil && res.Backup.Owners == proto.OwnersNone {
		return "On the new version the tables would lose their own owners (" + strings.TrimSuffix(res.Backup.OwnersWhy, ".") +
			"), and the app's own database user may not reach them, so it was not switched.", nil
	}
	if !m.RoomOnly && res.Backup != nil && len(res.Backup.NoLogin) > 0 {
		w.noLogin = NoLoginWords(res.Backup.NoLogin) // said with the result (#1290)
	}
	return "", nil
}

// checkDB runs the upgrade check in a database.
func (d *Deps) checkDB(ctx context.Context, server uuid.UUID, ref proto.DBRef) (*proto.DBCheck, error) {
	res, err := d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBQuery, Timeout: checkJobTimeout,
		DBQuery: &proto.DBQueryJob{Database: ref, Mode: proto.DBQueryCheck}}, nil)
	switch {
	case err != nil:
		return nil, fmt.Errorf("could not reach the server: %w", err)
	case !res.OK:
		return nil, errors.New(res.Message)
	case res.DBQuery == nil || res.DBQuery.Check == nil:
		return nil, errors.New("the server's helper does not know this check yet; update it, then try again")
	}
	return res.DBQuery.Check, nil
}
