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
	"errors"
	"fmt"
	"slices"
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
			err := s.reconcileStorage(ctx, d.ws, d.storage, now)
			s.recMu.Lock()
			defer s.recMu.Unlock()
			if err == nil {
				delete(s.recSaid, d.storage)
				return
			}
			// The same trouble is said once, then retried quietly (#1232).
			if said := err.Error(); s.recSaid[d.storage] != said {
				s.recSaid[d.storage] = said
				if errors.Is(err, errTooOld) {
					s.d.logf("backups: skipped checking the restore points of storage %s: %v", d.storage, err)
				} else {
					s.d.logf("backups: restore points of storage %s were not checked against it: %v", d.storage, err)
				}
			}
			if !errors.Is(err, errTooOld) {
				s.recNext[d.storage] = now.Add(reconcileRetry)
			}
		}()
	}
	return nil
}

// listBatch is how many points one listing job asks about. The helper's
// answer names only these (missing or renamed, under 200 bytes each), so it
// stays far under the control server's read limit however many points the
// repository holds (#1223).
const defaultListBatch = 5000

var listBatch = defaultListBatch

// reconcileStorage lists the storage's restore points and marks the
// recorded ones it no longer holds. The records are read before the
// listing starts, and each is changed only while it still has the name
// read, so a point made or renamed during the listing is never judged by
// it. A point is found by its name, or by its run's tag under a new name
// (a keep whose answer was lost). A point marked gone keeps its name and
// is offered again when a later listing shows it. The points are asked
// about in batches; if any batch fails, nothing changes.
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
	all := append(slices.Clone(points), marked...)
	missing := map[string]bool{}
	renamed := map[string]string{}
	for start := 0; start < len(all); start += listBatch {
		batch := all[start:min(start+listBatch, len(all))]
		check := make([]proto.PointCheck, len(batch))
		for i, p := range batch {
			check[i] = proto.PointCheck{Name: p.name, Run: p.id.String()}
			if i+start >= len(points) {
				// A point marked gone comes back only under its own name.
				check[i].Run = ""
			}
		}
		j, server, err := s.storageJob(ctx, ws, storage, &proto.BackupJob{Check: check})
		if err != nil {
			return err
		}
		j.Kind = proto.JobBackupList
		res, err := s.d.Jobs.RunJob(ctx, server, j, nil)
		if err != nil {
			return err
		}
		if !res.OK {
			if strings.Contains(res.Message, "does not know the step") {
				return fmt.Errorf("%w (server %s)", errTooOld, server)
			}
			return errString(res.Message)
		}
		if res.Backup == nil || !res.Backup.Listed || !res.Backup.Checked {
			// It lists everything, or not at all, without answering for the
			// points asked about: nothing to judge by.
			return fmt.Errorf("%w (server %s)", errTooOld, server)
		}
		if res.Backup.Total == 0 {
			// A listing that held no point at all is more likely wrong than
			// the storage empty: nothing changes, for any batch.
			s.d.logf("backups: storage %s listed no restore points at all; nothing was marked", storage)
			return nil
		}
		for _, n := range res.Backup.Missing {
			missing[n] = true
		}
		for n, to := range res.Backup.Renamed {
			if snapshotName.MatchString(to) {
				renamed[n] = to
			}
		}
	}
	if after, err := s.locatedAt(ctx, storage); err != nil {
		return err
	} else if !after.Equal(located) {
		// Moved while being listed: the listing may be of the new place.
		return errString("the storage moved while it was being listed")
	}

	// Points marked gone that are there again: offered again.
	for _, p := range marked {
		if missing[p.name] {
			continue
		}
		name := p.name
		if p.deleted {
			_, err = s.d.Pool.Exec(ctx, `update deleted_app_points set snapshot_id = $5, gone_snapshot_id = ''
				where workspace_id = $1 and storage_id = $2 and id = $3 and snapshot_id = '' and gone_snapshot_id = $4`, ws, storage, p.id, p.name, name)
		} else {
			_, err = s.d.Pool.Exec(ctx, `update backup_runs set snapshot_id = $5, gone_snapshot_id = '', reason = `+earlierReasonAt(6)+`
				where workspace_id = $1 and storage_id = $2 and id = $3 and snapshot_id = '' and gone_snapshot_id = $4 and `+markedReasonAt(6),
				ws, storage, p.id, p.name, name, goneReason)
		}
		if err != nil {
			return err
		}
		s.d.logf("backups: restore point %s of storage %s is there again and is offered again", name, storage)
	}

	var gone []recorded
	present := 0
	for _, p := range points {
		if missing[p.name] {
			gone = append(gone, p)
			continue
		}
		present++
		if to, ok := renamed[p.name]; ok {
			// Renamed by a tag change whose answer was lost: the record
			// takes the point's new name, so it can be restored.
			if _, err := s.d.Pool.Exec(ctx, `update `+table(p)+` set snapshot_id = $5
				where workspace_id = $1 and storage_id = $2 and id = $3 and snapshot_id = $4`, ws, storage, p.id, p.name, to); err != nil {
				return err
			}
		}
	}
	if len(gone) == 0 {
		return nil
	}
	if present == 0 {
		// Not one recorded point is there: more likely another repository
		// than all of them gone. Nothing changes.
		s.d.logf("backups: storage %s lists none of its %d recorded restore points; nothing was marked", storage, len(points))
		return nil
	}
	for _, p := range gone {
		if p.deleted {
			_, err = s.d.Pool.Exec(ctx, `update deleted_app_points set gone_snapshot_id = snapshot_id, snapshot_id = ''
				where workspace_id = $1 and storage_id = $2 and id = $3 and snapshot_id = $4`, ws, storage, p.id, p.name)
		} else {
			// The run's earlier reason (a warning about what it copied) stays
			// after the gone reason, and is its reason again if the point
			// comes back (#1232).
			_, err = s.d.Pool.Exec(ctx, `update backup_runs set gone_snapshot_id = snapshot_id, snapshot_id = '',
				reason = $5 || case when reason <> '' then ' ' || reason else '' end
				where workspace_id = $1 and storage_id = $2 and id = $3 and snapshot_id = $4`, ws, storage, p.id, p.name, goneReason)
		}
		if err != nil {
			return err
		}
	}
	s.d.logf("backups: %d restore points recorded for storage %s are no longer in it and are no longer offered", len(gone), storage)
	return nil
}

