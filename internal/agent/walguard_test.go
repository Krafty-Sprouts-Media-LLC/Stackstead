// How each database's sending is doing, and the disk guard, on the helper
// (Phase 9 point-in-time, task 3): the newest second is the finish of the
// newest file the storage confirmed; a new place starts afresh; past 2 GB
// waiting, or 90% disk with a change waiting over 5 minutes, the spool is
// removed unsent and nothing more goes to that place, also after a restart;
// pg_wal is never counted toward the drop, only reported, with what
// PostgreSQL says about copying into the spool.
package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var guardNow = time.Date(2026, 11, 26, 15, 42, 0, 0, time.UTC)

// guardWorld is an archiving helper at guardNow, with the disk and pg_wal
// as the test says.
func guardWorld(t *testing.T) (r *agent.Reconciler, p *pushes, dir, state string, desired proto.Desired, disk *float64, pg *agent.PGArchive) {
	t.Helper()
	state, spool, w, desired, _ := archiveWorld(t)
	r, p = newArchiver(t, w, state, spool)
	disk, pg = new(float64), new(agent.PGArchive)
	r.Now = func() time.Time { return guardNow }
	r.WALDiskUsed = func() (float64, error) { return *disk, nil }
	r.PGArchive = func(context.Context, string) (agent.PGArchive, error) { return *pg, nil }
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	return r, p, filepath.Join(spool, "db1", "0a1"), state, desired, disk, pg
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
		!st.LastSentAt.Equal(guardNow.Add(-2*time.Minute)) || st.Waiting != 1 || st.OldestWaitingSecs != 60 {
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
	r2.WALDiskUsed, r2.PGArchive = r.WALDiskUsed, r.PGArchive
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

func TestGuardNeverDropsForPGWAL(t *testing.T) {
	r, p, dir, _, _, disk, pg := guardWorld(t)
	p.fail["000000010000000000000001"] = errors.New("storage away")
	one := finished(t, dir, "000000010000000000000001", guardNow.Add(-time.Minute))
	*disk = 0.10
	// A big pg_wal on its own (slots, wal_keep_size) is not changes
	// waiting to be sent: nothing is dropped, and it is reported.
	*pg = agent.PGArchive{WALBytes: 3 << 30}
	r.GuardSpools(context.Background())
	if _, err := os.Stat(one); err != nil {
		t.Fatal("dropped for pg_wal")
	}
	if st := walState(t, r); !st.DroppedAt.IsZero() || st.PGWALBytes != 3<<30 {
		t.Fatalf("state = %+v", st)
	}
}

func TestCopyingThatFailsIsReported(t *testing.T) {
	r, _, _, _, _, _, pg := guardWorld(t)
	// archive_command fails: the spool stays empty, and PostgreSQL keeps
	// its WAL files waiting. It is read and reported all the same.
	*pg = agent.PGArchive{WALBytes: 5 << 30, Ready: 4, OldestReady: 7 * time.Minute, Failing: true}
	r.GuardSpools(context.Background())
	st := walState(t, r)
	if st.Waiting != 0 || st.PGWALBytes != 5<<30 || st.ArchiveReady != 4 || st.ArchiveOldestSecs != 420 || !st.ArchiveFailing || !st.DroppedAt.IsZero() {
		t.Fatalf("state = %+v", st)
	}
}

func TestParsePGArchive(t *testing.T) {
	got, err := agent.ParsePGArchive("2147483648 3 400 t\n")
	if err != nil || got != (agent.PGArchive{WALBytes: 2 << 30, Ready: 3, OldestReady: 400 * time.Second, Failing: true}) {
		t.Fatalf("got %+v %v", got, err)
	}
	// PostgreSQL could not be asked: the files alone.
	if got, err := agent.ParsePGArchive("2147483648 3 400 t n:/var/lib/stackstead/walspool/0a1\n"); err != nil || !got.Failing || !got.SpoolMissing || got.SpoolDir != "/var/lib/stackstead/walspool/0a1" {
		t.Fatalf("a missing spool folder: %+v %v", got, err)
	}
	if got, err := agent.ParsePGArchive("2147483648 3 400 t y:/var/lib/stackstead/walspool/0a1\n"); err != nil || got.SpoolMissing || got.SpoolDir != "/var/lib/stackstead/walspool/0a1" {
		t.Fatalf("a spool folder that is there: %+v %v", got, err)
	}
	if got, err := agent.ParsePGArchive("16777216 0 0 \n"); err != nil || got.Failing || got.WALBytes != 16<<20 {
		t.Fatalf("got %+v %v", got, err)
	}
	if _, err := agent.ParsePGArchive("du: cannot access"); err == nil {
		t.Fatal("nonsense was read")
	}
}

func TestGuardBelowTwoGBKeeps(t *testing.T) {
	r, p, dir, _, _, disk, _ := guardWorld(t)
	p.fail["000000010000000000000001"] = errors.New("storage away")
	one := finished(t, dir, "000000010000000000000001", guardNow.Add(-time.Hour))
	*disk = 0.10
	r.GuardSpools(context.Background())
	if _, err := os.Stat(one); err != nil {
		t.Fatal("dropped under 2 GB with room on the disk")
	}
}

// #995: a database that keeps its changes but is missing from the list keeps
// its folder, and the disk guard still covers it: past the limits its
// changes are dropped and the drop recorded, so the disk never fills.
func TestKeptFolderIsGuarded(t *testing.T) {
	r, _, dir, _, desired, disk, _ := guardWorld(t)
	desired.Revision = 2
	desired.Archives = nil // still keeps its changes, but not listed
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	one := finished(t, dir, "000000010000000000000001", guardNow.Add(-10*time.Minute))
	if errs := r.SendSpooled(context.Background()); len(errs) != 1 || !strings.Contains(errs[0].Error(), "has not said where to send") {
		t.Fatalf("a kept change was not reported as waiting: %v", errs)
	}
	*disk = 0.95
	r.GuardSpools(context.Background())
	if _, err := os.Stat(one); !os.IsNotExist(err) {
		t.Fatal("the guard did not cover a kept folder on a full disk")
	}
	if st := walState(t, r); st.DroppedAt.IsZero() || st.Dropped != 1 {
		t.Fatalf("the drop was not recorded: %+v", st)
	}
}

// #995: the timeline a running database writes to now is kept, even when
// the list leaves it out and it is empty for a moment.
func TestCurrentTimelineIsNeverRemoved(t *testing.T) {
	r, _, dir, _, desired, _, _ := guardWorld(t)
	desired.Revision = 2
	desired.Archives = []proto.Archive{{ServiceID: "db1", Timeline: "0a2", Keep: true}} // 0a1 left out, but the command still writes to it
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the timeline the database writes to was removed: %v", err)
	}
}

// #995: an old timeline whose changes waited past the grace, with nowhere to
// go, is dropped and the drop recorded; within the grace it is kept.
func TestOldTimelineDroppedAfterItsGrace(t *testing.T) {
	r, _, _, _, desired, _, _ := guardWorld(t)
	old := filepath.Join(r.WALSpoolRoot, "db1", "0a0")
	desired.Revision = 2
	oldPlace := desired.Archives[0]
	oldPlace.Timeline, oldPlace.Prefix = "0a0", "stackstead/wal/db1/0a0"
	desired.Archives = append(desired.Archives, oldPlace)
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	f := finished(t, old, "000000010000000000000005", guardNow.Add(-time.Hour))
	desired.Revision = 3
	desired.Archives = desired.Archives[:1]
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err != nil {
		t.Fatal("an old timeline's change was dropped within its grace")
	}
	// While it waits, it is said under its own place only, never on the
	// current history.
	for _, st := range r.WALStates() {
		if st.Timeline == "0a0" && st.Prefix != "stackstead/wal/db1/0a0" {
			t.Fatalf("the waiting old timeline is said as %+v", st)
		}
	}
	// The grace counts from when it was unlisted (#1002): six hours and more later.
	r.Now = func() time.Time { return guardNow.Add(agent.OldTimelineGrace + time.Hour) }
	desired.Revision = 4
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("an old timeline past its grace was kept")
	}
	var dropped bool
	for _, st := range r.WALStates() {
		if st.Timeline == "0a0" && st.Dropped == 1 && !st.DroppedAt.IsZero() {
			dropped = true
			// Its own place: never "-", which would end the current history.
			if st.Prefix != st.DroppedPrefix {
				t.Fatalf("the drop is said with no place: %+v", st)
			}
			if st.DroppedPrefix != "stackstead/wal/db1/0a0" {
				t.Fatalf("the old timeline's drop names %q, want its own place", st.DroppedPrefix)
			}
		}
	}
	if !dropped {
		t.Fatalf("the old timeline's drop was not recorded: %+v", r.WALStates())
	}
}

