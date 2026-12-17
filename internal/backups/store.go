// Package backups keeps each service's database, volumes and settings safe
// (docs/superpowers/specs/2026-11-17-phase-4-backups-design.md): where backups
// go (storages), when they run and how many points are kept (policies), what
// each service backs up (attachments), and every run. The helpers do the work
// with restic; the control server orchestrates and never holds the key.
package backups

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

// Parts a backup can hold.
const (
	PartDatabase = "database"
	PartVolumes  = "volumes"
	PartSettings = "settings"
)

// Run states.
const (
	RunQueued    = "queued"
	RunRunning   = "running"
	RunSucceeded = "succeeded"
	RunFailed    = "failed"
	RunSkipped   = "skipped"
)

// Storage is an S3-compatible bucket backups go to. WorkspaceID is zero for
// the installation's own storage. The sealed secret key never leaves as JSON.
type Storage struct {
	ID           uuid.UUID  `json:"id"`
	WorkspaceID  uuid.UUID  `json:"-"`
	Name         string     `json:"name"`
	Endpoint     string     `json:"endpoint"`
	Bucket       string     `json:"bucket"`
	Region       string     `json:"region"`
	Prefix       string     `json:"prefix"`
	AccessKeyID  string     `json:"accessKeyId"`
	SecretSealed []byte     `json:"-"`
	LimitBytes   *int64     `json:"limitBytes"`
	UsedBytes    int64      `json:"usedBytes"`
	CheckedAt    *time.Time `json:"checkedAt"`
	CheckError   string     `json:"checkError"`
	// CleanupError is why removing old restore points last failed, or "" (#600).
	// It is read here and set only by SetCleanupError, never by SaveStorage.
	CleanupError string `json:"cleanupError"`
	// Damage is what the weekly read-back last found wrong with the stored
	// data, or "" (#601); VerifiedAt is when it last ran. Set by the
	// scheduler only, never by SaveStorage.
	Damage     string     `json:"damage"`
	VerifiedAt *time.Time `json:"verifiedAt"`
	// ExpiryState is what the last test found about the bucket's expiry
	// rules: "" (not read yet), "none", "rules" (one would delete what
	// Stackstead keeps) or "unchecked" (the provider could not say).
	// ExpiryNote is the sentence for the last two (#777).
	ExpiryState string `json:"expiryState"`
	ExpiryNote  string `json:"expiryNote"`
}

// Policy says when to back up, how many points to keep, and where.
type Policy struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"-"`
	Name        string    `json:"name"`
	Every       string    `json:"every"` // "hour", "day", "week" or "month"
	Hours       int       `json:"hours"` // every N hours, for "hour"
	At          string    `json:"at"`    // "HH:MM" UTC, for "day", "week" and "month"
	At2         string    `json:"at2"`   // the second time of a twice-a-day plan, or ""
	// Days are weekdays, 0 Sunday to 6 Saturday: those a daily plan runs on
	// (none is every day), or the one a weekly plan runs on.
	Days []int `json:"days"`
	// MonthDay is the day a monthly plan runs on, 1 to 28, or -1 for the
	// last day of the month.
	MonthDay    int         `json:"monthDay"`
	KeepHourly  int         `json:"keepHourly"`
	KeepDaily   int         `json:"keepDaily"`
	KeepWeekly  int         `json:"keepWeekly"`
	KeepMonthly int         `json:"keepMonthly"`
	StorageIDs  []uuid.UUID `json:"storageIds"`
	IsDefault   bool        `json:"isDefault"`
}

// Attachment is the policy a service follows and the parts it backs up.
type Attachment struct {
	ServiceID uuid.UUID `json:"serviceId"`
	PolicyID  uuid.UUID `json:"policyId"`
	Parts     []string  `json:"parts"`
}

// Run is one backup of one part of one service to one storage. ServiceID and
// WorkspaceID are zero for the platform's own backup.
type Run struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"-"`
	ServiceID   uuid.UUID `json:"serviceId"`
	StorageID   uuid.UUID `json:"storageId"`
	ServerID    uuid.UUID `json:"serverId"`
	Part        string    `json:"part"`
	Status      string    `json:"status"`
	Reason      string    `json:"reason"`
	SnapshotID  string    `json:"snapshotId"`
	Bytes       int64     `json:"bytes"` // added to the storage: what was new, not the backup's size
	// SourceBytes is the size of what the backup holds (#1947); null for a
	// run from before the helper reported it.
	SourceBytes *int64     `json:"sourceBytes"`
	Kept        bool       `json:"kept"`
	Trigger     string     `json:"trigger"` // schedule, manual or undo
	SQLite      bool       `json:"sqlite"`
	QueuedAt    time.Time  `json:"queuedAt"`
	StartedAt   *time.Time `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt"`
}

