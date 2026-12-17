// Tests for the spool folder hold (#1942, follow-ups to #1939): a heal that
// began before the switch must not remove the folder of a database the switch
// just listed; the hold lasts through a slow release step; and a hold made by
// a real start job protects the folder.
package agent_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// gateDocker waits in EnsureNetwork once armed, so a test can end the hold
// between a heal's copy of the desired state and its spool step.
type gateDocker struct {
	*startWatch
	mu      sync.Mutex
	armed   bool
	entered chan struct{}
	proceed chan struct{}
}

func (g *gateDocker) EnsureNetwork(ctx context.Context, name string, labels map[string]string) error {
	g.mu.Lock()
	armed := g.armed
	g.mu.Unlock()
	if armed {
		g.entered <- struct{}{}
		<-g.proceed
	}
	return g.startWatch.EnsureNetwork(ctx, name, labels)
}

// #1942, 1: Heal copies the desired state, then writes the spool folders
// later. A switch that ends the hold in between must not make the stale heal
// see the database as unlisted and unheld (#1750 again).
func TestHealRacingTheSwitchKeepsAHeldFolder(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	g := &gateDocker{startWatch: w, entered: make(chan struct{}), proceed: make(chan struct{})}
	r, err := agent.NewReconciler(g, state)
	if err != nil {
		t.Fatal(err)
	}
	r.WALSpoolRoot = spool
	db := desired.Services[0]
	folder := filepath.Join(spool, "db1", "0a1")
	other := proto.DesiredService{ID: "web1", Name: "web", Image: "nginx", Replicas: 1}
	st := proto.Desired{Revision: 1, Networks: []proto.Network{{Name: "n"}}, Services: []proto.DesiredService{other}}
	if err := r.Apply(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	if err := agent.MakeSpoolDir(folder); err != nil {
		t.Fatal(err)
	}
	r.Hold(db, agent.DeployHold)
	name := proto.ContainerName(db, 1)
	if _, err := g.Start(context.Background(), db, name); err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	g.armed = true
	g.mu.Unlock()
	done := make(chan error, 1)
	go func() { done <- r.Heal(context.Background()) }()
	<-g.entered // the heal has its copy of the state, and the hold was in it
	r.Release("db1")
	g.mu.Lock()
	g.armed = false
	g.mu.Unlock()
	g.proceed <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); err != nil {
		t.Fatalf("a heal that began while the database was held removed its folder: %v", err)
	}
	if list, _ := g.List(context.Background(), "db1"); len(list) != 1 || list[0].State != "running" {
		t.Fatalf("a heal that began while the database was held stopped it: %+v", list)
	}
}

// #1942, 2 and 6: a start job (not a direct Hold) holds the database, and a
// release step that runs for most of its 30 minutes must not outlive it.
func TestStartJobHoldLastsThroughASlowReleaseStep(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, _ := newArchiver(t, w, state, spool)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return now }
	ctx := context.Background()
	db := desired.Services[0]
	folder := filepath.Join(spool, "db1", "0a1")
	other := proto.DesiredService{ID: "web1", Name: "web", Image: "nginx", Replicas: 1}
	if err := r.Apply(ctx, proto.Desired{Revision: 1, Services: []proto.DesiredService{other}}); err != nil {
		t.Fatal(err)
	}
	if err := agent.MakeSpoolDir(folder); err != nil {
		t.Fatal(err)
	}
	if res := r.RunJob(ctx, proto.Job{ID: "j1", Kind: proto.JobStart, Service: db}); !res.OK {
		t.Fatalf("start: %+v", res)
	}
	if err := r.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); err != nil {
		t.Fatalf("the start job's hold did not keep the folder: %v", err)
	}
	// The database is healthy, then the release step runs for a long time.
	now = now.Add(time.Minute)
	if res := r.RunJob(ctx, proto.Job{ID: "j2", Kind: proto.JobRelease, Service: other, Timeout: 30 * time.Minute}); !res.OK {
		t.Fatalf("release: %+v", res)
	}
	now = now.Add(45 * time.Minute) // past the first 30 minutes, inside the release limit and what follows it
	if err := r.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); err != nil {
		t.Fatalf("the hold ran out during the release step: %v", err)
	}
	// A deploy given up still ends: long after the release limit the hold is gone.
	now = now.Add(2 * time.Hour)
	if err := r.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(spool, "db1")); !os.IsNotExist(err) {
		t.Fatal("a given-up deploy kept its hold for ever")
	}
}

