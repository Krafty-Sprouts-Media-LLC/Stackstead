// Restoring to a second or a named moment (Phase 9 point-in-time, task 5):
// the database is built from its changes before the copies start, from the
// newest base backup before the second; the second is checked against the
// window before anything starts, with the design's words; an idle tail is
// said plainly; files come from the nightly backup before the second; a
// moment goes back to its own restore point; the copy never archives.
package backups_test

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// pitrWorld is the restore world with notes-db keeping every change: one
// generation since 01:00, a base backup at 01:30, changes sent up to 14:00.
type pitrWorld struct {
	*restoreWorld
	gen    uuid.UUID
	mu     sync.Mutex
	jobs   []proto.Job
	pushed []int // copies pushed when each restore job ran
	done   proto.PITRRestored
}

func newPITRWorld(t *testing.T) *pitrWorld {
	t.Helper()
	r := newRestoreWorld(t)
	p := &pitrWorld{restoreWorld: r, gen: uuid.New()}
	p.generation(t, p.gen, at(1, 0), nil, at(14, 0), "000000010000000000000009")
	// The live database archives.
	ctx := context.Background()
	live, err := deploys.RunningOf(ctx, r.pool, r.d.Box, r.db)
	if err != nil || live == nil {
		t.Fatalf("running %v %v", live, err)
	}
	live.Command = databases.ArchiveCommand("0a1")
	if err := deploys.SaveRunning(ctx, r.pool, r.d.Box, r.ws, r.db, *live); err != nil {
		t.Fatal(err)
	}
	p.baseAt(t, p.gen, at(1, 30), "base_000000010000000000000002")
	plain := r.f.answer
	r.f.answer = func(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		switch {
		case j.Kind == proto.JobPITRRestore:
			p.mu.Lock()
			defer p.mu.Unlock()
			r.mu.Lock()
			p.pushed = append(p.pushed, len(r.pushed))
			r.mu.Unlock()
			p.jobs = append(p.jobs, j)
			done := p.done
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Restored: &done}}, true
		case j.Kind == proto.JobDBQuery && j.DBQuery != nil && j.DBQuery.Mode == proto.DBQueryCheck:
			return proto.JobResult{ID: j.ID, OK: true, DBQuery: &proto.DBQueryResult{Check: &proto.DBCheck{
				Tables: []proto.DBCheckTable{{Name: "orders", Rows: 2}}}}}, true
		}
		return plain(server, j)
	}
	r.setNow(at(15, 0))
	return p
}

// generation records one of notes-db's generations.
func (p *pitrWorld) generation(t *testing.T, id uuid.UUID, started time.Time, ended *time.Time, lastSent time.Time, lastFile string) {
	t.Helper()
	reason := any(nil)
	if ended != nil {
		reason = "timeline"
	}
	if _, err := p.pool.Exec(context.Background(), `insert into pitr_generations (id, workspace_id, service_id, storage_id, timeline, prefix,
			start_reason, started_at, ended_at, end_reason, last_sent_at, last_ok_at, reported_at, last_sent_file)
		values ($1, $2, $3, $4, $5, $6, 'on', $7, $8, $9, $10, $10, $10, $11)`,
		id, p.ws, p.db, p.st, id.String()[:3], "stackstead/wal/"+p.db.String()+"/"+id.String(), started, ended, reason, lastSent, lastFile); err != nil {
		t.Fatal(err)
	}
}

func (p *pitrWorld) baseAt(t *testing.T, gen uuid.UUID, finished time.Time, name string) {
	t.Helper()
	if _, err := p.pool.Exec(context.Background(), `insert into pitr_base_backups
		(id, workspace_id, service_id, generation_id, server_id, trigger, status, name, bytes, queued_at, started_at, finished_at)
		values ($1, $2, $3, $4, $5, 'nightly', 'succeeded', $6, 4096, $7, $7, $7)`,
		uuid.New(), p.ws, p.db, gen, p.server, name, finished); err != nil {
		t.Fatal(err)
	}
}

func (p *pitrWorld) startPITR(t *testing.T, in map[string]any) (uuid.UUID, error) {
	t.Helper()
	if in["serviceId"] == nil {
		in["serviceId"] = p.db
	}
	if in["parts"] == nil {
		in["parts"] = []string{"database"}
	}
	out, err := p.exec(t, developer, "backup.restore.start", in)
	if err != nil {
		return uuid.Nil, err
	}
	p.d.WaitRestores()
	return out["id"].(uuid.UUID), nil
}

func (p *pitrWorld) pitrJobs() []proto.Job {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]proto.Job(nil), p.jobs...)
}

