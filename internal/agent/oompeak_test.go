// Tests for a copy's memory peak between samples (#1795): its working set
// (memory.current minus inactive_file, as the sample counts it) read often
// from the cgroup the out-of-memory watch already finds, on a fake tree.
package agent_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const mb = int64(1) << 20

// memory writes a copy's memory.current and the inactive_file of its memory.stat.
func (h *oomHost) memory(id string, current, inactive int64) {
	h.t.Helper()
	dir := filepath.Join(h.cg, "system.slice", "docker-"+id+".scope")
	h.file(filepath.Join(dir, "memory.current"), fmt.Sprintf("%d\n", current))
	h.file(filepath.Join(dir, "memory.stat"), fmt.Sprintf("anon %d\nfile %d\ninactive_anon 0\ninactive_file %d\nactive_file 5\n", current-inactive, inactive, inactive))
}

// run is a web copy with its own name and the start of its run.
func run(pid int, started time.Time) docker.Running {
	c := web(pid, 768*mb)
	c.Name, c.StartedAt = fmt.Sprintf("web-%d", pid), started
	return c
}

func TestPeak_IsTheWorkingSetNotTheCache(t *testing.T) {
	h := newOOMHost(t)
	c := run(101, h.now)
	h.add(c, false)
	h.sample() // the watch follows it
	// An upload: 700 MB held, 600 MB of it cache that Docker's figure leaves out.
	h.memory(c.ID, 700*mb, 600*mb)
	h.w.PollPeaks()
	h.memory(c.ID, 300*mb, 150*mb)
	h.w.PollPeaks()
	if got := h.w.TakePeak(c.Name, c.StartedAt); got != 150*mb {
		t.Fatalf("peak = %d MB, want 150 (300 - 150 is the highest working set; 100 and 150)", got>>20)
	}
	// Taken: the next interval starts again.
	if got := h.w.TakePeak(c.Name, c.StartedAt); got != 0 {
		t.Fatalf("peak after taking = %d, want 0", got)
	}
	h.memory(c.ID, 200*mb, 0)
	h.w.PollPeaks()
	if got := h.w.TakePeak(c.Name, c.StartedAt); got != 200*mb {
		t.Fatalf("next interval = %d MB, want 200", got>>20)
	}
}

func TestPeak_NothingWhereItCannotBeRead(t *testing.T) {
	h := newOOMHost(t)
	v2, v1 := run(101, h.now), run(102, h.now)
	h.add(v2, false) // no memory.current written: an older layout
	h.add(v1, true)
	h.sample()
	h.w.PollPeaks()
	for _, id := range []string{v2.Name, v1.Name, "unknown"} {
		if got := h.w.TakePeak(id, h.now); got != 0 {
			t.Fatalf("peak of %s = %d, want 0 (the sampled value stands)", id, got)
		}
	}
}

func TestPeak_OOMEventTakesALastReading(t *testing.T) {
	h := newOOMHost(t)
	c := run(101, h.now)
	h.add(c, false)
	h.sample()
	h.memory(c.ID, 740*mb, 0)
	h.w.OnOOM(docker.OOM{ID: c.ID, At: h.now}) // before its exit removes the cgroup
	if got := h.w.TakePeak(c.Name, c.StartedAt); got != 740*mb {
		t.Fatalf("peak = %d MB, want the last reading, 740", got>>20)
	}
}

func TestPeak_AYoungCopyCountsFromItsFirstRead(t *testing.T) {
	h := newOOMHost(t)
	old := run(101, h.now)
	h.add(old, false)
	h.sample()
	young := run(102, h.now)
	h.add(young, false)
	h.sample() // it is followed from this sample on
	h.memory(young.ID, 90*mb, 0)
	h.w.PollPeaks()
	if got := h.w.TakePeak(young.Name, young.StartedAt); got != 90*mb {
		t.Fatalf("young copy's peak = %d MB, want 90", got>>20)
	}
}

// The sample carries each copy's peak beside its memory now; none where the
// watch has none (an older kernel), so the sample stands.
func TestSampleCarriesTheCopyPeak(t *testing.T) {
	h := newOOMHost(t)
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	r.OOM = h.w
	w := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, w)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(w, 1)
	c := run(101, h.now)
	c.Name = name
	f.mu.Lock()
	c.StartedAt = f.containers[name].StartedAt // the run the sample lists
	f.mu.Unlock()
	h.add(c, false)
	h.sample()
	f.mu.Lock()
	f.stats = map[string]agent.ContainerStats{name: {MemBytes: 146 * mb, MemLimitBytes: 768 * mb}}
	f.mu.Unlock()
	h.memory(c.ID, 690*mb, 0)
	h.w.PollPeaks()
	got := r.Containers(context.Background())
	if cp := got[0].Copies[0]; cp.MemBytes != 146*mb || cp.PeakBytes != 690*mb {
		t.Fatalf("copy = %+v, want 146 MB now and a 690 MB peak", cp)
	}
	if cp := r.Containers(context.Background())[0].Copies[0]; cp.PeakBytes != 0 {
		t.Fatalf("second sample's peak = %d, want 0: nothing was read since", cp.PeakBytes)
	}
}

