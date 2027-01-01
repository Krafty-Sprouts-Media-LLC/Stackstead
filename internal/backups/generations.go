package backups

// Generations and base backups (Phase 9 point-in-time, task 2; design 5.1
// and 5.4). A generation is one stretch of a database's changes sent to one
// place: one timeline, one storage, one prefix. Every minute the scheduler
// matches each database's open generation to what it runs:
//
//   - a database that starts keeping every change gets its first
//     generation, whose base backup waits for the night;
//   - a new timeline (a restore swapped in, Undo, an upgrade's switch or
//     Back) or a new storage ends the generation and starts the next one,
//     with a base backup at once;
//   - a database no policy covers, one that stopped keeping its changes,
//     and one that was removed end theirs.
//
// Base backups run on the database's server in the helper's backup slot,
// one at a time per server and never beside a backup run: at once for a new
// generation, then nightly after the policy's backups. A generation that
// ended over 7 days ago is removed from its storage.

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// How long going back reaches, and how long the place an old timeline
// spooled to is still sent after its generation ended.
const (
	PITRWindow   = 7 * 24 * time.Hour
	drainOldFor  = time.Hour
	baseRetryGap = time.Hour
)

// baseRetryAfter is how long after its last try a generation whose base
// backups have failed fails times is tried again: an hour, then twice as
// long each time up to 8 hours, so a base backup that keeps failing does not
// hold the server's one backup slot most of the day (#1950).
func baseRetryAfter(fails int) time.Duration {
	gap := baseRetryGap
	for i := 1; i < fails && gap < 8*time.Hour; i++ {
		gap *= 2
	}
	return min(gap, 8*time.Hour)
}

// Why a generation started or ended.
const (
	GenStartOn       = "on"       // the database started keeping every change
	GenStartTimeline = "timeline" // a restore, Undo or an upgrade gave it new data
	GenStartStorage  = "storage"  // its policy's first storage changed
	GenStartResumed  = "resumed"  // it keeps its changes again after a stop
	GenEndOff        = "off"
	GenEndNoPolicy   = "no-policy"
	GenEndRemoved    = "removed"
)

// baseName is WAL-G's name for a base backup.
var baseName = regexp.MustCompile(`^base_[0-9A-F]{24}(_D_[0-9A-F]{24})?$`)

// Generation is one stretch of a database's changes in one place.
type Generation struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	ServiceID   uuid.UUID
	StorageID   uuid.UUID
	Timeline    string
	Prefix      string
	StartReason string
	StartedAt   time.Time
	EndedAt     *time.Time
	EndReason   string
	RemovedAt   *time.Time
}

// BaseBackup is one base backup of a generation.
type BaseBackup struct {
	ID           uuid.UUID
	GenerationID uuid.UUID
	ServerID     *uuid.UUID
	Trigger      string // now or nightly
	Status       string // queued, running, succeeded, failed or skipped
	Reason       string
	Name         string
	Bytes        int64
	QueuedAt     time.Time
	StartedAt    *time.Time
	FinishedAt   *time.Time
}

const genCols = `id, workspace_id, service_id, storage_id, timeline, prefix, start_reason, started_at, ended_at, coalesce(end_reason, ''), removed_at`

func scanGen(r pgx.Row) (Generation, error) {
	var g Generation
	err := r.Scan(&g.ID, &g.WorkspaceID, &g.ServiceID, &g.StorageID, &g.Timeline, &g.Prefix, &g.StartReason, &g.StartedAt, &g.EndedAt, &g.EndReason, &g.RemovedAt)
	return g, err
}

// Generations are a database's generations, newest first.
func Generations(ctx context.Context, q db.Querier, ws, service uuid.UUID) ([]Generation, error) {
	rows, err := q.Query(ctx, `select `+genCols+` from pitr_generations where workspace_id = $1 and service_id = $2
		order by started_at desc, id desc`, ws, service)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Generation, error) { return scanGen(r) })
}

