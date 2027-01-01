package backups

// The scheduler (design, sections 4 and 6): every minute it shares the key
// with new servers, queues the runs policies make due, skips runs that waited
// over 2 hours, starts the oldest queued run on each online server that runs
// none, removes undo points past their 7 days, prunes each storage once a
// week, and reports services that are late. Runs are one part of one service
// to one storage; a server runs one at a time. It also keeps each database's
// generations of changes and their base backups (generations.go), which
// take the same one slot per server.

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/mod/semver"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// snapshotName is restic's name for a snapshot. Names are sent back to
// helpers as restic arguments, so nothing else is recorded.
var snapshotName = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

// How long things wait (design, Global Constraints of the plan).
const (
	staleAfter = 2 * time.Hour
	// busyWait is how long a queued run waits for a server whose slot a
	// job this control server runs holds, within that job's own limit
	// (#2009): a weekly storage clean-up that takes hours no longer costs
	// every app on the server its daily backup.
	busyWait      = 12 * time.Hour
	lateAfter     = 26 * time.Hour
	hourlyFresh   = 3 * time.Hour
	undoKeep      = 7 * 24 * time.Hour
	pruneEvery    = 7 * 24 * time.Hour
	spread        = 10 * time.Minute
	backupTimeout = 6 * time.Hour
	failsInARow   = 3
)

// Notifier hears what backups need people to know (internal/notify).
type Notifier interface {
	Failing(ctx context.Context, ws, service uuid.UUID, name, reason string)
	Late(ctx context.Context, ws, service uuid.UUID, name string, lastOK *time.Time)
	Recovered(ctx context.Context, ws, service uuid.UUID, name string)
	StorageNearlyFull(ctx context.Context, ws, storage uuid.UUID, name string, used, limit int64)
	StorageHasRoom(ctx context.Context, ws, storage uuid.UUID)
	// Restore-test outcomes (Phase 8 rest).
	TestFailed(ctx context.Context, ws, service uuid.UUID, name, reason string)
	TestSkipped(ctx context.Context, ws, service uuid.UUID, name, reason string)
	TestRecovered(ctx context.Context, ws, service uuid.UUID)
	TestNone(ctx context.Context, ws, service uuid.UUID, name string)
	TestNoneClear(ctx context.Context, ws, service uuid.UUID)
	// A server whose backups have waited 10 minutes for the backup key
	// (#1629); KeyWaitsAre is every such server now, after each look, and
	// closes the alert of every other.
	KeyWaiting(ctx context.Context, ws, server uuid.UUID, name, reason string)
	KeyWaitsAre(ctx context.Context, waiting map[uuid.UUID]bool)
}

// ServerNotifier hears a backup that failed or was skipped for a reason of
// its server's (busy or offline, no key yet, lost mid-run), not the part's:
// one alert for the server and the reason, however many parts it holds
// (#1951). A Notifier that is not one gets Failing.
type ServerNotifier interface {
	FailingOnServer(ctx context.Context, ws, service uuid.UUID, name, reason string)
}

// Scheduler queues and starts backups.
type Scheduler struct {
	d    *Deps
	wg   sync.WaitGroup
	kick chan struct{}
	// testing is set while a restore-test run goes on, so the tick never
	// starts a second one (single flight).
	testing atomic.Bool
	// runTest restores and checks one part; Deps.RunTest unless a test swaps it.
	runTest func(context.Context, PartRef) (TestResult, error)
	// afterRecorded, when a test sets it, runs once a succeeded run is
	// recorded and found still there, before its details are added.
	afterRecorded func(Run)
	// recNext is when each storage's restore points are next checked
	// against it (reconcile.go); empty after a start, so each is checked
	// once after the control server starts.
	recMu   sync.Mutex
	recNext map[uuid.UUID]time.Time
	recSaid map[uuid.UUID]string // what the last failed reconcile of a storage said
	// withheld holds the runs whose PostgreSQL dump was not asked of an old
	// helper (#1561 item 1), as job decided it.
	withheld sync.Map
	// besides are the steps that wait on a server, each run beside the
	// round, one at a time (aside).
	besideMu sync.Mutex
	besides  map[string]*beside
}

// beside is one such step: whether it runs now, and when it may start again
// after it failed.
type beside struct {
	running bool
	next    time.Time
}

// besideAgain is how long a step that failed waits before it is tried again:
// each try takes a server's one backup slot.
const besideAgain = 10 * time.Minute

// aside runs fn beside the round, never in it: it waits for a server's slot
// and for the storage's lock, and no backup of any server started meanwhile
// (#2232).
func (s *Scheduler) aside(name string, fn func(context.Context, time.Time) error) func(context.Context, time.Time) error {
	return func(ctx context.Context, now time.Time) error {
		s.besideMu.Lock()
		defer s.besideMu.Unlock()
		if s.besides == nil {
			s.besides = map[string]*beside{}
		}
		b := s.besides[name]
		if b == nil {
			b = &beside{}
			s.besides[name] = b
		}
		if b.running || now.Before(b.next) {
			return nil
		}
		b.running = true
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			err := fn(ctx, now)
			s.besideMu.Lock()
			defer s.besideMu.Unlock()
			b.running, b.next = false, time.Time{}
			if err != nil {
				// With no server to ask, none was held up: again next round.
				if !errors.Is(err, errNoHolderNow) {
					b.next = s.d.now().Add(besideAgain)
				}
				if ctx.Err() == nil {
					s.d.logf("backups: %s: %v", name, err)
				}
			}
		}()
		return nil
	}
}

// NewScheduler makes the scheduler; "Back up now" kicks it.
func NewScheduler(d *Deps) *Scheduler {
	s := &Scheduler{d: d, kick: make(chan struct{}, 1), runTest: d.RunTest, recNext: map[uuid.UUID]time.Time{}, recSaid: map[uuid.UUID]string{}}
	d.kick = s.Kick
	d.WithSlots()
	return s
}

// Kick makes the scheduler look again now, instead of within a minute.
func (s *Scheduler) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Wait waits for the runs and prunes the scheduler started.
func (s *Scheduler) Wait() { s.wg.Wait() }

// Run ticks every minute until ctx ends.
func (s *Scheduler) Run(ctx context.Context) {
	if err := s.Recover(ctx); err != nil {
		s.d.logf("backups: could not close runs left running: %v", err)
	}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
			s.d.logf("backups: %v", err)
		}
		select {
		case <-ctx.Done():
			s.Wait()
			return
		case <-t.C:
		case <-s.kick:
		}
	}
}