// #1942, 5: a held database with no place yet (its first deploy, before the
// switch lists it) is a waiting spool, but the disk guard must not drop its
// changes with the open generation's mark: the new first generation could end
// before it began. Nor is the "not in the list" line said at every heal.
func TestGuardLeavesAHeldSpoolWithNoPlaceAlone(t *testing.T) {
	// A first deploy: nothing applied before, so no place was ever told.
	state, spool, w, desired, _ := archiveWorld(t)
	r, _ := newArchiver(t, w, state, spool)
	disk := new(float64)
	r.Now = func() time.Time { return guardNow }
	r.WALDiskUsed = func() (float64, error) { return *disk, nil }
	r.PGArchive = func(context.Context, string) (agent.PGArchive, error) { return agent.PGArchive{}, nil }
	dir := filepath.Join(spool, "db1", "0a1")
	ctx := context.Background()
	var logs []string
	r.Logf = func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
	db := desired.Services[0]
	r.Hold(db, agent.DeployHold)
	// The deploy's state does not list the database yet.
	other := proto.DesiredService{ID: "web1", Name: "web", Image: "nginx", Replicas: 1}
	if err := r.Apply(ctx, proto.Desired{Revision: 2, Services: []proto.DesiredService{other}}); err != nil {
		t.Fatal(err)
	}
	if err := agent.MakeSpoolDir(dir); err != nil {
		t.Fatal(err)
	}
	f := finished(t, dir, "000000010000000000000001", guardNow.Add(-2*time.Hour))
	*disk = 0.95
	for range 2 {
		if err := r.Heal(ctx); err != nil {
			t.Fatal(err)
		}
	}
	r.GuardSpools(ctx)
	if _, err := os.Stat(f); err != nil {
		t.Fatalf("the guard dropped the changes of a database its deploy holds: %v", err)
	}
	for _, l := range logs {
		if strings.Contains(l, "was not in the list") {
			t.Fatalf("a held database said it was missing from the list: %q", l)
		}
	}
}

// restartSpy says what the helper reports while the database restarts.
type restartSpy struct {
	*startWatch
	during func()
}

func (s *restartSpy) Restart(ctx context.Context, name string, grace time.Duration) error {
	if s.during != nil {
		s.during()
	}
	return s.startWatch.Restart(ctx, name, grace)
}

// #1942, 3: a report sent while the restart is under way (set only after it
// returns, before) still said the copy was failing, and the alert could open.
func TestNoFailureSaidWhileTheRestartIsUnderWay(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	spy := &restartSpy{startWatch: w}
	r, err := agent.NewReconciler(spy, state)
	if err != nil {
		t.Fatal(err)
	}
	r.WALSpoolRoot = spool
	pg := agent.PGArchive{WALBytes: 64 << 20, Ready: 3, OldestReady: 2 * time.Minute, Failing: true, SpoolDir: proto.WALSpoolPath("0a1"), SpoolMissing: true}
	r.Now = func() time.Time { return guardNow }
	r.PGArchive = func(context.Context, string) (agent.PGArchive, error) { return pg, nil }
	if err := r.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(spool, "db1")); err != nil {
		t.Fatal(err)
	}
	var mid proto.WALState
	spy.during = func() { mid = walState(t, r) }
	r.GuardSpools(context.Background())
	if mid.ServiceID == "" {
		t.Fatal("the database was not restarted")
	}
	if mid.ArchiveFailing || mid.ArchiveReady != 0 || mid.ArchiveOldestSecs != 0 {
		t.Fatalf("a report sent during the restart said the copy was failing: %+v", mid)
	}
}

