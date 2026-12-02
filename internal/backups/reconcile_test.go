// Tests for the reconcile of restore points against the storage (#1217):
// a run whose point restic no longer lists is marked gone, with a reason;
// one that is listed is untouched; a failed or doubtful listing changes
// nothing; it runs once after the control server starts, then daily.
package backups_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// reconcileRun inserts a succeeded settings run of the app with snapshot,
// finished at.
func reconcileRun(t *testing.T, x *sched, part, snap string, finished time.Time) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := x.pool.Exec(context.Background(), `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status,
		snapshot_id, trigger, queued_at, started_at, finished_at) values ($1, $2, $3, $4, $5, $6, 'succeeded', $7, 'schedule', $8, $8, $8)`,
		id, x.ws, x.app, x.st, x.server, part, snap, finished); err != nil {
		t.Fatal(err)
	}
	return id
}

// runByID is the run with id, as the runs list shows it.
func runByID(t *testing.T, x *sched, id uuid.UUID) backups.Run {
	t.Helper()
	for _, r := range x.runs(t, x.app) {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no run %s", id)
	return backups.Run{}
}

// listing makes every list job answer with names, or with answer when set.
func listing(x *sched, names []string, answer *proto.JobResult) *int {
	return listingRuns(x.f, names, nil, answer)
}

// listingRuns is listing with each listed point's run, by full name.
func listingRuns(f *fleet, names []string, runs map[string]string, answer *proto.JobResult) *int {
	n := new(int)
	f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobBackupList {
			return proto.JobResult{}, false
		}
		*n++
		if answer != nil {
			a := *answer
			a.ID = j.ID
			return a, true
		}
		listed := make([]proto.ListedPoint, 0, len(names))
		for _, name := range names {
			listed = append(listed, proto.ListedPoint{Name: name, Run: runs[name]})
		}
		missing, renamed := proto.CheckPoints(listed, j.Backup.Check)
		return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Listed: true, Checked: true, Total: len(listed), Missing: missing, Renamed: renamed}}, true
	}
	return n
}

func TestReconcileMarksOnlyPointsTheStorageNoLongerHas(t *testing.T) {
	x := newSched(t)
	here, gone := strings.Repeat("1a", 32), strings.Repeat("2b", 32)
	short := "3c3c3c3c"
	old := at(2, 0).Add(-48 * time.Hour)
	kept := reconcileRun(t, x, "settings", here, old)
	lost := reconcileRun(t, x, "volumes", gone, old.Add(time.Hour))
	byShort := reconcileRun(t, x, "database", short, old.Add(2*time.Hour))
	// Finished after the listing started: never judged by it.
	late := reconcileRun(t, x, "settings", strings.Repeat("4d", 32), at(2, 0).Add(time.Minute))
	// Finished minutes ago: a bucket's listing may not show it yet.
	recent := reconcileRun(t, x, "settings", strings.Repeat("5e", 32), at(2, 0).Add(-30*time.Minute))
	listing(x, []string{here, short + strings.Repeat("0", 56)}, nil)
	x.tick(t, at(2, 0))
	if r := runByID(t, x, lost); r.SnapshotID != "" || !strings.Contains(r.Reason, "no longer in the storage") {
		t.Fatalf("a run whose point is gone = %+v", r)
	}
	for _, id := range []uuid.UUID{kept, byShort, late, recent} {
		if r := runByID(t, x, id); r.SnapshotID == "" {
			t.Fatalf("a run whose point is there was marked gone: %+v", r)
		}
	}
}

func TestReconcileChangesNothingOnADoubtfulListing(t *testing.T) {
	for _, c := range []struct {
		name   string
		names  []string
		answer *proto.JobResult
	}{
		{"failed", nil, &proto.JobResult{Message: "restic warned while listing the restore points"}},
		{"not listed", nil, &proto.JobResult{OK: true, Backup: &proto.BackupResult{}}}, // an older helper
		{"empty", []string{}, nil},
		{"another repository", []string{strings.Repeat("9f", 32)}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := newSched(t)
			old := at(2, 0).Add(-48 * time.Hour)
			a := reconcileRun(t, x, "settings", strings.Repeat("1a", 32), old)
			b := reconcileRun(t, x, "volumes", strings.Repeat("2b", 32), old)
			n := listing(x, c.names, c.answer)
			x.tick(t, at(2, 0))
			if *n == 0 {
				t.Fatal("no listing was asked for")
			}
			for _, id := range []uuid.UUID{a, b} {
				if r := runByID(t, x, id); r.SnapshotID == "" {
					t.Fatalf("a %s listing marked %+v", c.name, r)
				}
			}
		})
	}
}