// RunFilter narrows Runs.
type RunFilter struct {
	ServiceID *uuid.UUID
	Status    string
	Limit     int
}

// ErrNotFound is a storage, policy, run or restore that is not in the
// workspace. The API answers it as "not found".
var ErrNotFound = projects.ErrNotFound

// canSee refuses (as not found) a project the caller is not in.
func canSee(ctx context.Context, q db.Querier, c actions.Call, project uuid.UUID) error {
	return projects.Can(ctx, q, c.Actor, c.WorkspaceID, project)
}

// nullable is nil for the zero UUID.
func nullable(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func newID(id *uuid.UUID) {
	if *id == uuid.Nil {
		*id = uuid.Must(uuid.NewV7())
	}
}

const storageCols = `id, coalesce(workspace_id, '00000000-0000-0000-0000-000000000000'), name, endpoint, bucket, region, prefix,
	access_key_id, secret_sealed, limit_bytes, used_bytes, checked_at, check_error, cleanup_error, damage, verified_at, expiry_state, expiry_note`

func scanStorage(r pgx.Row) (Storage, error) {
	var s Storage
	err := r.Scan(&s.ID, &s.WorkspaceID, &s.Name, &s.Endpoint, &s.Bucket, &s.Region, &s.Prefix, &s.AccessKeyID,
		&s.SecretSealed, &s.LimitBytes, &s.UsedBytes, &s.CheckedAt, &s.CheckError, &s.CleanupError, &s.Damage, &s.VerifiedAt, &s.ExpiryState, &s.ExpiryNote)
	return s, err
}

// Storages lists a workspace's storages by name.
func Storages(ctx context.Context, q db.Querier, ws uuid.UUID) ([]Storage, error) {
	rows, err := q.Query(ctx, `select `+storageCols+` from backup_storages where workspace_id = $1 order by lower(name)`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Storage, error) { return scanStorage(r) })
}

// GetStorage returns one of a workspace's storages, or ErrNotFound.
func GetStorage(ctx context.Context, q db.Querier, ws, id uuid.UUID) (Storage, error) {
	s, err := scanStorage(q.QueryRow(ctx, `select `+storageCols+` from backup_storages
		where id = $2 and workspace_id is not distinct from $1`, nullable(ws), id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Storage{}, ErrNotFound
	}
	return s, err
}

// SaveStorage inserts or updates a storage, giving it an ID when new.
func SaveStorage(ctx context.Context, q db.Querier, s *Storage) error {
	newID(&s.ID)
	_, err := q.Exec(ctx, `insert into backup_storages (id, workspace_id, name, endpoint, bucket, region, prefix,
			access_key_id, secret_sealed, limit_bytes, used_bytes, checked_at, check_error, expiry_state, expiry_note)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		on conflict (id) do update set name = $3, endpoint = $4, bucket = $5, region = $6, prefix = $7,
			access_key_id = $8, secret_sealed = $9, limit_bytes = $10, used_bytes = $11, checked_at = $12, check_error = $13, expiry_state = $14, expiry_note = $15`,
		s.ID, nullable(s.WorkspaceID), s.Name, s.Endpoint, s.Bucket, s.Region, s.Prefix, s.AccessKeyID, s.SecretSealed,
		s.LimitBytes, s.UsedBytes, s.CheckedAt, s.CheckError, s.ExpiryState, s.ExpiryNote)
	return err
}

// SetCleanupError records why removing a storage's old restore points
// failed, or clears it with "" when a clean-up worked (#600).
func SetCleanupError(ctx context.Context, q db.Querier, storage uuid.UUID, why string) error {
	_, err := q.Exec(ctx, `update backup_storages set cleanup_error = $2 where id = $1`, storage, why)
	return err
}

const policyCols = `p.id, p.workspace_id, p.name, p.every, p.hours, p.at, p.at2, p.days, p.month_day, p.keep_hourly, p.keep_daily, p.keep_weekly, p.keep_monthly,
	p.is_default, coalesce((select array_agg(storage_id order by storage_id) from backup_policy_storages where policy_id = p.id), '{}')`

func scanPolicy(r pgx.Row) (Policy, error) {
	var p Policy
	err := r.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Every, &p.Hours, &p.At, &p.At2, &p.Days, &p.MonthDay, &p.KeepHourly, &p.KeepDaily, &p.KeepWeekly,
		&p.KeepMonthly, &p.IsDefault, &p.StorageIDs)
	if p.Days == nil {
		p.Days = []int{} // every day reads [], not null
	}
	return p, err
}

