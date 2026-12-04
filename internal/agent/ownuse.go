// What Stackstead itself uses on a server (#781): the memory of the helper
// process, its web proxy and builder containers, and Docker's own processes
// (dockerd and containerd). Read with every sample, apart from the apps'
// use, so a person can tell what is left for apps.
package agent

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// The processes' files. Tests point them at a folder of their own.
var (
	procRoot = "/proc"
	procSelf = "self" // the helper itself
)

// dockerProcs are Docker's own processes, by their name in /proc (a name is
// cut to 15 characters there): the daemons, a shim per running container,
// and the port forwarder.
var dockerProcs = []string{"dockerd", "containerd", "containerd-shim", "docker-proxy"}

// listProcs lists /proc's entries (tests count the calls).
var listProcs = readProcDir

func readProcDir() []os.DirEntry {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil
	}
	return entries
}

// dockerFound is Docker's processes as last found in /proc, by process id
// and name, when, and how many copies were running then: each running copy
// has a shim of its own, so a copy that started or stopped means looking
// again.
type dockerFound struct {
	pids   map[string]string
	copies int
	at     time.Time
}

// lookAgainAfter is how long the found processes are kept at most: a
// container Stackstead does not manage (the owner's own, a one-off run)
// starts a shim the copies count does not see.
const lookAgainAfter = 5 * time.Minute

// OwnUse reads the memory Stackstead's own pieces use now. A piece that
// cannot be read is left out, never sent as zero; the builder only while it
// runs. The proxy and the builder come from the last Containers reading,
// which measures them with the apps, so Docker is asked nothing more here.
func (r *Reconciler) OwnUse(_ context.Context) []proto.OwnPart {
	var out []proto.OwnPart
	// read sums the processes' memory. It is false when a process is gone
	// or its number now names another process (want gives the names).
	read := func(name string, pids []string, want map[string]string) bool {
		var sum uint64
		for _, pid := range pids {
			m, comm, ok := procMem(pid)
			if !ok || (want != nil && comm != want[pid]) {
				return false
			}
			sum += m
		}
		if len(pids) > 0 {
			out = append(out, proto.OwnPart{Name: name, MemBytes: sum})
		}
		return true
	}
	read("helper", []string{procSelf}, nil)
	// Docker's processes are found once and kept, so /proc is not listed
	// every sample: only when one is gone, the running copies changed, or
	// after lookAgainAfter.
	r.mu.Lock()
	kept, copies, own := r.dockerFound, r.copies, r.ownContainers
	r.mu.Unlock()
	now := r.Now()
	if kept.pids == nil || kept.copies != copies || now.Sub(kept.at) >= lookAgainAfter ||
		!read("docker", slices.Sorted(maps.Keys(kept.pids)), kept.pids) {
		kept = dockerFound{pids: procsNamed(dockerProcs...), copies: copies, at: now}
		// None found (Docker not started yet), or one stopped while being
		// read: look again next time.
		if len(kept.pids) == 0 || !read("docker", slices.Sorted(maps.Keys(kept.pids)), kept.pids) {
			kept.pids = nil
		}
		r.mu.Lock()
		r.dockerFound = kept
		r.mu.Unlock()
	}
	return append(out, own...)
}

// procMem reads a process's resident memory in bytes and its name.
func procMem(pid string) (mem uint64, name string, ok bool) {
	status, err := os.ReadFile(filepath.Join(procRoot, pid, "status"))
	if err != nil {
		return 0, "", false
	}
	for line := range strings.SplitSeq(string(status), "\n") {
		if rest, found := strings.CutPrefix(line, "Name:"); found {
			name = strings.TrimSpace(rest)
		}
		if rest, found := strings.CutPrefix(line, "VmRSS:"); found {
			f := strings.Fields(rest)
			if len(f) >= 1 {
				kb, err := strconv.ParseUint(f[0], 10, 64)
				if err != nil {
					return 0, "", false
				}
				mem = kb * 1024
			}
		}
	}
	return mem, name, true
}

// procsNamed finds the processes whose name is one of names, by id.
func procsNamed(names ...string) map[string]string {
	out := map[string]string{}
	for _, e := range listProcs() {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		comm, err := os.ReadFile(filepath.Join(procRoot, e.Name(), "comm"))
		if err != nil {
			continue
		}
		if n := strings.TrimSpace(string(comm)); slices.Contains(names, n) {
			out[e.Name()] = n
		}
	}
	return out
}