// BaseBackups are a generation's base backups, newest first.
func BaseBackups(ctx context.Context, q db.Querier, ws, generation uuid.UUID) ([]BaseBackup, error) {
	rows, err := q.Query(ctx, `select id, generation_id, server_id, trigger, status, reason, name, bytes, queued_at, started_at, finished_at
		from pitr_base_backups where workspace_id = $1 and generation_id = $2 order by queued_at desc, id desc`, ws, generation)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (BaseBackup, error) {
		var b BaseBackup
		err := r.Scan(&b.ID, &b.GenerationID, &b.ServerID, &b.Trigger, &b.Status, &b.Reason, &b.Name, &b.Bytes, &b.QueuedAt, &b.StartedAt, &b.FinishedAt)
		return b, err
	})
}

// primaryStorage is the storage a database's changes go to: its policy's
// first (lowest id). False when no policy covers it.
func primaryStorage(ctx context.Context, q db.Querier, ws, service uuid.UUID) (uuid.UUID, bool, error) {
	var storage uuid.UUID
	err := q.QueryRow(ctx, `select ps.storage_id from service_backup b
		join backup_policy_storages ps on ps.policy_id = b.policy_id
		join backup_storages st on st.id = ps.storage_id and st.workspace_id = $1
		where b.service_id = $2 order by ps.storage_id limit 1`, ws, service).Scan(&storage)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return storage, err == nil, err
}

// pitrDatabase is a database as the generations see it.
type pitrDatabase struct {
	s      services.Service
	server *uuid.UUID
}

func (d *Deps) pitrDatabases(ctx context.Context) ([]pitrDatabase, error) {
	rows, err := d.Pool.Query(ctx, `select s.id, s.workspace_id, s.name, s.settings, s.live_settings, coalesce(s.live_tag, ''), e.server_id
		from services s join environments e on e.id = s.environment_id
		where s.kind = 'database' and s.restore_of is null order by s.created_at, s.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (pitrDatabase, error) {
		var p pitrDatabase
		var settings, live []byte
		if err := r.Scan(&p.s.ID, &p.s.WorkspaceID, &p.s.Name, &settings, &live, &p.s.LiveTag, &p.server); err != nil {
			return p, err
		}
		p.s.Kind = services.KindDatabase
		p.s.Settings = services.Defaults()
		_ = json.Unmarshal(settings, &p.s.Settings)
		if live != nil {
			ls := services.Defaults()
			_ = json.Unmarshal(live, &ls)
			p.s.LiveSettings = &ls
		}
		return p, nil
	})
}

// syncGenerations matches every database's open generation to what it runs
// and where its policy sends, and tells the servers whose generations
// changed.
func (s *Scheduler) syncGenerations(ctx context.Context, now time.Time) error {
	list, err := s.d.pitrDatabases(ctx)
	if err != nil {
		return err
	}
	push := map[uuid.UUID]bool{}
	for _, p := range list {
		changed, err := s.d.syncGeneration(ctx, p, now)
		if err != nil {
			s.d.logf("backups: the generation of %s: %v", p.s.Name, err)
			continue
		}
		if changed && p.server != nil {
			push[*p.server] = true
		}
	}
	// A removed database's changes stay for their 7 days, then go.
	if _, err := s.d.Pool.Exec(ctx, `update pitr_generations g set ended_at = $1, end_reason = 'removed'
		where ended_at is null and not exists (select 1 from services s where s.id = g.service_id)`, now); err != nil {
		return err
	}
	for server := range push {
		if err := s.d.push(ctx, server); err != nil {
			s.d.logf("backups: %v", err)
		}
	}
	return nil
}

// syncGeneration ends and starts p's generations as needed; true when it
// changed one.
func (d *Deps) syncGeneration(ctx context.Context, p pitrDatabase, now time.Time) (bool, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	open, err := scanGen(tx.QueryRow(ctx, `select `+genCols+` from pitr_generations where service_id = $1 and ended_at is null for update`, p.s.ID))
	hasOpen := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	end := func(reason string) error {
		_, err := tx.Exec(ctx, `update pitr_generations set ended_at = $2, end_reason = $3 where id = $1`, open.ID, now, reason)
		return err
	}
	_, set, _ := databases.Running(p.s)
	on := p.s.LiveTag != "" && databases.ArchiveOn(p.s)
	storage, covered, err := primaryStorage(ctx, tx, p.s.WorkspaceID, p.s.ID)
	if err != nil {
		return false, err
	}
	var reason string
	switch {
	case !on:
		if !hasOpen {
			return false, nil
		}
		if err := end(GenEndOff); err != nil {
			return false, err
		}
	case !covered:
		if !hasOpen {
			return false, nil
		}
		if err := end(GenEndNoPolicy); err != nil {
			return false, err
		}
	case hasOpen && open.Timeline == set.Timeline && open.StorageID == storage:
		return false, nil
	case hasOpen && open.Timeline != set.Timeline:
		reason = GenStartTimeline
	case hasOpen:
		reason = GenStartStorage
	default:
		var before bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from pitr_generations where service_id = $1)`, p.s.ID).Scan(&before); err != nil {
			return false, err
		}
		reason = GenStartOn
		if before {
			reason = GenStartResumed
		}
	}
	if reason != "" {
		if hasOpen {
			if err := end(reason); err != nil {
				return false, err
			}
		}
		if _, err := startGeneration(ctx, tx, p, storage, set.Timeline, reason, now); err != nil {
			return false, err
		}
	}
	return true, tx.Commit(ctx)
}