// The copy is followed by name; a copy the sample could not read still has its
// interval's peak taken, so it does not carry into the next one.
type statsFail struct {
	*fakeDocker
	fail bool
}

func (d *statsFail) Stats(ctx context.Context, id string) (agent.ContainerStats, error) {
	if d.fail {
		return agent.ContainerStats{}, fmt.Errorf("docker is busy")
	}
	return d.fakeDocker.Stats(ctx, id)
}

func TestPeak_AFailedStatsReadStillTakesThePeak(t *testing.T) {
	h := newOOMHost(t)
	f := &statsFail{fakeDocker: newFakeDocker()}
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.OOM = h.w
	w := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, w)); err != nil {
		t.Fatal(err)
	}
	c := run(101, h.now)
	c.Name = proto.ContainerName(w, 1)
	f.mu.Lock()
	c.StartedAt = f.containers[c.Name].StartedAt // the run the sample lists
	f.mu.Unlock()
	h.add(c, false)
	h.sample()
	h.memory(c.ID, 690*mb, 0)
	h.w.PollPeaks()
	f.fail = true
	r.Containers(context.Background()) // the read fails; the 690 MB belongs to that interval
	f.fail = false
	if fs := r.PeakFinals(); len(fs) != 1 || fs[0].PeakBytes != 690*mb || fs[0].Name != c.Name || fs[0].ServiceID != w.ID {
		t.Fatalf("finals = %+v, want the unread interval's 690 MB, sent rather than lost", fs)
	}
	f.mu.Lock()
	f.stats = map[string]agent.ContainerStats{c.Name: {MemBytes: 100 * mb, MemLimitBytes: 768 * mb}}
	f.mu.Unlock()
	h.memory(c.ID, 100*mb, 0)
	h.w.PollPeaks()
	if cp := r.Containers(context.Background())[0].Copies[0]; cp.PeakBytes != 100*mb {
		t.Fatalf("peak = %d MB, want 100: the last interval's 690 must not carry over", cp.PeakBytes>>20)
	}
}

// restart makes the same container run again: a new process and start, the same id and name.
func (h *oomHost) restart(c *docker.Running, pid int, at time.Time) {
	h.t.Helper()
	_ = os.RemoveAll(filepath.Join(h.pr, fmt.Sprint(c.Pid)))
	h.file(filepath.Join(h.pr, fmt.Sprint(pid), "cgroup"), "0::/system.slice/docker-"+c.ID+".scope\n")
	c.Pid, c.StartedAt = pid, at
	for i := range h.running {
		if h.running[i].ID == c.ID {
			h.running[i] = *c
		}
	}
}

func TestPeak_ARestartKeepsBothRunsApart(t *testing.T) {
	h := newOOMHost(t)
	first := h.now
	c := run(101, first)
	h.add(c, false)
	h.sample()
	h.memory(c.ID, 740*mb, 0)
	h.w.PollPeaks() // the run that crashes
	second := h.now.Add(10 * time.Second)
	h.restart(&c, 202, second)
	h.memory(c.ID, 50*mb, 0)
	h.w.PollPeaks() // the new run's memory is not the dead run's: its process is gone
	// The sample comes before the watch has followed the restart.
	if got := h.w.TakePeak(c.Name, second); got != 0 {
		t.Fatalf("the new run's peak = %d MB, want 0: the 740 MB was the run before", got>>20)
	}
	finals := h.w.TakeFinals()
	if len(finals) != 1 || finals[0].StartedAt != first || finals[0].PeakBytes != 740*mb || finals[0].Name != c.Name || finals[0].ServiceID != svcWeb {
		t.Fatalf("finals = %+v, want the first run's 740 MB under its own start", finals)
	}
	h.sample() // follows the restart
	h.memory(c.ID, 80*mb, 0)
	h.w.PollPeaks()
	if got := h.w.TakePeak(c.Name, second); got != 80*mb {
		t.Fatalf("the new run's peak = %d MB, want 80", got>>20)
	}
}

