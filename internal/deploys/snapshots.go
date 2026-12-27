// The snapshot before a release step (design 9): each PostgreSQL database
// linked to the deploy's services is dumped on its server right before the
// release step, which never starts while a dump runs. A database over 10 GB
// asks to continue without a snapshot or cancel; a snapshot that fails asks
// to retry, go on without it, or cancel. A restore stops the linked apps,
// puts the database back in one transaction and can roll the app back too.
package deploys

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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Time limits for a snapshot and a restore.
const (
	snapshotTimeout = 2 * time.Hour
	restoreTimeout  = 2 * time.Hour
)

// offer waits for one of choices from deploy.snapshot_choice; nil takes the
// offer back.
func (rs *runState) offer(choices []string) <-chan string {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.choices = choices
	rs.answer = make(chan string, 1)
	return rs.answer
}

// choose answers the question the deploy asks.
func (rs *runState) choose(c string) bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if !slices.Contains(rs.choices, c) {
		return false
	}
	rs.choices = nil
	rs.answer <- c
	return true
}

// ask stops the deploy until a person chooses: the deployment waits, its
// reason is the question.
func (r *deployRun) ask(ctx context.Context, question string, choices ...string) (string, error) {
	bg := context.WithoutCancel(ctx)
	r.log("%s", question)
	ch := r.rs.offer(choices)
	defer r.rs.offer(nil)
	if _, err := r.e.d.Pool.Exec(bg, `update deployments set status = 'waiting', reason = $2 where id = $1`, r.d.ID, question); err != nil {
		return "", err
	}
	var c string
	select {
	case c = <-ch:
	case <-ctx.Done():
		return "", context.Cause(ctx)
	}
	if _, err := r.e.d.Pool.Exec(bg, `update deployments set status = 'running', reason = null where id = $1 and status = 'waiting'`, r.d.ID); err != nil {
		return "", err
	}
	return c, nil
}

func gigabytes(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/(1<<30)) }

// snapshots takes a snapshot of each PostgreSQL database linked to the
// deploy's services, before its release step.
func (r *deployRun) snapshots(ctx context.Context, server uuid.UUID) error {
	bg := context.WithoutCancel(ctx)
	dbs, err := databases.LinkedPostgres(bg, r.e.d.Pool, r.d.WorkspaceID, r.d.ServiceIDs)
	if err != nil {
		return err
	}
	// A database never deployed holds no data yet: an app's first deploy
	// starts it with nothing to keep (#1195). A deleted app brought back
	// has its data restored before it, from a backup point that is kept.
	dbs = slices.DeleteFunc(dbs, func(x services.Service) bool { return x.LiveSettings == nil })
	// An update of a database's own image takes a snapshot of it first, or,
	// for MariaDB, MySQL and ClickHouse, its normal backup.
	var backs []services.Service
	if r.req.snapshotSelf {
		for _, id := range r.d.ServiceIDs {
			s, err := services.Get(bg, r.e.d.Pool, actions.Actor{Kind: actions.ActorSystem}, r.d.WorkspaceID, id)
			if err != nil {
				continue
			}
			d, err := databases.Of(s)
			switch {
			case err != nil || s.LiveSettings == nil:
			case d.Engine == databases.Postgres && !slices.ContainsFunc(dbs, func(x services.Service) bool { return x.ID == s.ID }):
				dbs = append(dbs, s)
			case databases.MySQLLike(d.Engine), d.Engine == databases.ClickHouse:
				backs = append(backs, s)
			}
		}
	}
	for _, db := range backs {
		if err := r.backupFirst(ctx, db); err != nil {
			return err
		}
	}
	for _, db := range dbs {
		r.moment(ctx, db)
		key := "snapshot:" + db.ID.String()
		if r.req.retry && r.prior[key] == StepSucceeded {
			r.log("The snapshot of %s was taken in the earlier attempt", db.Name)
			continue
		}
	again:
		err := r.stage(ctx, key, func() error { return r.snapshot(ctx, server, db, key) })
		var se stepError
		switch {
		case err == nil:
			continue
		case !errors.As(err, &se):
			return err
		}
		choice, err := r.ask(ctx, db.Name+": "+se.msg+" Retry the snapshot, go on without it, or cancel.", "retry", "continue", "cancel")
		if err != nil {
			return err
		}
		switch choice {
		case "retry":
			goto again
		case "cancel":
			return stopped{"Cancelled before the release step, so nothing changed."}
		}
		r.log("Going on without a snapshot of %s", db.Name)
		_ = r.e.steps.Finish(bg, r.d.ID, key, StepSkipped, "Went on without it: "+se.msg)
	}
	return nil
}

