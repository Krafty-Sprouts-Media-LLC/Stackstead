// Tests for a copy's memory peak between samples (#1795): its working set
// (memory.current minus inactive_file, as the sample counts it) read often
// from the cgroup the out-of-memory watch already finds, on a fake tree.
package agent_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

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

func TestPeak_IsTheWorkingSetNotTheCache(t *testing.T) {
	h := newOOMHost(t)
	c := web(101, 768*mb)
	h.add(c, false)
	h.sample() // the watch follows it
	// An upload: 700 MB held, 600 MB of it cache that Docker's figure leaves out.
	h.memory(c.ID, 700*mb, 600*mb)
	h.w.PollPeaks()
	h.memory(c.ID, 300*mb, 150*mb)
	h.w.PollPeaks()
	if got := h.w.TakePeak(c.ID); got != 150*mb {
		t.Fatalf("peak = %d MB, want 150 (300 - 150 is the highest working set; 100 and 150)", got>>20)
	}
	// Taken: the next interval starts again.
	if got := h.w.TakePeak(c.ID); got != 0 {
		t.Fatalf("peak after taking = %d, want 0", got)
	}
	h.memory(c.ID, 200*mb, 0)
	h.w.PollPeaks()
	if got := h.w.TakePeak(c.ID); got != 200*mb {
		t.Fatalf("next interval = %d MB, want 200", got>>20)
	}
}

func TestPeak_NothingWhereItCannotBeRead(t *testing.T) {
	h := newOOMHost(t)
	v2, v1 := web(101, 0), web(102, 0)
	h.add(v2, false) // no memory.current written: an older layout
	h.add(v1, true)
	h.sample()
	h.w.PollPeaks()
	for _, id := range []string{v2.ID, v1.ID, "unknown"} {
		if got := h.w.TakePeak(id); got != 0 {
			t.Fatalf("peak of %s = %d, want 0 (the sampled value stands)", id, got)
		}
	}
}

func TestPeak_OOMEventTakesALastReading(t *testing.T) {
	h := newOOMHost(t)
	c := web(101, 768*mb)
	h.add(c, false)
	h.sample()
	h.memory(c.ID, 740*mb, 0)
	h.w.OnOOM(docker.OOM{ID: c.ID, At: h.now}) // before its exit removes the cgroup
	if got := h.w.TakePeak(c.ID); got != 740*mb {
		t.Fatalf("peak = %d MB, want the last reading, 740", got>>20)
	}
}

func TestPeak_AYoungCopyCountsFromItsFirstRead(t *testing.T) {
	h := newOOMHost(t)
	old := web(101, 0)
	h.add(old, false)
	h.sample()
	young := web(102, 0)
	h.add(young, false)
	h.sample() // it is followed from this sample on
	h.memory(young.ID, 90*mb, 0)
	h.w.PollPeaks()
	if got := h.w.TakePeak(young.ID); got != 90*mb {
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
	c := web(101, 768*mb)
	h.add(c, false)
	h.sample()
	name := proto.ContainerName(w, 1)
	f.mu.Lock()
	f.stats = map[string]agent.ContainerStats{name: {MemBytes: 146 * mb, MemLimitBytes: 768 * mb, ID: c.ID}}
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