func TestRestoreAppToASecond(t *testing.T) {
	p := newPITRWorld(t)
	second := at(10, 0).Add(15*time.Second + 250*time.Millisecond)
	id, err := p.startPITR(t, map[string]any{"serviceId": p.notes, "storageId": p.st, "point": "second", "at": second, "parts": []string{"volumes"}})
	if err != nil {
		t.Fatal(err)
	}
	got := p.restore(t, id)
	if got.State != "ready" || got.Point != "second" || !got.PointAt.Equal(second) {
		t.Fatalf("restore = %+v", got)
	}
	jobs := p.pitrJobs()
	if len(jobs) != 1 {
		t.Fatalf("restore-to-a-second jobs = %d", len(jobs))
	}
	j := jobs[0].Backup
	dbVol := deploys.VolumeName(p.env, "pgdata")
	if j.PITR.ServiceID != p.db.String() || j.PITR.Prefix != "stackstead/wal/"+p.db.String()+"/"+p.gen.String() ||
		j.PITR.Base != "base_000000010000000000000002" || !j.PITR.TargetTime.Equal(second) || j.PITR.TargetName != "" ||
		!strings.HasPrefix(j.PITR.Into[dbVol], dbVol+"-r") || len(j.PITR.Into) != 1 {
		t.Fatalf("job = %+v", j.PITR)
	}
	// It replays only what was confirmed sent when it started.
	if j.PITR.LastFile != "000000010000000000000009" {
		t.Fatalf("last file = %q", j.PITR.LastFile)
	}
	// Built from the live database's changes, before any copy started.
	if j.Database == nil || j.Database.ServiceID != p.db.String() || j.Database.User != "notes" || p.pushed[0] != 0 {
		t.Fatalf("database %+v, pushed before %v", j.Database, p.pushed)
	}
	if j.Repo.SecretKey == "" || len(j.Wrapped) == 0 {
		t.Fatal("the job has no storage to fetch from")
	}
	// The database's nightly dump is not restored over it; the app's files
	// still come from the nightly backup.
	var dumps, files int
	for _, s := range p.f.sent {
		if s.Kind == proto.JobBackupRestore && s.Backup.Into != nil {
			if s.Backup.Into.Database != nil {
				dumps++
			} else if len(s.Backup.Into.Volumes) > 0 {
				files++
			}
		}
	}
	if dumps != 0 || files != 1 {
		t.Fatalf("dumps %d, files %d", dumps, files)
	}
	// The copy never archives.
	cp, _ := deploys.RunningOf(context.Background(), p.pool, p.d.Box, uuid.MustParse(got.Copies[p.db.String()]))
	if cp == nil || slices.Contains(cp.Command, proto.ArchiveOnFlag) || !slices.Contains(cp.Command, proto.ArchiveOffFlag) {
		t.Fatalf("copy = %+v", cp)
	}
	var c string
	for _, x := range got.Checks {
		if x.Name == "notes-db restored without errors" && x.OK {
			c = x.Detail
		}
	}
	if c != "orders: 2 As at 10:00:15 UTC." {
		t.Fatalf("checks = %+v", got.Checks)
	}
	var n int
	_ = p.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and summary = 'Started restoring notes to 17 Nov 10:00:15 UTC into a test copy'`, p.ws).Scan(&n)
	if n != 1 {
		t.Fatal("no Activity entry")
	}
}

func TestRestoreToAnIdleSecondSaysNothingChanged(t *testing.T) {
	p := newPITRWorld(t)
	p.done = proto.PITRRestored{ReachedEnd: true, LastChange: at(9, 58).Add(11 * time.Second)}
	id, err := p.startPITR(t, map[string]any{"point": "second", "at": at(10, 0).Add(30 * time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	got := p.restore(t, id)
	if len(got.Checks) != 1 || !got.Checks[0].OK ||
		got.Checks[0].Detail != "orders: 2 Nothing changed after 09:58:11, so the copy is the same as at 10:00:30 UTC." {
		t.Fatalf("checks = %+v", got.Checks)
	}
}

func TestRestoreToASecondOutsideTheWindowIsRefused(t *testing.T) {
	p := newPITRWorld(t)
	// A later generation after a gap: changes reach 14:00 in the first
	// (ended at 12:00), and start again at 13:00 in the second.
	ctx := context.Background()
	ended := at(12, 0)
	if _, err := p.pool.Exec(ctx, `update pitr_generations set ended_at = $2, end_reason = 'timeline' where id = $1`, p.gen, ended); err != nil {
		t.Fatal(err)
	}
	next := uuid.New()
	p.generation(t, next, at(12, 30), nil, at(14, 20), "00000002000000000000000A")
	p.baseAt(t, next, at(13, 0), "base_000000020000000000000004")
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{at(1, 10), "That is before the oldest second you can reach (Tue 17 Nov 01:30 UTC)."},
		{at(14, 30), "That is after the newest second sent (14:20 UTC)."},
		{at(12, 40), "That second is in a gap in notes-db's changes: they reach Tue 17 Nov 12:00 UTC, then start again at Tue 17 Nov 13:00 UTC."},
	} {
		if _, err := p.startPITR(t, map[string]any{"point": "second", "at": c.at}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: err = %v", c.at, err)
		}
	}
	if n := len(p.pitrJobs()); n != 0 {
		t.Fatalf("%d jobs ran", n)
	}
	var n int
	_ = p.pool.QueryRow(ctx, `select count(*) from restores`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d restores recorded", n)
	}
	// Each side of the gap is reachable, from its own generation.
	if _, err := p.startPITR(t, map[string]any{"point": "second", "at": at(13, 30)}); err != nil {
		t.Fatal(err)
	}
	if j := p.pitrJobs(); len(j) != 1 || j[0].Backup.PITR.Base != "base_000000020000000000000004" || !strings.HasSuffix(j[0].Backup.PITR.Prefix, next.String()) {
		t.Fatalf("jobs = %+v", j)
	}
}

func TestRestoreToASecondTakesFilesFromBefore(t *testing.T) {
	p := newPITRWorld(t)
	// 01:50 is in the window, but the app's files were backed up only
	// after it (02:0x): a nightly backup after the second never stands in.
	_, err := p.startPITR(t, map[string]any{"serviceId": p.notes, "storageId": p.st, "point": "second", "at": at(1, 50), "parts": []string{"volumes"}})
	if err == nil || !strings.Contains(err.Error(), "There is no backup of notes's volumes in that storage from before then.") {
		t.Fatalf("err = %v", err)
	}
}

func TestRestoreToASecondNeedsChangesKept(t *testing.T) {
	p := newPITRWorld(t)
	if _, err := p.pool.Exec(context.Background(), `delete from pitr_generations`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.startPITR(t, map[string]any{"point": "second", "at": at(10, 0)}); err == nil ||
		!strings.Contains(err.Error(), "notes-db does not keep every change, so it cannot go back to a second.") {
		t.Fatalf("err = %v", err)
	}
	if _, err := p.startPITR(t, map[string]any{"point": "sometime", "at": at(10, 0)}); err == nil {
		t.Fatal("an unknown point was taken")
	}
}

func TestRestoreToANamedMoment(t *testing.T) {
	p := newPITRWorld(t)
	ctx := context.Background()
	moment := uuid.New()
	if _, err := p.pool.Exec(ctx, `insert into pitr_moments (id, workspace_id, service_id, generation_id, name, lsn, wal_file, at, by_label)
		values ($1, $2, $3, $4, 'Before the import', '0/5000028', '000000010000000000000005', $5, 'dev')`,
		moment, p.ws, p.db, p.gen, at(11, 0).Add(7*time.Second)); err != nil {
		t.Fatal(err)
	}
	id, err := p.startPITR(t, map[string]any{"point": "moment", "moment": moment})
	if err != nil {
		t.Fatal(err)
	}
	got := p.restore(t, id)
	if got.Point != "moment" || got.Moment != "Before the import" || !got.PointAt.Equal(at(11, 0).Add(7*time.Second)) {
		t.Fatalf("restore = %+v", got)
	}
	j := p.pitrJobs()
	if len(j) != 1 || j[0].Backup.PITR.TargetName != "stackstead-"+moment.String() || !j[0].Backup.PITR.TargetTime.IsZero() ||
		j[0].Backup.PITR.LastFile != "000000010000000000000005" {
		t.Fatalf("jobs = %+v", j)
	}
	if got.Checks[0].Detail != "orders: 2 As at the moment “Before the import” (11:00:07 UTC)." {
		t.Fatalf("checks = %+v", got.Checks)
	}
	var n int
	_ = p.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and summary = 'Started restoring notes-db to the moment “Before the import” into a test copy'`, p.ws).Scan(&n)
	if n != 1 {
		t.Fatal("no Activity entry")
	}

	// Past its 7 days, or its changes gone: refused before anything starts.
	p.setNow(at(11, 0).Add(8 * 24 * time.Hour))
	if _, err := p.startPITR(t, map[string]any{"point": "moment", "moment": moment}); err == nil || !strings.Contains(err.Error(), "can no longer be reached") {
		t.Fatalf("err = %v", err)
	}
	p.setNow(at(15, 0))
	if _, err := p.pool.Exec(ctx, `update pitr_generations set removed_at = $2 where id = $1`, p.gen, at(14, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.startPITR(t, map[string]any{"point": "moment", "moment": moment}); err == nil || !strings.Contains(err.Error(), "can no longer be reached") {
		t.Fatalf("err = %v", err)
	}
	if _, err := p.startPITR(t, map[string]any{"point": "moment", "moment": uuid.New()}); err == nil || !strings.Contains(err.Error(), "not there any more") {
		t.Fatalf("err = %v", err)
	}
	if n := len(p.pitrJobs()); n != 1 {
		t.Fatalf("%d jobs ran", n)
	}
}

func TestRestoreFromChangesThatFailsLeavesLiveAlone(t *testing.T) {
	p := newPITRWorld(t)
	plain := p.f.answer
	p.f.answer = func(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobPITRRestore {
			return proto.JobResult{ID: j.ID, OK: false, Message: "The copy's database could not be built: Archive '000000010000000000000006' does not exist."}, true
		}
		return plain(server, j)
	}
	id, err := p.startPITR(t, map[string]any{"point": "second", "at": at(10, 0)})
	if err != nil {
		t.Fatal(err)
	}
	got := p.restore(t, id)
	if got.State != "failed" || !strings.Contains(got.Error, "000000010000000000000006") {
		t.Fatalf("restore = %+v", got)
	}
	p.restoreWorld.mu.Lock()
	defer p.restoreWorld.mu.Unlock()
	if len(p.restoreWorld.pushed) != 0 {
		t.Fatal("copies started after the build failed")
	}
}

// A later base backup that began after the second already reaches past it:
// the restore replays up to the file it began in, no further.
func TestRestoreToASecondStopsAtALaterBaseBackup(t *testing.T) {
	p := newPITRWorld(t)
	if _, err := p.pool.Exec(context.Background(), `insert into pitr_base_backups
		(id, workspace_id, service_id, generation_id, server_id, trigger, status, name, bytes, queued_at, started_at, finished_at)
		values ($1, $2, $3, $4, $5, 'nightly', 'succeeded', 'base_000000010000000000000006', 4096, $6, $6, $7)`,
		uuid.New(), p.ws, p.db, p.gen, p.server, at(11, 0), at(11, 5)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.startPITR(t, map[string]any{"point": "second", "at": at(10, 0)}); err != nil {
		t.Fatal(err)
	}
	j := p.pitrJobs()
	if len(j) != 1 || j[0].Backup.PITR.Base != "base_000000010000000000000002" || j[0].Backup.PITR.LastFile != "000000010000000000000006" {
		t.Fatalf("jobs = %+v", j[0].Backup.PITR)
	}
}

// Nothing confirmed sent since the base backup: no file to stop at, so
// nothing starts.
func TestRestoreToASecondNeedsAFileSent(t *testing.T) {
	p := newPITRWorld(t)
	if _, err := p.pool.Exec(context.Background(), `update pitr_generations set last_sent_file = '00000002.history'`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.startPITR(t, map[string]any{"point": "second", "at": at(10, 0)}); err == nil || !strings.Contains(err.Error(), "No change file was sent") {
		t.Fatalf("err = %v", err)
	}
	if n := len(p.pitrJobs()); n != 0 {
		t.Fatalf("%d jobs ran", n)
	}
}

// A copy that holds a change after the second asked for is never used,
// whatever built it.
func TestRestoreHoldingALaterChangeFails(t *testing.T) {
	p := newPITRWorld(t)
	p.done = proto.PITRRestored{ReachedEnd: true, LastChange: at(10, 0).Add(31 * time.Second)}
	id, err := p.startPITR(t, map[string]any{"point": "second", "at": at(10, 0).Add(30 * time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	got := p.restore(t, id)
	if got.State != "failed" || !strings.Contains(got.Error, "after the second asked for") {
		t.Fatalf("restore = %+v", got)
	}
	p.restoreWorld.mu.Lock()
	defer p.restoreWorld.mu.Unlock()
	if len(p.restoreWorld.pushed) != 0 {
		t.Fatal("copies started")
	}
}

// The restore job carries one place and one wrap for each key generation
// its changes were written with (#251); before any key change that is the
// generation's own prefix with the generation 1 key.
func TestRestoreFromChangesSendsOnePartPerKeyGeneration(t *testing.T) {
	p := newPITRWorld(t)
	plain := p.f.answer
	var sent *proto.PITRJob
	var wrapped []byte
	p.f.answer = func(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobPITRRestore {
			sent, wrapped = j.Backup.PITR, j.Backup.Wrapped
		}
		return plain(server, j)
	}
	id, err := p.startPITR(t, map[string]any{"point": "second", "at": at(10, 0)})
	if err != nil {
		t.Fatal(err)
	}
	p.restore(t, id)
	if sent == nil || len(sent.Parts) != 1 || sent.Parts[0].Prefix != sent.Prefix || !bytes.Equal(sent.Parts[0].Wrapped, wrapped) || proto.KeyGenOf(sent.Prefix) != 1 {
		t.Fatalf("restore job = %+v", sent)
	}
}