// ErrNoBackupPolicy says a database follows no backup policy, so no backup
// could be taken before its update.
var ErrNoBackupPolicy = errors.New("it follows no backup policy")

// backupFirst takes the normal backup of a MariaDB, MySQL or ClickHouse database before
// its update and waits for it (review of #1489): the old copy stops only
// after it. One that fails asks to retry, go on without it, or cancel, as
// a snapshot does; with no policy to take it with, to go on or cancel.
func (r *deployRun) backupFirst(ctx context.Context, db services.Service) error {
	bg := context.WithoutCancel(ctx)
	key := "backup:" + db.ID.String()
	if r.req.retry && r.prior[key] == StepSucceeded {
		r.log("The backup of %s was taken in the earlier attempt", db.Name)
		return nil
	}
	for {
		err := r.stage(ctx, key, func() error {
			if r.e.d.BackupFirst == nil {
				return stepError{key, "Backups are not ready on this control server yet."}
			}
			r.log("Backing up %s before the update", db.Name)
			bctx, cancel := context.WithTimeout(ctx, snapshotTimeout)
			defer cancel()
			err := r.e.d.BackupFirst(bctx, r.d.WorkspaceID, db.ID)
			switch {
			case err == nil:
				r.log("Backup of %s done", db.Name)
				return nil
			case ctx.Err() != nil:
				return context.Cause(ctx)
			case errors.Is(err, ErrNoBackupPolicy):
				return stepError{key, db.Name + " follows no backup policy, so no backup was taken."}
			}
			msg := strings.TrimSuffix(strings.TrimSpace(err.Error()), ".")
			return stepError{key, "The backup did not finish (" + msg + ")."}
		})
		var se stepError
		switch {
		case err == nil:
			return nil
		case !errors.As(err, &se):
			return err
		}
		q, choices := db.Name+": "+se.msg+" Retry the backup, go on without it, or cancel.", []string{"retry", "continue", "cancel"}
		if strings.Contains(se.msg, "no backup policy") {
			q, choices = db.Name+": "+se.msg+" Go on without a backup, or cancel.", []string{"continue", "cancel"}
		}
		choice, err := r.ask(ctx, q, choices...)
		if err != nil {
			return err
		}
		switch choice {
		case "retry":
			continue
		case "cancel":
			return stopped{"Cancelled before the update, so nothing changed."}
		}
		r.log("Going on without a backup of %s", db.Name)
		_ = r.e.steps.Finish(bg, r.d.ID, key, StepSkipped, "Went on without it: "+se.msg)
		return nil
	}
}

func (r *deployRun) snapshot(ctx context.Context, server uuid.UUID, db services.Service, key string) error {
	bg := context.WithoutCancel(ctx)
	r.log("Taking a snapshot of %s before the release step", db.Name)
	res, err := r.e.job(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobSnapshot, Service: proto.DesiredService{ID: db.ID.String(), Name: db.Name},
		Snapshot: &proto.SnapshotJob{DeploymentID: r.d.ID.String(), Commit: r.d.CommitSHA, Keep: databases.KeepSnapshots, MaxBytes: databases.SnapshotMaxBytes, Database: dbRef(db)}, Timeout: snapshotTimeout})
	switch {
	case err != nil && ctx.Err() != nil:
		return context.Cause(ctx)
	case err != nil:
		return stepError{key, "The server is not connected, so no snapshot was taken."}
	case res.TooBig:
		q := fmt.Sprintf("%s is %s, over the %s a snapshot is taken for. Continue without a snapshot, or cancel.", db.Name, gigabytes(res.SizeBytes), gigabytes(databases.SnapshotMaxBytes))
		choice, err := r.ask(ctx, q, "continue", "cancel")
		if err != nil {
			return err
		}
		if choice == "cancel" {
			return stopped{"Cancelled before the release step, so nothing changed."}
		}
		return skipStep{fmt.Sprintf("Not taken: %s is %s, over %s.", db.Name, gigabytes(res.SizeBytes), gigabytes(databases.SnapshotMaxBytes))}
	case !res.OK || res.Snapshot == nil:
		msg := res.Message
		if msg == "" {
			msg = "The snapshot failed."
		}
		return stepError{key, msg}
	}
	s := res.Snapshot
	id := r.d.ID
	if _, err := databases.RecordSnapshot(bg, r.e.d.Pool, databases.Snapshot{WorkspaceID: r.d.WorkspaceID, DatabaseID: db.ID, DeploymentID: &id, ServerID: server,
		Path: s.Path, Size: s.Size, SHA256: s.SHA256, PGVersion: s.PGVersion, Commit: r.d.CommitSHA, TakenAt: s.TakenAt}); err != nil {
		return err
	}
	if err := databases.SnapshotsRemoved(bg, r.e.d.Pool, server, s.Removed); err != nil {
		return err
	}
	r.log("Snapshot of %s done: %s, checksum recorded. The last %d are kept.", db.Name, gigabytesOrLess(s.Size), databases.KeepSnapshots)
	return nil
}

