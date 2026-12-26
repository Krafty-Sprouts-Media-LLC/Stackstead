// Tests for what the helper reports about each service between heals: the
// copies that died, and each service's resource use summed over its copies.
package agent_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestHealRecordsDeathWithExitCode(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	f.mu.Lock()
	f.containers[name].State = "exited"
	f.containers[name].ExitCode = 137
	f.mu.Unlock()
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	d := r.TakeDeaths()
	if len(d) != 1 || d[0].ServiceID != web.ID || d[0].ExitCode != 137 || d[0].Container != name || d[0].At.IsZero() {
		t.Fatalf("deaths = %+v, want one with exit code 137", d)
	}
	if again := r.TakeDeaths(); len(again) != 0 {
		t.Fatalf("deaths taken twice: %+v", again)
	}
}

func TestRestartCountRiseIsADeath(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	for _, n := range []int{2, 4} {
		f.mu.Lock()
		f.containers[name].Restarts = n
		f.mu.Unlock()
		if err := r.Heal(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if d := r.TakeDeaths(); len(d) != 2 || d[0].ServiceID != web.ID {
		t.Fatalf("deaths = %+v, want 2 (restarts went from 2 to 4)", d)
	}
}

// #2461: a new copy that restarts seven times before the helper first looks at
// it. Each is a stop, with its own time: the control server keeps one for a
// part, a copy and a time, so seven at one time would be one.
func TestACopyThatCrashesBeforeTheFirstLookIsCounted(t *testing.T) {
	for _, events := range []bool{true, false} {
		f := newFakeDocker()
		r := newReconciler(t, f, t.TempDir())
		web := svc("aaaaaaaa-0000", "web:v1", 1)
		if err := r.Apply(context.Background(), desired(1, web)); err != nil {
			t.Fatal(err)
		}
		name := proto.ContainerName(web, 1)
		f.mu.Lock()
		f.containers[name].CreatedAt = time.Now()
		f.containers[name].Restarts = 7
		f.mu.Unlock()
		if events {
			for i := range 7 {
				r.Exited(docker.Exit{Container: name, ServiceID: web.ID, At: time.Now().Add(time.Duration(i-10) * time.Second), ExitCode: 70 + i})
			}
		}
		if err := r.Heal(context.Background()); err != nil {
			t.Fatal(err)
		}
		d := r.TakeDeaths()
		times := map[time.Time]bool{}
		for i, x := range d {
			times[x.At] = true
			if events && x.ExitCode != 70+i {
				t.Errorf("stop %d ended with %d, want %d", i, x.ExitCode, 70+i)
			}
		}
		if len(d) != 7 || len(times) != 7 {
			t.Fatalf("events %v: %d stops at %d times, want 7 at 7", events, len(d), len(times))
		}
		// Looked at again, none is counted twice.
		if err := r.Heal(context.Background()); err != nil {
			t.Fatal(err)
		}
		if d := r.TakeDeaths(); len(d) != 0 {
			t.Fatalf("counted again: %+v", d)
		}
	}
}

func TestSampleCarriesContainers(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return now }
	web := svc("aaaaaaaa-0000", "web:v1", 2)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	a, b := proto.ContainerName(web, 1), proto.ContainerName(web, 2)
	f.mu.Lock()
	f.stats = map[string]agent.ContainerStats{
		a: {CPUPct: 10, MemBytes: 100, MemLimitBytes: 1000, NetRxBytes: 1000, NetTxBytes: 0},
		b: {CPUPct: 20, MemBytes: 200, MemLimitBytes: 1000, NetRxBytes: 3000},
	}
	f.mu.Unlock()
	if got := r.Containers(context.Background()); len(got) != 1 || got[0].CPUPct != 30 || got[0].MemBytes != 300 || got[0].MemLimitBytes != 2000 {
		t.Fatalf("first sample = %+v, want one service with its two copies summed", got)
	}
	now = now.Add(10 * time.Second)
	f.mu.Lock()
	f.stats[a] = agent.ContainerStats{CPUPct: 10, MemBytes: 100, MemLimitBytes: 1000, NetRxBytes: 2000}
	f.stats[b] = agent.ContainerStats{CPUPct: 20, MemBytes: 200, MemLimitBytes: 1000, NetRxBytes: 5000}
	f.mu.Unlock()
	got := r.Containers(context.Background())
	if len(got) != 1 || got[0].ServiceID != web.ID || got[0].NetRxBps != 300 {
		t.Fatalf("second sample = %+v, want 300 bytes a second received (3000 over 10 s)", got)
	}
	// Each copy's own memory, with its start, for the growth warning (#308).
	if cs := got[0].Copies; len(cs) != 2 || cs[0].Name != a || cs[0].MemBytes != 100 || cs[1].MemBytes != 200 || cs[0].StartedAt.IsZero() {
		t.Fatalf("copies = %+v", cs)
	}
}

// slowStats answers each reading after wait, as Docker does, which takes two
// samples a second or more apart; most is how many it was asked at once.
type slowStats struct {
	*fakeDocker
	wait time.Duration
	mu   sync.Mutex
	now  int
	most int
}

func (d *slowStats) Stats(ctx context.Context, id string) (agent.ContainerStats, error) {
	d.mu.Lock()
	d.now++
	d.most = max(d.most, d.now)
	d.mu.Unlock()
	defer func() { d.mu.Lock(); d.now--; d.mu.Unlock() }()
	select {
	case <-time.After(d.wait):
	case <-ctx.Done():
		return agent.ContainerStats{}, ctx.Err()
	}
	return d.fakeDocker.Stats(ctx, id)
}

// #2464: a server with many copies is still read in a few seconds: they are
// read side by side, a few at a time so Docker is not flooded.
func TestManyCopiesAreReadSideBySide(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 60)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	slow := &slowStats{fakeDocker: f, wait: 20 * time.Millisecond}
	r.Driver = slow
	start := time.Now()
	got := r.Containers(context.Background())
	if took := time.Since(start); took > 60*slow.wait/2 {
		t.Errorf("60 copies took %s, one by one would be %s", took, 60*slow.wait)
	}
	if slow.most < 2 || slow.most > agent.StatsAtOnce {
		t.Errorf("%d read at once, want 2 to %d", slow.most, agent.StatsAtOnce)
	}
	if len(got) != 1 || len(got[0].Copies) != 60 {
		t.Fatalf("sample = %+v, want one service with 60 copies", got)
	}
}

