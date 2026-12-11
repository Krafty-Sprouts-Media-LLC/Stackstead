// Tests for reading a container's true memory peak from cgroup v2's
// memory.peak (#1795), on a fake cgroup tree.
package agent_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const peakID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func writePeak(t *testing.T, root, dir string, v int64) {
	t.Helper()
	p := filepath.Join(root, dir, "memory.peak")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strconv.FormatInt(v, 10)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCgroupPeak_ReportsOnlyAPeakThatMoved(t *testing.T) {
	root := t.TempDir()
	r := &agent.PeakReader{Root: root}
	dir := "system.slice/docker-" + peakID + ".scope"
	writePeak(t, root, dir, 100<<20)
	// The first read is the baseline: it may hold a peak from before the helper looked.
	if got := r.Peak(peakID); got != 0 {
		t.Fatalf("first read = %d, want 0 (a baseline)", got)
	}
	if got := r.Peak(peakID); got != 0 {
		t.Fatalf("unchanged peak = %d, want 0: it is old news, the sampled value stands", got)
	}
	writePeak(t, root, dir, 690<<20)
	if got := r.Peak(peakID); got != 690<<20 {
		t.Fatalf("raised peak = %d, want 690 MB", got)
	}
	if got := r.Peak(peakID); got != 0 {
		t.Fatalf("same peak again = %d, want 0", got)
	}
	// A copy restarted in place starts a new cgroup: its lower peak is new.
	writePeak(t, root, dir, 50<<20)
	if got := r.Peak(peakID); got != 50<<20 {
		t.Fatalf("after a restart = %d, want 50 MB", got)
	}
}

func TestCgroupPeak_FindsTheCgroupfsLayout(t *testing.T) {
	root := t.TempDir()
	r := &agent.PeakReader{Root: root}
	writePeak(t, root, "docker/"+peakID, 10<<20)
	r.Peak(peakID)
	writePeak(t, root, "docker/"+peakID, 20<<20)
	if got := r.Peak(peakID); got != 20<<20 {
		t.Fatalf("cgroupfs peak = %d, want 20 MB", got)
	}
}

func TestCgroupPeak_MissingFileFallsBack(t *testing.T) {
	r := &agent.PeakReader{Root: t.TempDir()} // cgroup v1 or an older kernel: no memory.peak
	for range 2 {
		if got := r.Peak(peakID); got != 0 {
			t.Fatalf("no memory.peak = %d, want 0 (the sampled peak stands)", got)
		}
	}
	if got := r.Peak(""); got != 0 {
		t.Fatalf("no id = %d, want 0", got)
	}
	// A path-like id is never followed out of the tree.
	if got := r.Peak("../../etc"); got != 0 {
		t.Fatalf("odd id = %d, want 0", got)
	}
}

func TestCgroupPeak_ForgetsGoneContainers(t *testing.T) {
	root := t.TempDir()
	r := &agent.PeakReader{Root: root}
	writePeak(t, root, "docker/"+peakID, 10<<20)
	r.Peak(peakID)
	r.Forget(nil) // none running any more
	writePeak(t, root, "docker/"+peakID, 10<<20)
	if got := r.Peak(peakID); got != 0 {
		t.Fatalf("after forgetting, the first read is a baseline again; got %d", got)
	}
}

// The helper sends each copy's peak between samples beside its sampled memory,
// and nothing where memory.peak has not moved (an older control server or
// kernel then see what they always saw).
func TestSampleCarriesTheCopyPeak(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	root := t.TempDir()
	r.Peaks = &agent.PeakReader{Root: root}
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	f.mu.Lock()
	f.stats = map[string]agent.ContainerStats{name: {MemBytes: 146 << 20, MemLimitBytes: 768 << 20, ID: peakID}}
	f.mu.Unlock()
	writePeak(t, root, "system.slice/docker-"+peakID+".scope", 146<<20)
	if got := r.Containers(context.Background()); len(got) != 1 || len(got[0].Copies) != 1 || got[0].Copies[0].PeakBytes != 0 {
		t.Fatalf("first sample = %+v, want no peak yet", got)
	}
	writePeak(t, root, "system.slice/docker-"+peakID+".scope", 690<<20)
	got := r.Containers(context.Background())
	if c := got[0].Copies[0]; c.MemBytes != 146<<20 || c.PeakBytes != 690<<20 {
		t.Fatalf("copy = %+v, want 146 MB now and a 690 MB peak", c)
	}
}