// Policies lists a workspace's policies, the default first.
func Policies(ctx context.Context, q db.Querier, ws uuid.UUID) ([]Policy, error) {
	rows, err := q.Query(ctx, `select `+policyCols+` from backup_policies p where p.workspace_id = $1
		order by p.is_default desc, lower(p.name)`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Policy, error) { return scanPolicy(r) })
}

// GetPolicy returns one of a workspace's policies, or ErrNotFound.
func GetPolicy(ctx context.Context, q db.Querier, ws, id uuid.UUID) (Policy, error) {
	p, err := scanPolicy(q.QueryRow(ctx, `select `+policyCols+` from backup_policies p where p.workspace_id = $1 and p.id = $2`, ws, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Policy{}, ErrNotFound
	}
	return p, err
}

// SavePolicy inserts or updates a policy and replaces its storages.
func SavePolicy(ctx context.Context, q db.Querier, p *Policy) error {
	newID(&p.ID)
	if p.Hours == 0 {
		p.Hours = 1
	}
	if p.Days == nil {
		p.Days = []int{}
	}
	if _, err := q.Exec(ctx, `insert into backup_policies (id, workspace_id, name, every, at, keep_hourly, keep_daily,
			keep_weekly, keep_monthly, is_default, hours, at2, days, month_day)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		on conflict (id) do update set name = $3, every = $4, at = $5, keep_hourly = $6, keep_daily = $7,
			keep_weekly = $8, keep_monthly = $9, is_default = $10, hours = $11, at2 = $12, days = $13, month_day = $14`,
		p.ID, p.WorkspaceID, p.Name, p.Every, p.At, p.KeepHourly, p.KeepDaily, p.KeepWeekly, p.KeepMonthly, p.IsDefault,
		p.Hours, p.At2, p.Days, p.MonthDay); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `delete from backup_policy_storages where policy_id = $1`, p.ID); err != nil {
		return err
	}
	for _, s := range p.StorageIDs {
		if _, err := q.Exec(ctx, `insert into backup_policy_storages (policy_id, storage_id) values ($1, $2)`, p.ID, s); err != nil {
			return err
		}
	}
	return nil
}

// Attach makes a service follow a policy with the given parts.
func Attach(ctx context.Context, q db.Querier, a Attachment) error {
	_, err := q.Exec(ctx, `insert into service_backup (service_id, policy_id, parts) values ($1, $2, $3)
		on conflict (service_id) do update set policy_id = $2, parts = $3`, a.ServiceID, a.PolicyID, a.Parts)
	return err
}

// Detach stops a service's backups.
func Detach(ctx context.Context, q db.Querier, serviceID uuid.UUID) error {
	_, err := q.Exec(ctx, `delete from service_backup where service_id = $1`, serviceID)
	return err
}

