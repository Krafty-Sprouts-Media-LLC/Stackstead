// Reads a container's true memory peak from cgroup v2's memory.peak (#1795).
// The helper samples every 15 s, so a climb and a crash inside one interval
// never show in the samples; the kernel's own high-water mark does.
package agent

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// PeakReader reads memory.peak of containers, and says it only when it moved.
// memory.peak counts since the cgroup was made, so a value that has not changed
// since the last read is an old peak, not this interval's: the sampled
// value stands for it. Root is /sys/fs/cgroup when empty.
type PeakReader struct {
	Root string

	mu   sync.Mutex
	last map[string]int64
}

var containerID = regexp.MustCompile(`^[0-9a-f]{12,64}$`)

func (r *PeakReader) root() string {
	if r.Root == "" {
		return "/sys/fs/cgroup"
	}
	return r.Root
}

// Peak returns the container's peak memory in bytes when memory.peak has risen
// (or restarted lower, a copy restarted in place) since the last read, else 0.
// The first read of a container is its baseline and gives 0: it may hold a
// peak from before the helper looked. 0 also means there is no memory.peak
// (cgroup v1, an older kernel): the caller keeps the sampled peak.
func (r *PeakReader) Peak(id string) int64 {
	if !containerID.MatchString(id) {
		return 0
	}
	var v int64
	found := false
	// systemd's cgroup driver, then cgroupfs's.
	for _, dir := range []string{"system.slice/docker-" + id + ".scope", "docker/" + id} {
		b, err := os.ReadFile(filepath.Join(r.root(), dir, "memory.peak"))
		if err != nil {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		if err != nil || n <= 0 {
			continue
		}
		v, found = n, true
		break
	}
	if !found {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		r.last = map[string]int64{}
	}
	prev, seen := r.last[id]
	r.last[id] = v
	if !seen || v == prev {
		return 0
	}
	return v
}

// Forget drops the containers not in running, so a long-lived helper keeps no
// reading of a copy that is gone.
func (r *PeakReader) Forget(running []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range r.last {
		keep := false
		for _, x := range running {
			if x == id {
				keep = true
				break
			}
		}
		if !keep {
			delete(r.last, id)
		}
	}
}