// Recover fails runs a previous control server left running: their result
// can no longer arrive. Leftover restore-test copies are removed and recorded
// as skipped (Phase 8 rest).
func (s *Scheduler) Recover(ctx context.Context) error {
	// Only what the previous control server left: a restore claimed since
	// this one started (the web server comes up while this runs) is its own
	// (review of #1369).
	started := s.d.now()
	if _, err := s.d.Pool.Exec(ctx, `update backup_runs set status = 'failed', finished_at = $1,
		reason = 'The control server restarted during this backup, so its result was lost. It is tried again by itself.'
		where status = 'running'`, s.d.now()); err != nil {
		return err
	}
	if err := s.d.recoverBases(ctx); err != nil {
		return err
	}
	// An old generation whose removal was cut off is asked for again (#2289).
	if _, err := s.d.Pool.Exec(ctx, `update pitr_generations set removed_at = null where removed_at is not null and not removal_done`); err != nil {
		return err
	}
	if err := s.d.cleanLeftoverTests(ctx); err != nil {
		return err
	}
	if err := s.d.recoverRevives(ctx); err != nil {
		return err
	}
	rows, err := s.d.Pool.Query(ctx, `select `+restoreCols+` from restores
		where state in ('preparing', 'checking', 'applying') and not test and updated_at <= $1`, started)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Restore, error) { return scanRestore(r) })
	if err != nil {
		return err
	}
	for _, x := range list {
		msg := "The control server restarted while this restore was " + x.State + ", so it stopped there. Discard it, or use Undo if it had started switching." + closedWords(x)
		// One that fails is logged and the rest go on: nothing runs this
		// again until the next start.
		if _, err := s.d.Pool.Exec(ctx, `update restores set state = 'failed', updated_at = $2, error = $3
			where id = $1 and state in ('preparing', 'checking', 'applying') and updated_at <= $4`, x.ID, s.d.now(), msg, started); err != nil {
			s.d.logf("backups: restore %s: could not close it after the restart: %v", x.ID, err)
		}
	}
	return nil
}

// Tick does one round.
func (s *Scheduler) Tick(ctx context.Context) error {
	now := s.d.now()
	if err := s.d.ShareKey(ctx); err != nil {
		s.d.logf("backups: sharing the key: %v", err)
	}
	// Databases a stopped restore closed refuse writes until opened: this
	// runs whatever the other steps do (#733 review 5).
	if err := s.d.reopenClosed(ctx, now); err != nil {
		s.d.logf("backups: opening databases a stopped restore closed: %v", err)
	}
	for _, step := range []struct {
		name string
		fn   func(context.Context, time.Time) error
	}{
		{"putting back moves a restart cut short", s.d.putBackCutShort},
		{"carrying on moves that switched", s.d.finishSwitched},
		{"ending quiet times of moves that ended", func(ctx context.Context, now time.Time) error { return s.d.undoLeft(ctx, now, nil) }},
		{"telling owners of moves that wait for a choice", s.d.chooseLeft},
		{"ending the forwards of moved apps", s.d.endForwards},
		{"reminding of moved apps' old copies", s.d.remindOldCopies},
		{"queueing due backups", s.queueDue},
		{"skipping stale runs", s.skipStale},
		{"telling owners of servers waiting for the key", s.keyWaits},
		{"freeing servers that dropped mid-run", s.freeDropped},
		{"changing backup keys", s.keyChanges},
		{"keeping the earlier backup key", s.keyEarlier},
		{"matching generations of changes", s.syncGenerations},
		{"queueing base backups", s.queueBases},
		{"skipping stale base backups", s.skipStaleBases},
		{"starting runs", s.startRuns},
		{"starting base backups", s.startBases},
		{"removing old generations of changes", s.dropOldGenerations},
		{"checking that changes are sent", s.checkSending},
		{"removing moments no longer listed", s.dropOldMoments},
		{"removing old undo points", s.aside("undo", s.forgetUndo)},
		{"removing deleted apps' backups", s.aside("deleted", s.removeDeleted)},
		{"pruning storages", s.prune},
		{"checking restore points against their storages", s.reconcile},
		{"looking for late backups", s.late},
		{"handing off restore tests", s.startRestoreTests},
		{"removing old test copies", s.d.cleanCopies},
		{"removing volumes left on servers", s.aside("volumes", s.d.retryRemovals)},
		{"removing data replaced over 7 days ago", s.d.removeReplaced},
	} {
		if err := step.fn(ctx, now); err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
	}
	return nil
}

// jitter spreads a service's runs over up to 10 minutes, the same each time.
func jitter(service uuid.UUID) time.Duration {
	return time.Duration(binary.BigEndian.Uint64(service[8:])%uint64(spread/time.Second)) * time.Second
}

// attached is a service that follows a policy, with what a run needs.
type attached struct {
	service, ws, env, server uuid.UUID
	name, kind               string
	volumes                  int
	parts                    []string
	policy                   Policy
	// stopped is a database held stopped (#1034): nothing runs to copy,
	// and its data cannot change until it starts again.
	stopped bool
	// moving is a part of an environment a move has locked (#546): no
	// scheduled backups until the move ends.
	moving bool
	// deployed is a part that has been deployed at least once (#1683): a part
	// never deployed has nothing to back up, and a database that never ran
	// would only fail.
	deployed bool
}

func (s *Scheduler) attachments(ctx context.Context, ws *uuid.UUID, service *uuid.UUID) ([]attached, error) {
	rows, err := s.d.Pool.Query(ctx, `select b.service_id, s.workspace_id, s.environment_id, coalesce(e.server_id, '00000000-0000-0000-0000-000000000000'),
			s.name, s.kind, coalesce(jsonb_array_length(s.settings->'volumes'), 0), b.parts, (s.kind = 'database' and coalesce((s.settings->>'paused')::boolean, false)),
			not `+moves.NotMovingSQL("s.environment_id")+`, s.live_settings is not null, `+policyCols+`
		from service_backup b join services s on s.id = b.service_id join environments e on e.id = s.environment_id
		join backup_policies p on p.id = b.policy_id
		where s.restore_of is null and ($1::uuid is null or s.workspace_id = $1) and ($2::uuid is null or s.id = $2)
		order by s.created_at, s.id`, ws, service)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (attached, error) {
		var a attached
		p := &a.policy
		err := r.Scan(&a.service, &a.ws, &a.env, &a.server, &a.name, &a.kind, &a.volumes, &a.parts, &a.stopped, &a.moving, &a.deployed,
			&p.ID, &p.WorkspaceID, &p.Name, &p.Every, &p.Hours, &p.At, &p.At2, &p.Days, &p.MonthDay, &p.KeepHourly, &p.KeepDaily, &p.KeepWeekly, &p.KeepMonthly, &p.IsDefault, &p.StorageIDs)
		return a, err
	})
}

