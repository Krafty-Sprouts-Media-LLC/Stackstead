// Tests for automated restore tests (Phase 8 rest, task 2): one part, no
// address, counts compared, copy removed.
package backups_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// testWorld is a restore world with a succeeded database backup that recorded
// table counts.
type testWorld struct {
	*restoreWorld
	runID uuid.UUID
}

func newTestWorld(t *testing.T) *testWorld {
	t.Helper()
	r := newRestoreWorld(t)
	ctx := context.Background()
	// Newest database backup of notes-db with saved table count (after the
	// scheduled ticks, so RunTest picks this one).
	r.now = r.now.Add(time.Hour)
	runID := uuid.Must(uuid.NewV7())
	snap := strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := r.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status,
		snapshot_id, bytes, trigger, queued_at, started_at, finished_at, saved_tables)
		values ($1, $2, $3, $4, $5, 'database', 'succeeded', $6, 100, 'schedule', $7, $7, $7, 4)`,
		runID, r.ws, r.db, r.st, r.server, snap, r.now); err != nil {
		t.Fatal(err)
	}
	tw := &testWorld{restoreWorld: r, runID: runID}
	tw.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore {
			res := proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}
			if j.Backup.Into != nil && j.Backup.Into.Database != nil && j.Backup.Into.Database.Engine == "postgres" {
				res.Backup.Tables = []proto.Count{
					{Name: "a", N: 1}, {Name: "b", N: 1}, {Name: "c", N: 1}, {Name: "d", N: 1},
				}
				res.Backup.Saved = &proto.BackupSaved{Tables: 4}
			}
			if j.Backup.Into != nil && len(j.Backup.Into.Volumes) > 0 {
				res.Backup.Saved = &proto.BackupSaved{Files: 12}
			}
			return res, true
		}
		if j.Kind == proto.JobVolumeRemove {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}, true
		}
		return proto.JobResult{}, false
	}
	return tw
}

func (tw *testWorld) runDB(t *testing.T) backups.TestResult {
	t.Helper()
	res, err := tw.d.RunTest(context.Background(), backups.PartRef{WorkspaceID: tw.ws, ServiceID: tw.db, Part: backups.PartDatabase})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestTestCopyHasNoAddress(t *testing.T) {
	tw := newTestWorld(t)
	var sawAddress bool
	var netOK bool
	answer := tw.f.answer
	tw.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		return answer(s, j)
	}
	// Spy: after RunTest internals set ready, address must stay empty. We check
	// the restore row never got an address by watching Push (copies start) and
	// reading any test restore mid-flight via Actual after Push.
	origPush := tw.d.Push
	tw.d.Push = func(ctx context.Context, server uuid.UUID) error {
		rows, _ := tw.pool.Query(ctx, `select address, detail from restores where test order by created_at desc limit 1`)
		if rows.Next() {
			var addr string
			var detail []byte
			_ = rows.Scan(&addr, &detail)
			if addr != "" {
				sawAddress = true
			}
			if strings.Contains(string(detail), "ss-net-restore-") || strings.Contains(string(detail), `"suffix"`) {
				netOK = true
			}
		}
		rows.Close()
		// Confirm the copy is on the restore network.
		var copyID uuid.UUID
		_ = tw.pool.QueryRow(ctx, `select id from services where restore_of is not null order by created_at desc limit 1`).Scan(&copyID)
		if ds, _ := deploys.RunningOf(ctx, tw.pool, tw.d.Box, copyID); ds != nil {
			if strings.HasPrefix(ds.Network, "ss-net-restore-") {
				netOK = true
			}
		}
		if origPush != nil {
			return origPush(ctx, server)
		}
		return nil
	}
	res := tw.runDB(t)
	if res.State != backups.TestPassed {
		t.Fatalf("result = %+v", res)
	}
	if sawAddress {
		t.Fatal("a restore test got a temporary address")
	}
	if !netOK {
		t.Fatal("the copy was not on its own restore network")
	}
	var addr string
	_ = tw.pool.QueryRow(context.Background(), `select address from restores where test order by created_at desc limit 1`).Scan(&addr)
	if addr != "" {
		t.Fatalf("address left on the restore row: %q", addr)
	}
}

func TestTestPassesWhenCountsMatch(t *testing.T) {
	tw := newTestWorld(t)
	res := tw.runDB(t)
	if res.State != backups.TestPassed || res.Found.Tables != 4 || res.Expected == nil || res.Expected.Tables != 4 {
		t.Fatalf("result = %+v", res)
	}
}

func TestTestFailsOnEmptyCopy(t *testing.T) {
	tw := newTestWorld(t)
	tw.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore {
			res := proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Saved: &proto.BackupSaved{Tables: 0}}}
			return res, true
		}
		if j.Kind == proto.JobVolumeRemove {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}, true
		}
		return proto.JobResult{}, false
	}
	res := tw.runDB(t)
	if res.State != backups.TestFailed || res.Found.Tables != 0 {
		t.Fatalf("result = %+v", res)
	}
	if res.Reason != "restored, but 0 tables; its backup had 4" {
		t.Fatalf("reason = %q", res.Reason)
	}
}

func TestTestOfOldBackupOnlyOpens(t *testing.T) {
	tw := newTestWorld(t)
	ctx := context.Background()
	if _, err := tw.pool.Exec(ctx, `update backup_runs set saved_tables = null where id = $1`, tw.runID); err != nil {
		t.Fatal(err)
	}
	res := tw.runDB(t)
	if res.State != backups.TestPassed || res.Expected != nil {
		t.Fatalf("result = %+v", res)
	}
}

func TestCopyRemovedRightAfter(t *testing.T) {
	tw := newTestWorld(t)
	res := tw.runDB(t)
	if res.State != backups.TestPassed {
		t.Fatalf("result = %+v", res)
	}
	var n int
	_ = tw.pool.QueryRow(context.Background(), `select count(*) from services where restore_of = $1`, tw.db).Scan(&n)
	if n != 0 {
		t.Fatalf("copy still present: %d", n)
	}
}

func TestTestsNotInRestoreList(t *testing.T) {
	tw := newTestWorld(t)
	_ = tw.runDB(t)
	// A person's restore also exists.
	out := tw.start(t, map[string]any{"parts": []string{"volumes"}, "serviceId": tw.notes})
	list, err := backups.ListRestores(context.Background(), tw.pool, tw.ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if x.ID == out["id"].(uuid.UUID) {
			continue
		}
		// Any automated test restore must not appear.
		var isTest bool
		_ = tw.pool.QueryRow(context.Background(), `select test from restores where id = $1`, x.ID).Scan(&isTest)
		if isTest {
			t.Fatalf("list includes a test restore: %+v", x)
		}
	}
	var tests int
	_ = tw.pool.QueryRow(context.Background(), `select count(*) from restores where test`).Scan(&tests)
	if tests == 0 {
		t.Fatal("expected a test restore row to exist (hidden from the list)")
	}
	for _, x := range list {
		var isTest bool
		_ = tw.pool.QueryRow(context.Background(), `select test from restores where id = $1`, x.ID).Scan(&isTest)
		if isTest {
			t.Fatal("ListRestores returned a test restore")
		}
	}
}

func TestSkippedWhenNoRoom(t *testing.T) {
	tw := newTestWorld(t)
	if _, err := tw.pool.Exec(context.Background(), `update servers set name = 'apps-01' where id = $1`, tw.server); err != nil {
		t.Fatal(err)
	}
	tw.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore {
			return proto.JobResult{ID: j.ID, Message: "Not enough room: apps-01 needs 6.0 GB free, has 4.0 GB. Free some space, then try again."}, true
		}
		if j.Kind == proto.JobVolumeRemove {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}, true
		}
		return proto.JobResult{}, false
	}
	res := tw.runDB(t)
	if res.State != backups.TestSkipped {
		t.Fatalf("result = %+v", res)
	}
	if !strings.Contains(res.Reason, "apps-01") || !strings.Contains(res.Reason, "6.0 GB") || !strings.Contains(res.Reason, "4.0 GB") {
		t.Fatalf("reason = %q", res.Reason)
	}
	var n int
	_ = tw.pool.QueryRow(context.Background(), `select count(*) from services where restore_of is not null`).Scan(&n)
	if n != 0 {
		t.Fatalf("copy left behind after skip: %d", n)
	}
}

func TestSkippedWhilePersonRestores(t *testing.T) {
	tw := newTestWorld(t)
	_ = tw.start(t, map[string]any{"parts": []string{"database"}, "serviceId": tw.db, "withDatabases": []uuid.UUID{}})
	// Person restore of the database may be via the app; open a ready restore on the db service.
	ctx := context.Background()
	id := uuid.Must(uuid.NewV7())
	if _, err := tw.pool.Exec(ctx, `insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, created_at, updated_at, test)
		values ($1, $2, $3, $4, $5, '{database}', 'ready', $5, $5, false)`, id, tw.ws, tw.db, tw.st, tw.now); err != nil {
		t.Fatal(err)
	}
	res := tw.runDB(t)
	if res.State != backups.TestSkipped || !strings.Contains(res.Reason, "already running") {
		t.Fatalf("result = %+v", res)
	}
}

func TestLeftoverTestCopyRemovedOnStart(t *testing.T) {
	tw := newTestWorld(t)
	ctx := context.Background()
	copyID := uuid.Must(uuid.NewV7())
	restoreID := uuid.Must(uuid.NewV7())
	testID := uuid.Must(uuid.NewV7())
	suffix := "abcdef"
	if _, err := tw.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
		select $1, workspace_id, environment_id, kind, $2, image, tag, settings, id from services where id = $3`,
		copyID, "notes-db-restore-"+suffix, tw.db); err != nil {
		t.Fatal(err)
	}
	detail := []byte(`{"suffix":"` + suffix + `","server":"` + tw.server.String() + `","members":[{"live":"` + tw.db.String() + `","copy":"` + copyID.String() + `","name":"notes-db","kind":"database","engine":"postgres","parts":["database"],"points":{},"volumes":{}}]}`)
	if _, err := tw.pool.Exec(ctx, `insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, detail, created_at, updated_at, test)
		values ($1, $2, $3, $4, $5, '{database}', 'preparing', $6, $7, $5, $5, true)`,
		restoreID, tw.ws, tw.db, tw.st, tw.now, []byte(`{"`+tw.db.String()+`":"`+copyID.String()+`"}`), detail); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.pool.Exec(ctx, `insert into restore_tests (id, workspace_id, service_id, part, backup_run_id, state, started_at)
		values ($1, $2, $3, 'database', $4, 'skipped', $5)`, testID, tw.ws, tw.db, tw.runID, tw.now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := tw.s.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	var state, reason string
	var ended *time.Time
	if err := tw.pool.QueryRow(ctx, `select state, reason, ended_at from restore_tests where id = $1`, testID).Scan(&state, &reason, &ended); err != nil {
		t.Fatal(err)
	}
	if state != backups.TestSkipped || reason != "Stopped before it finished" || ended == nil {
		t.Fatalf("leftover test = %s %q ended=%v", state, reason, ended)
	}
	var n int
	_ = tw.pool.QueryRow(ctx, `select count(*) from services where id = $1`, copyID).Scan(&n)
	if n != 0 {
		t.Fatal("leftover test copy was not removed")
	}
}

