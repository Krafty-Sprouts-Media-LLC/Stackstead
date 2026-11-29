// Generations of a database's changes and their base backups (Phase 9
// point-in-time, task 2): Turn on starts the first, whose base backup waits
// for the night; a new timeline or storage starts the next with a base
// backup at once; one prefix holds one timeline; base backups take the
// server's one backup slot; generations older than 7 days are removed; a
// database no policy covers, and a test copy, get none.
package backups_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// cover puts database id on the default policy (its database part).
func (x *sched) cover(t *testing.T, id uuid.UUID) {
	t.Helper()
	def, err := backups.DefaultPolicy(context.Background(), x.pool, x.ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(context.Background(), `insert into service_backup (service_id, policy_id, parts) values ($1, $2, '{database}')
		on conflict (service_id) do update set policy_id = excluded.policy_id`, id, def.ID); err != nil {
		t.Fatal(err)
	}
}

// settle ticks a minute apart from from, four times: backups queued
// before a base backup go first, one at a time.
func (x *sched) settle(t *testing.T, from time.Time) {
	t.Helper()
	for i := range 4 {
		x.tick(t, from.Add(time.Duration(i)*time.Minute))
	}
}

func (x *sched) gens(t *testing.T, id uuid.UUID) []backups.Generation {
	t.Helper()
	list, err := backups.Generations(context.Background(), x.pool, x.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (x *sched) bases(t *testing.T, gen uuid.UUID) []backups.BaseBackup {
	t.Helper()
	list, err := backups.BaseBackups(context.Background(), x.pool, x.ws, gen)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// pitrFleet answers base backups and removals; fail makes them fail.
type pitrFleet struct {
	mu   sync.Mutex
	fail bool
	jobs []proto.Job
}

func (x *sched) answerPITR() *pitrFleet {
	p := &pitrFleet{}
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobPITRBase && j.Kind != proto.JobPITRDrop {
			return proto.JobResult{}, false
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.jobs = append(p.jobs, j)
		if p.fail {
			return proto.JobResult{ID: j.ID, Message: "The base backup did not finish: could not connect to the database."}, true
		}
		res := proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}
		if j.Kind == proto.JobPITRBase {
			res.Backup.Base = &proto.PITRBase{Name: "base_000000010000000000000002", Bytes: 4096}
		}
		return res, true
	}
	return p
}

func (p *pitrFleet) of(kind proto.JobKind) []proto.Job {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []proto.Job
	for _, j := range p.jobs {
		if j.Kind == kind {
			out = append(out, j)
		}
	}
	return out
}

// newTimeline gives database id new data's timeline, in its settings and in
// what runs, as a restore, Undo or an upgrade does.
func (x *sched) newTimeline(t *testing.T, id uuid.UUID) string {
	t.Helper()
	ctx := context.Background()
	tl := databases.NewTimeline()
	var settings, live []byte
	if err := x.pool.QueryRow(ctx, `select settings, live_settings from services where id = $1`, id).Scan(&settings, &live); err != nil {
		t.Fatal(err)
	}
	settings, ok1, err1 := databases.NewTimelineIn(settings, tl)
	live, ok2, err2 := databases.NewTimelineIn(live, tl)
	if !ok1 || !ok2 || err1 != nil || err2 != nil {
		t.Fatalf("new timeline: %v %v %v %v", ok1, ok2, err1, err2)
	}
	if _, err := x.pool.Exec(ctx, `update services set settings = $2, live_settings = $3 where id = $1`, id, settings, live); err != nil {
		t.Fatal(err)
	}
	return tl
}

func day(d, h, m int) time.Time { return time.Date(2026, 11, d, h, m, 0, 0, time.UTC) }

func TestTurnOnStartsGenerationWithBaseThatNight(t *testing.T) {
	x := newSched(t)
	p := x.answerPITR()
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	gens := x.gens(t, db)
	if len(gens) != 1 {
		t.Fatalf("generations = %+v", gens)
	}
	g := gens[0]
	if g.StartReason != backups.GenStartOn || g.Timeline != "0a1" || g.Prefix != "stackstead/wal/"+db.String()+"/"+g.ID.String() || g.EndedAt != nil {
		t.Fatalf("generation = %+v", g)
	}
	x.tick(t, at(23, 0))
	if b := x.bases(t, g.ID); len(b) != 0 {
		t.Fatalf("a base backup before the night: %+v", b)
	}
	// That night, after its backup (which was queued in the same tick).
	x.settle(t, day(18, 3, 11))
	b := x.bases(t, g.ID)
	if len(b) != 1 || b[0].Trigger != "nightly" || b[0].Status != backups.RunSucceeded || b[0].Name != "base_000000010000000000000002" || b[0].Bytes != 4096 {
		t.Fatalf("bases = %+v", b)
	}
	jobs := p.of(proto.JobPITRBase)
	if len(jobs) != 1 {
		t.Fatalf("base jobs = %d", len(jobs))
	}
	j := jobs[0].Backup
	if j.PITR == nil || j.PITR.Prefix != g.Prefix || j.PITR.ServiceID != db.String() || !j.PITR.KeepFrom.Equal(day(18, 3, 14).Add(-backups.PITRWindow)) {
		t.Fatalf("pitr = %+v", j.PITR)
	}
	if j.Database == nil || j.Database.ServiceID != db.String() || j.Database.Engine != "postgres" || j.Wrapped == nil || !strings.HasPrefix(j.Repo.URL, "s3:") {
		t.Fatalf("job = %+v", j)
	}
	// The plain key never travels.
	raw, _ := json.Marshal(jobs)
	if x.f.leaked(raw) {
		t.Fatal("a base backup job carried the plain key")
	}
	// The next night, one more.
	x.settle(t, day(19, 3, 11))
	if b := x.bases(t, g.ID); len(b) != 2 || b[0].Trigger != "nightly" {
		t.Fatalf("bases the next night = %+v", b)
	}
}

func TestOnePrefixOneTimeline(t *testing.T) {
	x := newSched(t)
	p := x.answerPITR()
	ctx := context.Background()
	var pushed []uuid.UUID
	var mu sync.Mutex
	x.d.Push = func(_ context.Context, server uuid.UUID) error {
		mu.Lock()
		defer mu.Unlock()
		pushed = append(pushed, server)
		return nil
	}
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	first := x.gens(t, db)[0]

	// A restore is swapped in: new data, a new timeline. Until the next
	// tick, the new timeline's changes wait and the old one still sends.
	tl := x.newTimeline(t, db)
	list, _ := x.d.ArchiveFor(ctx, x.pool, x.server, x.get(t, db))
	if len(list) != 2 || list[0].Timeline != tl || !list[0].Keep || list[1].Timeline != "0a1" || list[1].Prefix != first.Prefix {
		t.Fatalf("archives before the tick = %+v", list)
	}
	x.settle(t, at(14, 5))
	gens := x.gens(t, db)
	if len(gens) != 2 {
		t.Fatalf("generations = %+v", gens)
	}
	next, old := gens[0], gens[1]
	if old.EndedAt == nil || old.EndReason != backups.GenStartTimeline || next.StartReason != backups.GenStartTimeline || next.Timeline != tl {
		t.Fatalf("generations = %+v", gens)
	}
	if next.Prefix == old.Prefix || next.StorageID != old.StorageID {
		t.Fatalf("two timelines share a prefix: %+v", gens)
	}
	// Its base backup ran at once.
	if b := x.bases(t, next.ID); len(b) != 1 || b[0].Trigger != "now" || b[0].Status != backups.RunSucceeded {
		t.Fatalf("bases = %+v", b)
	}
	if j := p.of(proto.JobPITRBase); len(j) != 1 || j[0].Backup.PITR.Prefix != next.Prefix {
		t.Fatalf("base jobs = %+v", j)
	}
	mu.Lock()
	if len(pushed) == 0 || pushed[len(pushed)-1] != x.server {
		t.Fatalf("the server was not told: %v", pushed)
	}
	mu.Unlock()

	// For an hour, the old timeline's last changes still go to their own
	// place, and never to the new one.
	list, _ = x.d.ArchiveFor(ctx, x.pool, x.server, x.get(t, db))
	if len(list) != 2 || list[0].Timeline != tl || list[0].Prefix != next.Prefix || list[0].Keep ||
		list[1].Timeline != "0a1" || list[1].Prefix != old.Prefix {
		t.Fatalf("archives = %+v", list)
	}
	x.setNow(at(15, 8))
	list, _ = x.d.ArchiveFor(ctx, x.pool, x.server, x.get(t, db))
	if len(list) != 1 || list[0].Timeline != tl {
		t.Fatalf("archives after an hour = %+v", list)
	}
	// Every prefix ever used holds one timeline.
	seen := map[string]string{}
	for _, g := range x.gens(t, db) {
		if tl, ok := seen[g.Prefix]; ok && tl != g.Timeline {
			t.Fatalf("prefix %s holds %s and %s", g.Prefix, tl, g.Timeline)
		}
		seen[g.Prefix] = g.Timeline
	}
}

func TestStorageChangeStartsNextGeneration(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	ctx := context.Background()
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	second := x.readyStorage(t, x.f)
	def, _ := backups.DefaultPolicy(ctx, x.pool, x.ws)
	if _, err := x.pool.Exec(ctx, `delete from backup_policy_storages where policy_id = $1 and storage_id <> $2`, def.ID, second); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `insert into backup_policy_storages (policy_id, storage_id) values ($1, $2) on conflict do nothing`, def.ID, second); err != nil {
		t.Fatal(err)
	}
	x.settle(t, at(14, 5))
	gens := x.gens(t, db)
	if len(gens) != 2 || gens[1].EndReason != backups.GenStartStorage || gens[0].StartReason != backups.GenStartStorage ||
		gens[0].StorageID != second || gens[0].Timeline != "0a1" {
		t.Fatalf("generations = %+v", gens)
	}
	if b := x.bases(t, gens[0].ID); len(b) != 1 || b[0].Trigger != "now" || b[0].Status != backups.RunSucceeded {
		t.Fatalf("bases = %+v", b)
	}
}

func TestNoPolicyNoGeneration(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	ctx := context.Background()
	never := x.archivingDatabase(t, "never-db", "0b1")
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	// A test copy of it, started from its settings, never gets one.
	if _, err := x.pool.Exec(ctx, `update services set restore_of = $2 where id = $1`, never, db); err != nil {
		t.Fatal(err)
	}
	uncovered := x.archivingDatabase(t, "lonely-db", "0c1")
	if _, err := x.pool.Exec(ctx, `delete from service_backup where service_id = any($1)`, []uuid.UUID{uncovered, never}); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(14, 0))
	if g := x.gens(t, never); len(g) != 0 {
		t.Fatalf("a copy got a generation: %+v", g)
	}
	if g := x.gens(t, uncovered); len(g) != 0 {
		t.Fatalf("a database no policy covers got a generation: %+v", g)
	}
	if len(x.gens(t, db)) != 1 {
		t.Fatal("no generation")
	}
	if _, err := x.pool.Exec(ctx, `delete from service_backup where service_id = $1`, db); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(14, 5))
	gens := x.gens(t, db)
	if len(gens) != 1 || gens[0].EndReason != backups.GenEndNoPolicy {
		t.Fatalf("generations = %+v", gens)
	}
	list, _ := x.d.ArchiveFor(ctx, x.pool, x.server, x.get(t, db))
	if len(list) != 1 || !list[0].Off {
		t.Fatalf("archives = %+v", list)
	}
	// Covered again: the next generation's base backup runs at once.
	x.cover(t, db)
	x.settle(t, at(14, 10))
	gens = x.gens(t, db)
	if len(gens) != 2 || gens[0].StartReason != backups.GenStartResumed {
		t.Fatalf("generations = %+v", gens)
	}
	if b := x.bases(t, gens[0].ID); len(b) != 1 || b[0].Trigger != "now" {
		t.Fatalf("bases = %+v", b)
	}
}