// wanted is the parts a run backs up now: an app with no volumes has no
// volumes to copy.
func (a attached) wanted() []string {
	var out []string
	for _, p := range a.parts {
		if p == PartVolumes && (a.kind == "database" || a.volumes == 0) {
			continue
		}
		if p == PartDatabase && (a.kind != "database" || a.stopped) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// queue queues one run per part and storage; it returns how many were new.
func (s *Scheduler) queue(ctx context.Context, a attached, trigger string, now time.Time) (int, error) {
	n := 0
	for _, part := range a.wanted() {
		for _, st := range a.policy.StorageIDs {
			r := Run{WorkspaceID: a.ws, ServiceID: a.service, StorageID: st, ServerID: a.server, Part: part, Trigger: trigger, QueuedAt: now}
			created, err := QueueRun(ctx, s.d.Pool, &r)
			if err != nil {
				return n, err
			}
			if created {
				n++
			}
		}
	}
	return n, nil
}

func (s *Scheduler) queueDue(ctx context.Context, now time.Time) error {
	list, err := s.attachments(ctx, nil, nil)
	if err != nil {
		return err
	}
	for _, a := range list {
		if a.moving {
			continue // the move ends first (#546)
		}
		if !a.deployed {
			continue // nothing to back up before its first deploy (#1683)
		}
		slot := a.policy.lastSlot(a.service, now)
		var done bool
		if err := s.d.Pool.QueryRow(ctx, `select exists (select 1 from backup_runs where service_id = $1 and trigger = 'schedule'
			and queued_at >= $2)`, a.service, slot).Scan(&done); err != nil {
			return err
		}
		if done {
			if err := s.makeUp(ctx, a, slot, now); err != nil {
				return err
			}
			continue
		}
		if _, err := s.queue(ctx, a, "schedule", now); err != nil {
			return err
		}
	}
	return nil
}

// A run skipped, or cut short through no fault of its own, is made up for in
// the same slot instead of the next night (#2233): at most madeUpTimes, each
// makeUpAfter the last ended.
const (
	madeUpTimes = 3
	makeUpAfter = 30 * time.Minute
)

// lostRun is SQL true of a run r that never got to its end: skipped, or cut
// short by a restart, a reconnect or a server that went away.
const lostRun = `(r.status = 'skipped' or r.status = 'failed' and (r.reason like 'The control server restarted during this%'
	or r.reason like 'The server went offline during this%' or r.reason like 'The server''s helper reconnected during this%'))`

// makeUp queues again the parts of a whose every run since slot was lost.
func (s *Scheduler) makeUp(ctx context.Context, a attached, slot, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select r.part::text, r.storage_id from backup_runs r
		where r.service_id = $1 and r.trigger = 'schedule' and r.queued_at >= $2
		group by 1, 2 having bool_and(`+lostRun+`) and count(*) <= $3 and max(r.finished_at) <= $4`, a.service, slot, madeUpTimes, now.Add(-makeUpAfter))
	if err != nil {
		return err
	}
	type lost struct {
		Part    string
		Storage uuid.UUID
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[lost])
	if err != nil {
		return err
	}
	want := a.wanted()
	for _, l := range list {
		if !slices.Contains(want, l.Part) || !slices.Contains(a.policy.StorageIDs, l.Storage) {
			continue // no longer backed up, or not there
		}
		r := Run{WorkspaceID: a.ws, ServiceID: a.service, StorageID: l.Storage, ServerID: a.server, Part: l.Part, Trigger: "schedule", QueuedAt: now}
		if _, err := QueueRun(ctx, s.d.Pool, &r); err != nil {
			return err
		}
	}
	return nil
}

// skipStale skips runs that waited too long, saying why: what held their
// server when something did (#1950), else that it was busy or offline. Too
// long is busyWait on a server that is online, whose next run starts as soon
// as its slot is free, and staleAfter on one away that long (#2082).
//
// The runs are locked in id order first (a server at a time), as an app's
// delete locks its open runs (keepDeleted), so the two can never deadlock
// (#1179).
func (s *Scheduler) skipStale(ctx context.Context, now time.Time) error {
	const noKey = "Skipped: this server has not been given the backup key yet. A server that holds it must be online to share it, or give it from your recovery kit in Settings, Backups."
	rows, err := s.d.Pool.Query(ctx, `select distinct server_id from backup_runs where status = 'queued' and queued_at < $1`, now.Add(-staleAfter))
	if err != nil {
		return err
	}
	servers, err := pgx.CollectRows(rows, pgx.RowTo[*uuid.UUID])
	if err != nil {
		return err
	}
	type hit struct {
		ws, svc      uuid.UUID
		name, reason string
	}
	var hits []hit
	seen := map[uuid.UUID]bool{}
	for _, server := range servers {
		cutoff := now.Add(-staleAfter)
		// Without the key it cannot start however long it waits: said after 2 hours.
		keyless := cutoff
		busy := "Skipped: the server was busy or offline for over 2 hours, so this backup did not start."
		if server != nil && s.d.online(*server) {
			// It takes the next run as soon as its slot is free: the ones behind
			// wait up to busyWait, whether a job holds the slot at this moment
			// (#2009) or the last one just ended (#2082).
			cutoff = now.Add(-busyWait)
			busy = "Skipped: the server was busy with other backups for over 12 hours, so this backup could not start."
			if held := s.d.heldBy(ctx, *server); held != "" {
				busy = "Skipped: " + held + " and kept the server busy for over 12 hours, so this backup could not start."
			}
		} else if server != nil {
			// A helper that reconnects, or a control server that restarted a
			// moment ago, is no server that was away for 2 hours (#2082).
			away, err := s.awaySince(ctx, *server)
			if err != nil {
				return err
			}
			if away.After(cutoff) {
				cutoff = now.Add(-busyWait)
			}
		}
		rows, err := s.d.Pool.Query(ctx, `update backup_runs r set status = 'skipped', finished_at = $1,
				reason = case when `+hasCurrentWrap("r.workspace_id", "r.server_id")+`
					then $2 else $4 end
			from services s where s.id = r.service_id and r.status = 'queued' and r.server_id is not distinct from $5
				and (r.queued_at < $3 or r.queued_at < $6 and not `+hasCurrentWrap("r.workspace_id", "r.server_id")+`)
				and r.id in (select id from backup_runs where status = 'queued' and queued_at < $6 and server_id is not distinct from $5 order by id for update)
			returning r.workspace_id, r.service_id, s.name, r.reason`, now, busy, cutoff, noKey, server, keyless)
		if err != nil {
			return err
		}
		for rows.Next() {
			var h hit
			if err := rows.Scan(&h.ws, &h.svc, &h.name, &h.reason); err != nil {
				rows.Close()
				return err
			}
			if !seen[h.svc] {
				seen[h.svc] = true
				hits = append(hits, h)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for _, h := range hits {
		s.d.failingOnServer(ctx, h.ws, h.svc, h.name, h.reason)
	}
	return nil
}

// awaySince is when a server that is not online was last heard from; the zero
// time when it never was.
func (s *Scheduler) awaySince(ctx context.Context, server uuid.UUID) (time.Time, error) {
	var at *time.Time
	err := s.d.Pool.QueryRow(ctx, `select last_seen_at from servers where id = $1`, server).Scan(&at)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, err
	}
	if at == nil {
		return time.Time{}, nil
	}
	return *at, nil
}

// droppedAfter is how long a run on a server that went offline keeps its
// server's slot before it is given up.
const droppedAfter = 10 * time.Minute

// freeDropped gives up runs whose server went offline mid-run, so the
// server's slot is free when it comes back; their late results are ignored.
// Like skipStale, it locks the runs in id order first (#1179).
func (s *Scheduler) freeDropped(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select distinct server_id from backup_runs where status = 'running' and server_id is not null
		and started_at < $1`, now.Add(-droppedAfter))
	if err != nil {
		return err
	}
	servers, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	const why = "The server went offline during this backup, so its result was lost. It is tried again by itself."
	for _, server := range servers {
		if s.d.online(server) {
			continue
		}
		rows, err := s.d.Pool.Query(ctx, `update backup_runs r set status = 'failed', reason = $3, finished_at = $2
			from services s where s.id = r.service_id and r.status = 'running' and r.server_id = $1 and r.started_at < $4
				and r.id in (select id from backup_runs where status = 'running' and server_id = $1 and started_at < $4 order by id for update)
			returning r.workspace_id, r.service_id, s.name`, server, now, why, now.Add(-droppedAfter))
		if err != nil {
			return err
		}
		type hit struct {
			ws, svc uuid.UUID
			name    string
		}
		var hits []hit
		for rows.Next() {
			var h hit
			if rows.Scan(&h.ws, &h.svc, &h.name) == nil {
				hits = append(hits, h)
			}
		}
		rows.Close()
		for _, h := range hits {
			s.d.failingOnServer(ctx, h.ws, h.svc, h.name, why)
		}
	}
	return nil
}

func (s *Scheduler) startRuns(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select distinct server_id from backup_runs r where status = 'queued' and server_id is not null
		and service_id is not null
		and `+hasCurrentWrap("r.workspace_id", "r.server_id")+`
		and not `+keySwitching("r.workspace_id")+`
		and not exists (select 1 from backup_runs x where x.server_id = r.server_id and x.status = 'running')
		and not `+convertingSQL("r.service_id")+`
		and not `+baseBusy)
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
		var r Run
		err := s.d.Pool.QueryRow(ctx, `update backup_runs set status = 'running', started_at = $2
			where id = (select id from backup_runs r where server_id = $1 and status = 'queued' and service_id is not null
				and `+hasCurrentWrap("r.workspace_id", "r.server_id")+`
				and not `+keySwitching("r.workspace_id")+`
				and not `+convertingSQL("r.service_id")+`
				order by queued_at, id limit 1 for update skip locked)
			returning `+runCols, server, now).Scan(&r.ID, &r.WorkspaceID, &r.ServiceID, &r.StorageID, &r.ServerID, &r.Part, &r.Status,
			&r.Reason, &r.SnapshotID, &r.Bytes, &r.Kept, &r.Trigger, &r.SQLite, &r.QueuedAt, &r.StartedAt, &r.FinishedAt, &r.SourceBytes)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			// The next one starts now, not at the next minute (#2082).
			defer s.Kick()
			s.runOne(context.WithoutCancel(ctx), r)
		}()
	}
	return nil
}

// settingsPart is the settings part: the service's record, its settings,
// and what its last deploy runs (variables resolved), so the recovery kit
// can bring its configuration back without Stackstead.
func (s *Scheduler) settingsPart(ctx context.Context, service uuid.UUID) ([]byte, error) {
	var name, kind, image, tag string
	var settings json.RawMessage
	if err := s.d.Pool.QueryRow(ctx, `select name, kind, image, tag, settings from services where id = $1`, service).
		Scan(&name, &kind, &image, &tag, &settings); err != nil {
		return nil, err
	}
	running, err := deploys.RunningOf(ctx, s.d.Pool, s.d.Box, service)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"service":  map[string]any{"id": service, "name": name, "kind": kind, "image": image, "tag": tag},
		"settings": settings,
		"running":  running,
	})
}

// job builds the helper job for a run.
func (s *Scheduler) job(ctx context.Context, r Run) (proto.Job, string, error) {
	list, err := s.attachments(ctx, &r.WorkspaceID, &r.ServiceID)
	if err != nil {
		return proto.Job{}, "", err
	}
	var a attached
	switch {
	case len(list) > 0:
		a = list[0]
	case r.Trigger == TriggerMove:
		// A move backs up every part with data, policy or not (#546).
		if err := s.d.Pool.QueryRow(ctx, `select name, environment_id from services where id = $1`, r.ServiceID).Scan(&a.name, &a.env); err != nil {
			return proto.Job{}, "", err
		}
	default:
		return proto.Job{}, "", errors.New("This service no longer follows a backup policy.") //nolint:staticcheck // a sentence for people
	}
	st, err := GetStorage(ctx, s.d.Pool, r.WorkspaceID, r.StorageID)
	if err != nil {
		return proto.Job{}, "", err
	}
	secret, err := s.d.secretOf(st)
	if err != nil {
		return proto.Job{}, a.name, err
	}
	wrapped, err := s.d.CurrentWrap(ctx, r.WorkspaceID, r.ServerID)
	if err != nil {
		return proto.Job{}, a.name, err
	}
	b := &proto.BackupJob{Repo: RepoFor(st, r.WorkspaceID, secret), Wrapped: wrapped, Parts: []string{r.Part},
		Tags: []string{"service:" + r.ServiceID.String(), "run:" + r.ID.String()}}
	// A move's backup runs no retention: the move's lock holds it back
	// until the move ends (#546).
	if r.Trigger != TriggerMove {
		b.Keep = &proto.Retention{Hourly: a.policy.KeepHourly, Daily: a.policy.KeepDaily, Weekly: a.policy.KeepWeekly, Monthly: a.policy.KeepMonthly}
	}
	// The bucket's map, written beside the backup so a person can find it
	// by hand (#1097). Without it the backup still runs.
	if files, err := MapFiles(ctx, s.d.Pool, r.WorkspaceID, st, s.d.now()); err != nil {
		s.d.logf("backups: the bucket map for run %s: %v", r.ID, err)
	} else {
		b.Map = files
	}
	switch r.Part {
	case PartVolumes:
		var vols []services.Volume
		var raw []byte
		var kind, image string
		if err := s.d.Pool.QueryRow(ctx, `select coalesce(settings->'volumes', '[]'), kind, image from services where id = $1`, r.ServiceID).Scan(&raw, &kind, &image); err != nil {
			return proto.Job{}, a.name, err
		}
		_ = json.Unmarshal(raw, &vols)
		for _, v := range vols {
			b.Volumes = append(b.Volumes, deploys.PartVolume(a.env, v))
		}
		b.Dump = dumpFirst(kind, image, vols)
		if b.Dump != nil && b.Dump.Engine != "mysql" {
			// Helpers 1.9 and 1.10 dump MySQL only, and helpers before 2.3.1
			// no ClickHouse (#2061): they fail any other engine's backup
			// (#1559 review), so an older helper copies the files as before,
			// and the volume keeps its note.
			var v string
			if err := s.d.Pool.QueryRow(ctx, `select coalesce(agent_version, '') from servers where id = $1`, r.ServerID).Scan(&v); err != nil || !helperDumps(b.Dump.Engine, v) {
				b.Dump = nil
				s.withheld.Store(r.ID, true)
			}
		}
	case PartDatabase:
		ds, err := databaseSettings(ctx, s.d.Pool, r.ServiceID)
		if err != nil {
			return proto.Job{}, a.name, err
		}
		b.Database = databases.Ref(r.ServiceID.String(), ds)
	case PartSettings:
		if b.Settings, err = s.settingsPart(ctx, r.ServiceID); err != nil {
			return proto.Job{}, a.name, err
		}
	}
	// Its limit follows the size the last good one read (not what it added,
	// which an old helper reports alone: then the size is not known), never
	// under an hour; one whose last try ran out of time gets the longest.
	var last int64
	_ = s.d.Pool.QueryRow(ctx, `select coalesce(source_bytes, 0) from backup_runs
		where service_id = $1 and part = $2 and status = 'succeeded' order by finished_at desc nulls last limit 1`, r.ServiceID, r.Part).Scan(&last)
	var ranOut bool
	_ = s.d.Pool.QueryRow(ctx, `select coalesce(status = 'failed' and reason like '%did not finish within%', false) from backup_runs
		where service_id = $1 and part = $2 and status in ('succeeded', 'failed') order by finished_at desc nulls last limit 1`, r.ServiceID, r.Part).Scan(&ranOut)
	limit := slotLimit(last)
	if ranOut {
		limit = backupTimeout
	}
	return proto.Job{ID: uuid.NewString(), Kind: proto.JobBackup, Timeout: limit, Backup: b}, a.name, nil
}

// runOne runs a started run on its server and records how it went.
func (s *Scheduler) runOne(ctx context.Context, r Run) {
	name := s.serviceName(ctx, r.ServiceID)
	fail := func(reason string) {
		if err := FinishRunAt(ctx, s.d.Pool, r.ID, RunFailed, reason, "", 0, s.d.now()); err != nil {
			s.d.logf("backups: could not record run %s: %v", r.ID, err)
		}
		s.d.failing(ctx, r.WorkspaceID, r.ServiceID, name, reason)
		// A failure can make it late (3 hourly failures in a row): say so now.
		if c, err := coverageOf(ctx, s.d.Pool, r.WorkspaceID, &r.ServiceID, nil, s.d.now()); err == nil && len(c) == 1 && c[0].State == StateLate {
			s.d.late(ctx, r.WorkspaceID, r.ServiceID, name, c[0].LastOK)
		}
	}
	defer s.withheld.Delete(r.ID)
	j, _, err := s.job(ctx, r)
	if err != nil {
		fail(sentence(err))
		return
	}
	res, err := s.d.Jobs.RunJob(ctx, r.ServerID, j, nil)
	if err != nil {
		fail("Could not reach the server: " + err.Error())
		return
	}
	if !res.OK || res.Backup == nil {
		fail(res.Message)
		return
	}
	snap := res.Backup.SnapshotIDs[r.Part]
	if !snapshotName.MatchString(snap) {
		fail("The server did not say which restore point it made.")
		return
	}
	if missed := missedDatabases(j.Backup, res.Backup); len(missed) > 0 {
		// A helper from before #733 dumps the main database only.
		fail("The server's helper backed up only the main database, not " + strings.Join(missed, ", ") + ". Update the helper on that server.")
		return
	}
	var vols []string
	if r.Part == PartVolumes && j.Backup != nil {
		vols = j.Backup.Volumes
	}
	if err := FinishBackupAt(ctx, s.d.Pool, r.ID, snap, res.Backup.Bytes, vols, s.d.now()); err != nil {
		s.d.logf("backups: could not record run %s: %v", r.ID, err)
		return
	}
	if err := SetSourceBytes(ctx, s.d.Pool, r.ID, res.Backup.SourceBytes); err != nil {
		s.d.logf("backups: could not record the size run %s read: %v", r.ID, err)
	}
	// The retention forget that followed the backup removed these restore
	// points: they are no longer offered (#1169).
	if err := s.d.forgotten(ctx, r.WorkspaceID, r.StorageID, res.Backup.Forgotten); err != nil {
		s.d.logf("backups: could not record the restore points retention removed from storage %s: %v", r.StorageID, err)
	}
	// Its part was deleted with its app while it ran, and the run's record
	// with it: the restore point goes with the deleted app's (#1174).
	var recorded bool
	if err := s.d.Pool.QueryRow(ctx, `select exists (select 1 from backup_runs where id = $1)`, r.ID).Scan(&recorded); err == nil && !recorded {
		s.lateOfDeleted(ctx, r, snap, res.Backup.Bytes, vols)
		return
	}
	if s.afterRecorded != nil {
		s.afterRecorded(r)
	}
	if res.Backup.MapError != "" {
		s.d.logf("backups: run %s: the bucket map was not written: %s", r.ID, res.Backup.MapError)
	}
	dumped := ""
	if _, withheld := s.withheld.Load(r.ID); withheld && j.Backup != nil && j.Backup.Dump == nil {
		// A PostgreSQL app part on a helper older than 1.11 was copied as
		// files, as before (#1559): it says so, and to update the helper,
		// as a MySQL part on a helper too old to dump does (#1561 item 1).
		dumped = DumpMissing
		if _, err := s.d.Pool.Exec(ctx, `update backup_runs set dump = $2 where id = $1`, r.ID, dumped); err != nil {
			s.d.logf("backups: could not record the dump of run %s: %v", r.ID, err)
		}
	}
	if j.Backup != nil && j.Backup.Dump != nil {
		// What the helper did about the dump it was asked for (#1428); an
		// older helper says nothing, and Coverage then says the copy may
		// not restore.
		dumped = cmp.Or(res.Backup.Dumped, DumpMissing)
		if _, err := s.d.Pool.Exec(ctx, `update backup_runs set dump = $2 where id = $1`, r.ID, dumped); err != nil {
			s.d.logf("backups: could not record the dump of run %s: %v", r.ID, err)
		}
	}
	// A dumped (or stopped) MySQL, MariaDB or PostgreSQL part needs no "its
	// files were copied while it ran" note: the dump is in the same restore
	// point.
	if safe := dumped == DumpDone || dumped == DumpStopped || dumped == DumpOne; (res.Backup.SQLite || res.Backup.LiveDB != "") && (!safe || res.Backup.LiveDB != dumpedEngine(j.Backup.Dump)) {
		engine := res.Backup.LiveDB
		if engine == "" {
			engine = "SQLite" // an older helper only says sqlite
		}
		_, _ = s.d.Pool.Exec(ctx, `update backup_runs set sqlite = true, live_db = $2 where id = $1`, r.ID, engine)
	}
	if res.Backup.Saved != nil {
		which, n := savedField(r.Part, j.Backup, *res.Backup.Saved)
		if which != "" {
			if err := SetSaved(ctx, s.d.Pool, r.ID, which, n); err != nil {
				s.d.logf("backups: could not record saved counts for run %s: %v", r.ID, err)
			}
		}
		if res.Backup.Saved.Objects != nil {
			if err := SetSavedObjects(ctx, s.d.Pool, r.ID, res.Backup.Saved.Objects); err != nil {
				s.d.logf("backups: could not record saved objects for run %s: %v", r.ID, err)
			}
		}
		if res.Backup.Saved.Rows != nil {
			if err := SetSavedRows(ctx, s.d.Pool, r.ID, res.Backup.Saved.Rows); err != nil {
				s.d.logf("backups: could not record saved rows for run %s: %v", r.ID, err)
			}
		}
	}
	// Retention ran with the backup: keep its failure on the storage, or clear it (#600).
	if j.Backup != nil && j.Backup.Keep != nil {
		if err := SetCleanupError(ctx, s.d.Pool, r.StorageID, res.Detail); err != nil {
			s.d.logf("backups: could not record the clean-up of storage %s: %v", r.StorageID, err)
		}
	}
	s.countBytes(ctx, r, res.Backup.Bytes)
	if c, err := coverageOf(ctx, s.d.Pool, r.WorkspaceID, &r.ServiceID, nil, s.d.now()); err == nil && len(c) == 1 && c[0].State == StateCovered {
		s.d.recovered(ctx, r.WorkspaceID, r.ServiceID, name)
	}
}

// savedField picks which count a run stores from the helper's Saved, by part
// and engine. Empty which means nothing to store (settings).
func savedField(part string, job *proto.BackupJob, s proto.BackupSaved) (which string, n int64) {
	switch part {
	case PartVolumes:
		return "files", s.Files
	case PartDatabase:
		if job != nil && job.Database != nil && proto.RedisLike(job.Database.Engine) {
			return "keys", s.Keys
		}
		return "tables", s.Tables
	}
	return "", 0
}

// sentence makes an error read as a sentence for people.
func sentence(err error) string {
	m := err.Error()
	if m == "" {
		return m
	}
	m = strings.ToUpper(m[:1]) + m[1:]
	if !strings.HasSuffix(m, ".") {
		m += "."
	}
	return m
}

func (s *Scheduler) serviceName(ctx context.Context, id uuid.UUID) string {
	var name string
	_ = s.d.Pool.QueryRow(ctx, `select name from services where id = $1`, id).Scan(&name)
	return name
}

// countBytes adds a run's bytes to its storage and warns when it nears its
// limit.
func (s *Scheduler) countBytes(ctx context.Context, r Run, added int64) {
	var used int64
	var limit *int64
	var name string
	if err := s.d.Pool.QueryRow(ctx, `update backup_storages set used_bytes = used_bytes + $2 where id = $1
		returning used_bytes, limit_bytes, name`, r.StorageID, max(added, 0)).Scan(&used, &limit, &name); err != nil {
		return
	}
	if limit != nil && *limit > 0 && used*100 >= *limit*95 {
		s.d.nearlyFull(ctx, r.WorkspaceID, r.StorageID, name, used, *limit)
	} else if s.d.Notify != nil && (limit == nil || *limit <= 0 || used*100 < *limit*90) {
		s.d.Notify.StorageHasRoom(ctx, r.WorkspaceID, r.StorageID)
	}
}

// forgetUndo removes undo points past their 7 days, by name.
func (s *Scheduler) forgetUndo(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select workspace_id, storage_id, array_agg(snapshot_id order by snapshot_id), array_agg(id)
		from backup_runs where trigger = 'undo' and status = 'succeeded' and snapshot_id <> '' and finished_at < $1
		and workspace_id is not null group by workspace_id, storage_id`, now.Add(-undoKeep))
	if err != nil {
		return err
	}
	type batch struct {
		ws, storage uuid.UUID
		snaps       []string
		runs        []uuid.UUID
	}
	var batches []batch
	for rows.Next() {
		var b batch
		if err := rows.Scan(&b.ws, &b.storage, &b.snaps, &b.runs); err != nil {
			rows.Close()
			return err
		}
		batches = append(batches, b)
	}
	rows.Close()
	for _, b := range batches {
		j, server, err := s.storageJob(ctx, b.ws, b.storage, &proto.BackupJob{ForgetIDs: b.snaps})
		if err != nil {
			continue // no server online with the key: next time
		}
		res, err := s.d.Jobs.RunJob(ctx, server, j, nil)
		if err != nil || !res.OK {
			continue
		}
		if _, err := s.d.Pool.Exec(ctx, `update backup_runs set snapshot_id = '', reason = 'Removed after 7 days.' where id = any($1)`, b.runs); err != nil {
			return err
		}
	}
	return nil
}

