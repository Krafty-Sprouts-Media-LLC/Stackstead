// The server's one backup slot (#1950): every job that takes it has a time
// limit scaled to its size, is failed with a plain reason when it runs out
// (or when its helper's connection ended, which loses its result), has the
// helper stop it, and a run skipped behind a job names it.
package backups_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestSlotLimitScalesWithSizeAndIsNeverUnderAnHour(t *testing.T) {
	if got := backups.SlotLimit(0); got < time.Hour {
		t.Fatalf("unknown size: %v", got)
	}
	if got := backups.SlotLimit(1 << 20); got != time.Hour+time.Second/2 && got != time.Hour {
		t.Fatalf("tiny: %v", got)
	}
	small, big := backups.SlotLimit(1<<30), backups.SlotLimit(50<<30)
	if small < time.Hour || big <= small {
		t.Fatalf("1 GiB %v, 50 GiB %v", small, big)
	}
	if huge := backups.SlotLimit(100 << 40); huge != 6*time.Hour {
		t.Fatalf("huge: %v, want the 6 hour ceiling", huge)
	}
}

func TestBackupJobsCarryTheirSizedLimit(t *testing.T) {
	x := newSched(t)
	x.tick(t, at(2, 0))
	if len(x.f.sent) == 0 {
		t.Fatal("no job sent")
	}
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackup && j.Timeout < time.Hour {
			t.Fatalf("a backup's limit is %v, under an hour", j.Timeout)
		}
	}
}

func TestBaseBackupRetryBacksOff(t *testing.T) {
	want := []time.Duration{time.Hour, time.Hour, 2 * time.Hour, 4 * time.Hour, 8 * time.Hour, 8 * time.Hour}
	for fails, w := range want {
		if got := backups.BaseRetryAfter(fails); got != w {
			t.Fatalf("after %d failures: %v, want %v", fails, got, w)
		}
	}
}

// A backup that never ends on an online server is failed with its limit in
// words, the helper is told to stop it, and the server runs the next one.
func TestStuckBackupIsFailedAndItsSlotFreed(t *testing.T) {
	defer backups.SetSlotLimits(30*time.Millisecond, 30*time.Millisecond, 20*time.Millisecond, time.Hour)()
	x := newSched(t)
	second := x.service(t, "shop-worker")
	x.f.hang.Store(true)
	x.setNow(at(2, 0))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	x.s.Wait()
	all := append(x.runs(t, x.app), x.runs(t, second)...)
	var failed []backups.Run
	for _, r := range all {
		if r.Status == backups.RunFailed {
			failed = append(failed, r)
		}
	}
	if len(failed) != 1 || !strings.Contains(failed[0].Reason, "did not finish within") || !strings.Contains(failed[0].Reason, "backup slot was freed") {
		t.Fatalf("runs = %+v", all)
	}
	x.f.mu.Lock()
	cancelled := len(x.f.cancelled)
	x.f.mu.Unlock()
	if cancelled == 0 {
		t.Fatal("the helper was not told to stop the job")
	}
	// The slot is free: the run that waited starts.
	x.f.hang.Store(false)
	x.tick(t, at(2, 5))
	x.tick(t, at(2, 6))
	done := 0
	for _, r := range append(x.runs(t, x.app), x.runs(t, second)...) {
		if r.Status == backups.RunSucceeded {
			done++
		}
	}
	if done == 0 {
		t.Fatalf("nothing ran after the slot was freed: %+v", append(x.runs(t, x.app), x.runs(t, second)...))
	}
}

// A job whose helper's connection ended is failed at once, though the server
// is online again: the helper stops its jobs with the connection.
func TestRunLostWithItsHelperConnectionIsFailedAtOnce(t *testing.T) {
	defer backups.SetSlotLimits(time.Hour, time.Hour, time.Minute, 10*time.Millisecond)()
	x := newSched(t)
	var mu sync.Mutex
	since := time.Now().Add(-time.Hour)
	x.d.ConnectedSince = func(uuid.UUID) (time.Time, bool) {
		mu.Lock()
		defer mu.Unlock()
		return since, true
	}
	x.f.hang.Store(true)
	x.setNow(at(2, 0))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for x.f.byKindCount(proto.JobBackup) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	since = time.Now().Add(time.Second) // the helper reconnected after the job was sent: its job is gone
	mu.Unlock()
	x.s.Wait()
	var failed *backups.Run
	for _, r := range x.runs(t, x.app) {
		if r.Status == backups.RunFailed {
			failed = &r
		}
	}
	if failed == nil || !strings.Contains(failed.Reason, "reconnected") {
		t.Fatalf("runs = %+v", x.runs(t, x.app))
	}
}

