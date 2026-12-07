package backups

// A major PostgreSQL version tried on a copy (Phase 9 database tools, task
// 10, design 5.5). The newest backup of the database is restored twice, into
// hidden copies like a restore test's: one on the version the database runs,
// one on the new version. Restoring the dump into the new version is the
// dump and restore the real upgrade does. Both copies are then checked the
// same way (every table's rows, columns, indexes and a fingerprint of its
// contents, every sequence, the views) and compared, and both are removed.
// Live data is never read or changed. It lives here, not in databases,
// because it restores backups; databases asks for it through Rehearser.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// checkJobTimeout bounds checking one copy: every table counted.
const checkJobTimeout = 2 * time.Hour

// RehearseUpgrade tries a database's move to another major version on two
// copies of its newest backup and says how it went.
func (d *Deps) RehearseUpgrade(ctx context.Context, ws, id uuid.UUID, to databases.Target) databases.Rehearsal {
	res, err := d.rehearse(ctx, ws, id, to)
	if err != nil {
		res = databases.Rehearsal{State: databases.RunFailed, Reason: sentence(err)}
	}
	return res
}

func (d *Deps) rehearse(ctx context.Context, ws, id uuid.UUID, to databases.Target) (databases.Rehearsal, error) {
	skip := func(reason string) (databases.Rehearsal, error) {
		return databases.Rehearsal{State: databases.RunSkipped, Reason: reason}, nil
	}
	name, server, err := d.serviceNameServer(ctx, id)
	if err != nil {
		return databases.Rehearsal{}, err
	}
	if busy, err := personRestoreOpen(ctx, d.Pool, id); err != nil {
		return databases.Rehearsal{}, err
	} else if busy {
		return skip("A restore of " + name + " is open. Apply or discard it, then try again.")
	}
	d.cleanRehearsalCopies(ctx, id)
	run, err := newestBackup(ctx, d.Pool, id, PartDatabase)
	if err != nil {
		return databases.Rehearsal{}, err
	}
	if run.ID == uuid.Nil {
		return skip(name + " has no backup of its database to try it on. Back it up first, then try again.")
	}

	var made []uuid.UUID
	defer func() {
		for _, r := range made {
			d.removeRehearsalCopy(context.WithoutCancel(ctx), r)
		}
	}()
	var owners rehearsalOwners
	old, rid, _, reason, noRoom, err := d.rehearsalCopy(ctx, ws, id, run, server, nil, &owners)
	if rid != uuid.Nil {
		made = append(made, rid)
	}
	if err != nil {
		return databases.Rehearsal{}, err
	}
	if noRoom {
		return skip(reason)
	}
	if reason != "" {
		return databases.Rehearsal{State: databases.RunFailed, Reason: "The copy on the version it runs now: " + reason}, nil
	}
	fresh, rid, took, reason, noRoom, err := d.rehearsalCopy(ctx, ws, id, run, server, &to, &owners)
	if rid != uuid.Nil {
		made = append(made, rid)
	}
	if err != nil {
		return databases.Rehearsal{}, err
	}
	if noRoom {
		return skip(reason)
	}
	if reason != "" {
		return databases.Rehearsal{State: databases.RunFailed, TookMs: took.Milliseconds(),
			Reason: fmt.Sprintf("The copy on %s %s: %s", to.Word(), to.Version, reason)}, nil
	}

	before, err := d.checkCopy(ctx, server, old)
	if err != nil {
		return databases.Rehearsal{State: databases.RunFailed, Reason: "Could not check the copy on the version it runs now: " + err.Error()}, nil
	}
	after, err := d.checkCopy(ctx, server, fresh)
	if err != nil {
		return databases.Rehearsal{State: databases.RunFailed, Reason: fmt.Sprintf("Could not check the copy on %s %s: %s", to.Word(), to.Version, err.Error())}, nil
	}
	rows, answers, diffs := databases.CompareChecks(before, after)
	out := databases.Rehearsal{State: databases.RunPassed, RowsMatch: rows, QueriesMatch: answers, Tables: len(before.Tables),
		TookMs: took.Milliseconds(), Differences: diffs}
	if !rows || !answers {
		out.State = databases.RunFailed
	}
	// The copy's tables lost their own owners, or roles were made without a
	// login: said with the result, before any upgrade (#1268, #1290).
	out.Reason = owners.words()
	return out, nil
}

// rehearsalOwners is what a try's copies said about the tables' owners.
type rehearsalOwners struct {
	lost    string // OwnersNoneWords, when a copy lost them
	noLogin string // NoLoginWords, when a copy made roles without a login
}

func (o rehearsalOwners) words() string {
	if o.lost != "" {
		return o.lost + " An upgrade copies the live database instead, and stops before the switch if that copy loses them too: this version then keeps running unchanged."
	}
	return o.noLogin
}

