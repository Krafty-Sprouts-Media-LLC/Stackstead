// Tests for the scheduler: runs queue at their policy's time, one at a time
// per server, stale ones are skipped, "Back up now" never doubles a run, a
// failing storage leaves a backup "in one place only", late and failing
// services are reported, points are kept for good, undo points go after 7
// days, and storages are pruned weekly.
package backups_test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var developer = actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleDeveloper}

// events records what the scheduler reports.
type events struct {
	mu   sync.Mutex
	list []string
	// waits: each look's set of servers waiting for the key, kept apart so
	// the event lists other tests compare stay as they were.
	waits []map[uuid.UUID]bool
}

func (e *events) add(s string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, s)
}

func (e *events) Failing(_ context.Context, _, _ uuid.UUID, name, reason string) {
	e.add("failing " + name + ": " + reason)
}
func (e *events) Late(_ context.Context, _, _ uuid.UUID, name string, _ *time.Time) {
	e.add("late " + name)
}
func (e *events) Recovered(_ context.Context, _, _ uuid.UUID, name string) {
	e.add("recovered " + name)
}
func (e *events) StorageHasRoom(context.Context, uuid.UUID, uuid.UUID) {}

func (e *events) StorageNearlyFull(_ context.Context, _, _ uuid.UUID, name string, used, limit int64) {
	e.add("full " + name)
}
func (e *events) TestFailed(_ context.Context, _, _ uuid.UUID, name, reason string) {
	e.add("test-failed " + name + ": " + reason)
}
func (e *events) TestSkipped(_ context.Context, _, _ uuid.UUID, name, reason string) {
	e.add("test-skipped " + name + ": " + reason)
}
func (e *events) TestRecovered(context.Context, uuid.UUID, uuid.UUID) {}
func (e *events) TestNone(_ context.Context, _, _ uuid.UUID, name string) {
	e.add("test-none " + name)
}
func (e *events) TestNoneClear(context.Context, uuid.UUID, uuid.UUID) {}
func (e *events) KeyWaiting(_ context.Context, _, _ uuid.UUID, name, reason string) {
	e.add("key-waiting " + name + ": " + reason)
}
func (e *events) KeyWaitsAre(_ context.Context, waiting map[uuid.UUID]bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.waits = append(e.waits, waiting)
}
func (e *events) MoveChoose(_ context.Context, _, _ uuid.UUID, app, _, _ string, _ uuid.UUID, _ string) {
	e.add("move-choose " + app)
}
func (e *events) MoveChosen(context.Context, uuid.UUID, uuid.UUID) { e.add("move-chosen") }
func (e *events) MoveOldCopy(_ context.Context, _, _ uuid.UUID, app, from, _ string) {
	e.add("move-old-copy " + app + " on " + from)
}
func (e *events) WALStopped(_ context.Context, _, _ uuid.UUID, name, words, _ string) {
	e.add("wal-stopped " + name + ": " + words)
}
func (e *events) WALDropped(_ context.Context, _, _ uuid.UUID, name, words string) {
	e.add("wal-dropped " + name + ": " + words)
}
func (e *events) WALNotCopied(_ context.Context, _, _ uuid.UUID, name, words, reason string) {
	e.add("wal-not-copied " + name + ": " + words + " | " + reason)
}
func (e *events) WALSending(context.Context, uuid.UUID, uuid.UUID) { e.add("wal-sending") }

// last is the newest event that starts with prefix, or "".
func (e *events) last(prefix string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := len(e.list) - 1; i >= 0; i-- {
		if strings.HasPrefix(e.list[i], prefix) {
			return e.list[i]
		}
	}
	return ""
}

