package backups

// The reconcile of restore points against the storage (#1217). Retention
// reports what it removes from 1.6.0 on (#1169), but points removed before
// that, or by a forget whose answer was lost, were never reported, so their
// runs still look restorable. Once after the control server starts (so once
// after an upgrade) and then daily, each storage's restore points are
// listed and every run whose point is no longer there is marked gone, with
// a reason. It only ever marks a record: it never removes a point. A
// listing that failed, that restic warned about, that is empty, or that
// holds none of the recorded points (another repository) changes nothing,
// and points made before the storage last moved, or in the last hour, are
// never judged.

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Reconcile timing: daily, and an hour after a listing that failed. Only
// points that ended over an hour before the listing are judged, as some
// buckets list a new object late.
const (
	reconcileEvery  = 24 * time.Hour
	reconcileRetry  = time.Hour
	reconcileSettle = time.Hour
)

// goneReason is what a run whose restore point the storage no longer holds
// says.
const goneReason = "This restore point is no longer in the storage, so it can't be restored. It was removed by its keep rules or outside Stackstead, " +
	"or the storage was pointed elsewhere before Stackstead noted where. The other restore points are not affected."

// recorded is a restore point the control server recorded: a run's, or a
// deleted app's.
type recorded struct {
	id      uuid.UUID
	name    string
	deleted bool // a deleted app's point
}