func TestGenerationsOlderThanSevenDaysRemoved(t *testing.T) {
	x := newSched(t)
	p := x.answerPITR()
	ctx := context.Background()
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	x.newTimeline(t, db)
	x.tick(t, at(14, 5))
	old := x.gens(t, db)[1]
	x.tick(t, day(24, 14, 4)) // 6 days 23 hours 59 minutes
	if j := p.of(proto.JobPITRDrop); len(j) != 0 {
		t.Fatalf("removed too early: %+v", j)
	}
	p.mu.Lock()
	p.fail = true
	p.mu.Unlock()
	x.tick(t, day(24, 14, 6))
	if g := x.gens(t, db)[1]; g.RemovedAt != nil {
		t.Fatalf("a removal that failed was recorded: %+v", g)
	}
	p.mu.Lock()
	p.fail = false
	p.mu.Unlock()
	x.tick(t, day(24, 14, 7))
	drops := p.of(proto.JobPITRDrop)
	if len(drops) != 2 || drops[1].Backup.PITR.Prefix != old.Prefix || drops[1].Backup.PITR.ServiceID != db.String() || drops[1].Backup.Wrapped == nil {
		t.Fatalf("drops = %+v", drops)
	}
	gens := x.gens(t, db)
	if gens[1].RemovedAt == nil || gens[0].RemovedAt != nil {
		t.Fatalf("generations = %+v", gens)
	}
	x.tick(t, day(24, 14, 8))
	if n := len(p.of(proto.JobPITRDrop)); n != 2 {
		t.Fatalf("removed twice: %d", n)
	}
	// A removed database's changes stay for their 7 days, then go.
	if _, err := x.pool.Exec(ctx, `delete from services where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	x.tick(t, day(24, 15, 0))
	if g := x.gens(t, db)[0]; g.EndReason != backups.GenEndRemoved {
		t.Fatalf("generation = %+v", g)
	}
	x.tick(t, day(31, 15, 1))
	if g := x.gens(t, db)[0]; g.RemovedAt == nil {
		t.Fatalf("generation = %+v", g)
	}
}

func TestBaseBackupsTakeTheOneSlot(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	ctx := context.Background()
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	x.newTimeline(t, db)
	// A backup is running on the server: the base backup waits.
	r := backups.Run{WorkspaceID: x.ws, ServiceID: x.app, StorageID: x.st, ServerID: x.server, Part: "settings", Trigger: "now"}
	if _, err := backups.QueueRun(ctx, x.pool, &r); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `update backup_runs set status = 'running', started_at = $2 where id = $1`, r.ID, at(14, 4)); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(14, 5))
	next := x.gens(t, db)[0]
	if b := x.bases(t, next.ID); len(b) != 1 || b[0].Status != "queued" {
		t.Fatalf("bases while a backup runs = %+v", b)
	}
	if _, err := x.pool.Exec(ctx, `update backup_runs set status = 'succeeded', finished_at = $2 where id = $1`, r.ID, at(14, 6)); err != nil {
		t.Fatal(err)
	}
	// A base backup running holds backups back.
	if _, err := x.pool.Exec(ctx, `update pitr_base_backups set status = 'running', started_at = $2 where generation_id = $1`, next.ID, at(14, 7)); err != nil {
		t.Fatal(err)
	}
	r2 := backups.Run{WorkspaceID: x.ws, ServiceID: x.app, StorageID: x.st, ServerID: x.server, Part: "settings", Trigger: "now"}
	if _, err := backups.QueueRun(ctx, x.pool, &r2); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(14, 8))
	runs := x.runs(t, x.app)
	if runs[0].ID != r2.ID || runs[0].Status != "queued" {
		t.Fatalf("a backup started beside a base backup: %+v", runs[0])
	}
	// The control server restarts: the base backup's result is lost.
	if err := x.s.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if b := x.bases(t, next.ID); b[0].Status != backups.RunFailed || !strings.Contains(b[0].Reason, "restarted") {
		t.Fatalf("bases after a restart = %+v", b)
	}
}

func TestFailedBaseBackupTriedAgainHourly(t *testing.T) {
	x := newSched(t)
	p := x.answerPITR()
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	p.mu.Lock()
	p.fail = true
	p.mu.Unlock()
	x.newTimeline(t, db)
	x.settle(t, at(14, 5))
	g := x.gens(t, db)[0]
	b := x.bases(t, g.ID)
	if len(b) != 1 || b[0].Status != backups.RunFailed || !strings.Contains(b[0].Reason, "could not connect") {
		t.Fatalf("bases = %+v", b)
	}
	x.tick(t, at(14, 40))
	if b := x.bases(t, g.ID); len(b) != 1 {
		t.Fatalf("tried again too soon: %+v", b)
	}
	p.mu.Lock()
	p.fail = false
	p.mu.Unlock()
	x.settle(t, at(15, 8))
	if b := x.bases(t, g.ID); len(b) != 2 || b[0].Status != backups.RunSucceeded || b[0].Trigger != "now" {
		t.Fatalf("bases = %+v", b)
	}
	x.tick(t, at(16, 10))
	if b := x.bases(t, g.ID); len(b) != 2 {
		t.Fatalf("tried again after it worked: %+v", b)
	}
}

// #1002: a paused database (held stopped, as a major upgrade holds the old
// one) gets no nightly base backup: it runs nowhere, so the backup could
// only fail.
func TestPausedDatabaseGetsNoNightlyBase(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	gens := x.gens(t, db)
	if len(gens) != 1 {
		t.Fatalf("generations = %+v", gens)
	}
	if _, err := x.pool.Exec(context.Background(), `update services set live_settings = live_settings || '{"paused": true}' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	x.settle(t, day(18, 3, 11))
	if b := x.bases(t, gens[0].ID); len(b) != 0 {
		t.Fatalf("a paused database got base backups: %+v", b)
	}
}
