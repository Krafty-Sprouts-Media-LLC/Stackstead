package backups

// "Back up now" and keeping a restore point for good. SavedOf reads what a
// succeeded run counted (Phase 8 rest), so a restore test can compare.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func registerRunActions(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "backup.run", Risk: actions.RiskSafe, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID `json:"serviceId"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			name, _, err := serviceOf(ctx, tx, c, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := moves.Refuse(ctx, tx, "Backups wait until the move ends.", in.ServiceID); err != nil {
				return actions.Result{}, err
			}
			s := &Scheduler{d: d}
			list, err := s.attachments(ctx, &c.WorkspaceID, &in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if len(list) == 0 {
				return actions.Result{}, actions.Invalid(name + " follows no backup policy. Choose one first.")
			}
			if list[0].stopped {
				return actions.Result{}, actions.Invalid(name + " is stopped, so there is nothing running to copy, and its data cannot change until it starts. Start it again on its Settings to back it up.")
			}
			// One Back up now at a time (#1095): while any part of the service
			// is queued or being copied, a second press starts nothing, even
			// for the parts that already finished.
			var busy bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from backup_runs where service_id = $1
				and status in ('queued', 'running') and trigger <> 'undo')`, in.ServiceID).Scan(&busy); err != nil {
				return actions.Result{}, err
			}
			if busy {
				return actions.Result{Output: map[string]any{"alreadyQueued": true, "queued": 0}}, nil
			}
			n := 0
			for _, part := range list[0].wanted() {
				for _, st := range list[0].policy.StorageIDs {
					r := Run{WorkspaceID: c.WorkspaceID, ServiceID: in.ServiceID, StorageID: st, ServerID: list[0].server,
						Part: part, Trigger: "manual", QueuedAt: d.now()}
					created, err := QueueRun(ctx, tx, &r)
					if err != nil {
						return actions.Result{}, err
					}
					if created {
						n++
					}
				}
			}
			if n == 0 {
				return actions.Result{Output: map[string]any{"alreadyQueued": true, "queued": 0}}, nil
			}
			if d.kick != nil {
				defer d.kick()
			}
			return actions.Result{Output: map[string]any{"queued": n},
				Activity: activity.Entry{Summary: "Started a backup of " + name, TargetKind: "service", TargetID: in.ServiceID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "backup.keep", Risk: actions.RiskSafe, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				RunID uuid.UUID `json:"runId"`
				Keep  bool      `json:"keep"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var r Run
			err := tx.QueryRow(ctx, `select `+runCols+` from backup_runs where workspace_id = $1 and id = $2`, c.WorkspaceID, in.RunID).
				Scan(&r.ID, &r.WorkspaceID, &r.ServiceID, &r.StorageID, &r.ServerID, &r.Part, &r.Status, &r.Reason, &r.SnapshotID,
					&r.Bytes, &r.Kept, &r.Trigger, &r.SQLite, &r.QueuedAt, &r.StartedAt, &r.FinishedAt, &r.SourceBytes)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			name, _, err := serviceOf(ctx, tx, c, r.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if r.Status != RunSucceeded || r.SnapshotID == "" {
				return actions.Result{}, actions.Invalid("Only a backup that succeeded and still exists can be kept.")
			}
			// By its run tag: tagging gives the point a new name, read back below.
			b := &proto.BackupJob{Tags: []string{"run:" + r.ID.String()}}
			if in.Keep {
				b.TagAdd = []string{"keep"}
			} else {
				b.TagRemove = []string{"keep"}
			}
			j, server, err := (&Scheduler{d: d}).storageJob(ctx, c.WorkspaceID, r.StorageID, b)
			if err != nil {
				return actions.Result{}, actions.Invalid(sentence(err))
			}
			j.Kind = proto.JobBackupTag
			res, err := d.Jobs.RunJob(ctx, server, j, nil)
			if err != nil {
				return actions.Result{}, actions.Invalid("Could not reach the server: " + err.Error())
			}
			if !res.OK {
				return actions.Result{}, actions.Invalid(res.Message)
			}
			snap := r.SnapshotID
			if res.Backup != nil && snapshotName.MatchString(res.Backup.SnapshotIDs["tagged"]) {
				snap = res.Backup.SnapshotIDs["tagged"]
			}
			if _, err := tx.Exec(ctx, `update backup_runs set kept = $2, snapshot_id = $3, gone_snapshot_id = '',
				reason = `+earlierReasonAt(4)+` where id = $1`, r.ID, in.Keep, snap, goneReason); err != nil {
				return actions.Result{}, err
			}
			when := r.QueuedAt.UTC().Format("2 Jan 15:04 UTC")
			summary := fmt.Sprintf("Kept the %s backup of %s from %s for good", r.Part, name, when)
			if !in.Keep {
				summary = fmt.Sprintf("The %s backup of %s from %s follows its policy again", r.Part, name, when)
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: summary, TargetKind: "service", TargetID: r.ServiceID.String()}}, nil
		},
	})
}