func TestReconcileRunsOnceAfterStartThenDaily(t *testing.T) {
	x := newSched(t)
	here := strings.Repeat("1a", 32)
	reconcileRun(t, x, "settings", here, at(2, 0).Add(-48*time.Hour))
	n := listing(x, []string{here}, nil)
	x.tick(t, at(2, 0))
	x.tick(t, at(3, 0))
	if *n != 1 {
		t.Fatalf("%d listings in the first day, want 1", *n)
	}
	x.tick(t, at(2, 0).Add(25*time.Hour))
	if *n != 2 {
		t.Fatalf("%d listings after a day, want 2", *n)
	}
	// A new control server (an upgrade) lists again at once.
	s2 := backups.NewScheduler(x.d)
	x.setNow(at(2, 0).Add(26 * time.Hour))
	if err := s2.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	s2.Wait()
	if *n != 3 {
		t.Fatalf("%d listings after a restart, want 3", *n)
	}
}

// A point made before the storage's location changed is in the old bucket
// or prefix, not the one listed now: it is never judged by that listing.
func TestReconcileLeavesPointsFromBeforeALocationChange(t *testing.T) {
	x := newSched(t)
	old, made := strings.Repeat("1a", 32), strings.Repeat("2b", 32)
	before := reconcileRun(t, x, "settings", old, at(2, 0).Add(-72*time.Hour))
	x.setNow(at(2, 0).Add(-48 * time.Hour))
	in := storageInput()
	in["id"], in["bucket"] = x.st, "shop-backups-2"
	if _, err := x.exec(t, admin, "backup.storage.save", in); err != nil {
		t.Fatal(err)
	}
	if out, err := x.exec(t, admin, "backup.storage.test", map[string]any{"id": x.st}); err != nil || out["ok"] != true {
		t.Fatalf("test = %v %v", out, err)
	}
	after := reconcileRun(t, x, "settings", made, at(2, 0).Add(-24*time.Hour))
	gone := reconcileRun(t, x, "volumes", strings.Repeat("3c", 32), at(2, 0).Add(-23*time.Hour))
	listing(x, []string{made}, nil)
	x.tick(t, at(2, 0))
	if r := runByID(t, x, before); r.SnapshotID != old || r.Reason != "" {
		t.Fatalf("a point from the old location was judged by the new one: %+v", r)
	}
	if r := runByID(t, x, after); r.SnapshotID != made {
		t.Fatalf("a listed point was marked: %+v", r)
	}
	if r := runByID(t, x, gone); r.SnapshotID != "" {
		t.Fatalf("a point made at the new location and gone from it was not marked: %+v", r)
	}
}

// A new access key on the same bucket may be another account's bucket of
// that name: it counts as a move too.
func TestANewAccessKeyCountsAsAMove(t *testing.T) {
	x := newSched(t)
	in := storageInput()
	in["id"], in["accessKeyId"] = x.st, "0031b"
	if _, err := x.exec(t, admin, "backup.storage.save", in); err != nil {
		t.Fatal(err)
	}
	var moved bool
	if err := x.pool.QueryRow(context.Background(), `select located_at is not null from backup_storages where id = $1`, x.st).Scan(&moved); err != nil || !moved {
		t.Fatalf("a new access key did not count as a move (%v)", err)
	}
}

// Keeping a point for good renames it; when the keep's answer was lost the
// run still has the old name, but the point carries the run's tag, so it is
// found by its run and the run takes its new name.
func TestReconcileFindsARenamedPointByItsRun(t *testing.T) {
	x := newSched(t)
	here, was, now := strings.Repeat("1a", 32), strings.Repeat("2b", 32), strings.Repeat("6f", 32)
	old := at(2, 0).Add(-48 * time.Hour)
	reconcileRun(t, x, "settings", here, old)
	renamed := reconcileRun(t, x, "volumes", was, old)
	listingRuns(x.f, []string{here, now}, map[string]string{now: renamed.String()}, nil)
	x.tick(t, at(2, 0))
	if r := runByID(t, x, renamed); r.SnapshotID != now || r.Reason != "" {
		t.Fatalf("a renamed point = %+v, want it found by its run under %s", r, now)
	}
}