// #1268: a restore test whose copy came back without the app's own owners
// passes on its counts and says so, in its reason and in Activity.
func TestTestSaysWhenTheOwnersWereNotKept(t *testing.T) {
	tw := newTestWorld(t)
	answer := tw.f.answer
	tw.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		res, ok := answer(s, j)
		if j.Kind == proto.JobBackupRestore && res.Backup != nil && j.Backup.Into.Database != nil {
			res.Backup.Owners, res.Backup.OwnersWhy = proto.OwnersNone, "the dump's table owners could not be read (it was empty)"
		}
		return res, ok
	}
	res := tw.runDB(t)
	want := "Restored without the app's own owners: the dump's table owners could not be read (it was empty). Its own database user may not reach these tables."
	if res.State != backups.TestPassed || res.Reason != want {
		t.Fatalf("result = %+v", res)
	}
	var n int
	_ = tw.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and action = 'backup.test' and summary like '%' || $2`, tw.ws, want).Scan(&n)
	if n != 1 {
		t.Fatalf("activity entries = %d", n)
	}
}

// #1290: a restore test whose copy made roles without a login says so.
func TestTestSaysRolesMadeWithoutALogin(t *testing.T) {
	tw := newTestWorld(t)
	answer := tw.f.answer
	tw.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		res, ok := answer(s, j)
		if j.Kind == proto.JobBackupRestore && res.Backup != nil && j.Backup.Into.Database != nil {
			res.Backup.Owners, res.Backup.NoLogin = proto.OwnersKept, []string{"reporter"}
		}
		return res, ok
	}
	res := tw.runDB(t)
	if res.State != backups.TestPassed || !strings.Contains(res.Reason, "Made without a login") || !strings.Contains(res.Reason, "reporter") {
		t.Fatalf("result = %+v", res)
	}
}

// A part's own newest restore test is on the tests status, so its panel can
// show why it failed (#1943).
func TestTestsStatusHasEachPartsNewest(t *testing.T) {
	tw := newTestWorld(t)
	ctx := context.Background()
	ins := func(state, reason string, ended time.Time) {
		if _, err := tw.pool.Exec(ctx, `insert into restore_tests (id, workspace_id, service_id, part, backup_run_id, state, reason, started_at, ended_at)
			values ($1, $2, $3, 'database', $4, $5, $6, $7, $7)`, uuid.Must(uuid.NewV7()), tw.ws, tw.db, tw.runID, state, reason, ended); err != nil {
			t.Fatal(err)
		}
	}
	ins("passed", "", tw.now.Add(-48*time.Hour))
	ins("failed", "The restored copy had no keys.", tw.now.Add(-time.Hour))
	got, err := backups.TestsOf(ctx, tw.pool, tw.ws, owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Parts) != 1 {
		t.Fatalf("Parts = %+v; want the one part's newest test", got.Parts)
	}
	p := got.Parts[0]
	if p.ServiceID != tw.db || p.Part != "database" || p.State != "failed" || p.Reason != "The restored copy had no keys." {
		t.Fatalf("part test = %+v; want the newest, failed, with its reason", p)
	}
}