// table is where a recorded point is kept.
func table(p recorded) string {
	if p.deleted {
		return "deleted_app_points"
	}
	return "backup_runs"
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

// markedPoints are the storage's points the reconcile marked gone, by the
// name they had: its runs' and its deleted apps'.
func (s *Scheduler) markedPoints(ctx context.Context, ws, storage uuid.UUID) ([]recorded, error) {
	rows, err := s.d.Pool.Query(ctx, `select id, gone_snapshot_id, false from backup_runs
			where workspace_id = $1 and storage_id = $2 and snapshot_id = '' and gone_snapshot_id <> '' and `+markedReasonAt(3)+`
		union all
		select id, gone_snapshot_id, true from deleted_app_points
			where workspace_id = $1 and storage_id = $2 and snapshot_id = '' and gone_snapshot_id <> ''`, ws, storage, goneReason)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (recorded, error) {
		var p recorded
		return p, r.Scan(&p.id, &p.name, &p.deleted)
	})
}

// markedReasonAt is the SQL test that a run's reason is the gone reason
// (passed as $n), alone or before the run's earlier reason.
func markedReasonAt(n int) string {
	return fmt.Sprintf("(reason = $%d or starts_with(reason, $%d || ' '))", n, n)
}

// earlierReasonAt is the run's reason with the gone reason ($n) taken off.
func earlierReasonAt(n int) string {
	return fmt.Sprintf("case when reason = $%d then '' when starts_with(reason, $%d || ' ') then substr(reason, length($%d) + 2) else reason end", n, n, n)
}

// errTooOld is a helper too old to check restore points against the
// storage: skipped until it is updated.
var errTooOld = errors.New("the helper is too old to check restore points against the storage; they are checked once it is updated")

// errString is a helper's message as an error.
type errString string

func (e errString) Error() string { return string(e) }