// A connection that began before the job was sent carried it: not lost.
func TestRunSentOnTheCurrentConnectionIsNotLost(t *testing.T) {
	defer backups.SetSlotLimits(30*time.Millisecond, 30*time.Millisecond, 20*time.Millisecond, 5*time.Millisecond)()
	x := newSched(t)
	x.d.ConnectedSince = func(uuid.UUID) (time.Time, bool) { return time.Now().Add(-time.Minute), true }
	x.f.hang.Store(true)
	x.setNow(at(2, 0))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	x.s.Wait()
	for _, r := range x.runs(t, x.app) {
		if r.Status == backups.RunFailed && strings.Contains(r.Reason, "reconnected") {
			t.Fatalf("a job on the current connection was called lost: %+v", r)
		}
	}
}

// After a try that ran out of its time, the next gets the longest limit.
func TestRunAfterOneThatRanOutOfTimeGetsTheLongestLimit(t *testing.T) {
	x := newSched(t)
	x.tick(t, at(1, 0)) // first points, taken
	if _, err := x.pool.Exec(context.Background(), `delete from backup_runs`); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(context.Background(), `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, reason, trigger, queued_at, started_at, finished_at)
		values (gen_random_uuid(), $1, $2, $3, $4, 'settings', 'failed', 'This settings backup did not finish within 3 hours, so it was stopped.', 'schedule', $5, $5, $5)`,
		x.ws, x.app, x.st, x.server, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	next := backups.Run{WorkspaceID: x.ws, ServiceID: x.app, StorageID: x.st, ServerID: x.server, Part: "settings", Trigger: "now"}
	if _, err := backups.QueueRun(context.Background(), x.pool, &next); err != nil {
		t.Fatal(err)
	}
	x.f.mu.Lock()
	x.f.sent = nil
	x.f.mu.Unlock()
	x.tick(t, at(2, 0))
	x.tick(t, at(2, 1))
	x.tick(t, at(2, 2))
	found := false
	x.f.mu.Lock()
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackup && j.Timeout == 6*time.Hour {
			found = true
		}
	}
	x.f.mu.Unlock()
	if !found {
		t.Fatalf("no backup got the longest limit: %+v", x.f.sent)
	}
}

func (f *fleet) byKindCount(k proto.JobKind) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.byKind[k]
}

// A run skipped behind a base backup says which one, where and since when.
func TestSkippedRunNamesTheBaseBackupThatHeldTheServer(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	ctx := context.Background()
	db := x.archivingDatabase(t, "ingenuary", "0a1")
	x.cover(t, db)
	x.tick(t, at(1, 0))
	g := x.gens(t, db)[0]
	if _, err := x.pool.Exec(ctx, `insert into pitr_base_backups (id, workspace_id, service_id, generation_id, server_id, trigger, status, queued_at, started_at)
		values ($1, $2, $3, $4, $5, 'nightly', 'running', $6, $6)`, uuid.New(), x.ws, db, g.ID, x.server, at(3, 0)); err != nil {
		t.Fatal(err)
	}
	r := backups.Run{WorkspaceID: x.ws, ServiceID: x.app, StorageID: x.st, ServerID: x.server, Part: "settings", Trigger: "schedule"}
	if _, err := backups.QueueRun(ctx, x.pool, &r); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `update backup_runs set queued_at = $2 where id = $1`, r.ID, at(3, 5)); err != nil {
		t.Fatal(err)
	}
	// Online, it waits its turn for 12 hours, not 2 (#2082).
	x.tick(t, at(5, 30))
	for _, run := range x.runs(t, x.app) {
		if run.ID == r.ID && run.Status == backups.RunSkipped {
			t.Fatalf("skipped after 2 hours on an online server: %q", run.Reason)
		}
	}
	x.tick(t, at(15, 30))
	var got string
	for _, run := range x.runs(t, x.app) {
		if run.ID == r.ID {
			got = run.Reason
		}
	}
	want := "Skipped: ingenuary's database base backup had been running on main-01 since 03:00 UTC and kept the server busy for over 12 hours, so this backup could not start."
	if got != want {
		t.Fatalf("reason = %q\nwant     %q", got, want)
	}
}