func gigabytesOrLess(n int64) string {
	if n >= 1<<30 {
		return gigabytes(n)
	}
	return fmt.Sprintf("%d MB", (n+(1<<20)-1)/(1<<20))
}

// registerSnapshotActions adds deploy.snapshot_choice and database.restore_snapshot.
func (e *Engine) registerSnapshotActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "deploy.snapshot_choice", Risk: actions.RiskHigh, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DeploymentID uuid.UUID
				Choice       string // continue, retry or cancel, as the deploy offers
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			d, err := visibleDeployment(ctx, tx, c, in.DeploymentID)
			if err != nil {
				return actions.Result{}, err
			}
			rs := e.runOf(d.ID)
			if d.Status != StatusWaiting || rs == nil {
				return actions.Result{}, actions.Invalid("This deploy is not waiting for a choice.")
			}
			if !rs.choose(in.Choice) {
				return actions.Result{}, actions.Invalid("That is not one of the choices this deploy offers.")
			}
			svcs, _ := servicesByID(ctx, tx, c.WorkspaceID, d.ServiceIDs)
			words := map[string]string{"continue": "go on without a snapshot", "retry": "take the snapshot again", "cancel": "cancel"}[in.Choice]
			return actions.Result{Output: map[string]any{"deploymentId": d.ID},
				Activity: activityEntry("Chose to "+words+" in the deploy of "+serviceNames(svcs), "deployment", d.ID)}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "database.restore_snapshot", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				SnapshotID  uuid.UUID
				Confirm     string // the database's name
				RollbackApp bool   // also roll the app back to the deployment before
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			snap, err := databases.GetSnapshot(ctx, tx, c.WorkspaceID, in.SnapshotID)
			if err != nil {
				return actions.Result{}, err
			}
			db, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, snap.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if snap.RemovedAt != nil {
				return actions.Result{}, actions.Invalid("That snapshot is no longer kept. Restore one of the last " + fmt.Sprint(databases.KeepSnapshots) + ".")
			}
			if strings.TrimSpace(in.Confirm) != db.Name {
				return actions.Result{}, actions.Invalid("Type the database's name, " + db.Name + ", to restore it.")
			}
			// Not while it moves to a new version: the restore would write
			// into the old data the move is copying (#1507 review).
			if err := RefuseUpgrading(ctx, tx, c.WorkspaceID, []uuid.UUID{db.ID}); err != nil {
				return actions.Result{}, err
			}
			apps, err := databases.LinkedApps(ctx, tx, c.WorkspaceID, db.ID)
			if err != nil {
				return actions.Result{}, err
			}
			running, err := e.running(ctx, tx, db.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			var stop []proto.DesiredService
			var names []string
			for _, a := range apps {
				ds, ok := running[a.ID]
				if !ok {
					ds = proto.DesiredService{ID: a.ID.String(), Name: a.Name}
				}
				stop = append(stop, ds)
				names = append(names, a.Name)
			}
			var prev *uuid.UUID
			if in.RollbackApp && snap.DeploymentID != nil {
				var id uuid.UUID
				err := tx.QueryRow(ctx, `select p.id from deployments p join deployments s on s.id = $2
					where p.workspace_id = $1 and p.status = 'succeeded' and p.service_ids && s.service_ids and p.created_at < s.created_at
					order by p.created_at desc limit 1`, c.WorkspaceID, *snap.DeploymentID).Scan(&id)
				switch {
				case err == nil:
					prev = &id
				case !errors.Is(err, pgx.ErrNoRows):
					return actions.Result{}, err
				}
			}
			summary := "Started restoring " + db.Name + " to the snapshot taken " + utcWhen(snap.TakenAt)
			if len(names) > 0 {
				summary += "; " + strings.Join(names, ", ") + " stop" + plural(len(names), "s", "") + " while it restores"
			}
			if in.RollbackApp {
				summary += ", then the app goes back to the deployment before"
			}
			actor, ws := c.Actor, c.WorkspaceID
			return actions.Result{
				Output:      map[string]any{"snapshotId": snap.ID},
				Activity:    activityEntry(summary+".", "service", db.ID),
				AfterCommit: func() { go e.restore(ws, actor, snap, db, stop, prev) },
			}, nil
		},
	})
}