// AttachmentOf returns a service's attachment, or nil when it has none.
func AttachmentOf(ctx context.Context, q db.Querier, serviceID uuid.UUID) (*Attachment, error) {
	var a Attachment
	err := q.QueryRow(ctx, `select service_id, policy_id, parts from service_backup where service_id = $1`, serviceID).
		Scan(&a.ServiceID, &a.PolicyID, &a.Parts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// QueueRun records a queued run. created is false, and nothing changes, when
// the same service, storage and part already has a run queued or running.
func QueueRun(ctx context.Context, q db.Querier, r *Run) (created bool, err error) {
	newID(&r.ID)
	if r.Status == "" {
		r.Status = RunQueued
	}
	if r.Trigger == "" {
		r.Trigger = "schedule"
	}
	var queuedAt *time.Time
	if !r.QueuedAt.IsZero() {
		queuedAt = &r.QueuedAt
	}
	tag, err := q.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, trigger, queued_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, coalesce($9, now())) on conflict do nothing`,
		r.ID, nullable(r.WorkspaceID), nullable(r.ServiceID), r.StorageID, nullable(r.ServerID), r.Part, r.Status, r.Trigger, queuedAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

const runCols = `id, coalesce(workspace_id, '00000000-0000-0000-0000-000000000000'), coalesce(service_id, '00000000-0000-0000-0000-000000000000'),
	storage_id, coalesce(server_id, '00000000-0000-0000-0000-000000000000'), part, status, reason, snapshot_id, bytes, kept,
	trigger, sqlite, queued_at, started_at, finished_at, source_bytes`

func scanRun(r pgx.Row) (Run, error) {
	var x Run
	err := r.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.StorageID, &x.ServerID, &x.Part, &x.Status, &x.Reason,
		&x.SnapshotID, &x.Bytes, &x.Kept, &x.Trigger, &x.SQLite, &x.QueuedAt, &x.StartedAt, &x.FinishedAt, &x.SourceBytes)
	return x, err
}

// Runs lists a workspace's runs, newest first.
func Runs(ctx context.Context, q db.Querier, ws uuid.UUID, f RunFilter) ([]Run, error) {
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := q.Query(ctx, `select `+runCols+` from backup_runs where workspace_id = $1
		and ($2::uuid is null or service_id = $2) and ($3 = '' or status = $3)
		order by queued_at desc, id desc limit $4`, ws, f.ServiceID, f.Status, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Run, error) { return scanRun(r) })
}

// FinishRun records how a run ended, now.
func FinishRun(ctx context.Context, q db.Querier, id uuid.UUID, status, reason, snapshot string, bytes int64) error {
	return FinishRunAt(ctx, q, id, status, reason, snapshot, bytes, time.Now())
}

// FinishBackupAt records a run that succeeded, at a given time, with the
// volumes a volumes backup copied (nil keeps what is recorded), in one
// statement: an app deleted right after it keeps them too (#1179).
func FinishBackupAt(ctx context.Context, q db.Querier, id uuid.UUID, snapshot string, bytes int64, volumes []string, at time.Time) error {
	_, err := q.Exec(ctx, `update backup_runs set status = 'succeeded', reason = '', snapshot_id = $2, bytes = $3,
		volumes = coalesce($4, volumes), finished_at = $5, started_at = coalesce(started_at, $5)
		where id = $1 and status in ('queued', 'running')`, id, snapshot, bytes, volumes, at)
	return err
}

// FinishRunAt records how a run ended, at a given time.
func FinishRunAt(ctx context.Context, q db.Querier, id uuid.UUID, status, reason, snapshot string, bytes int64, at time.Time) error {
	// A run given up (its server dropped) keeps what was recorded.
	_, err := q.Exec(ctx, `update backup_runs set status = $2, reason = $3, snapshot_id = $4, bytes = $5,
		finished_at = $6, started_at = coalesce(started_at, $6) where id = $1 and status in ('queued', 'running')`,
		id, status, reason, snapshot, bytes, at)
	return err
}

// SetSourceBytes records the size of what a run's backup read, for a move's
// disk check (#1395 item 3). 0 is a helper before 1.11.2, which did not say:
// nothing is written.
func SetSourceBytes(ctx context.Context, q db.Querier, id uuid.UUID, n int64) error {
	if n <= 0 {
		return nil
	}
	_, err := q.Exec(ctx, `update backup_runs set source_bytes = $2 where id = $1`, id, n)
	return err
}
