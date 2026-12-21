package backups

// Restore tests (Phase 8 rest, task 2): restore one part into a throwaway
// copy with no temporary address, compare what it has with what its backup
// recorded, then remove the copy. Live data is never read.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Test result states.
const (
	TestPassed  = "passed"
	TestFailed  = "failed"
	TestSkipped = "skipped"
)

// PartRef names one backed-up part of one service to test.
type PartRef struct {
	WorkspaceID uuid.UUID
	ServiceID   uuid.UUID
	Part        string // PartDatabase or PartVolumes
}

// TestResult is how a restore test went.
type TestResult struct {
	State    string             // passed, failed, skipped
	Found    proto.BackupSaved  `json:"found"`
	Expected *proto.BackupSaved `json:"expected"`
	Reason   string             `json:"reason"`
	RunID    uuid.UUID          `json:"runId"`
}

// ListRestores lists a workspace's restores that a person started (not
// automated restore tests), newest first.
func ListRestores(ctx context.Context, q db.Querier, ws uuid.UUID) ([]Restore, error) {
	rows, err := q.Query(ctx, `select `+restoreCols+` from restores where workspace_id = $1 and not test
		order by created_at desc, id desc`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Restore, error) { return scanRestore(r) })
}

// RunTest restores the newest backup of a part into a throwaway copy, checks
// it, records the result, and removes the copy. It never gives the copy an
// address and never reads live data.
func (d *Deps) RunTest(ctx context.Context, part PartRef) (TestResult, error) {
	if err := d.cleanLeftoverTests(ctx); err != nil {
		return TestResult{}, err
	}
	if part.Part != PartDatabase && part.Part != PartVolumes {
		return TestResult{}, fmt.Errorf("a restore test has no part called %q", part.Part)
	}
	name, server, err := d.serviceNameServer(ctx, part.ServiceID)
	if err != nil {
		return TestResult{}, err
	}
	if busy, err := personRestoreOpen(ctx, d.Pool, part.ServiceID); err != nil {
		return TestResult{}, err
	} else if busy {
		return d.recordSkip(ctx, part, uuid.Nil, fmt.Sprintf("A restore of %s is already running.", name))
	}
	run, err := newestBackup(ctx, d.Pool, part.ServiceID, part.Part)
	if err != nil {
		return TestResult{}, err
	}
	if run.ID == uuid.Nil {
		return d.recordSkip(ctx, part, uuid.Nil, name+" has no backup of its "+part.Part+" to test yet.")
	}
	expected, known, err := SavedOf(ctx, d.Pool, run.ID)
	if err != nil {
		return TestResult{}, err
	}
	var expPtr *proto.BackupSaved
	if known {
		e := expected
		expPtr = &e
	}

	testID := uuid.Must(uuid.NewV7())
	started := d.now()
	if _, err := d.Pool.Exec(ctx, `insert into restore_tests (id, workspace_id, service_id, part, backup_run_id, state, started_at)
		values ($1, $2, $3, $4, $5, $6, $7)`, testID, part.WorkspaceID, part.ServiceID, part.Part, run.ID, TestSkipped, started); err != nil {
		return TestResult{}, err
	}

	res, err := d.runTestCopy(ctx, part, run, server, name, expPtr)
	ended := d.now()
	foundRaw, _ := json.Marshal(res.Found)
	if _, uerr := d.Pool.Exec(ctx, `update restore_tests set state = $2, found = $3, reason = $4, ended_at = $5 where id = $1`,
		testID, res.State, foundRaw, res.Reason, ended); uerr != nil && err == nil {
		err = uerr
	}
	ws := part.WorkspaceID
	_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead",
		Action: "backup.test", TargetKind: "service", TargetID: part.ServiceID.String(), Summary: testActivity(name, part.Part, res)})
	res.RunID = run.ID
	return res, err
}

func testActivity(name, part string, res TestResult) string {
	switch res.State {
	case TestPassed:
		if res.Reason != "" {
			return fmt.Sprintf("Restore test of %s's %s passed. %s", name, part, res.Reason)
		}
		return fmt.Sprintf("Restore test of %s's %s passed", name, part)
	case TestFailed:
		return fmt.Sprintf("Restore test of %s's %s failed: %s", name, part, res.Reason)
	default:
		return fmt.Sprintf("Restore test of %s's %s skipped: %s", name, part, res.Reason)
	}
}

