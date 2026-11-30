// Tests for the restore-test schedule (Phase 8 rest, task 3): when tests run,
// which parts, big parts monthly, never, and the alert levels.
package backups_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestTestTimeAfterLatestDailyPolicy(t *testing.T) {
	loc, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 25, 12, 0, 0, 0, loc)
	policies := []backups.Policy{
		{Every: "day", At: "01:00"},
		{Every: "day", At: "02:00"},
		{Every: "hour", At: "00:00"},
	}
	got := backups.TestSlot(policies, loc, day)
	want := time.Date(2026, 11, 25, 4, 0, 0, 0, loc) // 02:00 + 2h
	if !got.Equal(want) {
		t.Fatalf("TestSlot = %v, want %v", got, want)
	}
}

func TestTestTimeWhenOnlyHourly(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 3, 10, 12, 0, 0, 0, loc)
	got := backups.TestSlot([]backups.Policy{{Every: "hour", At: "00:00"}}, loc, day)
	want := time.Date(2026, 3, 10, 4, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("TestSlot = %v, want %v", got, want)
	}
	got = backups.TestSlot(nil, loc, day)
	if !got.Equal(want) {
		t.Fatalf("empty policies TestSlot = %v, want %v", got, want)
	}
}

func TestWeekRunsEveryBackedUpPartSmallestFirst(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	dbSmall := w.database(t, "db-small")
	dbBig := w.database(t, "db-big")
	vol := w.appWithVolume(t, "shop-files")
	attachDB(t, w, dbSmall)
	attachDB(t, w, dbBig)
	attachVol(t, w, vol)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	insertOKRun(t, w, dbSmall, st, backups.PartDatabase, 100, now)
	insertOKRun(t, w, dbBig, st, backups.PartDatabase, 5000, now)
	insertOKRun(t, w, vol, st, backups.PartVolumes, 200, now)

	parts, err := d.PartsToTest(ctx, w.ws, backups.TestsWeek, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 3 {
		t.Fatalf("parts = %d, want 3: %+v", len(parts), parts)
	}
	if parts[0].Bytes != 100 || parts[1].Bytes != 200 || parts[2].Bytes != 5000 {
		t.Fatalf("order by size = %d, %d, %d", parts[0].Bytes, parts[1].Bytes, parts[2].Bytes)
	}
}

func TestOver20GBMonthly(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	db := w.database(t, "huge-db")
	attachDB(t, w, db)
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) // mid-month
	insertOKRun(t, w, db, st, backups.PartDatabase, 21<<30, now)

	mid, err := d.PartsToTest(ctx, w.ws, backups.TestsWeek, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(mid) != 0 {
		t.Fatalf("21 GiB part tested mid-month on week: %+v", mid)
	}
	first, err := d.PartsToTest(ctx, w.ws, backups.TestsWeek, true)
	if err != nil || len(first) != 1 {
		t.Fatalf("month-first week = %d, %v", len(first), err)
	}
}

func TestNeverRunsNothing(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	db := w.database(t, "notes-db")
	attachDB(t, w, db)
	now := time.Now().UTC()
	insertOKRun(t, w, db, st, backups.PartDatabase, 100, now)
	if _, err := w.exec(t, owner, "backups.tests.set", map[string]any{"setting": backups.TestsNever}); err != nil {
		t.Fatal(err)
	}
	parts, err := d.PartsToTest(ctx, w.ws, backups.TestsNever, true)
	if err != nil || len(parts) != 0 {
		t.Fatalf("never = %d, %v", len(parts), err)
	}
	if next, ok := backups.NextTest(ctx, w.pool, w.ws); ok {
		t.Fatalf("NextTest with never = %v, true", next)
	}
}

func TestFailedTestWakes(t *testing.T) {
	if got := alerts.LevelOf(alerts.KindRestoreTestFailed, alerts.Action, false, true); got != notify.Wake {
		t.Fatalf("LevelOf(restore-test-failed) = %q, want wake", got)
	}
	reason := "restored, but 0 tables; its backup had 4"
	alert := alerts.RestoreTestFailedAlert(uuid.New(), uuid.New(), "notes-db", reason)
	if alert.Cause == nil || alert.Cause.Line() != "Cause: "+reason {
		t.Fatalf("cause line = %q", alert.Cause.Line())
	}
}

func TestSkippedIsJustKeepIt(t *testing.T) {
	if got := alerts.LevelOf(alerts.KindRestoreTestSkipped, alerts.Advisory, false, false); got != notify.Keep {
		t.Fatalf("LevelOf(restore-test-skipped) = %q, want keep", got)
	}
}

func TestNoPassIn35DaysTellsToday(t *testing.T) {
	if got := alerts.LevelOf(alerts.KindRestoreTestNone, alerts.Action, false, false); got != notify.Today {
		t.Fatalf("LevelOf(restore-test-none) = %q, want today", got)
	}
	// Off while tests are never: the scheduler's checkNonePassed skips those
	// workspaces; the level itself stays Today when raised.
}

// --- helpers ---

func (w *world) database(t *testing.T, name string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(context.Background(), `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings)
		values ($1, $2, $3, 'database', $4, 'postgres', '18', '{"database":{"engine":"postgres","version":"18"}}')`,
		id, w.ws, w.env, name); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *world) appWithVolume(t *testing.T, name string) uuid.UUID {
	t.Helper()
	s, err := w.exec(t, owner, "service.create", map[string]any{
		"environmentId": w.env, "kind": "app", "name": name,
		"image": "ghcr.io/org/shop", "tag": "v1",
		"settings": map[string]any{"port": 3000, "volumes": []map[string]any{{"name": "data", "path": "/data"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s["id"].(uuid.UUID)
}

func attachDB(t *testing.T, w *world, svc uuid.UUID) {
	t.Helper()
	def, err := backups.DefaultPolicy(context.Background(), w.pool, w.ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.exec(t, owner, "backup.attach", map[string]any{
		"serviceId": svc, "policyId": def.ID, "parts": []string{backups.PartDatabase},
	}); err != nil {
		t.Fatal(err)
	}
}

func attachVol(t *testing.T, w *world, svc uuid.UUID) {
	t.Helper()
	def, err := backups.DefaultPolicy(context.Background(), w.pool, w.ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.exec(t, owner, "backup.attach", map[string]any{
		"serviceId": svc, "policyId": def.ID, "parts": []string{backups.PartVolumes, backups.PartSettings},
	}); err != nil {
		t.Fatal(err)
	}
}

func insertOKRun(t *testing.T, w *world, svc, st uuid.UUID, part string, bytes int64, at time.Time) {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	snap := "snap" + id.String()[:8]
	if _, err := w.pool.Exec(context.Background(), `insert into backup_runs
		(id, workspace_id, service_id, storage_id, server_id, part, status, snapshot_id, bytes, trigger, queued_at, started_at, finished_at)
		values ($1, $2, $3, $4, $5, $6, 'succeeded', $7, $8, 'schedule', $9, $9, $9)`,
		id, w.ws, svc, st, w.server, part, snap, bytes, at); err != nil {
		t.Fatal(err)
	}
}

// A slow restore test must not hold up the tick (issue #510): a due backup is
// still queued while a test runs, and a second tick does not start a second
// test run.
func TestSlowRestoreTestDoesNotHoldUpTheTick(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	db := x.database(t, "slow-db")
	attachDB(t, x.world, db)
	insertOKRun(t, x.world, db, x.st, backups.PartDatabase, 100, at(1, 0))
	gate := make(chan struct{})
	var calls atomic.Int32
	x.s.SetRunTest(func(context.Context, backups.PartRef) (backups.TestResult, error) {
		calls.Add(1)
		<-gate
		return backups.TestResult{State: backups.TestPassed}, nil
	})
	tick := func(now time.Time) {
		t.Helper()
		x.setNow(now)
		done := make(chan error, 1)
		go func() { done <- x.s.Tick(ctx) }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the tick waited for a restore test")
		}
	}
	tick(at(12, 0))
	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if calls.Load() != 1 {
		t.Fatalf("restore tests started = %d, want 1", calls.Load())
	}
	tick(at(12, 1)) // the first test is still running
	time.Sleep(100 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Fatalf("restore tests after a second tick = %d, want 1 (single flight)", n)
	}
	if len(x.runs(t, x.app)) == 0 {
		t.Fatal("no backup was queued while the restore test ran")
	}
	close(gate)
	x.s.Wait()
}

// The 35-day "no restore test passed" alert waits for a part to be 35 days
// old, and never applies to a part that keeps no data (#1052).
func TestNoPassAlertWaitsAndSkipsPartsWithoutData(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	now := time.Now()
	young := x.database(t, "young-db")
	attachDB(t, x.world, young)
	insertOKRun(t, x.world, young, x.st, backups.PartDatabase, 100, now.Add(-time.Minute))
	old := x.database(t, "old-db")
	attachDB(t, x.world, old)
	insertOKRun(t, x.world, old, x.st, backups.PartDatabase, 100, now.AddDate(0, 0, -40))
	web, err := x.exec(t, owner, "service.create", map[string]any{
		"environmentId": x.env, "kind": "app", "name": "plain-web", "image": "ghcr.io/org/web", "tag": "v1",
		"settings": map[string]any{"port": 3000},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{young, old, web["id"].(uuid.UUID)} {
		if _, err := x.pool.Exec(ctx, `update services set created_at = $2 where id = $1`, id, now.AddDate(0, 0, -40)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := x.pool.Exec(ctx, `update services set created_at = $2 where id = $1`, young, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := x.s.CheckNonePassed(ctx, now); err != nil {
		t.Fatal(err)
	}
	if x.ev.last("test-none young-db") != "" {
		t.Fatal("alerted for a part made minutes ago")
	}
	if x.ev.last("test-none plain-web") != "" {
		t.Fatal("alerted for a part that keeps no data")
	}
	if x.ev.last("test-none old-db") == "" {
		t.Fatal("no alert for a database with no passed test in 40 days")
	}
}