// RunView is a run with the names people read.
type RunView struct {
	Run
	Service string `json:"service"`
	Storage string `json:"storage"`
}

// RunsFor lists the runs of services the actor may see, newest first.
func RunsFor(ctx context.Context, q db.Querier, ws uuid.UUID, actor actions.Actor, f RunFilter) ([]RunView, error) {
	list, err := projects.List(ctx, q, actor, ws)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(list))
	for i, p := range list {
		ids[i] = p.ID
	}
	all, _, err := projects.Visible(ctx, q, actor, ws)
	if err != nil {
		return nil, err
	}
	names, err := VisibleNames(ctx, q, ws, all, ids)
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := q.Query(ctx, `select `+runColsR+`, s.name, st.name
		from backup_runs r join services s on s.id = r.service_id join environments e on e.id = s.environment_id
		join backup_storages st on st.id = r.storage_id
		where r.workspace_id = $1 and e.project_id = any($2) and ($3::uuid is null or r.service_id = $3) and ($4 = '' or r.status = $4)
		order by r.queued_at desc, r.id desc limit $5`, ws, ids, f.ServiceID, f.Status, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (RunView, error) {
		var v RunView
		x := &v.Run
		err := r.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.StorageID, &x.ServerID, &x.Part, &x.Status, &x.Reason,
			&x.SnapshotID, &x.Bytes, &x.Kept, &x.Trigger, &x.SQLite, &x.QueuedAt, &x.StartedAt, &x.FinishedAt, &x.SourceBytes, &v.Service, &v.Storage)
		x.Reason = HideHolder(x.Reason, names)
		return v, err
	})
}

// runColsR is runCols for backup_runs as r.
const runColsR = `r.id, coalesce(r.workspace_id, '00000000-0000-0000-0000-000000000000'), coalesce(r.service_id, '00000000-0000-0000-0000-000000000000'),
	r.storage_id, coalesce(r.server_id, '00000000-0000-0000-0000-000000000000'), r.part, r.status, r.reason, r.snapshot_id, r.bytes, r.kept,
	r.trigger, r.sqlite, r.queued_at, r.started_at, r.finished_at, r.source_bytes`

// SetSaved stores what a succeeded backup counted. which is "tables", "keys"
// or "files"; n may be zero. The other two columns stay null so SavedOf can
// tell a counted empty database from a run that recorded nothing.
func SetSaved(ctx context.Context, q db.Querier, id uuid.UUID, which string, n int64) error {
	var tables, keys, files *int64
	switch which {
	case "tables":
		tables = &n
	case "keys":
		keys = &n
	case "files":
		files = &n
	default:
		return fmt.Errorf("unknown saved count %q", which)
	}
	_, err := q.Exec(ctx, `update backup_runs set saved_tables = $2, saved_keys = $3, saved_files = $4 where id = $1`,
		id, tables, keys, files)
	return err
}

// SetSavedObjects records what a MariaDB or MySQL backup held, per
// database (#96).
func SetSavedObjects(ctx context.Context, q db.Querier, id uuid.UUID, objects []proto.DBObjects) error {
	raw, err := json.Marshal(objects)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `update backup_runs set saved_objects = $2 where id = $1`, id, raw)
	return err
}

// SetSavedRows records what a ClickHouse backup held, per table (#715).
func SetSavedRows(ctx context.Context, q db.Querier, id uuid.UUID, rows []proto.TableRows) error {
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `update backup_runs set saved_rows = $2 where id = $1`, id, raw)
	return err
}