// A run skipped behind another backup says which, and a queued base backup
// skipped behind one says so too.
func TestSkippedRunAndBaseNameTheBackupThatHeldTheServer(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	ctx := context.Background()
	db := x.archivingDatabase(t, "ingenuary", "0a1")
	x.cover(t, db)
	x.tick(t, at(1, 0))
	g := x.gens(t, db)[0]
	// The first points that tick queued would collide with the two below.
	if _, err := x.pool.Exec(ctx, `delete from backup_runs`); err != nil {
		t.Fatal(err)
	}
	holder := backups.Run{WorkspaceID: x.ws, ServiceID: db, StorageID: x.st, ServerID: x.server, Part: "database", Trigger: "schedule"}
	if _, err := backups.QueueRun(ctx, x.pool, &holder); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `update backup_runs set status = 'running', started_at = $2 where id = $1`, holder.ID, at(3, 0)); err != nil {
		t.Fatal(err)
	}
	queued := backups.Run{WorkspaceID: x.ws, ServiceID: x.app, StorageID: x.st, ServerID: x.server, Part: "settings", Trigger: "schedule"}
	if _, err := backups.QueueRun(ctx, x.pool, &queued); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `update backup_runs set queued_at = $2 where id = $1`, queued.ID, at(3, 5)); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `delete from pitr_base_backups where generation_id = $1`, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `insert into pitr_base_backups (id, workspace_id, service_id, generation_id, server_id, trigger, status, queued_at)
		values ($1, $2, $3, $4, $5, 'nightly', 'queued', $6)`, uuid.New(), x.ws, db, g.ID, x.server, at(3, 6)); err != nil {
		t.Fatal(err)
	}
	// The server is online, so the run is not freed as dropped; the queued one
	// waits 12 hours for it (#2082), and so does the base backup (#2237).
	x.tick(t, at(6, 0))
	if b := x.bases(t, g.ID); len(b) != 1 || b[0].Status != "queued" {
		t.Fatalf("after 3 hours behind a running backup: %+v", b)
	}
	x.tick(t, at(15, 30))
	for _, run := range x.runs(t, x.app) {
		if run.ID == queued.ID && run.Reason != "Skipped: ingenuary's database backup had been running on main-01 since 03:00 UTC and kept the server busy for over 12 hours, so this backup could not start." {
			t.Fatalf("run reason = %q", run.Reason)
		}
	}
	b := x.bases(t, g.ID)
	if len(b) != 1 || b[0].Status != "skipped" ||
		b[0].Reason != "Skipped: ingenuary's database backup had been running on main-01 since 03:00 UTC, so this base backup could not start." {
		t.Fatalf("bases = %+v", b)
	}
}

// With nothing known to hold the server, the old words stay.
func TestSkippedRunOfAnOfflineServerKeepsItsWords(t *testing.T) {
	x := newSched(t)
	x.f.online[x.server] = false
	x.tick(t, at(2, 0))
	x.tick(t, at(4, 1))
	for _, r := range x.runs(t, x.app) {
		if r.Status == backups.RunSkipped && r.Reason != "Skipped: the server was busy or offline for over 2 hours, so this backup did not start." {
			t.Fatalf("reason = %q", r.Reason)
		}
	}
}

// #2009: while a job this control server runs holds the server's slot,
// within its own limit, the runs queued behind it wait for it instead of
// being skipped after 2 hours (a weekly storage clean-up that took hours
// cost every app on biokpo its daily backup); after 12 hours they are
// skipped, saying so.
func TestQueuedRunsWaitForAJobThatHoldsTheServer(t *testing.T) {
	defer backups.SetSlotLimits(5*time.Second, 5*time.Second, time.Second, time.Hour)()
	x := newSched(t)
	second := x.service(t, "shop-worker")
	x.f.hang.Store(true)
	x.setNow(at(2, 0))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for x.f.byKindCount(proto.JobBackup) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if x.f.byKindCount(proto.JobBackup) == 0 {
		t.Fatal("no backup took the slot")
	}
	runs := func() []backups.Run { return append(x.runs(t, x.app), x.runs(t, second)...) }
	// Three hours on, the job still holds the slot: nothing is skipped.
	x.setNow(at(5, 0))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	queued := 0
	for _, r := range runs() {
		if r.Status == backups.RunSkipped {
			t.Fatalf("a run was skipped while a running job held the server: %+v", r)
		}
		if r.Status == backups.RunQueued {
			queued++
		}
	}
	if queued == 0 {
		t.Fatalf("no run waited behind the job: %+v", runs())
	}
	// Past 12 hours they are skipped, saying how long the server was held.
	x.setNow(at(14, 30))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	skipped := 0
	for _, r := range runs() {
		if r.Status == backups.RunSkipped {
			skipped++
			if !strings.Contains(r.Reason, "kept the server busy for over 12 hours") {
				t.Errorf("reason = %q", r.Reason)
			}
		}
	}
	if skipped == 0 {
		t.Fatalf("nothing was skipped after 12 hours: %+v", runs())
	}
	x.f.hang.Store(false)
	x.s.Wait()
}