func TestDyingCopyOutputKept(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	r.Logs = &agent.LogStore{Root: t.TempDir()}
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	f.mu.Lock()
	f.containers[name].State = "exited"
	f.mu.Unlock()
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	_ = r.Logs.Flush()
	q := proto.LogQuery{ServiceID: web.ID, From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Hour), Text: "hello from " + name}
	p, err := r.Logs.Search(context.Background(), q)
	if err != nil || len(p.Lines) != 1 {
		t.Fatalf("kept = %+v, %v; want the dead copy's last output", p.Lines, err)
	}
}

// A death read from Docker's events keeps its exit code and the
// out-of-memory flag, and the restart Docker made after it is not counted
// a second time.
func TestDeathFromEventsKeepsExitCodeAndOOM(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	if err := r.Heal(context.Background()); err != nil { // the baseline
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	r.Exited(docker.Exit{Container: name, ServiceID: web.ID, At: time.Now(), ExitCode: 137, OOMKilled: true})
	f.mu.Lock()
	f.containers[name].Restarts = 1
	f.containers[name].ExitCode = 0 // Docker started it again
	f.mu.Unlock()
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	d := r.TakeDeaths()
	if len(d) != 1 || d[0].ExitCode != 137 || !d[0].OOMKilled || d[0].Container != name {
		t.Fatalf("deaths = %+v, want one with 137 and the flag", d)
	}
}

func TestRestartWithoutEventStillCounts(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	f.mu.Lock()
	f.containers[name].Restarts = 1
	f.mu.Unlock()
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Docker restarted it before its exit was seen: the code is not known,
	// rather than the 0 of a copy running again.
	if d := r.TakeDeaths(); len(d) != 1 || d[0].OOMKilled || !d[0].ExitUnknown {
		t.Fatalf("deaths = %+v, want one, not flagged, exit unknown", d)
	}
}

// A copy the helper or a run stopped on purpose is not a death: Docker's
// events only add how a copy ended to a death found the usual way
// (final review C1).
func TestEventAloneIsNotADeath(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.Exited(docker.Exit{Container: "ss-run-nightly-1", ServiceID: web.ID, At: time.Now(), ExitCode: 0})
	r.Exited(docker.Exit{Container: "ss-old-copy", ServiceID: web.ID, At: time.Now(), ExitCode: 143})
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d := r.TakeDeaths(); len(d) != 0 {
		t.Fatalf("deaths = %+v, want none from deliberate stops", d)
	}
}

// A current copy found stopped, with its die event, is one death that keeps
// the event's exit code and flag (final review I6).
func TestReplacedCopyCountedOnceWithEvent(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	r.Exited(docker.Exit{Container: name, ServiceID: web.ID, At: time.Now(), ExitCode: 137, OOMKilled: true})
	f.mu.Lock()
	f.containers[name].State = "exited"
	f.containers[name].ExitCode = 0
	f.mu.Unlock()
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d := r.TakeDeaths(); len(d) != 1 || d[0].ExitCode != 137 || !d[0].OOMKilled {
		t.Fatalf("deaths = %+v, want one with 137 and the flag", d)
	}
}

// A copy Stackstead stopped itself (a failed deploy's clean-up) that is found
// stopped before it could be removed is no crash: it must not count towards
// "Keeps stopping" (#1052).
func TestStoppedOnPurposeIsNoDeath(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	v1 := svc("aaaaaaaa-0000", "db:v1", 1)
	if err := r.Apply(ctx, desired(1, v1)); err != nil {
		t.Fatal(err)
	}
	v2 := svc("aaaaaaaa-0000", "db:v2", 1)
	started := r.RunJob(ctx, job(proto.JobStart, v2)).Containers
	f.mu.Lock()
	f.removeErr = context.DeadlineExceeded // the stop works, the removal does not
	f.mu.Unlock()
	r.RunJob(ctx, job(proto.JobStop, v2, started...))
	f.mu.Lock()
	f.removeErr = nil
	f.mu.Unlock()
	if err := r.Apply(ctx, desired(2, v2)); err != nil {
		t.Fatal(err)
	}
	if d := r.TakeDeaths(); len(d) != 0 {
		t.Fatalf("deaths = %+v, want none: Stackstead stopped the copy itself", d)
	}
}