// prefixKeyGen is proto.KeyGenOf in SQL, for a prefix column.
func prefixKeyGen(col string) string {
	return `coalesce((substring(` + col + ` from '/g([0-9]+)$'))::int, 1)`
}

// startGeneration records a new generation and, unless it is the first
// (whose base backup waits for the night), queues its base backup at once.
func startGeneration(ctx context.Context, tx pgx.Tx, p pitrDatabase, storage uuid.UUID, timeline, reason string, now time.Time) (Generation, error) {
	id := uuid.Must(uuid.NewV7())
	// Written with the key generation backups use now; its prefix says
	// which, so it is always read with that key (#251).
	keyGen, err := KeyGeneration(ctx, tx, p.s.WorkspaceID)
	if err != nil {
		return Generation{}, err
	}
	g := Generation{ID: id, WorkspaceID: p.s.WorkspaceID, ServiceID: p.s.ID, StorageID: storage, Timeline: timeline,
		Prefix: proto.WALPrefixKey(p.s.ID.String(), id.String(), keyGen), StartReason: reason, StartedAt: now}
	if _, err := tx.Exec(ctx, `insert into pitr_generations (id, workspace_id, service_id, storage_id, timeline, prefix, start_reason, started_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8)`, g.ID, g.WorkspaceID, g.ServiceID, g.StorageID, g.Timeline, g.Prefix, g.StartReason, g.StartedAt); err != nil {
		return g, err
	}
	if reason != GenStartOn && p.server != nil {
		if err := queueBase(ctx, tx, g, *p.server, "now", now); err != nil {
			return g, err
		}
	}
	return g, nil
}

// queueBase queues a base backup of g on server, unless one is queued or
// running already.
func queueBase(ctx context.Context, q db.Querier, g Generation, server uuid.UUID, trigger string, now time.Time) error {
	_, err := q.Exec(ctx, `insert into pitr_base_backups (id, workspace_id, service_id, generation_id, server_id, trigger, status, queued_at)
		values ($1, $2, $3, $4, $5, $6, 'queued', $7) on conflict (generation_id) where status in ('queued', 'running') do nothing`,
		uuid.Must(uuid.NewV7()), g.WorkspaceID, g.ServiceID, g.ID, server, trigger, now)
	return err
}