// forgottenReason is what a run whose restore point its policy's retention
// removed says.
const forgottenReason = "Removed by its backup policy, which keeps newer restore points in its place."

// forgotten marks the restore points retention removed from a storage as
// gone (#1169): their runs lose their name and say why, so no list offers
// them for restore, and a deleted app's points by those names are dropped.
// names are restic's full names; a run recorded with a short name (shorter
// than restic's 64) matches the full name it starts, a full one only itself.
// Only names restic itself gives are used.
func (d *Deps) forgotten(ctx context.Context, ws, storage uuid.UUID, names []string) error {
	names = slices.DeleteFunc(slices.Clone(names), func(x string) bool { return !snapshotName.MatchString(x) })
	if len(names) == 0 {
		return nil
	}
	if _, err := d.Pool.Exec(ctx, `update backup_runs set snapshot_id = '', reason = $4
		where workspace_id = $1 and storage_id = $2 and snapshot_id <> ''
		and exists (select 1 from unnest($3::text[]) f where f = snapshot_id or (length(snapshot_id) < 64 and starts_with(f, snapshot_id)))`, ws, storage, names, forgottenReason); err != nil {
		return err
	}
	_, err := d.Pool.Exec(ctx, `delete from deleted_app_points where workspace_id = $1 and storage_id = $2 and snapshot_id <> ''
		and exists (select 1 from unnest($3::text[]) f where f = snapshot_id or (length(snapshot_id) < 64 and starts_with(f, snapshot_id)))`, ws, storage, names)
	return err
}