func (d *Deps) recordSkip(ctx context.Context, part PartRef, runID uuid.UUID, reason string) (TestResult, error) {
	id := uuid.Must(uuid.NewV7())
	now := d.now()
	var run any
	if runID != uuid.Nil {
		run = runID
	}
	if _, err := d.Pool.Exec(ctx, `insert into restore_tests (id, workspace_id, service_id, part, backup_run_id, state, reason, started_at, ended_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $8)`, id, part.WorkspaceID, part.ServiceID, part.Part, run, TestSkipped, reason, now); err != nil {
		return TestResult{}, err
	}
	return TestResult{State: TestSkipped, Reason: reason, RunID: runID}, nil
}

func (d *Deps) serviceNameServer(ctx context.Context, id uuid.UUID) (name string, server uuid.UUID, err error) {
	err = d.Pool.QueryRow(ctx, `select s.name, e.server_id from services s join environments e on e.id = s.environment_id where s.id = $1`, id).
		Scan(&name, &server)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", uuid.Nil, ErrNotFound
	}
	return name, server, err
}

func personRestoreOpen(ctx context.Context, q db.Querier, service uuid.UUID) (bool, error) {
	var open bool
	err := q.QueryRow(ctx, `select exists (select 1 from restores where service_id = $1 and not test
		and state in ('preparing', 'checking', 'ready', 'applying'))`, service).Scan(&open)
	return open, err
}

// newestBackup is the newest succeeded run of a service's part.
func newestBackup(ctx context.Context, q db.Querier, service uuid.UUID, part string) (Run, error) {
	var r Run
	err := q.QueryRow(ctx, `select `+runCols+` from backup_runs where service_id = $1 and part = $2
		and status = 'succeeded' and snapshot_id <> '' order by finished_at desc nulls last, queued_at desc limit 1`,
		service, part).Scan(&r.ID, &r.WorkspaceID, &r.ServiceID, &r.StorageID, &r.ServerID, &r.Part, &r.Status, &r.Reason,
		&r.SnapshotID, &r.Bytes, &r.Kept, &r.Trigger, &r.SQLite, &r.QueuedAt, &r.StartedAt, &r.FinishedAt, &r.SourceBytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, nil
	}
	return r, err
}

