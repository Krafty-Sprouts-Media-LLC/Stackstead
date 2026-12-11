// A copy's memory peak between two samples (#1795). The helper samples every
// 15 s, so a climb and a crash inside one interval never show. The OOM watch
// already knows each running copy's cgroup; this reads its working set from
// it every couple of seconds and keeps the highest. The working set is what
// the sample counts: memory.current minus inactive_file, so page cache from
// an upload does not look like use (memory.peak counts it, so it is not used).
package agent

import (
	"context"
	"path/filepath"
	"time"
)

// PeakEvery is how often RunPeaks reads each running copy's memory: two small
// files per copy.
const PeakEvery = 2 * time.Second

// RunPeaks reads the tracked copies' memory every PeakEvery until ctx ends.
func (w *OOMWatch) RunPeaks(ctx context.Context) {
	t := time.NewTicker(PeakEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.PollPeaks()
		}
	}
}

// PollPeaks reads every tracked copy's working set once and keeps the highest.
func (w *OOMWatch) PollPeaks() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, t := range w.tracked {
		w.readPeak(t)
	}
}

// readPeak reads one copy's working set (cgroup v2 only; on v1 or with a
// file missing nothing is kept and the sample stands). The lock is held.
func (w *OOMWatch) readPeak(t *oomTarget) {
	if t.v1 {
		return
	}
	dir := filepath.Join(w.cgroupRoot(), t.path)
	cur, err := readKeyed1(filepath.Join(dir, "memory.current"))
	if err != nil {
		return
	}
	stat, err := readKeyed(filepath.Join(dir, "memory.stat"))
	if err != nil {
		return
	}
	ws := cur - stat["inactive_file"]
	if ws < 0 {
		ws = cur
	}
	t.peak = max(t.peak, ws)
}

// TakePeak returns the highest working set of copy id (its Docker id) since
// the last call, and starts the next interval. 0 is none read: the sampled
// value then stands. Safe on a nil watch.
func (w *OOMWatch) TakePeak(id string) int64 {
	if w == nil {
		return 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	t := w.tracked[id]
	if t == nil {
		return 0
	}
	p := t.peak
	t.peak = 0
	return p
}