func (e *events) count(prefix string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, s := range e.list {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

// sched is a world with a tested storage, a clock and a scheduler.
type sched struct {
	*world
	f     *fleet
	d     *backups.Deps
	s     *backups.Scheduler
	clock sync.Mutex // the restore-test goroutine reads the time while a test sets it
	now   time.Time
	ev    *events
	st    uuid.UUID
	// undeployed are parts a test keeps never deployed: tick marks every other
	// part the test made as deployed (#1683).
	undeployed []uuid.UUID
}

func newSched(t *testing.T) *sched {
	t.Helper()
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	x := &sched{world: w, f: f, d: d, now: time.Date(2026, 11, 17, 2, 0, 0, 0, time.UTC), ev: &events{}}
	d.Now = x.getNow
	d.Notify = x.ev
	x.st = w.readyStorage(t, f)
	x.s = backups.NewScheduler(d)
	return x
}

func (x *sched) getNow() time.Time {
	x.clock.Lock()
	defer x.clock.Unlock()
	return x.now
}

func (x *sched) setNow(t time.Time) {
	x.clock.Lock()
	defer x.clock.Unlock()
	x.now = t
}

func (x *sched) tick(t *testing.T, at time.Time) {
	t.Helper()
	// The parts these tests make run: the schedule leaves a part never
	// deployed (#1683), so each tick counts them as deployed, except those a
	// test keeps undeployed.
	if _, err := x.pool.Exec(context.Background(), `update services set live_settings = settings, live_image = image, live_tag = tag
		where restore_of is null and live_settings is null and not (id = any($1))`, append([]uuid.UUID{}, x.undeployed...)); err != nil {
		t.Fatal(err)
	}
	x.setNow(at)
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	x.s.Wait()
}

func (x *sched) runs(t *testing.T, svc uuid.UUID) []backups.Run {
	t.Helper()
	list, err := backups.Runs(context.Background(), x.pool, x.ws, backups.RunFilter{ServiceID: &svc})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (x *sched) coverage(t *testing.T, svc uuid.UUID) backups.ServiceCoverage {
	t.Helper()
	list, err := backups.Coverage(context.Background(), x.pool, x.ws, owner, x.getNow())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list {
		if c.ServiceID == svc {
			return c
		}
	}
	t.Fatalf("no coverage for %s", svc)
	return backups.ServiceCoverage{}
}

func at(h, m int) time.Time { return time.Date(2026, 11, 17, h, m, 0, 0, time.UTC) }

func TestDailyPolicyQueuesOnceAtItsTime(t *testing.T) {
	x := newSched(t)
	x.tick(t, at(2, 0)) // a newly protected service gets its first point at once
	if n := len(x.runs(t, x.app)); n != 1 {
		t.Fatalf("runs after first tick = %d, want 1", n)
	}
	x.tick(t, at(2, 59))
	if n := len(x.runs(t, x.app)); n != 1 {
		t.Fatalf("runs before 03:00 = %d, want 1", n)
	}
	x.tick(t, at(3, 11)) // 03:00 plus up to 10 minutes
	x.tick(t, at(3, 12))
	runs := x.runs(t, x.app)
	if len(runs) != 2 || runs[0].Status != backups.RunSucceeded || runs[0].Part != "settings" {
		t.Fatalf("runs = %+v", runs)
	}
	if runs[0].SnapshotID == "" || runs[0].Bytes != 100 {
		t.Fatalf("run = %+v", runs[0])
	}
	if c := x.coverage(t, x.app); c.State != "covered" {
		t.Fatalf("coverage = %+v", c)
	}
}

func TestOneRunAtATimePerServer(t *testing.T) {
	x := newSched(t)
	second := x.service(t, "shop-worker")
	x.f.gate = make(chan struct{})
	x.setNow(at(2, 0))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for x.f.backups.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := x.s.Tick(context.Background()); err != nil { // the server is busy
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if n := x.f.backups.Load(); n != 1 {
		t.Fatalf("backups sent while one ran = %d, want 1", n)
	}
	close(x.f.gate)
	x.s.Wait()
	x.tick(t, at(2, 1))
	if n := x.f.backups.Load(); n != 2 {
		t.Fatalf("backups after the first ended = %d, want 2", n)
	}
	if r := x.runs(t, second); len(r) != 1 || r[0].Status != backups.RunSucceeded {
		t.Fatalf("second service runs = %+v", r)
	}
}

func TestQueuedOverTwoHoursIsSkipped(t *testing.T) {
	x := newSched(t)
	x.f.online[x.server] = false
	x.tick(t, at(2, 0))
	x.tick(t, at(4, 1))
	runs := x.runs(t, x.app)
	var skipped *backups.Run
	for i := range runs {
		if runs[i].Status == backups.RunSkipped {
			skipped = &runs[i]
		}
	}
	if skipped == nil || !strings.Contains(skipped.Reason, "2 hours") {
		t.Fatalf("runs = %+v", runs)
	}
	if x.ev.count("failing shop-web") != 1 {
		t.Fatalf("events = %v", x.ev.list)
	}
}

// #2082: an online server's queue is worked through, however slow: a run is not
// skipped because no other holds the slot at that instant.
func TestAnOnlineServersQueueIsNotSkipped(t *testing.T) {
	x := newSched(t)
	x.service(t, "shop-worker")
	x.service(t, "shop-jobs")
	x.tick(t, at(2, 0))
	x.tick(t, at(4, 15))
	x.tick(t, at(4, 16))
	var n, skipped int
	if err := x.pool.QueryRow(context.Background(), `select count(*) filter (where status = 'succeeded'), count(*) filter (where status = 'skipped') from backup_runs
		where queued_at < $1`, at(2, 30)).Scan(&n, &skipped); err != nil {
		t.Fatal(err)
	}
	if skipped != 0 || n != 3 {
		t.Fatalf("%d done and %d skipped of the three queued at 02:00", n, skipped)
	}
}

// #2082: a helper that reconnects, or a control server that restarted a moment
// ago, is no server that was away for 2 hours.
func TestAShortReconnectSkipsNothing(t *testing.T) {
	x := newSched(t)
	seen := func(at time.Time) {
		if _, err := x.pool.Exec(context.Background(), `update servers set last_seen_at = $2 where id = $1`, x.server, at); err != nil {
			t.Fatal(err)
		}
	}
	x.f.online[x.server] = false
	seen(at(2, 0))
	x.tick(t, at(2, 0))
	seen(at(4, 14))
	x.tick(t, at(4, 15))
	for _, r := range x.runs(t, x.app) {
		if r.Status == backups.RunSkipped {
			t.Fatalf("skipped a minute after the server was heard from: %q", r.Reason)
		}
	}
	// Really away for over 2 hours: skipped, saying so.
	x.tick(t, at(6, 20))
	var said bool
	for _, r := range x.runs(t, x.app) {
		said = said || r.Status == backups.RunSkipped && strings.Contains(r.Reason, "offline for over 2 hours")
	}
	if !said {
		t.Fatalf("runs = %+v", x.runs(t, x.app))
	}
}

func TestReturningServerRunsOnlyFreshRuns(t *testing.T) {
	x := newSched(t)
	x.f.online[x.server] = false
	x.tick(t, at(2, 0))
	x.tick(t, at(4, 1)) // the 02:00 run is skipped; the 03:00 slot queues one
	x.f.online[x.server] = true
	x.tick(t, at(5, 0))
	x.tick(t, at(5, 1))
	if n := x.f.backups.Load(); n != 1 {
		t.Fatalf("backups sent when the server came back = %d, want 1", n)
	}
}

func TestBackUpNowWhileQueued(t *testing.T) {
	x := newSched(t)
	x.f.online[x.server] = false
	x.tick(t, at(2, 0))
	out, err := x.exec(t, developer, "backup.run", map[string]any{"serviceId": x.app})
	if err != nil {
		t.Fatal(err)
	}
	if out["alreadyQueued"] != true {
		t.Fatalf("back up now = %v", out)
	}
	if n := len(x.runs(t, x.app)); n != 1 {
		t.Fatalf("runs = %d, want 1", n)
	}
}

func TestBackUpNowQueuesEveryPart(t *testing.T) {
	x := newSched(t)
	out, err := x.exec(t, developer, "backup.run", map[string]any{"serviceId": x.app})
	if err != nil || out["queued"] != 1 {
		t.Fatalf("back up now = %v, %v", out, err)
	}
	if r := x.runs(t, x.app); len(r) != 1 || r[0].Trigger != "manual" {
		t.Fatalf("runs = %+v", r)
	}
	if _, err := x.exec(t, viewer, "backup.run", map[string]any{"serviceId": x.app}); err == nil {
		t.Fatal("a viewer started a backup")
	}
}

// secondStorage adds a tested storage in another bucket and puts it in the
// default policy.
func (x *sched) secondStorage(t *testing.T, bucket string) uuid.UUID {
	t.Helper()
	in := storageInput()
	in["name"], in["bucket"] = "R2 copy", bucket
	out, err := x.exec(t, admin, "backup.storage.save", in)
	if err != nil {
		t.Fatal(err)
	}
	id := out["id"].(uuid.UUID)
	if out, err := x.exec(t, admin, "backup.storage.test", map[string]any{"id": id}); err != nil || out["ok"] != true {
		t.Fatalf("test = %v %v", out, err)
	}
	def, _ := backups.DefaultPolicy(context.Background(), x.pool, x.ws)
	if _, err := x.exec(t, admin, "backup.policy.save", map[string]any{"id": def.ID, "name": def.Name, "every": "day", "at": "03:00",
		"keepDaily": 7, "keepWeekly": 4, "keepMonthly": 6, "storageIds": []uuid.UUID{x.st, id}}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOneStorageFailsShowsOnePlace(t *testing.T) {
	x := newSched(t)
	x.secondStorage(t, "r2-copy")
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && strings.Contains(j.Backup.Repo.URL, "/r2-copy/") {
			return proto.JobResult{ID: j.ID, Message: "The settings backup failed: Access Denied."}, true
		}
		return proto.JobResult{}, false
	}
	x.tick(t, at(2, 0))
	x.tick(t, at(2, 1))
	runs := x.runs(t, x.app)
	if len(runs) != 2 {
		t.Fatalf("runs = %+v", runs)
	}
	failed := 0
	for _, r := range runs {
		if r.Status == backups.RunFailed {
			failed++
			if !strings.Contains(r.Reason, "Access Denied") {
				t.Fatalf("reason = %q", r.Reason)
			}
		}
	}
	if failed != 1 {
		t.Fatalf("failed runs = %d", failed)
	}
	c := x.coverage(t, x.app)
	if c.State != "one-place" || len(c.Parts) != 1 || c.Parts[0].Held != 1 || c.Parts[0].Wanted != 2 {
		t.Fatalf("coverage = %+v", c)
	}
	if n := x.ev.count("failing shop-web"); n != 1 {
		t.Fatalf("failing events = %d (%v)", n, x.ev.list)
	}
}

func TestRecoveredAfterFailing(t *testing.T) {
	x := newSched(t)
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup {
			return proto.JobResult{ID: j.ID, Message: "Access Denied."}, true
		}
		return proto.JobResult{}, false
	}
	x.tick(t, at(2, 0))
	if c := x.coverage(t, x.app); c.State != "failing" {
		t.Fatalf("coverage = %+v", c)
	}
	x.f.answer = nil
	if _, err := x.exec(t, developer, "backup.run", map[string]any{"serviceId": x.app}); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 5))
	if x.ev.count("recovered shop-web") != 1 || x.coverage(t, x.app).State != "covered" {
		t.Fatalf("events = %v", x.ev.list)
	}
}

func TestLateAfter26Hours(t *testing.T) {
	x := newSched(t)
	x.tick(t, at(2, 0))
	x.f.online[x.server] = false
	x.tick(t, at(2, 0).Add(25*time.Hour))
	if x.ev.count("late") != 0 {
		t.Fatalf("late too early: %v", x.ev.list)
	}
	x.tick(t, at(2, 0).Add(27*time.Hour))
	if x.ev.count("late shop-web") != 1 || x.coverage(t, x.app).State != "late" {
		t.Fatalf("events = %v, coverage = %+v", x.ev.list, x.coverage(t, x.app))
	}
}

func TestHourlyLateAfterThreeFailures(t *testing.T) {
	x := newSched(t)
	out, err := x.exec(t, admin, "backup.policy.save", map[string]any{"name": "Hourly", "every": "hour", "keepHourly": 24, "storageIds": []uuid.UUID{x.st}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.exec(t, admin, "backup.attach", map[string]any{"serviceId": x.app, "policyId": out["id"], "parts": []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup {
			return proto.JobResult{ID: j.ID, Message: "Access Denied."}, true
		}
		return proto.JobResult{}, false
	}
	x.tick(t, at(2, 11))
	x.tick(t, at(3, 11))
	if x.ev.count("late") != 0 {
		t.Fatalf("late after two failures: %v", x.ev.list)
	}
	x.tick(t, at(4, 11))
	// Late may be told twice: by the third failure as it finishes and by the
	// tick's sweep, in either order. The alerts engine keeps one open alert
	// per service, so the person hears once.
	if x.ev.count("late shop-web") == 0 {
		t.Fatalf("not late after three failures: %v", x.ev.list)
	}
}

func TestKeepTagsAndRetentionKeepsTag(t *testing.T) {
	x := newSched(t)
	x.tick(t, at(2, 0))
	var backup proto.Job
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackup {
			backup = j
		}
	}
	if k := backup.Backup.Keep; k == nil || k.Daily != 7 || k.Weekly != 4 || k.Monthly != 6 {
		t.Fatalf("retention sent = %+v", backup.Backup.Keep)
	}
	tags := strings.Join(backup.Backup.Tags, ",")
	if !strings.Contains(tags, "service:"+x.app.String()) || !strings.Contains(tags, "run:") {
		t.Fatalf("tags = %q", tags)
	}
	run := x.runs(t, x.app)[0]
	if _, err := x.exec(t, developer, "backup.keep", map[string]any{"runId": run.ID, "keep": true}); err == nil {
		t.Fatal("a developer kept a point for good")
	}
	if _, err := x.exec(t, admin, "backup.keep", map[string]any{"runId": run.ID, "keep": true}); err != nil {
		t.Fatal(err)
	}
	last := x.f.sent[len(x.f.sent)-1]
	// Found by its run tag: restic gives a tagged point a new name (C1).
	if last.Kind != proto.JobBackupTag || strings.Join(last.Backup.Tags, ",") != "run:"+run.ID.String() || strings.Join(last.Backup.TagAdd, ",") != "keep" {
		t.Fatalf("tag job = %+v", last)
	}
	if r := x.runs(t, x.app)[0]; !r.Kept {
		t.Fatal("the run is not marked kept")
	}
}

func TestStorage95PercentEvent(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	if _, err := x.pool.Exec(ctx, `update backup_storages set limit_bytes = 1000, used_bytes = 900 where id = $1`, x.st); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 0)) // adds 100 bytes: 1000 of 1000
	if x.ev.count("full B2 main") != 1 {
		t.Fatalf("events = %v", x.ev.list)
	}
}

// Review Focus 4: a server that has not been given the key yet keeps its
// runs waiting (no failure, no message); they run once the key arrives, and
// only after 2 hours are they skipped, saying why.
func TestRunWaitsForTheKey(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	var wrapped []byte
	_ = x.pool.QueryRow(ctx, `select wrapped from backup_key_wraps`).Scan(&wrapped)
	if _, err := x.pool.Exec(ctx, `delete from backup_key_wraps`); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 0))
	if r := x.runs(t, x.app); len(r) != 1 || r[0].Status != backups.RunQueued || x.f.backups.Load() != 0 || x.ev.count("failing") != 0 {
		t.Fatalf("runs = %+v, backups sent %d, events %v", r, x.f.backups.Load(), x.ev.list)
	}
	if _, err := x.pool.Exec(ctx, `insert into backup_key_wraps (workspace_id, server_id, wrapped) values ($1, $2, $3)`, x.ws, x.server, wrapped); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 30))
	if r := x.runs(t, x.app); r[0].Status != backups.RunSucceeded {
		t.Fatalf("after the key arrived = %+v", r)
	}
}