// queueBases queues each open generation's nightly base backup after its
// policy's nightly slot (03:00 for an hourly policy), and tries again,
// hourly, a generation whose base backups so far all failed.
func (s *Scheduler) queueBases(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select `+genColsG+`, e.server_id, p.every, p.at,
			(select max(queued_at) from pitr_base_backups b where b.generation_id = g.id),
			exists (select 1 from pitr_base_backups b where b.generation_id = g.id and b.status in ('queued', 'running', 'succeeded')),
			(select max(finished_at) from pitr_base_backups b where b.generation_id = g.id and b.status in ('failed', 'skipped')),
			(select count(*) from pitr_base_backups b where b.generation_id = g.id and b.status = 'failed')
		from pitr_generations g join services s on s.id = g.service_id join environments e on e.id = s.environment_id
		join service_backup sb on sb.service_id = g.service_id join backup_policies p on p.id = sb.policy_id
		where g.ended_at is null and e.server_id is not null
			and not coalesce((s.live_settings->>'paused')::boolean, false) -- a paused database runs nowhere to back up (#1002)
			and `+moves.NotMovingSQL("s.environment_id")) // nor one a move has locked (#546)
	if err != nil {
		return err
	}
	type due struct {
		g        Generation
		server   uuid.UUID
		trigger  string
		lastBase *time.Time
	}
	var list []due
	for rows.Next() {
		var x due
		var every, at string
		var anyGood bool
		var lastFail *time.Time
		var fails int
		if err := rows.Scan(&x.g.ID, &x.g.WorkspaceID, &x.g.ServiceID, &x.g.StorageID, &x.g.Timeline, &x.g.Prefix, &x.g.StartReason,
			&x.g.StartedAt, &x.g.EndedAt, &x.g.EndReason, &x.g.RemovedAt, &x.server, &every, &at, &x.lastBase, &anyGood, &lastFail, &fails); err != nil {
			rows.Close()
			return err
		}
		if every == "hour" {
			at = defaultPolicyAt
		}
		slot := Policy{Every: "day", At: at}.lastSlot(x.g.ServiceID, now)
		switch {
		case x.g.StartedAt.Before(slot) && (x.lastBase == nil || x.lastBase.Before(slot)):
			x.trigger = "nightly"
		case !anyGood && lastFail != nil && now.Sub(*lastFail) >= baseRetryAfter(fails):
			x.trigger = "now"
		default:
			continue
		}
		list = append(list, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range list {
		if err := queueBase(ctx, s.d.Pool, x.g, x.server, x.trigger, now); err != nil {
			return err
		}
	}
	return nil
}

const genColsG = `g.id, g.workspace_id, g.service_id, g.storage_id, g.timeline, g.prefix, g.start_reason, g.started_at, g.ended_at, coalesce(g.end_reason, ''), g.removed_at`

// skipStaleBases skips base backups that waited too long (over 2 hours for a
// server that is away, busyWait for one that is online: it waits behind every
// backup of the night, #2237), fails ones
// whose server dropped mid-run, and fails ones a previous control server
// left running (restarted is true only then).
func (s *Scheduler) skipStaleBases(ctx context.Context, now time.Time) error {
	// What held the server says why, as for a backup (#1950).
	rows, err := s.d.Pool.Query(ctx, `select distinct server_id from pitr_base_backups where status = 'queued' and queued_at < $1`, now.Add(-staleAfter))
	if err != nil {
		return err
	}
	stale, err := pgx.CollectRows(rows, pgx.RowTo[*uuid.UUID])
	if err != nil {
		return err
	}
	for _, server := range stale {
		cutoff := now.Add(-staleAfter)
		busy := "Skipped: the server was busy or offline for over 2 hours, so this base backup did not start."
		if server != nil {
			away, err := s.awaySince(ctx, *server)
			if err != nil {
				return err
			}
			if s.d.online(*server) || away.After(cutoff) {
				cutoff = now.Add(-busyWait)
				busy = "Skipped: the server was busy with other backups for over 12 hours, so this base backup could not start."
			}
		}
		if server != nil && s.d.online(*server) {
			if held := s.d.heldBy(ctx, *server); held != "" {
				busy = "Skipped: " + held + ", so this base backup could not start."
			}
		}
		if _, err := s.d.Pool.Exec(ctx, `update pitr_base_backups set status = 'skipped', finished_at = $1, reason = $3
			where status = 'queued' and queued_at < $2 and server_id is not distinct from $4`, now, cutoff, busy, server); err != nil {
			return err
		}
	}
	rows, err = s.d.Pool.Query(ctx, `select distinct server_id from pitr_base_backups where status = 'running' and server_id is not null
		and started_at < $1`, now.Add(-droppedAfter))
	if err != nil {
		return err
	}
	servers, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, server := range servers {
		if s.d.online(server) {
			continue
		}
		if _, err := s.d.Pool.Exec(ctx, `update pitr_base_backups set status = 'failed', finished_at = $2,
			reason = 'The server went offline during this base backup, so its result was lost. It is taken again.'
			where status = 'running' and server_id = $1 and started_at < $3`, server, now, now.Add(-droppedAfter)); err != nil {
			return err
		}
	}
	return nil
}

// recoverBases fails base backups a previous control server left running.
func (d *Deps) recoverBases(ctx context.Context) error {
	_, err := d.Pool.Exec(ctx, `update pitr_base_backups set status = 'failed', finished_at = $1,
		reason = 'The control server restarted during this base backup, so its result was lost. It is taken again.'
		where status = 'running'`, d.now())
	return err
}

// baseBusy is SQL true when server r.server_id runs a base backup now.
const baseBusy = `exists (select 1 from pitr_base_backups pb where pb.server_id = r.server_id and pb.status = 'running')`

// baseReady is SQL true when queued base backup b can start: its server
// holds the key its generation is written with; no key change is
// switching its workspace (backups pause then); and, for a generation
// started by a key change, its server has said it sends there, so every
// change the base backup needs is in the new place, under the new key
// (#251: WAL first, then the base).
const baseReady = `exists (select 1 from backup_key_wraps w join pitr_generations pg on pg.id = b.generation_id
		where w.workspace_id = b.workspace_id and w.server_id = b.server_id and w.generation = coalesce((substring(pg.prefix from '/g([0-9]+)$'))::int, 1)
			and (pg.start_reason <> 'key' or pg.reported_at is not null))
	and not exists (select 1 from backup_key_changes kc where kc.workspace_id = b.workspace_id and kc.state = 'switching')`

// startBases starts the oldest queued base backup on each online server
// that runs neither a backup nor a base backup, and has no backup that was
// queued before it: base backups take the same one slot as backups.
func (s *Scheduler) startBases(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select distinct b.server_id from pitr_base_backups b where b.status = 'queued' and b.server_id is not null
		and `+baseReady+`
		and not exists (select 1 from pitr_base_backups y where y.server_id = b.server_id and y.status = 'running')
		and not exists (select 1 from backup_runs x where x.server_id = b.server_id
			and (x.status = 'running' or (x.status = 'queued' and x.queued_at <= b.queued_at)))`)
	if err != nil {
		return err
	}
	servers, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, server := range servers {
		if !s.d.online(server) {
			continue
		}
		var b BaseBackup
		var ws, svc uuid.UUID
		err := s.d.Pool.QueryRow(ctx, `update pitr_base_backups set status = 'running', started_at = $2
			where id = (select id from pitr_base_backups b where server_id = $1 and status = 'queued'
				and `+baseReady+`
				and not exists (select 1 from backup_runs x where x.server_id = b.server_id
					and (x.status = 'running' or (x.status = 'queued' and x.queued_at <= b.queued_at)))
				order by queued_at, id limit 1 for update skip locked)
			returning id, generation_id, workspace_id, service_id, trigger`, server, now).Scan(&b.ID, &b.GenerationID, &ws, &svc, &b.Trigger)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.runBase(context.WithoutCancel(ctx), ws, svc, server, b)
		}()
	}
	return nil
}