// A run marked gone keeps the point's name, and takes it back when a later
// listing shows the point again (a storage set back to where it was).
func TestReconcileGivesBackAPointThatReturns(t *testing.T) {
	x := newSched(t)
	here, back := strings.Repeat("1a", 32), strings.Repeat("2b", 32)
	old := at(2, 0).Add(-48 * time.Hour)
	reconcileRun(t, x, "settings", here, old)
	id := reconcileRun(t, x, "volumes", back, old)
	short := reconcileRun(t, x, "database", "3c3c3c3c", old) // named by an older helper
	listing(x, []string{here}, nil)
	x.tick(t, at(2, 0))
	if r := runByID(t, x, id); r.SnapshotID != "" {
		t.Fatalf("not marked: %+v", r)
	}
	// Only its run's tag is listed, on two points: not the point it had.
	listingRuns(x.f, []string{here, strings.Repeat("7a", 32), strings.Repeat("7b", 32)},
		map[string]string{strings.Repeat("7a", 32): id.String(), strings.Repeat("7b", 32): id.String()}, nil)
	x.tick(t, at(2, 0).Add(25*time.Hour))
	if r := runByID(t, x, id); r.SnapshotID != "" {
		t.Fatalf("given back though its name is not listed: %+v", r)
	}
	listing(x, []string{here, back, "3c3c3c3c" + strings.Repeat("0", 56)}, nil)
	x.tick(t, at(2, 0).Add(50*time.Hour))
	if r := runByID(t, x, id); r.SnapshotID != back || r.Reason != "" {
		t.Fatalf("a point listed again = %+v, want %s offered again", r, back)
	}
	if r := runByID(t, x, short); r.SnapshotID != "3c3c3c3c" || r.Reason != "" {
		t.Fatalf("a short-named point listed again = %+v", r)
	}
}

// A storage moved while it was being listed: the listing may be of the new
// place, so nothing is judged by it.
func TestReconcileChangesNothingWhenTheStorageMovesDuringTheListing(t *testing.T) {
	x := newSched(t)
	old := at(2, 0).Add(-48 * time.Hour)
	here := strings.Repeat("1a", 32)
	reconcileRun(t, x, "settings", here, old)
	gone := reconcileRun(t, x, "volumes", strings.Repeat("2b", 32), old)
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobBackupList {
			return proto.JobResult{}, false
		}
		if _, err := x.pool.Exec(context.Background(), `update backup_storages set located_at = $2 where id = $1`, x.st, at(2, 0)); err != nil {
			t.Error(err)
		}
		missing, renamed := proto.CheckPoints([]proto.ListedPoint{{Name: here}}, j.Backup.Check)
		return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Listed: true, Checked: true, Total: 1, Missing: missing, Renamed: renamed}}, true
	}
	x.tick(t, at(2, 0))
	if r := runByID(t, x, gone); r.SnapshotID == "" {
		t.Fatalf("judged by a listing of a storage that moved meanwhile: %+v", r)
	}
}

// A point raced by the reconcile and then kept for good says nothing about
// being gone.
func TestKeepClearsTheGoneReason(t *testing.T) {
	x := newSched(t)
	id := reconcileRun(t, x, "settings", strings.Repeat("1a", 32), at(2, 0).Add(-48*time.Hour))
	if _, err := x.pool.Exec(context.Background(), `update backup_runs set reason = $2 where id = $1`, id, backups.GoneReason); err != nil {
		t.Fatal(err)
	}
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupTag {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"tagged": strings.Repeat("6f", 32)}}}, true
		}
		return proto.JobResult{}, false
	}
	if _, err := x.exec(t, admin, "backup.keep", map[string]any{"runId": id, "keep": true}); err != nil {
		t.Fatal(err)
	}
	if r := runByID(t, x, id); r.Reason != "" || !r.Kept {
		t.Fatalf("kept run = %+v", r)
	}
	// A run whose gone mark sits before an earlier reason gets that reason
	// back (#1232).
	const earlier = "Copied while the app ran: its SQLite files may not start again."
	other := reconcileRun(t, x, "volumes", strings.Repeat("2b", 32), at(2, 0).Add(-48*time.Hour))
	if _, err := x.pool.Exec(context.Background(), `update backup_runs set reason = $2 where id = $1`, other, backups.GoneReason+" "+earlier); err != nil {
		t.Fatal(err)
	}
	if _, err := x.exec(t, admin, "backup.keep", map[string]any{"runId": other, "keep": true}); err != nil {
		t.Fatal(err)
	}
	if r := runByID(t, x, other); r.Reason != earlier || !r.Kept {
		t.Fatalf("kept run = %+v, want reason %q", r, earlier)
	}
}