func TestRunWithoutKeySkippedAfterTwoHoursSaysWhy(t *testing.T) {
	x := newSched(t)
	if _, err := x.pool.Exec(context.Background(), `delete from backup_key_wraps`); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 0))
	x.tick(t, at(4, 1))
	var skipped *backups.Run
	for _, r := range x.runs(t, x.app) {
		if r.Status == backups.RunSkipped {
			skipped = &r
		}
	}
	if skipped == nil || !strings.Contains(skipped.Reason, "has not been given the backup key yet") || !strings.Contains(skipped.Reason, "recovery kit") {
		t.Fatalf("runs = %+v", x.runs(t, x.app))
	}
}

// A server that drops offline in the middle of a backup frees its slot after
// 10 minutes, so its other runs go once it is back; the lost run's late
// result does not overwrite what was recorded.
func TestRunOfServerThatDroppedFreesTheSlot(t *testing.T) {
	x := newSched(t)
	second := x.service(t, "shop-worker")
	x.f.gate = make(chan struct{})
	x.setNow(at(2, 0))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for x.f.backups.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	x.f.mu.Lock()
	x.f.online[x.server] = false
	x.f.mu.Unlock()
	x.setNow(at(2, 11))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	x.f.mu.Lock()
	x.f.online[x.server] = true
	x.f.mu.Unlock()
	x.setNow(at(2, 12))
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for x.f.backups.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := x.f.backups.Load(); n != 2 {
		t.Fatalf("backups started = %d, want 2 (the slot was freed)", n)
	}
	close(x.f.gate)
	x.s.Wait()
	all := append(x.runs(t, x.app), x.runs(t, second)...)
	failed := 0
	for _, r := range all {
		if r.Status == backups.RunFailed && strings.Contains(r.Reason, "offline") {
			failed++
		}
	}
	if failed != 1 {
		t.Fatalf("runs = %+v", all)
	}
}