// baseJob builds the helper job for a base backup of generation g.
func (d *Deps) baseJob(ctx context.Context, ws, svc, server, generation uuid.UUID) (proto.Job, error) {
	g, err := scanGen(d.Pool.QueryRow(ctx, `select `+genCols+` from pitr_generations where workspace_id = $1 and id = $2`, ws, generation))
	if err != nil {
		return proto.Job{}, err
	}
	if g.EndedAt != nil {
		return proto.Job{}, errors.New("its generation ended before this base backup started")
	}
	st, err := GetStorage(ctx, d.Pool, ws, g.StorageID)
	if err != nil {
		return proto.Job{}, err
	}
	secret, err := d.secretOf(st)
	if err != nil {
		return proto.Job{}, err
	}
	wrapped, err := d.WrappedFor(ctx, ws, server, proto.KeyGenOf(g.Prefix))
	if err != nil {
		return proto.Job{}, err
	}
	ds, err := databaseSettings(ctx, d.Pool, svc)
	if err != nil {
		return proto.Job{}, err
	}
	b := &proto.BackupJob{Repo: RepoFor(st, ws, secret), Wrapped: wrapped, Database: databases.Ref(svc.String(), ds),
		PITR: &proto.PITRJob{ServiceID: svc.String(), Prefix: g.Prefix, KeepFrom: d.now().Add(-PITRWindow)}}
	return proto.Job{ID: uuid.NewString(), Kind: proto.JobPITRBase, Timeout: baseLimit(ctx, d.Pool, svc), Backup: b}, nil
}