// runTestCopy makes one throwaway copy, checks it, and removes it.
func (d *Deps) runTestCopy(ctx context.Context, part PartRef, run Run, server uuid.UUID, name string, expected *proto.BackupSaved) (TestResult, error) {
	out := TestResult{Expected: expected, RunID: run.ID}
	suffix := randomWord(6, "abcdefghijklmnopqrstuvwxyz")
	call := actions.Call{Actor: actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead"}, WorkspaceID: part.WorkspaceID}
	m, err := d.newMember(ctx, d.Pool, call, part.ServiceID, []string{part.Part},
		&restoreInput{ServiceID: part.ServiceID, StorageID: run.StorageID, At: d.now(), Parts: []string{part.Part}}, suffix)
	if err != nil {
		out.State, out.Reason = TestFailed, sentence(err)
		return out, nil
	}
	restoreID := uuid.Must(uuid.NewV7())
	detail, _ := json.Marshal(restoreDetail{Suffix: suffix, Server: server, Members: []member{m}})
	copiesJSON, _ := json.Marshal(map[string]string{m.Live.String(): m.Copy.String()})
	if _, err := d.Pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
			select $1, workspace_id, environment_id, kind, $2, image, tag, settings, id from services where id = $3`,
		m.Copy, m.Name+"-restore-"+suffix, m.Live); err != nil {
		return out, err
	}
	now := d.now()
	if _, err := d.Pool.Exec(ctx, `insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, detail,
			username, created_at, updated_at, test)
		values ($1, $2, $3, $4, $5, $6, 'preparing', $7, $8, '', $9, $9, true)`,
		restoreID, part.WorkspaceID, part.ServiceID, run.StorageID, now, []string{part.Part}, copiesJSON, detail, now); err != nil {
		return out, err
	}
	defer d.discard(ctx, restoreID)

	x := Restore{ID: restoreID, WorkspaceID: part.WorkspaceID, ServiceID: part.ServiceID, StorageID: run.StorageID,
		PointAt: now, Parts: []string{part.Part}, detail: restoreDetail{Suffix: suffix, Server: server, Members: []member{m}}}

	backupAt := run.QueuedAt
	if run.FinishedAt != nil {
		backupAt = *run.FinishedAt
	}
	var note string
	found, reason, skip, err := d.checkTestCopy(ctx, x, m, part.Part, expected, backupAt, &note)
	out.Found = found
	if err != nil {
		out.State, out.Reason = TestFailed, sentence(err)
		return out, nil
	}
	if skip {
		out.State, out.Reason = TestSkipped, reason
		return out, nil
	}
	if reason != "" {
		out.State, out.Reason = TestFailed, reason
		return out, nil
	}
	out.State, out.Reason = TestPassed, note
	_ = name
	return out, nil
}

// checkTestCopy restores into the copy and compares counts. skip is true when
// there was not enough disk. note says what a test that passes should say
// too: a database whose tables came back without their owners (#1268).
func (d *Deps) checkTestCopy(ctx context.Context, x Restore, m member, part string, expected *proto.BackupSaved, backupAt time.Time, note *string) (found proto.BackupSaved, reason string, skip bool, err error) {
	switch part {
	case PartVolumes:
		if snap := m.Points[PartVolumes]; snap != "" && len(m.Volumes) > 0 {
			into := m.Stored
			if len(into) == 0 {
				into = m.Volumes
			}
			res, rerr := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: snap, Into: &proto.RestoreTarget{Volumes: into, Over: x.over}})
			if rerr != nil {
				if isNoRoom(rerr.Error()) {
					return found, noRoomReason(ctx, d, x.detail.Server, rerr.Error()), true, nil
				}
				return found, "", false, rerr
			}
			if res.Backup != nil && res.Backup.Saved != nil {
				found.Files = res.Backup.Saved.Files
			}
		}
		return compareSaved(found, expected, "files", found.Files, expectedFiles(expected))

	case PartDatabase:
		live, err := deploys.RunningOf(ctx, d.Pool, d.Box, m.Live)
		if err != nil || live == nil {
			return found, "", false, fmt.Errorf("%s has no running settings to copy", m.Name)
		}
		// Redis loads its data when it starts: it goes in place first, as a
		// restore's copies get it (#546 found restore tests started empty).
		if snap := m.Points[PartDatabase]; snap != "" && proto.RedisLike(m.Engine) {
			var data string
			for _, v := range m.Volumes {
				data = v
			}
			if _, rerr := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: snap, Into: &proto.RestoreTarget{
				Database: &proto.DBRef{ServiceID: m.Copy.String(), Engine: m.Engine}, Volumes: map[string]string{"data": data}}}); rerr != nil {
				if isNoRoom(rerr.Error()) {
					return found, noRoomReason(ctx, d, x.detail.Server, rerr.Error()), true, nil
				}
				return found, "", false, rerr
			}
		}
		ds := deploys.TestCopy(*live, m.Copy.String(), m.Name+"-restore-"+x.detail.Suffix, x.ID, m.Volumes)
		if ds.CPU == 0 || ds.CPU > 1 {
			ds.CPU = 1
		}
		if ds.MemoryBytes == 0 || ds.MemoryBytes > 512<<20 {
			ds.MemoryBytes = 512 << 20
		}
		if m.Engine == databases.ClickHouse {
			// ClickHouse's floor (decision 0015 section 4): the copy needs 1 GB.
			ds.MemoryBytes = databases.MinMemoryBytes(databases.ClickHouse)
		}
		if databases.MySQLLike(m.Engine) {
			// Its server's options follow its memory (#96): the live part's
			// would ask for more than the copy has.
			st, err := databaseSettings(ctx, d.Pool, m.Live)
			if err != nil {
				return found, "", false, err
			}
			ds.Command = databases.MySQLCommand(m.Engine, st.Version, ds.MemoryBytes)
		}
		if err := deploys.SaveRunning(ctx, d.Pool, d.Box, x.WorkspaceID, m.Copy, ds); err != nil {
			return found, "", false, err
		}
		if d.Push != nil {
			if err := d.Push(ctx, x.detail.Server); err != nil {
				return found, "", false, fmt.Errorf("could not tell the server to start the copy: %w", err)
			}
		}
		if up := d.waitRunning(ctx, x.detail.Server, m.Copy); up != "" {
			return found, up, false, nil
		}
		switch m.Engine {
		case "postgres":
			res, rerr := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase],
				Into: &proto.RestoreTarget{Database: m.ref()}})
			if rerr != nil {
				if isNoRoom(rerr.Error()) {
					return found, noRoomReason(ctx, d, x.detail.Server, rerr.Error()), true, nil
				}
				return found, "", false, rerr
			}
			if res.Backup != nil {
				if res.Backup.Saved != nil {
					found.Tables = res.Backup.Saved.Tables
				} else {
					found.Tables = int64(len(res.Backup.Tables))
				}
				*note = OwnersNote(res.Backup) // lost owners, or roles without a login (#1290)
			}
			return compareSaved(found, expected, "tables", found.Tables, expectedTables(expected))
		case databases.MariaDB, databases.MySQL:
			users, err := databases.MySQLRestoreUsers(ctx, d.Pool, d.Box, m.Live)
			if err != nil {
				return found, "", false, err
			}
			res, rerr := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase],
				Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: m.Copy.String(), Engine: m.Engine}, Users: users}})
			if rerr != nil {
				if isNoRoom(rerr.Error()) {
					return found, noRoomReason(ctx, d, x.detail.Server, rerr.Error()), true, nil
				}
				return found, "", false, rerr
			}
			if res.Backup != nil && res.Backup.Saved != nil {
				found = *res.Backup.Saved
			}
			if why := ObjectsDiffer(found.Objects, expected); why != "" {
				return found, why, false, nil
			}
			return compareSaved(found, expected, "tables", found.Tables, expectedTables(expected))
		case proto.EngineRedis, proto.EngineValkey:
			res, rerr := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase],
				Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: m.Copy.String(), Engine: m.Engine}}})
			if rerr != nil {
				return found, "", false, rerr
			}
			if res.Backup != nil {
				if res.Backup.Saved != nil {
					found.Keys = res.Backup.Saved.Keys
				} else if len(res.Backup.Tables) > 0 {
					found.Keys = res.Backup.Tables[0].N
				}
			}
			return redisCompare(found, expectedKeys(expected), d.liveKeysAt(ctx, m.Live, backupAt))
		case databases.ClickHouse:
			users, err := databases.MySQLRestoreUsers(ctx, d.Pool, d.Box, m.Live)
			if err != nil {
				return found, "", false, err
			}
			res, rerr := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase],
				Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: m.Copy.String(), Engine: m.Engine}, Users: users}})
			if rerr != nil {
				if isNoRoom(rerr.Error()) {
					return found, noRoomReason(ctx, d, x.detail.Server, rerr.Error()), true, nil
				}
				return found, "", false, rerr
			}
			if res.Backup != nil && res.Backup.Saved != nil {
				found = *res.Backup.Saved
			}
			if why := RowsDiffer(found.Rows, expected); why != "" {
				return found, why, false, nil
			}
			return compareSaved(found, expected, "tables", found.Tables, expectedTables(expected))
		default:
			return found, "", false, fmt.Errorf("testing %s databases is not supported yet", m.Engine)
		}
	}
	return found, "", false, fmt.Errorf("unknown part %q", part)
}

// RowsDiffer compares a restored ClickHouse copy's tables with its backup's
// (#715, decision 0015 section 4): every table there, with the same rows. A
// table whose rows the backup could not count fails with that reason rather
// than passing. A backup with no counts of its own compares nothing.
func RowsDiffer(found []proto.TableRows, expected *proto.BackupSaved) string {
	if expected == nil || expected.Rows == nil {
		return ""
	}
	have := map[[2]string]proto.TableRows{}
	for _, t := range found {
		have[[2]string{t.Database, t.Table}] = t
	}
	for _, want := range expected.Rows {
		name := want.Database + "." + want.Table
		got, ok := have[[2]string{want.Database, want.Table}]
		switch {
		case !ok:
			return "restored, but the table " + name + " is missing"
		case !want.Counted:
			return "restored, but the rows of " + name + " could not be counted from its backup, so they cannot be compared"
		case got.Rows != want.Rows:
			return fmt.Sprintf("restored, but %s has %d rows; its backup had %d", name, got.Rows, want.Rows)
		}
	}
	return ""
}

// ObjectsDiffer compares what a MariaDB or MySQL copy holds with what its
// backup held, database by database (#96, section 2), and says the first
// difference, or "". A backup with no counts of its own compares nothing.
func ObjectsDiffer(found []proto.DBObjects, expected *proto.BackupSaved) string {
	if expected == nil || expected.Objects == nil {
		return ""
	}
	have := map[string]proto.DBObjects{}
	for _, o := range found {
		have[o.Database] = o
	}
	for _, want := range expected.Objects {
		got, ok := have[want.Database]
		if !ok {
			return "restored, but the database " + want.Database + " is missing"
		}
		for _, k := range []struct {
			what      string
			got, want int64
		}{
			{"tables", got.Tables, want.Tables}, {"views", got.Views, want.Views},
			{"procedures", got.Procedures, want.Procedures}, {"functions", got.Functions, want.Functions},
			{"triggers", got.Triggers, want.Triggers}, {"events", got.Events, want.Events},
		} {
			if k.got != k.want {
				return fmt.Sprintf("restored, but %s has %d %s; its backup had %d", want.Database, k.got, k.what, k.want)
			}
		}
	}
	return ""
}

func expectedTables(e *proto.BackupSaved) int64 {
	if e == nil {
		return -1
	}
	return e.Tables
}
func expectedKeys(e *proto.BackupSaved) int64 {
	if e == nil {
		return -1
	}
	return e.Keys
}
func expectedFiles(e *proto.BackupSaved) int64 {
	if e == nil {
		return -1
	}
	return e.Files
}

// compareSaved checks found against expected. expectedN < 0 means no expected
// (old backup): only opening the copy matters.
func compareSaved(found proto.BackupSaved, expected *proto.BackupSaved, kind string, got, want int64) (proto.BackupSaved, string, bool, error) {
	if expected == nil || want < 0 {
		return found, "", false, nil
	}
	if want > 0 && got == 0 {
		return found, fmt.Sprintf("restored, but 0 %s; its backup had %d", kind, want), false, nil
	}
	if got != want {
		return found, fmt.Sprintf("restored, but %d %s; its backup had %d", got, kind, want), false, nil
	}
	return found, "", false, nil
}

// redisCompare judges a restored Redis copy (#1100). Keys come and go by
// themselves (those with a time to live expire, and a backup counted by an
// older helper saw db0 only), so a different count is not a failure; a copy
// with no keys is, when its backup had some (want), or when the database had
// some around then by its own count (live; -1 when unknown).
func redisCompare(found proto.BackupSaved, want, live int64) (proto.BackupSaved, string, bool, error) {
	if found.Keys > 0 {
		return found, "", false, nil
	}
	switch {
	case want > 0:
		return found, fmt.Sprintf("restored, but 0 keys; its backup had %d", want), false, nil
	case want < 0 && live > 0:
		// Only when the backup has no count of its own: a known 0 is a
		// cache that was really empty then, whatever it held before (#1143).
		return found, fmt.Sprintf("restored, but 0 keys; the database had %d around the time of its backup", live), false, nil
	}
	return found, "", false, nil
}

// liveKeysAt is how many keys a Redis database said it held (Phase 9's
// engine numbers) in the hour up to at, or -1 when nothing was read.
func (d *Deps) liveKeysAt(ctx context.Context, service uuid.UUID, at time.Time) int64 {
	var v float64
	if err := d.Pool.QueryRow(ctx, `select value from database_samples where service_id = $1 and name = 'keys'
		and at <= $2 and at > $2 - interval '1 hour' order by at desc limit 1`, service, at).Scan(&v); err != nil {
		return -1
	}
	return int64(v)
}

func isNoRoom(msg string) bool {
	return strings.Contains(msg, "Not enough room") || (strings.Contains(msg, "needs") && strings.Contains(msg, "free"))
}

func noRoomReason(ctx context.Context, d *Deps, server uuid.UUID, msg string) string {
	name := "this server"
	var n string
	if d.Pool.QueryRow(ctx, `select name from servers where id = $1`, server).Scan(&n) == nil && n != "" {
		name = n
	}
	if i := strings.Index(msg, "needs "); i >= 0 {
		rest := strings.TrimSpace(msg[i:])
		rest = strings.TrimSuffix(rest, ".")
		if j := strings.Index(rest, ". Free"); j >= 0 {
			rest = rest[:j]
		}
		return name + " " + rest + "."
	}
	return name + ": " + msg
}

// cleanLeftoverTests removes test copies left unfinished (control server
// restarted mid-test) and records them as skipped.
func (d *Deps) cleanLeftoverTests(ctx context.Context) error {
	rows, err := d.Pool.Query(ctx, `select id, service_id from restore_tests where ended_at is null`)
	if err != nil {
		return err
	}
	type open struct{ id, svc uuid.UUID }
	var list []open
	for rows.Next() {
		var o open
		if err := rows.Scan(&o.id, &o.svc); err != nil {
			rows.Close()
			return err
		}
		list = append(list, o)
	}
	rows.Close()
	now := d.now()
	for _, o := range list {
		if _, err := d.Pool.Exec(ctx, `update restore_tests set state = $2, reason = $3, ended_at = $4 where id = $1 and ended_at is null`,
			o.id, TestSkipped, "Stopped before it finished", now); err != nil {
			return err
		}
		rrows, err := d.Pool.Query(ctx, `select id from restores where test and service_id = $1 and state in ('preparing', 'checking')
			and detail->>'move' is null`, o.svc)
		if err != nil {
			return err
		}
		var ids []uuid.UUID
		for rrows.Next() {
			var id uuid.UUID
			_ = rrows.Scan(&id)
			ids = append(ids, id)
		}
		rrows.Close()
		for _, id := range ids {
			_, _ = d.Pool.Exec(ctx, `update restores set state = 'discarded', updated_at = $2 where id = $1`, id, now)
			d.discard(ctx, id)
		}
	}
	return nil
}