func TestPeak_ACopyThatNeverReturnsKeepsItsFinalPeak(t *testing.T) {
	h := newOOMHost(t)
	c := run(101, h.now)
	h.add(c, false)
	h.sample()
	h.memory(c.ID, 740*mb, 0)
	h.w.OnOOM(docker.OOM{ID: c.ID, At: h.now})
	h.remove(c.ID)
	h.sample() // follow drops it
	finals := h.w.TakeFinals()
	if len(finals) != 1 || finals[0].PeakBytes != 740*mb || finals[0].StartedAt != c.StartedAt {
		t.Fatalf("finals = %+v, want its 740 MB", finals)
	}
	if again := h.w.TakeFinals(); len(again) != 0 {
		t.Fatalf("finals again = %+v, want none", again)
	}
}

// A final peak does not ride on a sample: it goes in its own list, so it is sent
// whether or not the part still has a copy running.
func TestSampleShipsAFinalPeak(t *testing.T) {
	h := newOOMHost(t)
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	r.OOM = h.w
	c := run(101, h.now)
	h.add(c, false)
	h.sample()
	h.memory(c.ID, 740*mb, 0)
	h.w.PollPeaks()
	h.remove(c.ID)
	h.sample()
	if got := r.Containers(context.Background()); len(got) != 0 {
		t.Fatalf("sample = %+v, want none: a final is no sample", got)
	}
	fs := r.PeakFinals()
	if len(fs) != 1 || fs[0].PeakBytes != 740*mb || fs[0].Name != c.Name || fs[0].ServiceID != svcWeb || !fs[0].StartedAt.Equal(c.StartedAt) {
		t.Fatalf("finals = %+v, want its 740 MB", fs)
	}
	if again := r.PeakFinals(); len(again) != 0 {
		t.Fatalf("finals again = %+v, want none", again)
	}
}

// A part restarted in place still has a copy running in the same sample: the run
// before still ships its peak, and the new run's copy does not take it.
func TestSampleShipsTheFinalPeakOfARestartInPlace(t *testing.T) {
	h := newOOMHost(t)
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	r.OOM = h.w
	w := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, w)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(w, 1)
	c := run(101, h.now)
	c.Name, c.ServiceID = name, w.ID
	f.mu.Lock()
	c.StartedAt = f.containers[name].StartedAt
	f.mu.Unlock()
	first := c.StartedAt
	h.add(c, false)
	h.sample()
	h.memory(c.ID, 740*mb, 0)
	h.w.PollPeaks() // the run that crashes
	second := first.Add(time.Minute)
	f.mu.Lock()
	f.containers[name].StartedAt = second
	f.stats = map[string]agent.ContainerStats{name: {MemBytes: 50 * mb, MemLimitBytes: 768 * mb}}
	f.mu.Unlock()
	h.restart(&c, 202, second)
	h.memory(c.ID, 50*mb, 0)
	got := r.Containers(context.Background())
	if len(got) != 1 || len(got[0].Copies) != 1 || !got[0].Copies[0].StartedAt.Equal(second) || got[0].Copies[0].PeakBytes != 0 {
		t.Fatalf("sample = %+v, want the new run's copy with no peak of the run before", got)
	}
	fs := r.PeakFinals()
	if len(fs) != 1 || fs[0].PeakBytes != 740*mb || !fs[0].StartedAt.Equal(first) || fs[0].ServiceID != w.ID {
		t.Fatalf("finals = %+v, want the first run's 740 MB under its own start", fs)
	}
}

// stat writes /proc/<pid>/stat with that start time (field 22, in ticks), as the kernel does.
func (h *oomHost) stat(pid int, start int64) {
	h.t.Helper()
	h.file(filepath.Join(h.pr, fmt.Sprint(pid), "stat"), fmt.Sprintf("%d (web (1)) S 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 %d 0 0\n", pid, start))
}

// A pid the system gave to another process after the copy's died is not the copy.
func TestPeak_AReusedPidIsNotCounted(t *testing.T) {
	h := newOOMHost(t)
	c := run(101, h.now)
	h.add(c, false)
	h.stat(101, 5000)
	h.sample() // the watch notes the process's start
	h.memory(c.ID, 300*mb, 0)
	h.w.PollPeaks()
	h.stat(101, 9000) // the same pid, another process
	h.memory(c.ID, 600*mb, 0)
	h.w.PollPeaks()
	h.w.OnOOM(docker.OOM{ID: c.ID, At: h.now})
	if got := h.w.TakePeak(c.Name, c.StartedAt); got != 300*mb {
		t.Fatalf("peak = %d MB, want 300: the reused pid's 600 is not this copy's", got>>20)
	}
}