// baseLimit is how long a base backup of database svc may run: its limit
// follows the last base backup's size (stored compressed, so the data is
// about four times it), never under an hour; after one that ran out of time,
// the longest.
func baseLimit(ctx context.Context, q db.Querier, svc uuid.UUID) time.Duration {
	var last int64
	_ = q.QueryRow(ctx, `select bytes from pitr_base_backups where service_id = $1 and status = 'succeeded' and bytes > 0
		order by finished_at desc nulls last limit 1`, svc).Scan(&last)
	var ranOut bool
	_ = q.QueryRow(ctx, `select coalesce(status = 'failed' and reason like '%did not finish within%', false) from pitr_base_backups
		where service_id = $1 and status in ('succeeded', 'failed') order by finished_at desc nulls last limit 1`, svc).Scan(&ranOut)
	if ranOut {
		return backupTimeout
	}
	return slotLimit(last * 4)
}

// runBase runs a started base backup on its server and records how it went.
func (s *Scheduler) runBase(ctx context.Context, ws, svc, server uuid.UUID, b BaseBackup) {
	finish := func(status, reason, name string, bytes int64, at time.Time) {
		if _, err := s.d.Pool.Exec(ctx, `update pitr_base_backups set status = $2, reason = $3, name = $4, bytes = $5, finished_at = $6
			where id = $1 and status = 'running'`, b.ID, status, reason, name, bytes, at); err != nil {
			s.d.logf("backups: could not record base backup %s: %v", b.ID, err)
		}
	}
	j, err := s.d.baseJob(ctx, ws, svc, server, b.GenerationID)
	if err != nil {
		finish(RunFailed, sentence(err), "", 0, s.d.now())
		return
	}
	res, err := s.d.Jobs.RunJob(ctx, server, j, nil)
	if err != nil {
		finish(RunFailed, "Could not reach the server: "+err.Error(), "", 0, s.d.now())
		return
	}
	if !res.OK || res.Backup == nil || res.Backup.Base == nil {
		msg := res.Message
		if msg == "" {
			msg = "The server did not say which base backup it took."
		}
		finish(RunFailed, msg, "", 0, s.d.now())
		return
	}
	if !baseName.MatchString(res.Backup.Base.Name) {
		finish(RunFailed, "The server did not say which base backup it took.", "", 0, s.d.now())
		return
	}
	// It finished when WAL-G said, on the helper's clock, the one the sends
	// are timed on: the window starts there, and a change sent after it (the
	// helper starts one) opens the window. Our own clock is a later time.
	at := s.d.now()
	if f := res.Backup.Base.FinishedAt; !f.IsZero() && f.Before(at) && at.Sub(f) < backupTimeout {
		at = f
	}
	finish(RunSucceeded, "", res.Backup.Base.Name, max(res.Backup.Base.Bytes, 0), at)
}