// #1002: the grace counts from when the timeline was unlisted, not from the
// age of its files: changes that waited long while the storage was away
// are kept for the whole grace once it is unlisted.
func TestOldTimelineGraceCountsFromUnlisted(t *testing.T) {
	r, _, _, _, desired, _, _ := guardWorld(t)
	old := filepath.Join(r.WALSpoolRoot, "db1", "0a0")
	oldPlace := desired.Archives[0]
	oldPlace.Timeline, oldPlace.Prefix = "0a0", "stackstead/wal/db1/0a0"
	desired.Archives = append(desired.Archives, oldPlace)
	desired.Revision = 2
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	f := finished(t, old, "000000010000000000000006", guardNow.Add(-2*agent.OldTimelineGrace))
	desired.Archives = desired.Archives[:1]
	desired.Revision = 3
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err != nil {
		t.Fatal("an old file was dropped the moment its timeline was unlisted, with no grace")
	}
}

// #1002: after a helper restart, an old timeline's drop still names its own
// place (kept on disk), never a made-up one.
func TestOldTimelinePlaceSurvivesARestart(t *testing.T) {
	r, p, _, state, desired, _, _ := guardWorld(t)
	_ = p
	old := filepath.Join(r.WALSpoolRoot, "db1", "0a0")
	oldPlace := desired.Archives[0]
	oldPlace.Timeline, oldPlace.Prefix = "0a0", "stackstead/wal/db1/0a0"
	desired.Archives = append(desired.Archives, oldPlace)
	desired.Revision = 2
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	finished(t, old, "000000010000000000000007", guardNow)
	desired.Archives = desired.Archives[:1]
	desired.Revision = 3
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	// A new helper on the same state folder, past the grace.
	w2 := &startWatch{fakeDocker: newFakeDocker(), found: map[string]bool{}, dir: func(id string) string { return filepath.Join(r.WALSpoolRoot, id, "0a1") }}
	r2, _ := newArchiver(t, w2, state, r.WALSpoolRoot)
	r2.Now = func() time.Time { return guardNow.Add(agent.OldTimelineGrace + time.Hour) }
	r2.WALDiskUsed = func() (float64, error) { return 0.1, nil }
	desired.Revision = 4
	if err := r2.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	for _, st := range r2.WALStates() {
		if st.Timeline == "0a0" {
			if st.DroppedPrefix != "stackstead/wal/db1/0a0" {
				t.Fatalf("after a restart the drop names %q, want the old timeline's own place", st.DroppedPrefix)
			}
			return
		}
	}
	t.Fatalf("the old timeline's drop was not reported after a restart: %+v", r2.WALStates())
}

