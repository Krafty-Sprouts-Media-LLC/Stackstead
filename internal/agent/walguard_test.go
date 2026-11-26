// How each database's sending is doing, and the disk guard, on the helper
// (Phase 9 point-in-time, task 3): the newest second is the finish of the
// newest file the storage confirmed; a new place starts afresh; past 2 GB
// waiting, or 90% disk with a change waiting over 5 minutes, the spool is
// removed unsent and nothing more goes to that place, also after a restart.
package agent_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var guardNow = time.Date(2026, 11, 26, 15, 42, 0, 0, time.UTC)

// guardWorld is an archiving helper at guardNow, with the disk and pg_wal
// as the test says.
func guardWorld(t *testing.T) (r *agent.Reconciler, p *pushes, dir, state string, desired proto.Desired, disk *float64, pgWAL *int64) {
	t.Helper()
	state, spool, w, desired, _ := archiveWorld(t)
	r, p = newArchiver(t, w, state, spool)
	disk, pgWAL = new(float64), new(int64)
	r.Now = func() time.Time { return guardNow }
	r.WALDiskUsed = func() (float64, error) { return *disk, nil }
	r.PGWALBytes = func(context.Context, string) (int64, error) { return *pgWAL, nil }
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	return r, p, filepath.Join(spool, "db1", "0a1"), state, desired, disk, pgWAL
}

// finished puts a WAL file in the spool, finished at at.
func finished(t *testing.T, dir, name string, at time.Time) string {
	t.Helper()
	f := spoolFile(t, dir, name)
	if err := os.Chtimes(f, at, at); err != nil {
		t.Fatal(err)
	}
	return f
}

func walState(t *testing.T, r *agent.Reconciler) proto.WALState {
	t.Helper()
	list := r.WALStates()
	if len(list) != 1 || list[0].ServiceID != "db1" || list[0].Timeline != "0a1" {
		t.Fatalf("states = %+v", list)
	}
	return list[0]
}

func TestSendsReportedPerPlace(t *testing.T) {
	r, p, dir, _, desired, _, _ := guardWorld(t)
	finished(t, dir, "000000010000000000000001", guardNow.Add(-3*time.Minute))
	finished(t, dir, "000000010000000000000002", guardNow.Add(-2*time.Minute))
	if errs := r.SendSpooled(context.Background()); len(errs) != 0 {
		t.Fatal(errs)
	}
	st := walState(t, r)
	if st.Prefix != "stackstead/wal/db1/0a1" || !st.LastSentAt.Equal(guardNow.Add(-2*time.Minute)) || !st.LastOKAt.Equal(guardNow) ||
		st.LastSentFile != "000000010000000000000002" || st.LastError != "" || st.Waiting != 0 {
		t.Fatalf("state = %+v", st)
	}

	// A failed send: the error, and what waits; the confirmed second stays.
	finished(t, dir, "000000010000000000000003", guardNow.Add(-time.Minute))
	p.fail["000000010000000000000003"] = errors.New("upload failed\nThe storage refused the upload: access denied.")
	_ = r.SendSpooled(context.Background())
	st = walState(t, r)
	if st.LastError != "The storage refused the upload: access denied." || !st.LastErrorAt.Equal(guardNow) ||
		!st.LastSentAt.Equal(guardNow.Add(-2*time.Minute)) || st.Waiting != 1 || !st.OldestWaitingAt.Equal(guardNow.Add(-time.Minute)) {
		t.Fatalf("state after a failure = %+v", st)
	}

	// A new place starts afresh: it never claims the old place's seconds.
	desired.Revision++
	desired.Archives[0].Prefix = "stackstead/wal/db1/0b2"
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	st = walState(t, r)
	if st.Prefix != "stackstead/wal/db1/0b2" || !st.LastSentAt.IsZero() || st.LastError != "" {
		t.Fatalf("state at a new place = %+v", st)
	}
}