// storageJob is a forget job for a storage, on an online server that holds
// the key.
func (s *Scheduler) storageJob(ctx context.Context, ws, storage uuid.UUID, b *proto.BackupJob) (proto.Job, uuid.UUID, error) {
	gen, err := KeyGeneration(ctx, s.d.Pool, ws)
	if err != nil {
		return proto.Job{}, uuid.Nil, err
	}
	server, err := s.d.onlineHolder(ctx, s.d.Pool, ws, gen)
	if err != nil {
		return proto.Job{}, uuid.Nil, err
	}
	st, err := GetStorage(ctx, s.d.Pool, ws, storage)
	if err != nil {
		return proto.Job{}, uuid.Nil, err
	}
	secret, err := s.d.secretOf(st)
	if err != nil {
		return proto.Job{}, uuid.Nil, err
	}
	wrapped, err := s.d.WrappedFor(ctx, ws, server, gen)
	if err != nil {
		return proto.Job{}, uuid.Nil, err
	}
	b.Repo, b.Wrapped = RepoFor(st, ws, secret), wrapped
	// A clean-up reads the storage's data to check it: its limit follows the
	// storage's size, never under an hour.
	return proto.Job{ID: uuid.NewString(), Kind: proto.JobBackupForget, Timeout: slotLimit(st.UsedBytes), Backup: b}, server, nil
}