func TestUndoPointsForgottenAfter7Days(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	for _, u := range []struct {
		snap string
		age  time.Duration
	}{{"0dd0aaaa", 8 * 24 * time.Hour}, {"0dd0bbbb", 6 * 24 * time.Hour}} {
		if _, err := x.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status,
			snapshot_id, trigger, queued_at, started_at, finished_at) values ($1, $2, $3, $4, $5, 'settings', 'succeeded', $6, 'undo', $7, $7, $7)`,
			uuid.Must(uuid.NewV7()), x.ws, x.app, x.st, x.server, u.snap, at(2, 0).Add(-u.age)); err != nil {
			t.Fatal(err)
		}
	}
	x.tick(t, at(2, 0))
	var forget *proto.Job
	for i, j := range x.f.sent {
		if j.Kind == proto.JobBackupForget && len(j.Backup.ForgetIDs) > 0 {
			forget = &x.f.sent[i]
		}
	}
	if forget == nil || strings.Join(forget.Backup.ForgetIDs, ",") != "0dd0aaaa" {
		t.Fatalf("forget job = %+v", forget)
	}
	x.tick(t, at(2, 1))
	n := 0
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackupForget && len(j.Backup.ForgetIDs) > 0 {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("undo forgets = %d, want 1", n)
	}
}

func TestSQLiteHintRecorded(t *testing.T) {
	x := newSched(t)
	s, err := x.exec(t, owner, "service.create", map[string]any{"environmentId": x.env, "kind": "app", "name": "notes",
		"image": "ghcr.io/org/notes", "tag": "v1", "settings": map[string]any{"port": 3000, "volumes": []map[string]any{{"name": "data", "path": "/data"}}}})
	if err != nil {
		t.Fatal(err)
	}
	notes := s["id"].(uuid.UUID)
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && j.Backup.Parts[0] == "volumes" {
			if len(j.Backup.Volumes) != 1 || !strings.HasSuffix(j.Backup.Volumes[0], "-data") {
				return proto.JobResult{ID: j.ID, Message: "wrong volumes " + strings.Join(j.Backup.Volumes, ",")}, true
			}
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"volumes": "a1b2c3d4"}, SQLite: true, Bytes: 100, SourceBytes: 5 << 30}}, true
		}
		return proto.JobResult{}, false
	}
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	found := false
	for _, r := range x.runs(t, notes) {
		if r.Part == "volumes" {
			found = true
			if r.Status != backups.RunSucceeded || !r.SQLite {
				t.Fatalf("volumes run = %+v", r)
			}
		}
	}
	if c := x.coverage(t, notes); !found || !c.SQLite || c.LiveDB != "SQLite" {
		t.Fatalf("no sqlite hint: %+v", x.runs(t, notes))
	}
	// What the backup read is kept beside what it added (#1395 item 3).
	var read *int64
	if err := x.pool.QueryRow(context.Background(), `select source_bytes from backup_runs where service_id = $1 and part = 'volumes' and status = 'succeeded' limit 1`, notes).Scan(&read); err != nil || read == nil || *read != 5<<30 {
		t.Fatalf("source_bytes = %v (%v)", read, err)
	}
}

// #599: a volume with a MySQL data folder is named as MySQL.
func TestLiveDatabaseHintNamesTheEngine(t *testing.T) {
	x := newSched(t)
	s, err := x.exec(t, owner, "service.create", map[string]any{"environmentId": x.env, "kind": "app", "name": "shop-db",
		"image": "mysql", "tag": "8.4", "settings": map[string]any{"port": 3306, "volumes": []map[string]any{{"name": "data", "path": "/var/lib/mysql"}}}})
	if err != nil {
		t.Fatal(err)
	}
	id := s["id"].(uuid.UUID)
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && j.Backup.Parts[0] == "volumes" {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"volumes": "a1b2c3d4"}, SQLite: true, LiveDB: "MySQL"}}, true
		}
		return proto.JobResult{}, false
	}
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	if c := x.coverage(t, id); c.LiveDB != "MySQL" {
		t.Fatalf("liveDb hint = %q, want MySQL", c.LiveDB)
	}
}

func TestWeeklyPrune(t *testing.T) {
	x := newSched(t)
	count := func() int {
		n := 0
		for _, j := range x.f.sent {
			if j.Kind == proto.JobBackupForget && j.Backup.Prune && len(j.Backup.ForgetIDs) == 0 {
				n++
			}
		}
		return n
	}
	x.tick(t, at(2, 0))
	x.tick(t, at(2, 1))
	if n := count(); n != 1 {
		t.Fatalf("prunes = %d, want 1", n)
	}
	x.tick(t, at(2, 0).Add(8*24*time.Hour))
	if n := count(); n != 2 {
		t.Fatalf("prunes a week later = %d, want 2", n)
	}
}

// #601: the weekly prune reads back a share of the data, and damage it
// finds is kept on the storage.
func TestWeeklyPruneVerifiesAndKeepsDamage(t *testing.T) {
	x := newSched(t)
	var share string
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupForget && j.Backup.Prune && len(j.Backup.ForgetIDs) == 0 {
			share = j.Backup.Verify
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Damage: "The stored data is damaged: pack 1a2b not found."}}, true
		}
		return proto.JobResult{}, false
	}
	x.tick(t, at(2, 0))
	x.s.Wait()
	if !regexp.MustCompile(`^[1-9][0-9]?/52$`).MatchString(share) {
		t.Fatalf("verify share = %q", share)
	}
	st, err := backups.GetStorage(context.Background(), x.pool, x.ws, x.st)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st.Damage, "pack 1a2b not found") || st.VerifiedAt == nil {
		t.Fatalf("storage after the check = %q at %v", st.Damage, st.VerifiedAt)
	}
}

func TestRecoverFailsRunsLeftRunning(t *testing.T) {
	x := newSched(t)
	r := backups.Run{WorkspaceID: x.ws, ServiceID: x.app, StorageID: x.st, ServerID: x.server, Part: "settings", Status: backups.RunRunning}
	if _, err := backups.QueueRun(context.Background(), x.pool, &r); err != nil {
		t.Fatal(err)
	}
	if err := x.s.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := x.runs(t, x.app)[0]
	if got.Status != backups.RunFailed || !strings.Contains(got.Reason, "restarted") {
		t.Fatalf("run = %+v", got)
	}
}

// A restore point's name reaches restic as an argument later, so a name that
// is not restic's hex is never recorded.
func TestBadSnapshotNameRefused(t *testing.T) {
	x := newSched(t)
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"settings": "--keep-last=0"}}}, true
		}
		return proto.JobResult{}, false
	}
	x.tick(t, at(2, 0))
	r := x.runs(t, x.app)[0]
	if r.Status != backups.RunFailed || r.SnapshotID != "" {
		t.Fatalf("run = %+v", r)
	}
}

// Keeping a point for good gives it a new name (restic rewrites it); the run
// records the new one, so the point can still be restored and un-kept.
func TestKeepRecordsTheNewSnapshotName(t *testing.T) {
	x := newSched(t)
	x.tick(t, at(2, 0))
	run := x.runs(t, x.app)[0]
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupTag {
			if len(j.Backup.Tags) != 1 || j.Backup.Tags[0] != "run:"+run.ID.String() {
				return proto.JobResult{ID: j.ID, Message: "tagged by snapshot name"}, true
			}
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"tagged": "beefbeefbeefbeef"}}}, true
		}
		return proto.JobResult{}, false
	}
	if _, err := x.exec(t, admin, "backup.keep", map[string]any{"runId": run.ID, "keep": true}); err != nil {
		t.Fatal(err)
	}
	if got := x.runs(t, x.app)[0]; !got.Kept || got.SnapshotID != "beefbeefbeefbeef" {
		t.Fatalf("run after keep = %+v", got)
	}
}

// lockOrderRuns inserts two runs of the app in the given state, the one
// with the larger id stored first, so a scan meets them out of id order.
func lockOrderRuns(t *testing.T, x *sched, status string, when time.Time) (small, big uuid.UUID) {
	t.Helper()
	a, b := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	small, big = a, b
	if a.String() > b.String() {
		small, big = b, a
	}
	for i, id := range []uuid.UUID{big, small} {
		if _, err := x.pool.Exec(context.Background(), `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status,
			trigger, queued_at, started_at) values ($1, $2, $3, $4, $5, $9, $6, 'schedule', $7, $8)`,
			id, x.ws, x.app, x.st, x.server, status, when, map[bool]any{true: when, false: nil}[status == "running"], []string{"settings", "volumes"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	return small, big
}

// #1179: the scheduler's updates of stale and dropped runs lock them in id
// order, as an app's delete does (keepDeleted), so the two never deadlock.
// The delete is played by a transaction that holds the smaller run and then
// takes the larger while the tick waits.
func TestStaleAndDroppedRunsLockInIDOrder(t *testing.T) {
	for _, c := range []struct {
		name, status string
		when         time.Duration
	}{{"stale", "queued", -3 * time.Hour}, {"dropped", "running", -20 * time.Minute}} {
		t.Run(c.name, func(t *testing.T) {
			x := newSched(t)
			ctx := context.Background()
			x.f.mu.Lock()
			x.f.online[x.server] = false
			x.f.mu.Unlock()
			now := at(2, 0)
			small, big := lockOrderRuns(t, x, c.status, now.Add(c.when))
			tx, err := x.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, `select 1 from backup_runs where id = $1 for update`, small); err != nil {
				t.Fatal(err)
			}
			x.setNow(now)
			done := make(chan error, 1)
			go func() { done <- x.s.Tick(ctx) }()
			// Wait until the tick waits for the held run.
			for end := time.Now().Add(10 * time.Second); ; {
				var waiting bool
				_ = x.pool.QueryRow(ctx, `select exists (select 1 from pg_stat_activity where datname = current_database() and wait_event_type = 'Lock' and query like '%backup_runs%')`).Scan(&waiting)
				if waiting {
					break
				}
				if time.Now().After(end) {
					t.Fatal("the tick never waited for the held run")
				}
				time.Sleep(20 * time.Millisecond)
			}
			if _, err := tx.Exec(ctx, `select 1 from backup_runs where id = $1 for update`, big); err != nil {
				t.Fatalf("the delete's second lock: %v", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatalf("tick: %v", err)
			}
			x.s.Wait()
		})
	}
}

// #1169: the retention forget after a backup removes older restore points
// from the storage. The helper says which; their runs stop looking
// restorable (no name, a reason), and only those: the kept ones, and runs of
// another storage with the same name, stay as they were.
func TestRetentionForgottenPointsAreNotRestorable(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	old := strings.Repeat("0a", 32)
	kept := strings.Repeat("0b", 32)
	short := "0c0c0c0c" // recorded short by an older helper
	for i, snap := range []string{old, kept, short} {
		if _, err := x.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status,
			snapshot_id, trigger, queued_at, started_at, finished_at) values ($1, $2, $3, $4, $5, 'settings', 'succeeded', $6, 'schedule', $7, $7, $7)`,
			uuid.Must(uuid.NewV7()), x.ws, x.app, x.st, x.server, snap, at(1, 0).Add(-time.Duration(3-i)*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	// The same name in another storage, and a full name that only starts
	// like the short one, are other restore points: they stay.
	other := x.addStorage(t)
	sameName, lookAlike := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, r := range []struct {
		id      uuid.UUID
		storage uuid.UUID
		snap    string
	}{{sameName, other, old}, {lookAlike, x.st, short + strings.Repeat("1", 56)}} {
		if _, err := x.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status,
			snapshot_id, trigger, queued_at, started_at, finished_at) values ($1, $2, $3, $4, $5, 'volumes', 'succeeded', $6, 'schedule', $7, $7, $7)`,
			r.id, x.ws, x.app, r.storage, x.server, r.snap, at(0, 30).Add(-5*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{
				SnapshotIDs: map[string]string{"settings": strings.Repeat("0d", 32)},
				Forgotten:   []string{old, short + strings.Repeat("0", 56), "--not-a-name"},
			}}, true
		}
		return proto.JobResult{}, false
	}
	x.tick(t, at(2, 0))
	got := map[string]backups.Run{}
	restorable := 0
	for _, r := range x.runs(t, x.app) {
		if r.ID == sameName || r.ID == lookAlike {
			if r.SnapshotID == "" {
				t.Fatalf("another restore point was marked gone: %+v", r)
			}
			continue
		}
		if r.Status == backups.RunSucceeded && r.SnapshotID != "" {
			restorable++
		}
		got[r.QueuedAt.Format("02")] = r
	}
	if restorable != 2 {
		t.Fatalf("%d restorable runs, want 2 (the new one and the kept one): %+v", restorable, got)
	}
	for _, h := range []string{"14", "16"} { // old (3 days before) and short (the day before)
		r := got[h]
		if r.SnapshotID != "" || !strings.Contains(r.Reason, "policy") {
			t.Fatalf("forgotten run at %s = %+v", h, r)
		}
	}
	if r := got["15"]; r.SnapshotID != kept {
		t.Fatalf("kept run = %+v", r)
	}
}

// A weekly plan runs on its day only, and is not late in between (#987).
func TestWeeklyPolicyRunsOnItsDayAndIsNotLateBetween(t *testing.T) {
	x := newSched(t)
	def, err := backups.DefaultPolicy(context.Background(), x.pool, x.ws)
	if err != nil || def == nil {
		t.Fatalf("default policy = %v, %v", def, err)
	}
	if _, err := x.exec(t, admin, "backup.policy.save", map[string]any{"id": def.ID, "name": def.Name, "every": "week", "at": "04:00",
		"days": []int{0}, "keepWeekly": 8, "keepMonthly": 6, "storageIds": def.StorageIDs, "confirmLower": true}); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 0)) // Tuesday: a newly protected service gets its first point at once
	if n := len(x.runs(t, x.app)); n != 1 {
		t.Fatalf("runs after first tick = %d, want 1", n)
	}
	x.tick(t, at(3, 15))                  // a daily plan would run now
	x.tick(t, at(4, 15).AddDate(0, 0, 3)) // Friday
	if n := len(x.runs(t, x.app)); n != 1 {
		t.Fatalf("runs before Sunday = %d, want 1", n)
	}
	if c := x.coverage(t, x.app); c.State != "covered" || x.ev.count("late") != 0 {
		t.Fatalf("three days after a weekly backup: coverage = %+v, events = %v", c, x.ev.list)
	}
	x.tick(t, at(4, 11).AddDate(0, 0, 5)) // Sunday, 04:00 plus up to 10 minutes
	x.tick(t, at(4, 12).AddDate(0, 0, 5))
	if n := len(x.runs(t, x.app)); n != 2 {
		t.Fatalf("runs after Sunday 04:00 = %d, want 2", n)
	}
}

// A lowered keep reaches the backups' retention only once it is confirmed
// (#1271).
func TestLoweredKeepAppliedOnlyAfterConfirming(t *testing.T) {
	x := newSched(t)
	def, err := backups.DefaultPolicy(context.Background(), x.pool, x.ws)
	if err != nil || def == nil {
		t.Fatalf("default policy = %v, %v", def, err)
	}
	keep := func() *proto.Retention {
		t.Helper()
		var k *proto.Retention
		for _, j := range x.f.sent {
			if j.Kind == proto.JobBackup {
				k = j.Backup.Keep
			}
		}
		return k
	}
	x.tick(t, at(2, 0))
	if k := keep(); k == nil || k.Monthly != 6 {
		t.Fatalf("retention = %+v", k)
	}
	lower := map[string]any{"id": def.ID, "name": def.Name, "every": "day", "at": "03:00", "keepDaily": 7, "keepWeekly": 4,
		"keepMonthly": 2, "storageIds": def.StorageIDs}
	if _, err := x.exec(t, admin, "backup.policy.save", lower); err == nil {
		t.Fatal("lowered the monthly keep without confirming")
	}
	x.tick(t, at(3, 15))
	if k := keep(); k == nil || k.Monthly != 6 {
		t.Fatalf("retention after a refused lowering = %+v", k)
	}
	lower["confirmLower"] = true
	if _, err := x.exec(t, admin, "backup.policy.save", lower); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(3, 15).AddDate(0, 0, 1))
	if k := keep(); k == nil || k.Monthly != 2 {
		t.Fatalf("retention after confirming = %+v", k)
	}
}

// The refusal counts the points a lowering removes, as restic forget would
// (#1271): "7 daily" keeps the three nights and, with days to spare, the
// oldest point too (restic 0.17 and later); "1 daily" keeps one night.
func TestLoweringCountsThePointsItRemoves(t *testing.T) {
	x := newSched(t)
	def, _ := backups.DefaultPolicy(context.Background(), x.pool, x.ws)
	x.tick(t, at(2, 0))
	for d := 0; d < 3; d++ {
		x.tick(t, at(3, 15).AddDate(0, 0, d))
	}
	runs := x.runs(t, x.app)
	if len(runs) == 0 || len(runs)%4 != 0 {
		t.Fatalf("runs = %d", len(runs))
	}
	parts := len(runs) / 4
	_, err := x.exec(t, admin, "backup.policy.save", map[string]any{"id": def.ID, "name": def.Name, "every": "day", "at": "03:00",
		"keepDaily": 1, "storageIds": def.StorageIDs})
	if want := fmt.Sprintf("about %d points", 3*parts); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("refusal = %v, want %q", err, want)
	}
}

// #1034: a database stopped on purpose has no running server to copy: its
// database part is not queued (its data cannot change while it is stopped),
// Back up now and a restore into it ask for it to start first, and its
// coverage says so instead of turning late.
func TestStoppedDatabaseWaitsForItsStart(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	db := x.database(t, "orders-db")
	attachDB(t, x.world, db)
	if _, err := x.pool.Exec(ctx, `update services set settings = settings || '{"paused": true}', live_settings = settings || '{"paused": true}' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	x.tick(t, x.now.Add(25*time.Hour))
	var n int
	if err := x.pool.QueryRow(ctx, `select count(*) from backup_runs where service_id = $1 and part = 'database'`, db).Scan(&n); err != nil || n != 0 {
		t.Fatalf("database runs queued for a stopped database = %d %v, want 0", n, err)
	}
	if _, err := x.exec(t, owner, "backup.run", map[string]any{"serviceId": db}); err == nil || !strings.Contains(err.Error(), "is stopped") {
		t.Fatalf("Back up now of a stopped database = %v", err)
	}
	if _, err := x.exec(t, owner, "backup.restore.replace", map[string]any{"serviceId": db, "confirmName": "orders-db"}); err == nil || !strings.Contains(err.Error(), "is stopped") {
		t.Fatalf("a restore into a stopped database = %v", err)
	}
	// An app's restore takes its linked databases along: refused too.
	if _, err := x.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, db, x.app); err != nil {
		t.Fatal(err)
	}
	if _, err := x.exec(t, owner, "backup.restore.replace", map[string]any{"serviceId": x.app, "confirmName": "Shop"}); err == nil || !strings.Contains(err.Error(), "orders-db is stopped") {
		t.Fatalf("a restore of an app whose database is stopped = %v", err)
	}
	cov, err := backups.Coverage(ctx, x.pool, x.ws, owner, x.now.Add(25*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cov {
		if c.ServiceID == db && (c.State == backups.StateLate || !strings.Contains(c.Reason, "stopped")) {
			t.Fatalf("coverage of a stopped database = %s %q", c.State, c.Reason)
		}
	}
}

// #1034 review: a database whose last backup before it stopped failed keeps
// saying so: stopping it must not turn a failure into "nothing to copy".
func TestStoppedDatabaseKeepsItsFailure(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	db := x.database(t, "orders-db")
	attachDB(t, x.world, db)
	// Older than the late window, as a database stopped for days is.
	failedAt := x.now.Add(-3 * 24 * time.Hour)
	if _, err := x.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, reason,
		trigger, queued_at, started_at, finished_at) values ($1, $2, $3, $4, $5, 'database', 'failed', 'The storage refused the upload.', 'schedule', $6, $6, $6)`,
		uuid.Must(uuid.NewV7()), x.ws, db, x.st, x.server, failedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `update services set settings = settings || '{"paused": true}', live_settings = settings || '{"paused": true}' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	cov, err := backups.Coverage(ctx, x.pool, x.ws, owner, x.now)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cov {
		if c.ServiceID == db && (c.State != backups.StateFailing || !strings.Contains(c.Reason, "refused") || !strings.Contains(c.Reason, "stopped")) {
			t.Fatalf("coverage of a stopped database whose last backup failed = %s %q, want failing, naming the failure and the stop", c.State, c.Reason)
		}
	}
}