// restore has the database's server restore the snapshot, records how it
// went in Activity, and on success rolls the app back when asked.
func (e *Engine) restore(ws uuid.UUID, actor actions.Actor, snap databases.Snapshot, db services.Service, apps []proto.DesiredService, prev *uuid.UUID) {
	ctx := context.Background()
	note := func(summary string) {
		if err := activity.Insert(ctx, e.d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: string(actions.ActorSystem), ActorLabel: "Stackstead",
			Action: "database.restore_snapshot", TargetKind: "service", TargetID: db.ID.String(), Summary: summary}); err != nil {
			e.d.Logf("could not record the restore of %s: %v", db.Name, err)
		}
	}
	res, err := e.job(ctx, snap.ServerID, proto.Job{ID: uuid.NewString(), Kind: proto.JobRestore, Service: proto.DesiredService{ID: db.ID.String(), Name: db.Name},
		Restore: &proto.RestoreJob{Path: snap.Path, SHA256: snap.SHA256, Apps: apps, Database: dbRef(db)}, Timeout: restoreTimeout})
	switch {
	case err != nil:
		note("The restore of " + db.Name + " failed, so nothing changed: its server is not connected.")
		return
	case !res.OK:
		note("The restore of " + db.Name + " failed, so nothing changed: " + strings.TrimPrefix(res.Message, "The restore failed, so nothing changed: "))
		return
	}
	// The helper says how the tables' owners came back, when there is
	// something to say (#1268).
	note(strings.TrimSpace("Restored " + db.Name + " to the snapshot taken " + utcWhen(snap.TakenAt) + ". " + res.Detail))
	if prev == nil {
		return
	}
	if e.reg == nil {
		return
	}
	raw, _ := json.Marshal(map[string]any{"deploymentId": *prev})
	if _, err := e.reg.Execute(ctx, "deploy.rollback", actions.Call{Actor: actor, WorkspaceID: ws, Input: raw}); err != nil {
		note("After restoring " + db.Name + ", the app could not be rolled back: " + err.Error())
	}
}

// dbRef names a database for a helper job, with its user and database.
func dbRef(db services.Service) *proto.DBRef {
	ds, _ := databases.Of(db)
	return databases.Ref(db.ID.String(), ds)
}

// moment names "Before deploy <commit>" of a linked database that keeps
// every change, before the release step, waiting up to 2 minutes until it is
// safely sent. A moment that cannot be named never stops the deploy: the
// step says so, and the deploy goes on.
func (r *deployRun) moment(ctx context.Context, db services.Service) {
	if r.e.d.Moment == nil || !databases.ArchiveOn(db) {
		return
	}
	key := "moment:" + db.ID.String()
	if r.req.retry && r.prior[key] == StepSucceeded {
		return
	}
	what := r.d.CommitSHA
	if len(what) > 7 {
		what = what[:7]
	}
	if what == "" {
		what = r.d.Tag
	}
	name := strings.TrimSpace("Before deploy " + what)
	_ = r.stage(ctx, key, func() error {
		r.log("Naming the moment %q of %s, so it can be gone back to", name, db.Name)
		if err := r.e.d.Moment(context.WithoutCancel(ctx), r.d.WorkspaceID, db, name); err != nil {
			msg := strings.TrimSpace(err.Error())
			if !strings.HasSuffix(msg, ".") {
				msg += "."
			}
			r.log("Going on without a moment of %s: %s", db.Name, msg)
			return skipStep{"Went on without it: " + msg}
		}
		r.log("Named %q of %s", name, db.Name)
		return nil
	})
}