// forgetLate forgets, one by one, the late restore points of a storage
// whose first forget failed (lateOfDeleted), and drops each it forgot. One
// restic no longer has (its first forget went through but its answer was
// lost) counts as gone, so it never holds up the others.
func (s *Scheduler) forgetLate(ctx context.Context, ws, storage uuid.UUID) error {
	rows, err := s.d.Pool.Query(ctx, `select snapshot_id from late_forgets where workspace_id = $1 and storage_id = $2 order by snapshot_id`, ws, storage)
	if err != nil {
		return err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range names {
		// Names go to restic as arguments: only what restic itself names.
		if snapshotName.MatchString(name) {
			j, server, err := s.storageJob(ctx, ws, storage, &proto.BackupJob{ForgetIDs: []string{name}})
			if err != nil {
				return err // no server can do it now: all wait
			}
			res, err := s.d.Jobs.RunJob(ctx, server, j, nil)
			if err == nil && !res.OK && !gone(errString(res.Message)) {
				err = errors.New(res.Message)
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
				continue
			}
		}
		if _, err := s.d.Pool.Exec(ctx, `delete from late_forgets where workspace_id = $1 and storage_id = $2 and snapshot_id = $3`, ws, storage, name); err != nil {
			return err
		}
	}
	return errors.Join(errs...)
}

// prune frees the space of forgotten points, once a week per storage.
func (s *Scheduler) prune(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select workspace_id, id from backup_storages where workspace_id is not null
		and checked_at is not null and check_error = '' and (pruned_at is null or pruned_at < $1)`, now.Add(-pruneEvery))
	if err != nil {
		return err
	}
	type due struct{ ws, storage uuid.UUID }
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.ws, &d.storage); err != nil {
			rows.Close()
			return err
		}
		list = append(list, d)
	}
	rows.Close()
	for _, d := range list {
		// A different 52nd of the data each week: a year reads it all (#601).
		_, week := now.ISOWeek()
		j, server, err := s.storageJob(ctx, d.ws, d.storage, &proto.BackupJob{Prune: true, Verify: fmt.Sprintf("%d/52", (week-1)%52+1)})
		if err != nil {
			continue
		}
		// Marked first, so the next tick does not start it again.
		if _, err := s.d.Pool.Exec(ctx, `update backup_storages set pruned_at = $2 where id = $1`, d.storage, now); err != nil {
			return err
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			// Late restore points whose forget failed go first, so this
			// prune frees their space too (#1181 review). Here, not in the
			// tick: a slow helper holds only this storage's prune (#1184).
			// They follow the scheduler's context, so a shutdown does not
			// wait for them: what is left waits for the next prune, which
			// is made due again.
			if err := s.forgetLate(ctx, d.ws, d.storage); err != nil {
				s.d.logf("backups: late restore points in storage %s are not removed yet: %v", d.storage, err)
			}
			if ctx.Err() != nil {
				_, _ = s.d.Pool.Exec(context.WithoutCancel(ctx), `update backup_storages set pruned_at = null where id = $1`, d.storage)
				return
			}
			res, err := s.d.Jobs.RunJob(context.WithoutCancel(ctx), server, j, nil)
			if err != nil || !res.OK {
				msg := "unreachable"
				if err == nil {
					msg = res.Message
				}
				s.d.logf("backups: pruning storage %s did not finish: %s", d.storage, msg)
				_ = SetCleanupError(context.WithoutCancel(ctx), s.d.Pool, d.storage, "Removing old restore points did not finish: "+msg)
				_, _ = s.d.Pool.Exec(context.WithoutCancel(ctx), `update backup_storages set pruned_at = null where id = $1`, d.storage)
				return
			}
			_ = SetCleanupError(context.WithoutCancel(ctx), s.d.Pool, d.storage, "")
			// Only a check that ran changes what the storage says (#601).
			if res.Backup != nil {
				_, _ = s.d.Pool.Exec(context.WithoutCancel(ctx), `update backup_storages set damage = $2, verified_at = $3 where id = $1`,
					d.storage, res.Backup.Damage, s.d.now())
			} else if res.Detail != "" {
				s.d.logf("backups: storage %s: %s", d.storage, res.Detail)
			}
		}()
	}
	return nil
}

// late reports services whose backups are late.
func (s *Scheduler) late(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select distinct workspace_id from service_backup b join services s on s.id = b.service_id`)
	if err != nil {
		return err
	}
	wss, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, ws := range wss {
		list, err := coverageOf(ctx, s.d.Pool, ws, nil, nil, now)
		if err != nil {
			return err
		}
		for _, c := range list {
			if c.State == StateLate {
				s.d.late(ctx, ws, c.ServiceID, c.Name, c.LastOK)
			}
		}
	}
	return nil
}