// reconcile starts the listing of each tested storage whose reconcile is
// due, each in its own goroutine, so a slow helper never holds the tick.
func (s *Scheduler) reconcile(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select workspace_id, id from backup_storages where workspace_id is not null
		and checked_at is not null and check_error = '' order by id`)
	if err != nil {
		return err
	}
	type due struct{ ws, storage uuid.UUID }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
		var d due
		return d, r.Scan(&d.ws, &d.storage)
	})
	if err != nil {
		return err
	}
	for _, d := range list {
		s.recMu.Lock()
		next, seen := s.recNext[d.storage]
		if seen && now.Before(next) {
			s.recMu.Unlock()
			continue
		}
		// Held until it ends: a listing still running is never started twice.
		s.recNext[d.storage] = now.Add(reconcileEvery)
		s.recMu.Unlock()
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			if err := s.reconcileStorage(ctx, d.ws, d.storage, now); err != nil {
				s.d.logf("backups: restore points of storage %s were not checked against it: %v", d.storage, err)
				s.recMu.Lock()
				s.recNext[d.storage] = now.Add(reconcileRetry)
				s.recMu.Unlock()
			}
		}()
	}
	return nil
}

// reconcileStorage lists the storage's restore points and marks the
// recorded ones it no longer holds. The records are read before the
// listing starts, and each is changed only while it still has the name
// read, so a point made or renamed during the listing is never judged by
// it. A point is found by its name, or by its run's tag under a new name
// (a keep whose answer was lost); a run marked gone keeps the name and
// takes it back when a later listing shows the point again.
func (s *Scheduler) reconcileStorage(ctx context.Context, ws, storage uuid.UUID, now time.Time) error {
	located, err := s.locatedAt(ctx, storage)
	if err != nil {
		return err
	}
	points, err := s.recordedPoints(ctx, ws, storage, now.Add(-reconcileSettle))
	if err != nil {
		return err
	}
	marked, err := s.markedPoints(ctx, ws, storage)
	if err != nil || len(points)+len(marked) == 0 {
		return err
	}
	j, server, err := s.storageJob(ctx, ws, storage, &proto.BackupJob{})
	if err != nil {
		return err
	}
	j.Kind = proto.JobBackupList
	res, err := s.d.Jobs.RunJob(ctx, server, j, nil)
	if err != nil {
		return err
	}
	if !res.OK {
		return errString(res.Message)
	}
	if res.Backup == nil || !res.Backup.Listed {
		return nil // an older helper: nothing to judge by
	}
	if after, err := s.locatedAt(ctx, storage); err != nil {
		return err
	} else if !after.Equal(located) {
		// Moved while being listed: the listing may be of the new place.
		return errString("the storage moved while it was being listed")
	}
	listed := make(map[string]bool, len(res.Backup.Snapshots))
	for _, n := range res.Backup.Snapshots {
		if snapshotName.MatchString(n) {
			listed[n] = true
		}
	}
	byRun := map[string][]string{}
	for n, run := range res.Backup.RunOf {
		if listed[n] {
			byRun[run] = append(byRun[run], n)
		}
	}
	has := func(name string) bool {
		if listed[name] {
			return true
		}
		if len(name) < 64 { // recorded short by an older helper
			for n := range listed {
				if strings.HasPrefix(n, name) {
					return true
				}
			}
		}
		return false
	}
	table := func(p recorded) string {
		if p.deleted {
			return "deleted_app_points"
		}
		return "backup_runs"
	}

	// Points listed again under the name they had: offered again.
	for _, p := range marked {
		if !has(p.name) {
			continue
		}
		if _, err := s.d.Pool.Exec(ctx, `update backup_runs set snapshot_id = gone_snapshot_id, gone_snapshot_id = '', reason = ''
			where workspace_id = $1 and storage_id = $2 and id = $3 and snapshot_id = '' and gone_snapshot_id = $4 and reason = $5`,
			ws, storage, p.id, p.name, goneReason); err != nil {
			return err
		}
		s.d.logf("backups: restore point %s of storage %s is there again and is offered again", p.name, storage)
	}

	var missing []recorded
	present := 0
	for _, p := range points {
		if has(p.name) {
			present++
			continue
		}
		if names := byRun[p.id.String()]; len(names) > 0 {
			present++
			if len(names) == 1 {
				// Renamed by a tag change whose answer was lost: the run
				// takes the point's new name, so it can be restored.
				if _, err := s.d.Pool.Exec(ctx, `update `+table(p)+` set snapshot_id = $5
					where workspace_id = $1 and storage_id = $2 and id = $3 and snapshot_id = $4`, ws, storage, p.id, p.name, names[0]); err != nil {
					return err
				}
			}
			continue
		}
		missing = append(missing, p)
	}
	if len(missing) == 0 {
		return nil
	}
	if present == 0 {
		// Not one recorded point is there: more likely another repository
		// than all of them gone. Nothing changes.
		s.d.logf("backups: storage %s lists none of its %d recorded restore points; nothing was marked", storage, len(points))
		return nil
	}
	for _, p := range missing {
		if p.deleted {
			_, err = s.d.Pool.Exec(ctx, `delete from deleted_app_points where workspace_id = $1 and storage_id = $2 and id = $3 and snapshot_id = $4`,
				ws, storage, p.id, p.name)
		} else {
			_, err = s.d.Pool.Exec(ctx, `update backup_runs set gone_snapshot_id = snapshot_id, snapshot_id = '', reason = $5
				where workspace_id = $1 and storage_id = $2 and id = $3 and snapshot_id = $4`, ws, storage, p.id, p.name, goneReason)
		}
		if err != nil {
			return err
		}
	}
	s.d.logf("backups: %d restore points recorded for storage %s are no longer in it and are no longer offered", len(missing), storage)
	return nil
}

// recordedPoints are the workspace's restore points recorded for a storage
// that ended before cutoff and were made where the storage points now: its
// runs' and its deleted apps'. A point whose run was queued before the
// storage last moved (or within a minute of it), or is not known, may be in
// the old place and is left out.
func (s *Scheduler) recordedPoints(ctx context.Context, ws, storage uuid.UUID, cutoff time.Time) ([]recorded, error) {
	rows, err := s.d.Pool.Query(ctx, `with st as (select located_at from backup_storages where id = $2)
		select r.id, r.snapshot_id, false from backup_runs r, st
			where r.workspace_id = $1 and r.storage_id = $2 and r.service_id is not null and r.status = 'succeeded' and r.snapshot_id <> ''
			and r.finished_at < $3 and (st.located_at is null or r.queued_at > st.located_at + interval '1 minute')
		union all
		select p.id, p.snapshot_id, true from deleted_app_points p, st
			where p.workspace_id = $1 and p.storage_id = $2 and p.snapshot_id <> '' and p.finished_at < $3
			and (st.located_at is null or p.queued_at > st.located_at + interval '1 minute')`,
		ws, storage, cutoff)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (recorded, error) {
		var p recorded
		return p, r.Scan(&p.id, &p.name, &p.deleted)
	})
}

// locatedAt is when the storage last moved, or the zero time.
func (s *Scheduler) locatedAt(ctx context.Context, storage uuid.UUID) (time.Time, error) {
	var at *time.Time
	if err := s.d.Pool.QueryRow(ctx, `select located_at from backup_storages where id = $1`, storage).Scan(&at); err != nil {
		return time.Time{}, err
	}
	if at == nil {
		return time.Time{}, nil
	}
	return *at, nil
}

// markedPoints are the storage's runs the reconcile marked gone, by the
// name they had.
func (s *Scheduler) markedPoints(ctx context.Context, ws, storage uuid.UUID) ([]recorded, error) {
	rows, err := s.d.Pool.Query(ctx, `select id, gone_snapshot_id from backup_runs
		where workspace_id = $1 and storage_id = $2 and snapshot_id = '' and gone_snapshot_id <> '' and reason = $3`, ws, storage, goneReason)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (recorded, error) {
		var p recorded
		return p, r.Scan(&p.id, &p.name)
	})
}

// errString is a helper's message as an error.
type errString string

func (e errString) Error() string { return string(e) }