func TestGuardDropsOnlyPastTheLimits(t *testing.T) {
	r, p, dir, state, desired, disk, _ := guardWorld(t)
	p.fail["000000010000000000000001"] = errors.New("storage away")
	one := finished(t, dir, "000000010000000000000001", guardNow.Add(-4*time.Minute))
	part := spoolFile(t, dir, ".000000010000000000000002.part")

	// Under both limits; then a full disk, but nothing has waited 5 minutes.
	for _, used := range []float64{0.5, 0.95} {
		*disk = used
		r.GuardSpools(context.Background())
		if _, err := os.Stat(one); err != nil {
			t.Fatalf("dropped at %.0f%% disk after 4 minutes", used*100)
		}
	}
	// A change waited over 5 minutes, and the disk is not full: kept.
	*disk = 0.80
	_ = os.Chtimes(one, guardNow.Add(-6*time.Minute), guardNow.Add(-6*time.Minute))
	r.GuardSpools(context.Background())
	if _, err := os.Stat(one); err != nil {
		t.Fatal("dropped with room on the disk")
	}
	if st := walState(t, r); !st.DroppedAt.IsZero() {
		t.Fatalf("state = %+v", st)
	}

	// Both: removed unsent, and said so.
	*disk = 0.91
	r.GuardSpools(context.Background())
	if _, err := os.Stat(one); !os.IsNotExist(err) {
		t.Fatal("kept past the limits")
	}
	if _, err := os.Stat(part); err != nil {
		t.Fatal("a copy still being made was removed")
	}
	st := walState(t, r)
	if !st.DroppedAt.Equal(guardNow) || st.Dropped != 1 || st.DroppedPrefix != "stackstead/wal/db1/0a1" || st.Waiting != 0 {
		t.Fatalf("state after the drop = %+v", st)
	}

	// Nothing more goes to that place: it would follow a gap.
	delete(p.fail, "000000010000000000000001")
	later := finished(t, dir, "000000010000000000000003", guardNow)
	if errs := r.SendSpooled(context.Background()); len(errs) != 0 || len(p.files) != 0 {
		t.Fatalf("sent after a drop: %v %v", p.files, errs)
	}

	// Also after the helper restarts.
	r2, err := agent.NewReconciler(newFakeDocker(), state)
	if err != nil {
		t.Fatal(err)
	}
	r2.WALSpoolRoot, r2.WALPush, r2.Now = r.WALSpoolRoot, p.push, r.Now
	r2.WALDiskUsed, r2.PGWALBytes = r.WALDiskUsed, r.PGWALBytes
	if err := r2.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if errs := r2.SendSpooled(context.Background()); len(errs) != 0 || len(p.files) != 0 {
		t.Fatalf("sent after a restart: %v %v", p.files, errs)
	}
	if st := walState(t, r2); !st.DroppedAt.Equal(guardNow) || st.DroppedPrefix != "stackstead/wal/db1/0a1" {
		t.Fatalf("the drop was lost in a restart: %+v", st)
	}

	// The next generation's place: sending goes on there.
	desired.Revision++
	desired.Archives[0].Prefix = "stackstead/wal/db1/0c3"
	if err := r2.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if errs := r2.SendSpooled(context.Background()); len(errs) != 0 || len(p.files) != 1 || p.files[0] != later {
		t.Fatalf("not sent to the next place: %v %v", p.files, errs)
	}
}

func TestGuardCountsPGWAL(t *testing.T) {
	r, p, dir, _, _, disk, pgWAL := guardWorld(t)
	p.fail["000000010000000000000001"] = errors.New("storage away")
	one := finished(t, dir, "000000010000000000000001", guardNow.Add(-time.Minute))
	*disk = 0.10
	// 2 GB waiting, the spool and pg_wal together, drops at once.
	*pgWAL = agent.GuardWaitingBytes - 10
	r.GuardSpools(context.Background())
	if _, err := os.Stat(one); !os.IsNotExist(err) {
		t.Fatal("2 GB waited and nothing was dropped")
	}
	if st := walState(t, r); st.Dropped != 1 || st.PGWALBytes != agent.GuardWaitingBytes-10 {
		t.Fatalf("state = %+v", st)
	}
}

func TestGuardBelowTwoGBKeeps(t *testing.T) {
	r, p, dir, _, _, disk, pgWAL := guardWorld(t)
	p.fail["000000010000000000000001"] = errors.New("storage away")
	one := finished(t, dir, "000000010000000000000001", guardNow.Add(-time.Hour))
	*disk, *pgWAL = 0.10, 1<<30
	r.GuardSpools(context.Background())
	if _, err := os.Stat(one); err != nil {
		t.Fatal("dropped under 2 GB with room on the disk")
	}
}