// #1942, 3: the repair that makes the folder again without a restart (what
// PostgreSQL sees is reachable at once) gets the same grace.
func TestRepairWithoutARestartGetsTheSameGrace(t *testing.T) {
	r, _, dir, _, _, _, pg := guardWorld(t)
	if err := os.RemoveAll(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	*pg = agent.PGArchive{WALBytes: 64 << 20, Ready: 3, OldestReady: 2 * time.Minute, Failing: true, SpoolDir: proto.WALSpoolPath("0a1"), SpoolMissing: true}
	calls := 0
	r.PGArchive = func(context.Context, string) (agent.PGArchive, error) {
		calls++
		p := *pg
		if calls > 1 {
			p.SpoolMissing = false // the folder made again is found: no restart
		}
		return p, nil
	}
	r.GuardSpools(context.Background())
	st := walState(t, r)
	if !st.RestartedAt.IsZero() || st.ArchiveFailing || st.ArchiveReady != 0 {
		t.Fatalf("right after a repair with no restart: %+v", st)
	}
}

// #1942, 4: the restart is said for the grace only, not with every report
// for ever (each said report costs the control server a query).
func TestRestartIsSaidOnlyForTheGrace(t *testing.T) {
	r, _, dir, _, _, _, pg := guardWorld(t)
	if err := os.RemoveAll(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	*pg = agent.PGArchive{WALBytes: 64 << 20, Ready: 3, OldestReady: 2 * time.Minute, Failing: true, SpoolDir: proto.WALSpoolPath("0a1"), SpoolMissing: true}
	r.GuardSpools(context.Background())
	if st := walState(t, r); !st.RestartedAt.Equal(guardNow) {
		t.Fatalf("not said at first: %+v", st)
	}
	// Said for 30 minutes, so a control server out of reach for a while
	// still learns of it; the quiet over the failing copies ends at 5.
	r.Now = func() time.Time { return guardNow.Add(20 * time.Minute) }
	if st := walState(t, r); !st.RestartedAt.Equal(guardNow) || !st.ArchiveFailing {
		t.Fatalf("not said at 20 minutes, or the failure still hidden: %+v", st)
	}
	r.Now = func() time.Time { return guardNow.Add(31 * time.Minute) }
	if st := walState(t, r); !st.RestartedAt.IsZero() {
		t.Fatalf("still said after 30 minutes: %+v", st)
	}
}

// #1942, 4: a helper that restarts before its next report still says the
// restart it made (it was kept on disk), so the entry is not lost.
func TestRestartIsKeptAcrossAHelperRestart(t *testing.T) {
	r, _, dir, state, desired, _, pg := guardWorld(t)
	if err := os.RemoveAll(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	*pg = agent.PGArchive{WALBytes: 64 << 20, Ready: 3, Failing: true, SpoolDir: proto.WALSpoolPath("0a1"), SpoolMissing: true}
	r.GuardSpools(context.Background())
	w2 := &startWatch{fakeDocker: newFakeDocker(), found: map[string]bool{}, dir: func(id string) string { return filepath.Join(r.WALSpoolRoot, id, "0a1") }}
	r2, _ := newArchiver(t, w2, state, r.WALSpoolRoot)
	r2.Now = func() time.Time { return guardNow.Add(time.Minute) }
	desired.Revision = 2
	if err := r2.Apply(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if got := r2.WALStates(); len(got) == 0 || !got[0].RestartedAt.Equal(guardNow) {
		t.Fatalf("the restart was lost with the helper's own: %+v", got)
	}
}

// #1942 (review): other apps releasing often must not keep an abandoned
// hold alive for ever; a hold ends at its start plus the deploy hold, the
// release limit and a margin, however often it is renewed.
func TestAbandonedHoldEndsEvenWhileOtherAppsRelease(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, _ := newArchiver(t, w, state, spool)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return now }
	ctx := context.Background()
	db := desired.Services[0]
	other := proto.DesiredService{ID: "web1", Name: "web", Image: "nginx", Replicas: 1}
	if err := r.Apply(ctx, proto.Desired{Revision: 1, Services: []proto.DesiredService{other}}); err != nil {
		t.Fatal(err)
	}
	if err := agent.MakeSpoolDir(filepath.Join(spool, "db1", "0a1")); err != nil {
		t.Fatal(err)
	}
	if res := r.RunJob(ctx, proto.Job{ID: "j1", Kind: proto.JobStart, Service: db}); !res.OK {
		t.Fatalf("start: %+v", res)
	}
	// The control server went away: nothing ends the deploy. Another app
	// releases every 20 minutes.
	for range 9 {
		now = now.Add(20 * time.Minute)
		if res := r.RunJob(ctx, proto.Job{ID: "jr", Kind: proto.JobRelease, Service: other, Timeout: 30 * time.Minute}); !res.OK {
			t.Fatalf("release: %+v", res)
		}
	}
	if err := r.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(spool, "db1")); !os.IsNotExist(err) {
		t.Fatal("an abandoned hold was kept alive by other apps' releases")
	}
}

// #1942 (review): a held spool with no place skips the usual limits, but a
// nearly full disk still takes its changes (97% or more), so a big load
// during a release cannot take every database on the server down.
func TestGuardDropsAHeldSpoolOnANearlyFullDisk(t *testing.T) {
	state, spool, w, desired, _ := archiveWorld(t)
	r, _ := newArchiver(t, w, state, spool)
	disk := new(float64)
	r.Now = func() time.Time { return guardNow }
	r.WALDiskUsed = func() (float64, error) { return *disk, nil }
	r.PGArchive = func(context.Context, string) (agent.PGArchive, error) { return agent.PGArchive{}, nil }
	dir := filepath.Join(spool, "db1", "0a1")
	ctx := context.Background()
	r.Hold(desired.Services[0], agent.DeployHold)
	other := proto.DesiredService{ID: "web1", Name: "web", Image: "nginx", Replicas: 1}
	if err := r.Apply(ctx, proto.Desired{Revision: 2, Services: []proto.DesiredService{other}}); err != nil {
		t.Fatal(err)
	}
	if err := agent.MakeSpoolDir(dir); err != nil {
		t.Fatal(err)
	}
	f := finished(t, dir, "000000010000000000000001", guardNow.Add(-2*time.Hour))
	if err := r.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	*disk = 0.96
	r.GuardSpools(ctx)
	if _, err := os.Stat(f); err != nil {
		t.Fatalf("dropped at 96%%: %v", err)
	}
	*disk = 0.98
	r.GuardSpools(ctx)
	if _, err := os.Stat(f); !os.IsNotExist(err) {
		t.Fatal("a held spool kept its changes on a 98% full disk")
	}
}