// The notifier, when there is one.
func (d *Deps) failing(ctx context.Context, ws, svc uuid.UUID, name, reason string) {
	if d.Notify != nil {
		d.Notify.Failing(ctx, ws, svc, name, reason)
	}
}

// failingOnServer is a failure whose cause is the server's.
func (d *Deps) failingOnServer(ctx context.Context, ws, svc uuid.UUID, name, reason string) {
	if n, ok := d.Notify.(ServerNotifier); ok {
		n.FailingOnServer(ctx, ws, svc, name, reason)
		return
	}
	d.failing(ctx, ws, svc, name, reason)
}

func (d *Deps) late(ctx context.Context, ws, svc uuid.UUID, name string, lastOK *time.Time) {
	if d.Notify != nil {
		d.Notify.Late(ctx, ws, svc, name, lastOK)
	}
}

func (d *Deps) recovered(ctx context.Context, ws, svc uuid.UUID, name string) {
	if d.Notify != nil {
		d.Notify.Recovered(ctx, ws, svc, name)
	}
}

func (d *Deps) nearlyFull(ctx context.Context, ws, storage uuid.UUID, name string, used, limit int64) {
	if d.Notify != nil {
		d.Notify.StorageNearlyFull(ctx, ws, storage, name, used, limit)
	}
}