var _ backups.MoveNotifier = (*events)(nil)

// #1683: a part never deployed has nothing to back up: the schedule leaves it,
// so a database that never ran is never "failing". Once it has its first
// deploy it gets its first point at once.
func TestScheduleLeavesAPartNeverDeployed(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	x.undeployed = []uuid.UUID{x.app}
	if _, err := x.pool.Exec(ctx, `update services set live_settings = null where id = $1`, x.app); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 0))
	if n := len(x.runs(t, x.app)); n != 0 {
		t.Fatalf("runs for a part never deployed = %d, want none", n)
	}
	x.undeployed = nil // its first deploy: tick marks it deployed
	x.tick(t, at(2, 5))
	if n := len(x.runs(t, x.app)); n != 1 {
		t.Fatalf("runs after its first deploy = %d, want 1: its first point at once", n)
	}
}

// #2233: a backup lost to a restart, or skipped, is taken again the same night,
// a while later and not for ever; one that failed by itself is not.
func TestALostBackupIsMadeUpForTheSameNight(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	x.tick(t, at(4, 0))
	x.s.Wait()
	count := func() (n int) {
		t.Helper()
		if err := x.pool.QueryRow(ctx, `select count(*) from backup_runs where service_id = $1 and trigger = 'schedule'`, x.app).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	first := count()
	lose := func(at time.Time, status, reason string) {
		t.Helper()
		if _, err := x.pool.Exec(ctx, `update backup_runs set status = $2, reason = $3, finished_at = $4 where service_id = $1`, x.app, status, reason, at); err != nil {
			t.Fatal(err)
		}
	}
	const restarted = "The control server restarted during this backup, so its result was lost. It is tried again by itself."
	lose(at(4, 10), "failed", "The volumes backup failed: no space left.")
	x.tick(t, at(5, 0))
	x.s.Wait()
	if n := count(); n != first {
		t.Fatalf("one that failed by itself was queued again: %d runs, had %d", n, first)
	}
	lose(at(4, 10), "failed", restarted)
	x.tick(t, at(4, 30))
	x.s.Wait()
	if n := count(); n != first {
		t.Fatalf("made up for too soon: %d runs", n)
	}
	x.tick(t, at(4, 41))
	x.s.Wait()
	if n := count(); n != 2*first {
		t.Fatalf("after a restart: %d runs, want %d", n, 2*first)
	}
	// It succeeded: nothing more.
	x.tick(t, at(5, 30))
	x.s.Wait()
	if n := count(); n != 2*first {
		t.Fatalf("after it succeeded: %d runs, want %d", n, 2*first)
	}
	// Lost each time: three more tries at most.
	for i := range 6 {
		lose(at(6+i, 0), "skipped", "Skipped: the server was busy.")
		x.tick(t, at(6+i, 45))
		x.s.Wait()
	}
	if n := count(); n != 4*first {
		t.Fatalf("lost every time: %d runs, want %d", n, 4*first)
	}
}

// #2244: a night counts each part once, by how it ended: skipped is a miss,
// one made up for is not, and nobody sees another workspace's.
func TestNightsCountWhatWasMissed(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	other := x.service(t, "shop-worker")
	today := at(0, 0)
	run := func(svc uuid.UUID, part, status string, at time.Time) {
		t.Helper()
		if _, err := x.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, trigger, queued_at, finished_at)
			values ($1, $2, $3, $4, $5, $6, $7, 'schedule', $8, $8)`, uuid.New(), x.ws, svc, x.st, x.server, part, status, at); err != nil {
			t.Fatal(err)
		}
	}
	run(x.app, "settings", "skipped", at(3, 0))
	run(x.app, "settings", "succeeded", at(4, 0)) // made up for
	run(x.app, "volumes", "succeeded", at(3, 0))
	run(x.app, "volumes", "failed", at(5, 0)) // one good one is enough
	run(other, "settings", "failed", at(3, 0))
	run(other, "settings", "skipped", at(6, 0))
	run(other, "volumes", "failed", at(3, 0))
	run(x.app, "settings", "succeeded", at(3, 0).AddDate(0, 0, -13))
	run(x.app, "settings", "failed", at(3, 0).AddDate(0, 0, -14)) // too old
	nights, last, err := backups.Nights(ctx, x.pool, x.ws, admin, today, at(12, 0))
	if err != nil {
		t.Fatal(err)
	}
	n := nights[len(nights)-1]
	if len(nights) != 14 || n.OK != 2 || n.Failed != 1 || n.Skipped != 1 || n.FinishedAt == nil || !n.FinishedAt.Equal(at(6, 0)) {
		t.Fatalf("tonight = %+v of %d", n, len(nights))
	}
	if last.OK != 2 || last.Failed != 1 || last.Skipped != 1 {
		t.Fatalf("the last day = %+v", last)
	}
	if nights[0].OK != 1 || nights[0].Failed != 0 || nights[5] != (backups.Night{}) {
		t.Fatalf("13 days ago %+v, 8 days ago %+v", nights[0], nights[5])
	}
	nights, last, err = backups.Nights(ctx, x.pool, uuid.New(), admin, today, at(12, 0))
	if err != nil || last != (backups.Night{}) || nights[13] != (backups.Night{}) {
		t.Fatalf("another workspace: %+v %+v %v", nights[13], last, err)
	}
}