// #1019 review: a timeline listed again (here under Keep, no working place)
// and unlisted later gets the whole grace again, not none.
func TestOldTimelineRelistedGetsItsGraceAgain(t *testing.T) {
	r, _, _, _, desired, _, _ := guardWorld(t)
	old := filepath.Join(r.WALSpoolRoot, "db1", "0a0")
	keep := proto.Archive{ServiceID: "db1", Timeline: "0a0", Keep: true}
	desired.Archives = append(desired.Archives, keep)
	desired.Revision = 2
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	f := finished(t, old, "000000010000000000000008", guardNow)
	desired.Archives = desired.Archives[:1] // unlisted at guardNow
	desired.Revision = 3
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	later := guardNow.Add(agent.OldTimelineGrace + time.Hour)
	r.Now = func() time.Time { return later }
	desired.Archives = append(desired.Archives, keep) // listed again, under Keep
	desired.Revision = 4
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	desired.Archives = desired.Archives[:1] // unlisted again
	desired.Revision = 5
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err != nil {
		t.Fatal("a relisted timeline's changes were dropped at once when unlisted again, with no grace")
	}
}

// writeGuard puts a disk guard record in the state folder, as an earlier
// helper left it: spool key (database/timeline) to what was kept.
func writeGuard(t *testing.T, state string, kept map[string]map[string]any) {
	t.Helper()
	out := map[string]map[string]any{}
	for k, v := range kept {
		id, tl, _ := strings.Cut(k, "/")
		out[filepath.Join(id, tl)] = v
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "walguard.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// restarted is a new helper on the same state and spool folders.
func restarted(t *testing.T, r *agent.Reconciler, state string, desired proto.Desired, now time.Time) *agent.Reconciler {
	t.Helper()
	w2 := &startWatch{fakeDocker: newFakeDocker(), found: map[string]bool{}, dir: func(id string) string { return filepath.Join(r.WALSpoolRoot, id, "0a1") }}
	r2, _ := newArchiver(t, w2, state, r.WALSpoolRoot)
	r2.Now = func() time.Time { return now }
	r2.WALDiskUsed = func() (float64, error) { return 0.1, nil }
	desired.Revision++
	if err := r2.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	return r2
}

// #1024: a drop made with no place ("-") whose timeline is no longer spooled
// is still said for a week, with its timeline, so the control server can put
// it on that timeline's generation. Its place stays "-", so the control
// server keeps no counts from it.
func TestGoneDashDropSaidWithItsTimeline(t *testing.T) {
	r, _, _, state, desired, _, _ := guardWorld(t)
	writeGuard(t, state, map[string]map[string]any{
		"db1/0a0": {"droppedAt": guardNow.Add(-time.Hour), "dropped": 3, "droppedPrefix": "-"},
	})
	r2 := restarted(t, r, state, desired, guardNow)
	for _, st := range r2.WALStates() {
		if st.Timeline == "0a0" {
			if st.DroppedPrefix != "-" || st.Prefix != "-" || st.Dropped != 3 || !st.DroppedAt.Equal(guardNow.Add(-time.Hour)) {
				t.Fatalf("the gone timeline's drop is said as %+v", st)
			}
			return
		}
	}
	t.Fatalf("a drop with no place, of a timeline no longer spooled, was not said: %+v", r2.WALStates())
}

// #1024: the guard's record forgets a timeline with no folder, no drop and
// no listing for a week; one with a recent drop is kept.
func TestGuardRecordForgetsGoneTimelines(t *testing.T) {
	r, _, _, state, desired, _, _ := guardWorld(t)
	week := 7 * 24 * time.Hour
	writeGuard(t, state, map[string]map[string]any{
		"db1/0z9": {"place": "stackstead/wal/db1/0z9", "unlistedAt": guardNow.Add(-10 * 24 * time.Hour)},
		"db1/0z8": {"place": "stackstead/wal/db1/0z8", "unlistedAt": guardNow.Add(-10 * 24 * time.Hour),
			"droppedAt": guardNow.Add(week - time.Hour), "dropped": 2, "droppedPrefix": "stackstead/wal/db1/0z8"},
	})
	r2 := restarted(t, r, state, desired, guardNow)
	_ = r2.WALStates()
	r2.Now = func() time.Time { return guardNow.Add(week + time.Hour) }
	_ = r2.WALStates()
	b, err := os.ReadFile(filepath.Join(state, "walguard.json"))
	if err != nil {
		t.Fatal(err)
	}
	var kept map[string]json.RawMessage
	if err := json.Unmarshal(b, &kept); err != nil {
		t.Fatal(err)
	}
	if _, ok := kept[filepath.Join("db1", "0z9")]; ok {
		t.Fatalf("a timeline gone for a week is still kept: %s", b)
	}
	if _, ok := kept[filepath.Join("db1", "0z8")]; !ok {
		t.Fatalf("a timeline with a drop from an hour ago was forgotten: %s", b)
	}
	if _, ok := kept[filepath.Join("db1", "0a1")]; !ok {
		t.Fatalf("the listed timeline was forgotten: %s", b)
	}
}

// #1024 review: before the first desired state after a start, every spool
// looks missing; an old timeline still holding changes, gone from the
// spools that long ago by its record, keeps its place.
func TestGuardRecordKeepsATimelineBeforeTheFirstDesiredState(t *testing.T) {
	r, _, _, state, _, _, _ := guardWorld(t)
	old := filepath.Join(r.WALSpoolRoot, "db1", "0a0")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	finished(t, old, "000000010000000000000009", guardNow.Add(-time.Hour))
	long := guardNow.Add(-8 * 24 * time.Hour)
	writeGuard(t, state, map[string]map[string]any{
		"db1/0a0": {"place": "stackstead/wal/db1/0a0", "unlistedAt": long, "goneAt": long},
	})
	w2 := &startWatch{fakeDocker: newFakeDocker(), found: map[string]bool{}, dir: func(id string) string { return filepath.Join(r.WALSpoolRoot, id, "0a1") }}
	r2, _ := newArchiver(t, w2, state, r.WALSpoolRoot)
	r2.Now = func() time.Time { return guardNow }
	_ = r2.WALStates() // as Actual does before the first Apply
	b, err := os.ReadFile(filepath.Join(state, "walguard.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "stackstead/wal/db1/0a0") {
		t.Fatalf("an old timeline still holding changes lost its place before the first desired state: %s", b)
	}
}

// #1750: PostgreSQL's spool folder was removed under it at its first
// start. Each copy then failed with "No such file or directory", and the
// running container kept the removed folder bound, so making it again on
// the server was not enough. The guard makes the folder again and, while
// PostgreSQL still cannot reach it, restarts the database once so it binds
// the folder that is there now.
func TestGuardRebindsAMissingSpoolFolder(t *testing.T) {
	r, _, dir, _, _, _, pg := guardWorld(t)
	w := r.Driver.(*startWatch)
	if err := os.RemoveAll(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	*pg = agent.PGArchive{WALBytes: 64 << 20, Ready: 3, OldestReady: 20 * time.Minute, Failing: true, SpoolDir: proto.WALSpoolPath("0a1"), SpoolMissing: true}
	r.GuardSpools(context.Background())
	if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("the spool folder was not made again: %v", err)
	}
	restarts := func() int {
		n := 0
		for _, c := range w.calls {
			if strings.HasPrefix(c, "restart ") {
				n++
			}
		}
		return n
	}
	if restarts() != 1 {
		t.Fatalf("the database was not restarted to bind its folder again: %v", w.calls)
	}
	// Once is enough for a while: a database that still fails is not
	// restarted again at every pass.
	r.GuardSpools(context.Background())
	if restarts() != 1 {
		t.Fatalf("restarted again at once: %v", w.calls)
	}
}

// A copy that fails while the folder is reachable (a full disk, say) is
// not the guard's to fix by restarting the database.
func TestGuardLeavesAReachableSpoolAlone(t *testing.T) {
	r, _, _, _, _, _, pg := guardWorld(t)
	w := r.Driver.(*startWatch)
	*pg = agent.PGArchive{WALBytes: 64 << 20, Ready: 3, Failing: true, SpoolDir: proto.WALSpoolPath("0a1")}
	r.GuardSpools(context.Background())
	for _, c := range w.calls {
		if strings.HasPrefix(c, "restart ") {
			t.Fatalf("restarted a database whose folder it can reach: %v", w.calls)
		}
	}
}

// #1939: after the guard restarted the database to bind its folder, it
// says so, and what PostgreSQL still shows of the failed copies is left
// unsaid for the grace (the repair cleared it, so no alert is needed); a
// copy still failing after the grace is said.
func TestRestartForSpoolIsSaidAndItsAftermathHeldBack(t *testing.T) {
	r, _, dir, _, _, _, pg := guardWorld(t)
	if err := os.RemoveAll(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	*pg = agent.PGArchive{WALBytes: 64 << 20, Ready: 3, OldestReady: 2 * time.Minute, Failing: true, SpoolDir: proto.WALSpoolPath("0a1"), SpoolMissing: true}
	r.GuardSpools(context.Background())
	st := walState(t, r)
	if !st.RestartedAt.Equal(guardNow) || st.ArchiveFailing || st.ArchiveReady != 0 || st.ArchiveOldestSecs != 0 {
		t.Fatalf("right after the restart: %+v", st)
	}
	// Still the same trouble after the grace: it is said.
	r.Now = func() time.Time { return guardNow.Add(10 * time.Minute) }
	r.GuardSpools(context.Background())
	if st := walState(t, r); !st.ArchiveFailing || st.ArchiveReady != 3 {
		t.Fatalf("after the grace: %+v", st)
	}
}