// SavedOf returns what a run recorded it saved. known is false when the run
// left no counts (an older backup, or settings).
func SavedOf(ctx context.Context, q db.Querier, runID uuid.UUID) (proto.BackupSaved, bool, error) {
	var tables, keys, files *int64
	var objects, rows []byte
	err := q.QueryRow(ctx, `select saved_tables, saved_keys, saved_files, saved_objects, saved_rows from backup_runs where id = $1`, runID).
		Scan(&tables, &keys, &files, &objects, &rows)
	if errors.Is(err, pgx.ErrNoRows) {
		return proto.BackupSaved{}, false, ErrNotFound
	}
	if err != nil {
		return proto.BackupSaved{}, false, err
	}
	if tables == nil && keys == nil && files == nil {
		return proto.BackupSaved{}, false, nil
	}
	var s proto.BackupSaved
	if tables != nil {
		s.Tables = *tables
	}
	if keys != nil {
		s.Keys = *keys
	}
	if files != nil {
		s.Files = *files
	}
	if len(objects) > 0 {
		if err := json.Unmarshal(objects, &s.Objects); err != nil {
			return proto.BackupSaved{}, false, err
		}
	}
	if len(rows) > 0 {
		if err := json.Unmarshal(rows, &s.Rows); err != nil {
			return proto.BackupSaved{}, false, err
		}
	}
	return s, true, nil
}

// Night is how a day's scheduled backups ended, each part in each storage
// counted once: by its success when it had one, so a run made up for later is
// no miss, else by its last run (#2244).
type Night struct {
	OK      int `json:"ok"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
	// FinishedAt is when the last of them ended.
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// NightCount is how many nights Nights gives.
const NightCount = 14

// Nights are the last NightCount days' backups of the apps a person sees,
// oldest first; today is when the person's day began. last is the 24 hours
// before now.
func Nights(ctx context.Context, q db.Querier, ws uuid.UUID, actor actions.Actor, today, now time.Time) (nights []Night, last Night, err error) {
	list, err := projects.List(ctx, q, actor, ws)
	if err != nil {
		return nil, last, err
	}
	ids := make([]uuid.UUID, len(list))
	for i, p := range list {
		ids[i] = p.ID
	}
	nights = make([]Night, NightCount)
	rows, err := q.Query(ctx, `with run as (
			select r.service_id, r.storage_id, r.part, r.status, r.finished_at, r.queued_at,
				floor(extract(epoch from r.queued_at - $3::timestamptz) / 86400)::int + $4 as day
			from backup_runs r join services s on s.id = r.service_id join environments e on e.id = s.environment_id
			where r.workspace_id = $1 and e.project_id = any($2) and r.trigger = 'schedule'
				and r.status in ('succeeded', 'failed', 'skipped') and r.queued_at >= least($3::timestamptz - ($4 || ' days')::interval, $5::timestamptz - interval '1 day')),
		ended as (
			(select distinct on (day, service_id, storage_id, part) day, status, finished_at from run
				order by day, service_id, storage_id, part, (status = 'succeeded') desc, queued_at desc)
			union all
			(select distinct on (service_id, storage_id, part) -1, status, finished_at from run where queued_at > $5::timestamptz - interval '1 day'
				order by service_id, storage_id, part, (status = 'succeeded') desc, queued_at desc))
		select day, status::text, count(*), max(finished_at) from ended where day between -1 and $4 group by 1, 2`,
		ws, ids, today, NightCount-1, now)
	if err != nil {
		return nil, last, err
	}
	defer rows.Close()
	for rows.Next() {
		var day, n int
		var status string
		var at *time.Time
		if err := rows.Scan(&day, &status, &n, &at); err != nil {
			return nil, last, err
		}
		x := &last
		if day >= 0 {
			x = &nights[day]
		}
		switch status {
		case RunSucceeded:
			x.OK += n
		case RunFailed:
			x.Failed += n
		case RunSkipped:
			x.Skipped += n
		}
		if at != nil && (x.FinishedAt == nil || at.After(*x.FinishedAt)) {
			x.FinishedAt = at
		}
	}
	return nights, last, rows.Err()
}