// A deleted app's point the storage no longer holds is no longer counted
// or offered with the app; its other points are.
func TestReconcileMarksADeletedAppsGonePoint(t *testing.T) {
	x := newDeletedWorld(t)
	x.deleteShop(t, false)
	before := x.deleted(t)
	if before == nil {
		t.Fatal("Shop is not listed")
	}
	gone := x.points["notes/volumes"]
	var rest []string
	for _, p := range x.all {
		if p != gone {
			rest = append(rest, p)
		}
	}
	// The storage moved before any of these points were made: they are
	// still judged, by when their runs were queued.
	if _, err := x.pool.Exec(context.Background(), `update backup_storages set located_at = $2 where id = $1`, x.st, at(2, 0).Add(-72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	rows := func() (marked, offered int) {
		t.Helper()
		if err := x.pool.QueryRow(context.Background(), `select count(*) filter (where snapshot_id = '' and gone_snapshot_id = $1),
			count(*) filter (where snapshot_id <> '') from deleted_app_points`, gone).Scan(&marked, &offered); err != nil {
			t.Fatal(err)
		}
		return marked, offered
	}
	listingRuns(x.f, rest, nil, nil)
	x.tick(t, x.now.Add(25*time.Hour))
	// Marked, as a run is: the row stays, with the name it had.
	if marked, offered := rows(); marked != 1 || offered != len(x.all)-1 {
		t.Fatalf("after the listing: %d marked, %d offered (of %d)", marked, offered, len(x.all))
	}
	if after := x.deleted(t); after == nil || after.Points != before.Points-1 {
		t.Fatalf("app = %+v, want %d points", after, before.Points-1)
	}
	// Retention forgetting another point on the storage leaves the mark.
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{
				SnapshotIDs: map[string]string{j.Backup.Parts[0]: strings.ReplaceAll(j.ID, "-", "")},
				Forgotten:   []string{strings.Repeat("ee", 32)},
			}}, true
		}
		return proto.JobResult{}, false
	}
	if _, err := x.exec(t, owner, "backup.run", map[string]any{"serviceId": x.blog}); err != nil {
		t.Fatal(err)
	}
	x.tick(t, x.now.Add(time.Minute))
	if r := x.runs(t, x.blog)[0]; r.Status != backups.RunSucceeded {
		t.Fatalf("the backup that forgets = %+v", r)
	}
	if marked, _ := rows(); marked != 1 {
		t.Fatalf("a forget of another point removed the mark: %d marked", marked)
	}
	// Listed again: offered again.
	listingRuns(x.f, x.all, nil, nil)
	x.tick(t, x.now.Add(50*time.Hour))
	if marked, offered := rows(); marked != 0 || offered != len(x.all) {
		t.Fatalf("after it was listed again: %d marked, %d offered (of %d)", marked, offered, len(x.all))
	}
	if after := x.deleted(t); after == nil || after.Points != before.Points {
		t.Fatalf("app = %+v, want %d points again", after, before.Points)
	}
}

// #1223: the points are asked about in batches, so each answer stays small;
// one batch that fails changes nothing for any.
func TestReconcileAsksInBatches(t *testing.T) {
	backups.SetListBatch(2)
	t.Cleanup(func() { backups.SetListBatch(0) })
	for _, fail := range []string{"", "failed", "empty"} {
		x := newSched(t)
		old := at(2, 0).Add(-48 * time.Hour)
		var names []string
		var ids []uuid.UUID
		for i := range 5 {
			name := strings.Repeat(fmt.Sprintf("%02x", i+16), 32)
			names = append(names, name)
			ids = append(ids, reconcileRun(t, x, "settings", name, old))
		}
		var jobs, biggest int
		x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
			if j.Kind != proto.JobBackupList {
				return proto.JobResult{}, false
			}
			jobs++
			biggest = max(biggest, len(j.Backup.Check))
			listed := []proto.ListedPoint{{Name: names[0]}, {Name: names[1]}}
			switch {
			case fail == "failed" && jobs == 3:
				return proto.JobResult{ID: j.ID, Message: "unable to create lock in backend"}, true
			case fail == "empty" && jobs == 3:
				listed = nil // a listing that read nothing, without a word
			}
			missing, renamed := proto.CheckPoints(listed, j.Backup.Check)
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Listed: true, Checked: true, Total: len(listed), Missing: missing, Renamed: renamed}}, true
		}
		x.tick(t, at(2, 0))
		if jobs != 3 || biggest != 2 {
			t.Fatalf("%d jobs, %d points in the biggest, want 3 of at most 2", jobs, biggest)
		}
		for i, id := range ids {
			r := runByID(t, x, id)
			if want := i < 2 || fail != ""; (r.SnapshotID != "") != want {
				t.Fatalf("batch %q: run %d = %+v", fail, i, r)
			}
		}
	}
}

