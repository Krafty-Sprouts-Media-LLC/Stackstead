package backups

// A MariaDB database's move to a newer line (#96, decision 0020 section 5,
// as the owner decided on 2026-12-07, in place of moving it in place): the
// parts stop, the database is checked, then stopped; its files are copied
// to a new volume; the new line starts on the copy, out of sight, with
// MARIADB_AUTO_UPGRADE, which upgrades it; the copy is checked against the
// database; then the database switches to the copy. The old volume is only
// ever read, so any failure ends with the database back on it, and Go back
// starts the old line on it again for 7 days, as PostgreSQL's does.

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// mariadbAutoUpgrade is the image's own switch: on start, it runs
// mariadb-upgrade on data an older version wrote, saving the system tables
// first.
const mariadbAutoUpgrade = "MARIADB_AUTO_UPGRADE"

// moveMariaDB is do for a MariaDB database; server and oldVolume are its.
func (w *upgradeWork) moveMariaDB(ctx context.Context, to databases.Target, users databases.UserMaker, server uuid.UUID, oldVolume string, ds databases.Settings) (databases.UpgradeResult, error) {
	d := w.d
	newVolume := oldVolume + "-mariadb" + strings.ReplaceAll(to.Version, ".", "-") + "-" + proto.ShortID(w.run.String(), 6)
	w.det = databases.UpgradeDetail{Server: server, OldImage: w.live.Image, OldVersion: ds.Version, OldPath: w.live.Volumes[0].Path,
		OldVolume: oldVolume, OldOnServer: w.live.Volumes[0].Volume, NewImage: to.Image, NewVersion: to.Version, NewPath: w.live.Volumes[0].Path,
		NewVolume: newVolume, NewOnServer: deploys.VolumeName(w.env, newVolume), Apps: []uuid.UUID{}, AppNames: []string{},
		Engine: ds.Engine, Safety: "its files are copied, and the old ones kept as they were for 7 days"}
	files := &proto.DBVolumeCopy{From: w.det.OldOnServer, To: w.det.NewOnServer, Image: w.live.Image}

	// Room first, before anything stops.
	if msg, err := w.moveJob(ctx, &proto.DBMoveJob{From: w.ref, RoomOnly: true, Volume: files}); err != nil {
		return databases.UpgradeResult{}, err
	} else if msg != "" {
		reason := msg
		if isNoRoom(msg) {
			reason = noRoomReason(ctx, d, server, msg)
		}
		return databases.UpgradeResult{State: databases.RunSkipped, Reason: reason}, nil
	}

	// 1. The parts stop, and the database is checked as it is.
	if err := w.stopParts(ctx, server); err != nil {
		return databases.UpgradeResult{Step: 1}, err
	}
	if msg := d.waitStopped(ctx, server, w.det.Apps); msg != "" {
		return w.fail(ctx, 1, msg), nil
	}
	before, err := d.checkDB(ctx, server, w.ref)
	if err != nil {
		return w.fail(ctx, 1, "could not check "+w.name+" on MariaDB "+w.det.OldVersion+": "+err.Error()), nil
	}
	w.save(ctx)
	w.done(1, w.det)

	// 2. The database stops, cleanly, as MariaDB advises before a major
	// upgrade: a full shutdown, proven from its log, before it is paused
	// (#1510 item 4, the owner's choice of 2026-12-08). A stop its pause
	// would cut short leaves files a new line cannot start on.
	// Marked before it is asked: a lost answer, or a stop that went
	// through after all, still has its hold let go by the undo (review of
	// #1557). Letting go of no hold is harmless.
	w.cleanStopped = true
	if msg, err := w.moveJob(ctx, &proto.DBMoveJob{From: w.ref, CleanStop: true}); err != nil {
		return databases.UpgradeResult{Step: 2}, err
	} else if msg != "" {
		if strings.HasPrefix(msg, "Only a PostgreSQL database can be moved") {
			msg = "Update the helper on this server first: it is older than this upgrade, which stops MariaDB cleanly before copying its files."
		}
		return w.fail(ctx, 2, msg), nil
	}
	if err := d.setPaused(ctx, []uuid.UUID{w.id}, true); err != nil {
		return databases.UpgradeResult{Step: 2}, err
	}
	w.dbStopped = true
	if err := d.push(ctx, server); err != nil {
		return databases.UpgradeResult{Step: 2}, err
	}
	if msg := d.waitStopped(ctx, server, []uuid.UUID{w.id}); msg != "" {
		return w.fail(ctx, 2, msg), nil
	}
	start := time.Now()
	if msg, err := w.moveJob(ctx, &proto.DBMoveJob{From: w.ref, Volume: files}); err != nil {
		return databases.UpgradeResult{Step: 2}, err
	} else if msg != "" {
		return w.fail(ctx, 2, msg), nil
	}
	w.done(2, w.det)

	// 3. The new line, on the copy, out of sight: it upgrades the files.
	w.copyID = uuid.Must(uuid.NewV7())
	copyName := w.name + "-upgrade-" + proto.ShortID(w.run.String(), 6)
	if _, err := d.Pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
			select $1, workspace_id, environment_id, kind, $2, image, tag, settings, id from services where id = $3`,
		w.copyID, copyName, w.id); err != nil {
		return databases.UpgradeResult{Step: 3}, err
	}
	c := deploys.TestCopy(w.live, w.copyID.String(), copyName, w.run, map[string]string{w.det.OldOnServer: w.det.NewOnServer})
	c.Image = to.Image
	c.Command = databases.MySQLCommand(ds.Engine, to.Version, c.MemoryBytes)
	if c.Env == nil {
		c.Env = map[string]string{}
	}
	c.Env[mariadbAutoUpgrade] = "1"
	if err := deploys.SaveRunning(ctx, d.Pool, d.Box, w.ws, w.copyID, c); err != nil {
		return databases.UpgradeResult{Step: 3}, err
	}
	if err := d.push(ctx, server); err != nil {
		return databases.UpgradeResult{Step: 3}, err
	}
	if msg := d.waitRunning(ctx, server, w.copyID); msg != "" {
		return w.fail(ctx, 3, "MariaDB "+to.Version+" did not start on the copy: "+msg), nil
	}
	took := time.Since(start)
	w.done(3, w.det)

	// 4. The checks: the copy holds what the database held.
	into := w.ref
	into.ServiceID = w.copyID.String()
	after, err := d.checkDB(ctx, server, into)
	if err != nil {
		return w.fail(ctx, 4, "could not check it on MariaDB "+to.Version+": "+err.Error()), nil
	}
	if rowsOK, answersOK, diffs := databases.CompareChecks(before, after); !rowsOK || !answersOK {
		r := w.fail(ctx, 4, "")
		r.Differences = diffs
		return r, nil
	}
	w.done(4, w.det)

	// 5. The switch: the copy goes (its volume stays), the database runs the
	// new line on it, the parts start (from then on the move stands), and
	// each app's user signs in. The
	// users came with the files, so none is made again.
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
	if err := d.setPaused(ctx, []uuid.UUID{w.id}, false); err != nil {
		return databases.UpgradeResult{Step: 5}, err
	}
	w.dbStopped = false
	if err := d.push(ctx, server); err != nil {
		return databases.UpgradeResult{Step: 5}, err
	}
	if msg := d.waitImage(ctx, server, w.id, to.Image); msg != "" {
		return w.fail(ctx, 5, "MariaDB "+to.Version+" did not start on the copied data: "+msg), nil
	}
	return w.startParts(ctx, server, users, databases.UpgradeResult{State: databases.RunPassed, TookMs: took.Milliseconds(), Tables: len(before.Tables)}), nil
}

// releaseMoveHold lets the helper's hold from a clean stop go (#1510 item
// 4): it says why it could not, or "". A helper too old to know the step
// held nothing, and its answer is no failure.
func (d *Deps) releaseMoveHold(ctx context.Context, server uuid.UUID, ref proto.DBRef) string {
	res, err := d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBMove, Timeout: 5 * time.Minute,
		DBMove: &proto.DBMoveJob{From: ref, Release: true}}, nil)
	switch {
	case err != nil:
		return err.Error()
	case res.OK, strings.HasPrefix(res.Message, "Only a PostgreSQL database can be moved"):
		return ""
	}
	return strings.TrimSuffix(res.Message, ".")
}