// missedDatabases are the databases a backup job asked for that its result
// does not hold (#733).
func missedDatabases(b *proto.BackupJob, res *proto.BackupResult) []string {
	if b == nil || b.Database == nil || len(b.Database.Also) == 0 {
		return nil
	}
	var out []string
	for _, n := range b.Database.Also {
		if !slices.Contains(res.Databases, n) {
			out = append(out, n)
		}
	}
	return out
}

// sqlDataPaths are where the MySQL and MariaDB images keep their data.
var sqlDataPaths = []string{"/var/lib/mysql", "/bitnami/mariadb", "/bitnami/mysql"}

// pgDataPaths are where the PostgreSQL images keep their data: the
// official image up to 17 (and those built on it), the official image
// from 18 (its volume is one folder above the versioned data), Bitnami,
// and timescaledb-ha.
var pgDataPaths = []string{"/var/lib/postgresql/data", "/var/lib/postgresql", "/bitnami/postgresql", "/home/postgres/pgdata"}

// chDataPaths are where ClickHouse's server image keeps its data (#2061).
var chDataPaths = []string{"/var/lib/clickhouse"}

// DumpDataPaths are the data folders a volumes backup dumps first: those of
// the MySQL and MariaDB images, those of the PostgreSQL images, and
// ClickHouse's (#2061). The backups guide names them, and a test holds the
// guide to this list.
func DumpDataPaths() (mysql, postgres, clickhouse []string) {
	return slices.Clone(sqlDataPaths), slices.Clone(pgDataPaths), slices.Clone(chDataPaths)
}

// dumpFirst is the dump a volumes backup of this part takes before its
// files are copied: for a MySQL or MariaDB (#1428) or PostgreSQL (#1559)
// image run as an app part, with its data folder on one of its volumes.
// Nil for anything else. A database Stackstead runs is backed up by its
// own dump (its database part), never as files.
func dumpFirst(kind, image string, vols []services.Volume) *proto.VolumeDump {
	if kind != "app" {
		return nil
	}
	engine, paths := "", []string(nil)
	switch {
	case proto.SQLImage(image):
		engine, paths = "mysql", sqlDataPaths
	case proto.PGImage(image):
		engine, paths = "postgres", pgDataPaths
	case proto.ClickHouseImage(image):
		engine, paths = "clickhouse", chDataPaths
	default:
		return nil
	}
	for _, v := range vols {
		if !v.ReadOnly && slices.Contains(paths, v.Path) {
			return &proto.VolumeDump{Engine: engine, Path: v.Path}
		}
	}
	return nil
}

// helperDumps reports whether a helper of this version dumps an app part of
// engine: PostgreSQL from 1.11 (#1559), ClickHouse from 2.3.1 (#2061), MySQL
// from 1.9. Release candidates count, and a development build does all.
// Unknown versions do not.
func helperDumps(engine, version string) bool {
	switch engine {
	case "postgres":
		return helperDumpsPostgres(version)
	case "clickhouse":
		return helperAtLeast(version, "v2.3.1")
	}
	return true
}

// helperAtLeast reports whether a helper's version is at least min; a
// development build is, an unknown version is not.
func helperAtLeast(version, min string) bool {
	if version == "dev" {
		return true
	}
	v := version
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !semver.IsValid(v) {
		return false
	}
	// A release candidate of min counts as min.
	return semver.Compare(semver.Canonical(strings.SplitN(v, "-", 2)[0]), min) >= 0
}

// helperDumpsPostgres reports whether a helper of this version dumps a
// PostgreSQL app part (#1559): 1.11 and later, release candidates
// included, and a development build. Unknown versions do not.
func helperDumpsPostgres(version string) bool {
	if version == "dev" {
		return true
	}
	v := version
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !semver.IsValid(v) {
		return false
	}
	return semver.Compare(semver.MajorMinor(v), "v1.11") >= 0
}

// dumpedEngine is the LiveDB name of the engine a dump made safe.
func dumpedEngine(d *proto.VolumeDump) string {
	switch {
	case d != nil && d.Engine == "postgres":
		return "PostgreSQL"
	case d != nil && d.Engine == "clickhouse":
		return "ClickHouse"
	}
	return "MySQL"
}