// #1217: restic's real words for a name it no longer has, copied from
// restic 0.19.1 (the pinned image), are read as gone; a failure to reach
// the bucket is not.
func TestResticsWordsForAMissingNameReadAsGone(t *testing.T) {
	for _, m := range []string{
		`Ignoring "deadbeef": no matching ID found for prefix "deadbeef"`,            // forget, on stderr, exit 0
		`Fatal: failed to find snapshot: no matching ID found for prefix "deadbeef"`, // restore, exit 1
		`failed to find snapshot: no matching ID found for prefix "deadbeef"`,        // as resticMessage passes it on
	} {
		if !backups.Gone(errString(m)) {
			t.Errorf("%q is not read as gone", m)
		}
	}
	for _, m := range []string{
		`Fatal: failed to find snapshot: failed to load snapshot deadbeef: connection reset by peer`,
		`unable to create lock in backend: repository is already locked`,
	} {
		if backups.Gone(errString(m)) {
			t.Errorf("%q is read as gone", m)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// logs collects what the control server logs, safe for the reconcile's
// goroutines.
type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) capture(x *sched) {
	x.d.Logf = func(format string, args ...any) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.lines = append(l.lines, fmt.Sprintf(format, args...))
	}
}

func (l *logs) count(part string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, s := range l.lines {
		if strings.Contains(s, part) {
			n++
		}
	}
	return n
}

// locatedAt is the storage's located_at, or nil.
func locatedAt(t *testing.T, x *sched) *time.Time {
	t.Helper()
	var at *time.Time
	if err := x.pool.QueryRow(context.Background(), `select located_at from backup_storages where id = $1`, x.st).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

// saveStorage saves the storage as the dashboard does on an edit: the
// secret key left empty keeps the one stored.
func saveStorage(t *testing.T, x *sched, change func(map[string]any)) {
	t.Helper()
	in := storageInput()
	in["id"], in["secretKey"] = x.st, ""
	change(in)
	if _, err := x.exec(t, admin, "backup.storage.save", in); err != nil {
		t.Fatal(err)
	}
}

// #1232: the whole way, as #1223 asked: a point made before 1.6.0, a later
// save that only renamed the storage or set its limit (no move), the point
// gone from the storage: it is judged and marked.
func TestReconcileEndToEndAfterARenameOnlySave(t *testing.T) {
	x := newSched(t)
	here, gone := strings.Repeat("1a", 32), strings.Repeat("2b", 32)
	old := at(2, 0).Add(-72 * time.Hour)
	reconcileRun(t, x, "settings", here, old)
	lost := reconcileRun(t, x, "volumes", gone, old)
	x.setNow(at(2, 0).Add(-48 * time.Hour))
	saveStorage(t, x, func(in map[string]any) { in["name"] = "B2 renamed" })
	saveStorage(t, x, func(in map[string]any) { in["name"], in["limitGb"] = "B2 renamed", 50.0 })
	if at := locatedAt(t, x); at != nil {
		t.Fatalf("a rename or a limit counted as a move at %v", at)
	}
	listing(x, []string{here}, nil)
	x.tick(t, at(2, 0))
	if r := runByID(t, x, lost); r.SnapshotID != "" || !strings.Contains(r.Reason, "no longer in the storage") {
		t.Fatalf("a point made before a rename and gone since = %+v", r)
	}
}

// #1232: a rename-only or limit-only save keeps the time of the last real
// move.
func TestARenameOrLimitKeepsTheMoveTime(t *testing.T) {
	x := newSched(t)
	moved := at(2, 0).Add(-time.Hour).UTC()
	if _, err := x.pool.Exec(context.Background(), `update backup_storages set located_at = $2 where id = $1`, x.st, moved); err != nil {
		t.Fatal(err)
	}
	saveStorage(t, x, func(in map[string]any) { in["name"] = "B2 renamed" })
	saveStorage(t, x, func(in map[string]any) { in["limitGb"] = 50.0 })
	saveStorage(t, x, func(in map[string]any) { in["limitGb"] = nil })
	if at := locatedAt(t, x); at == nil || !at.Equal(moved) {
		t.Fatalf("located_at = %v, want %v kept", at, moved)
	}
}

// #1232: a helper too old to check points (it lists without answering for
// them, or does not know the step) is said once to be too old and skipped,
// with nothing changed.
func TestReconcileSkipsATooOldHelper(t *testing.T) {
	for _, c := range []struct {
		name   string
		answer proto.JobResult
	}{
		{"lists everything", proto.JobResult{OK: true, Backup: &proto.BackupResult{Listed: true}}},
		{"unknown step", proto.JobResult{Message: `This helper does not know the step "backupList". Update the helper.`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := newSched(t)
			var l logs
			l.capture(x)
			old := at(2, 0).Add(-48 * time.Hour)
			reconcileRun(t, x, "settings", strings.Repeat("1a", 32), old)
			id := reconcileRun(t, x, "volumes", strings.Repeat("2b", 32), old)
			n := listing(x, nil, &c.answer)
			x.tick(t, at(2, 0))
			x.tick(t, at(2, 0).Add(2*time.Hour))
			x.tick(t, at(2, 0).Add(25*time.Hour))
			if *n != 2 {
				t.Fatalf("%d listings in a day and an hour, want 2 (skipped for a day)", *n)
			}
			if got := l.count("too old"); got != 1 {
				t.Fatalf("said %d times that the helper is too old, want once: %q", got, l.lines)
			}
			if l.count("listed no restore points") != 0 || l.count("were not checked") != 0 {
				t.Fatalf("misleading words: %q", l.lines)
			}
			if r := runByID(t, x, id); r.SnapshotID == "" {
				t.Fatalf("a too-old helper's answer marked %+v", r)
			}
		})
	}
}

// #1232: a run's earlier reason stays under the gone mark, and is its
// reason again when the point comes back.
func TestAGoneMarkKeepsTheEarlierReason(t *testing.T) {
	x := newSched(t)
	here, back := strings.Repeat("1a", 32), strings.Repeat("2b", 32)
	old := at(2, 0).Add(-48 * time.Hour)
	reconcileRun(t, x, "settings", here, old)
	id := reconcileRun(t, x, "volumes", back, old)
	const earlier = "Copied while the app ran: its SQLite files may not start again."
	if _, err := x.pool.Exec(context.Background(), `update backup_runs set reason = $2 where id = $1`, id, earlier); err != nil {
		t.Fatal(err)
	}
	listing(x, []string{here}, nil)
	x.tick(t, at(2, 0))
	r := runByID(t, x, id)
	if r.SnapshotID != "" || !strings.HasPrefix(r.Reason, backups.GoneReason) || !strings.Contains(r.Reason, earlier) {
		t.Fatalf("marked run = %+v, want the gone reason then the earlier one", r)
	}
	listing(x, []string{here, back}, nil)
	x.tick(t, at(2, 0).Add(25*time.Hour))
	if r := runByID(t, x, id); r.SnapshotID != back || r.Reason != earlier {
		t.Fatalf("given back = %+v, want reason %q", r, earlier)
	}
}

// #1232: no server online is said once, then quietly retried; once a
// listing works again, a later outage is said again.
func TestReconcileSaysNoServerOnlineOnce(t *testing.T) {
	x := newSched(t)
	var l logs
	l.capture(x)
	here := strings.Repeat("1a", 32)
	reconcileRun(t, x, "settings", here, at(2, 0).Add(-48*time.Hour))
	n := listing(x, []string{here}, nil)
	x.f.mu.Lock()
	x.f.online[x.server] = false
	x.f.mu.Unlock()
	for h := range 4 {
		x.tick(t, at(2, 0).Add(time.Duration(h)*(time.Hour+time.Minute)))
	}
	if got := l.count("No server that holds the backup key is online"); got != 1 {
		t.Fatalf("said %d times, want once: %q", got, l.lines)
	}
	x.f.mu.Lock()
	x.f.online[x.server] = true
	x.f.mu.Unlock()
	x.tick(t, at(2, 0).Add(5*time.Hour))
	if *n != 1 {
		t.Fatalf("%d listings after the server came back, want 1", *n)
	}
	x.f.mu.Lock()
	x.f.online[x.server] = false
	x.f.mu.Unlock()
	x.tick(t, at(2, 0).Add(30*time.Hour))
	if got := l.count("No server that holds the backup key is online"); got != 2 {
		t.Fatalf("a new outage said %d times in all, want 2", got)
	}
}