// rehearsalCopy restores run into a new hidden copy of the database, on to
// (nil: the version it runs). restoreID names the copy for removal, once it
// exists. took is how long the restore took. A reason is why the copy could
// not be made; noRoom says that was a lack of disk.
//
// owners is told when the copy came back without the app's own owners, or
// made roles without a login (#1268, #1290).
func (d *Deps) rehearsalCopy(ctx context.Context, ws, live uuid.UUID, run Run, server uuid.UUID, to *databases.Target, owners *rehearsalOwners) (m member, restoreID uuid.UUID, took time.Duration, reason string, noRoom bool, err error) {
	suffix := randomWord(6, "abcdefghijklmnopqrstuvwxyz")
	call := actions.Call{Actor: actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead"}, WorkspaceID: ws}
	m, err = d.newMember(ctx, d.Pool, call, live, []string{PartDatabase},
		&restoreInput{ServiceID: live, StorageID: run.StorageID, At: d.now(), Parts: []string{PartDatabase}}, suffix)
	if err != nil {
		var inv *actions.InvalidError
		if errors.As(err, &inv) {
			return m, uuid.Nil, 0, sentence(err), false, nil
		}
		return m, uuid.Nil, 0, "", false, err
	}
	id := uuid.Must(uuid.NewV7())
	detail := restoreDetail{Suffix: suffix, Server: server, Members: []member{m}, Rehearsal: true}
	raw, _ := json.Marshal(detail)
	copies, _ := json.Marshal(map[string]string{m.Live.String(): m.Copy.String()})
	if _, err := d.Pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
			select $1, workspace_id, environment_id, kind, $2, image, tag, settings, id from services where id = $3`,
		m.Copy, m.Name+"-try-"+suffix, m.Live); err != nil {
		return m, uuid.Nil, 0, "", false, err
	}
	now := d.now()
	if _, err := d.Pool.Exec(ctx, `insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, detail,
			username, created_at, updated_at, test)
		values ($1, $2, $3, $4, $5, $6, 'preparing', $7, $8, '', $9, $9, true)`,
		id, ws, live, run.StorageID, now, []string{PartDatabase}, copies, raw, now); err != nil {
		_, _ = d.Pool.Exec(context.WithoutCancel(ctx), `delete from services where id = $1 and restore_of is not null`, m.Copy)
		return m, uuid.Nil, 0, "", false, err
	}
	restoreID = id

	x := Restore{ID: restoreID, WorkspaceID: ws, ServiceID: live, StorageID: run.StorageID, PointAt: now,
		Parts: []string{PartDatabase}, detail: detail}
	ds, err := deploys.RunningOf(ctx, d.Pool, d.Box, live)
	if err != nil || ds == nil {
		return m, restoreID, 0, "it has no running settings to copy.", false, nil
	}
	c := deploys.TestCopy(*ds, m.Copy.String(), m.Name+"-try-"+suffix, restoreID, m.Volumes)
	if to != nil {
		c.Image = to.Image
		for i := range c.Volumes {
			c.Volumes[i].Path = to.DataPath
		}
		if databases.MySQLLike(to.Engine) {
			c.Command = databases.MySQLCommand(to.Engine, to.Version, c.MemoryBytes)
		}
	}
	if c.CPU == 0 || c.CPU > 1 {
		c.CPU = 1
	}
	if c.MemoryBytes == 0 || c.MemoryBytes > 512<<20 {
		c.MemoryBytes = 512 << 20
	}
	if err := deploys.SaveRunning(ctx, d.Pool, d.Box, ws, m.Copy, c); err != nil {
		return m, restoreID, 0, "", false, err
	}
	if d.Push != nil {
		if err := d.Push(ctx, server); err != nil {
			return m, restoreID, 0, "could not tell the server to start it: " + err.Error() + ".", false, nil
		}
	}
	if up := d.waitRunning(ctx, server, m.Copy); up != "" {
		return m, restoreID, 0, up, false, nil
	}
	start := time.Now()
	res, rerr := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase], Database: m.liveRef(), Into: &proto.RestoreTarget{Database: m.ref()}})
	took = time.Since(start)
	if rerr == nil && res.Backup != nil {
		switch {
		case res.Backup.Owners == proto.OwnersNone:
			owners.lost = OwnersNoneWords(res.Backup.OwnersWhy)
		case len(res.Backup.NoLogin) > 0:
			owners.noLogin = NoLoginWords(res.Backup.NoLogin)
		}
	}
	if rerr != nil {
		if isNoRoom(rerr.Error()) {
			return m, restoreID, took, noRoomReason(ctx, d, server, rerr.Error()), true, nil
		}
		return m, restoreID, took, "the backup did not load: " + rerr.Error(), false, nil
	}
	return m, restoreID, took, "", false, nil
}

// checkCopy runs the upgrade check in a copy.
func (d *Deps) checkCopy(ctx context.Context, server uuid.UUID, m member) (*proto.DBCheck, error) {
	res, err := d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBQuery, Timeout: checkJobTimeout,
		DBQuery: &proto.DBQueryJob{Database: *m.ref(), Mode: proto.DBQueryCheck}}, nil)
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

// removeRehearsalCopy removes a copy and its volume, and closes its restore.
func (d *Deps) removeRehearsalCopy(ctx context.Context, id uuid.UUID) {
	d.discard(ctx, id)
	if _, err := d.Pool.Exec(ctx, `update restores set state = 'discarded', updated_at = $2 where id = $1`, id, d.now()); err != nil {
		d.logf("backups: could not close a version try's copy %s: %v", id, err)
	}
}

// cleanRehearsalCopies removes copies a version try of service left behind
// (the control server stopped mid-try). One try runs per database at a time.
func (d *Deps) cleanRehearsalCopies(ctx context.Context, service uuid.UUID) {
	rows, err := d.Pool.Query(ctx, `select id from restores where test and service_id = $1 and state in ('preparing', 'checking')
		and detail->>'rehearsal' = 'true'`, service)
	if err != nil {
		d.logf("backups: could not look for leftover version try copies: %v", err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return
	}
	for _, id := range ids {
		d.removeRehearsalCopy(ctx, id)
	}
}