// dropOldGenerations removes from their storage the generations that ended
// over 7 days ago: nothing in the window needs them. A removal that does
// not finish is tried again on a later tick.
func (s *Scheduler) dropOldGenerations(ctx context.Context, now time.Time) error {
	// A deleted app's database whose backups were deleted now (#1031): its
	// changes go an hour after it went, once its last ones are sent.
	// One a key change ended (#251) is needed until the window passes
	// the first base backup of a later generation of the same timeline:
	// until then, a restore to a second after the switch starts from its
	// base and reads its changes, then the new place's.
	rows, err := s.d.Pool.Query(ctx, `select `+genCols+` from pitr_generations g where removed_at is null
		and ((ended_at < $1 and end_reason is distinct from 'key')
			or (end_reason = 'key' and ended_at < $1 and exists (select 1 from pitr_generations n join pitr_base_backups b on b.generation_id = n.id
				where n.service_id = g.service_id and n.timeline = g.timeline and n.started_at >= g.ended_at
					and b.status = 'succeeded' and b.finished_at < $1))
			or (drop_now and ended_at < $2))
		order by ended_at, id limit 20`, now.Add(-PITRWindow), now.Add(-time.Hour))
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Generation, error) { return scanGen(r) })
	if err != nil {
		return err
	}
	for _, g := range list {
		keyGen := proto.KeyGenOf(g.Prefix)
		server, err := s.d.onlineHolder(ctx, s.d.Pool, g.WorkspaceID, keyGen)
		if err != nil {
			continue // no server online with the key: next time
		}
		st, err := GetStorage(ctx, s.d.Pool, g.WorkspaceID, g.StorageID)
		if err != nil {
			continue
		}
		secret, err := s.d.secretOf(st)
		if err != nil {
			continue
		}
		wrapped, err := s.d.WrappedFor(ctx, g.WorkspaceID, server, keyGen)
		if err != nil {
			continue
		}
		// Marked first, so the next tick does not start it again.
		if _, err := s.d.Pool.Exec(ctx, `update pitr_generations set removed_at = $2 where id = $1`, g.ID, now); err != nil {
			return err
		}
		j := proto.Job{ID: uuid.NewString(), Kind: proto.JobPITRDrop, Timeout: backupTimeout, Backup: &proto.BackupJob{
			Repo: RepoFor(st, g.WorkspaceID, secret), Wrapped: wrapped,
			PITR: &proto.PITRJob{ServiceID: g.ServiceID.String(), Prefix: g.Prefix}}}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			res, err := s.d.Jobs.RunJob(context.WithoutCancel(ctx), server, j, nil)
			if err != nil || !res.OK {
				msg := "unreachable"
				if err == nil {
					msg = res.Message
				}
				s.d.logf("backups: removing an old generation of changes (%s) did not finish: %s", g.ID, msg)
				_, _ = s.d.Pool.Exec(context.WithoutCancel(ctx), `update pitr_generations set removed_at = null where id = $1`, g.ID)
				return
			}
			// Said only now: until then a restart asks for it again (#2289).
			if _, err := s.d.Pool.Exec(context.WithoutCancel(ctx), `update pitr_generations set removal_done = true where id = $1`, g.ID); err != nil {
				s.d.logf("backups: an old generation of changes (%s) was removed, but not recorded so: %v", g.ID, err)
			}
		}()
	}
	return nil
}

// generationsToSend are where database s sends each timeline it spools:
// its current timeline to its open generation (nil while none is open for
// it), and a timeline it left in the last hour (a restore, Undo or an
// upgrade) to the generation that timeline had, so the old copy's last
// changes are sent too.
func (d *Deps) generationsToSend(ctx context.Context, q db.Querier, s services.Service, timeline string) (current *Generation, older []Generation, err error) {
	rows, err := q.Query(ctx, `select distinct on (timeline) `+genCols+` from pitr_generations
		where workspace_id = $1 and service_id = $2 and removed_at is null
			and (ended_at is null or (ended_at > $3 and end_reason in ('timeline', 'storage')))
		order by timeline, ended_at desc nulls first, started_at desc`, s.WorkspaceID, s.ID, d.now().Add(-drainOldFor))
	if err != nil {
		return nil, nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Generation, error) { return scanGen(r) })
	if err != nil {
		return nil, nil, err
	}
	for _, g := range list {
		if g.Timeline == timeline {
			if g.EndedAt == nil {
				g := g
				current = &g
			}
			continue
		}
		older = append(older, g)
	}
	return current, older, nil
}
