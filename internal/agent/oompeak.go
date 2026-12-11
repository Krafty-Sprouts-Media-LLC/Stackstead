// A copy's memory peak between two samples (#1795). The helper samples every
// 15 s, so a climb and a crash inside one interval never show. The OOM watch
// already knows each running copy's cgroup; this reads its working set from
// it every couple of seconds and keeps the highest. The working set is what
// the sample counts: memory.current minus inactive_file, so page cache from
// an upload does not look like use (memory.peak counts it, so it is not used).
//
// A peak belongs to one run of a copy. A part that restarts in place keeps its
// Docker id and gets a new start, so every peak is kept with its run's start:
// when a run ends (or the sample sees another start), its peak moves to a
// list of finals that the next sample sends under that run.
package agent

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// PeakEvery is how often RunPeaks reads each running copy's memory: two small
// files per copy.
const PeakEvery = 2 * time.Second

// maxFinals bounds the list of ended runs' peaks, in case no sample takes them.
const maxFinals = 200

// PeakFinal is the last peak of a run that ended: its copy's name and start
// (which together name the run) and its part.
type PeakFinal struct {
	Name      string
	ServiceID string
	StartedAt time.Time
	PeakBytes int64
}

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
// The files are read without the lock, so a slow disk never holds up the watch.
func (w *OOMWatch) PollPeaks() {
	type job struct {
		t       *oomTarget
		dir     string
		pid     int
		started time.Time
	}
	w.mu.Lock()
	var jobs []job
	for _, t := range w.tracked {
		if !t.v1 {
			jobs = append(jobs, job{t, filepath.Join(w.cgroupRoot(), t.path), t.pid, t.started})
		}
	}
	w.mu.Unlock()
	type got struct {
		job
		ws int64
	}
	var read []got
	for _, j := range jobs {
		// A run whose process is gone is over: its cgroup, if it is made again
		// by a restart, holds the next run's memory, not this one's.
		if _, err := os.Stat(filepath.Join(w.procRoot(), strconv.Itoa(j.pid))); err != nil {
			continue
		}
		if ws, ok := workingSet(j.dir, false); ok {
			read = append(read, got{j, ws})
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, g := range read {
		if w.tracked[g.t.id] == g.t && g.t.pid == g.pid && g.t.started.Equal(g.started) {
			g.t.peak = max(g.t.peak, g.ws)
		}
	}
}

// workingSet reads a cgroup v2 copy's memory the way the sample counts it:
// memory.current minus inactive_file. Not on cgroup v1, nor with a file missing.
func workingSet(dir string, v1 bool) (int64, bool) {
	if v1 {
		return 0, false
	}
	cur, err := readKeyed1(filepath.Join(dir, "memory.current"))
	if err != nil {
		return 0, false
	}
	inactive := inactiveFile(filepath.Join(dir, "memory.stat"))
	if inactive < 0 || inactive > cur {
		inactive = 0
	}
	return cur - inactive, true
}

// inactiveFile is memory.stat's inactive_file line, or -1; the other lines are not parsed.
func inactiveFile(file string) int64 {
	f, err := os.Open(file)
	if err != nil {
		return -1
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "inactive_file "); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				return n
			}
		}
	}
	return -1
}

// endRun moves a run's peak to the finals (parts' own copies only). The lock is held.
func (w *OOMWatch) endRun(t *oomTarget) {
	if t.peak > 0 && t.job == "" && t.service != "" && !t.started.IsZero() {
		w.finals = append(w.finals, PeakFinal{Name: t.name, ServiceID: t.service, StartedAt: t.started, PeakBytes: t.peak})
		if len(w.finals) > maxFinals {
			w.finals = w.finals[len(w.finals)-maxFinals:]
		}
	}
	t.peak = 0
}

// TakePeak returns the highest working set of the run of copy name that began
// at started, since the last call, and starts the next interval. 0 is none
// read: the sampled value then stands. When the watch still holds the run
// before (a restart in place it has not followed yet), that run's peak goes to
// the finals and 0 is returned. Safe on a nil watch.
func (w *OOMWatch) TakePeak(name string, started time.Time) int64 {
	if w == nil {
		return 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, t := range w.tracked {
		if t.name != name {
			continue
		}
		if !started.IsZero() && !t.started.IsZero() && t.started.Sub(started).Abs() >= time.Second {
			w.endRun(t)
			t.started = started
			return 0
		}
		p := t.peak
		t.peak = 0
		return p
	}
	return 0
}

// TakeFinals returns the last peaks of runs that ended since the last call.
// Safe on a nil watch.
func (w *OOMWatch) TakeFinals() []PeakFinal {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	f := w.finals
	w.finals = nil
	return f
}
