// Tests for the reconcile of restore points against the storage (#1217):
// a run whose point restic no longer lists is marked gone, with a reason;
// one that is listed is untouched; a failed or doubtful listing changes
// nothing; it runs once after the control server starts, then daily.
package backups_test

import (
	"context"
	"strings"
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
	n := new(int)
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobBackupList {
			return proto.JobResult{}, false
		}
		*n++
		if answer != nil {
			a := *answer
			a.ID = j.ID
			return a, true
		}
		return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Listed: true, Snapshots: names}}, true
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
	listing(x, []string{here, short + strings.Repeat("0", 56)}, nil)
	x.tick(t, at(2, 0))
	if r := runByID(t, x, lost); r.SnapshotID != "" || !strings.Contains(r.Reason, "no longer in the storage") {
		t.Fatalf("a run whose point is gone = %+v", r)
	}
	for _, id := range []uuid.UUID{kept, byShort, late} {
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
