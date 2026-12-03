// What Stackstead itself uses on a server (#781): the helper process, its
// web proxy and builder containers, and Docker's own processes (dockerd and
// containerd). Read with every sample, apart from the apps' use, so a person
// can tell what is left for apps.
package agent

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// The processes' files. Tests point them at a folder of their own.
var (
	procRoot = "/proc"
	procSelf = "self" // the helper itself
	cpus     = 0      // 0: runtime.NumCPU
)

// clockTicks is how many CPU ticks a second /proc counts in (USER_HZ, 100 on
// every Linux Stackstead runs on).
const clockTicks = 100

// dockerProcs are Docker's own processes, by their name in /proc.
var dockerProcs = []string{"dockerd", "containerd"}

// ownMark is the CPU ticks each own piece had used at a sample.
type ownMark struct {
	at    time.Time
	ticks map[string]uint64
}

// OwnUse reads what Stackstead's own pieces use now. A piece that cannot be
// read is left out, never sent as zero; the builder only while it runs.
func (r *Reconciler) OwnUse(ctx context.Context) []proto.OwnPart {
	now := r.Now()
	ticks := map[string]uint64{}
	var out []proto.OwnPart
	// The helper.
	if mem, t, ok := procUse(procSelf); ok {
		out = append(out, proto.OwnPart{Name: "helper", MemBytes: mem})
		ticks["helper"] = t
	}
	// Docker: every dockerd and containerd process.
	var dmem, dt uint64
	found := false
	for _, pid := range procsNamed(dockerProcs...) {
		if mem, t, ok := procUse(pid); ok {
			dmem, dt, found = dmem+mem, dt+t, true
		}
	}
	if found {
		out = append(out, proto.OwnPart{Name: "docker", MemBytes: dmem})
		ticks["docker"] = dt
	}
	// CPU of the processes, since the previous reading.
	r.mu.Lock()
	prev := r.ownMark
	r.ownMark = ownMark{at: now, ticks: ticks}
	r.mu.Unlock()
	if secs := now.Sub(prev.at).Seconds(); !prev.at.IsZero() && secs > 0 {
		n := cpus
		if n <= 0 {
			n = runtime.NumCPU()
		}
		for i := range out {
			was, ok := prev.ticks[out[i].Name]
			if now := ticks[out[i].Name]; ok && now >= was {
				out[i].CPUPct = float64(now-was) / clockTicks / secs / float64(n) * 100
			}
		}
	}
	// The proxy and the builder, as Docker measures them.
	if all, err := r.Driver.List(ctx, ""); err == nil {
		for _, c := range all {
			if c.State != "running" {
				continue
			}
			name := ""
			switch {
			case isProxy(c.ServiceID):
				name = "proxy"
			case c.ServiceID == BuilderName:
				name = "builder"
			default:
				continue
			}
			st, err := r.Driver.Stats(ctx, c.Name)
			if err != nil || st.MemBytes < 0 {
				continue
			}
			out = append(out, proto.OwnPart{Name: name, MemBytes: uint64(st.MemBytes), CPUPct: st.CPUPct})
		}
	}
	return out
}

// procUse reads a process's resident memory in bytes and the CPU ticks it
// has used (user and system).
func procUse(pid string) (mem, ticks uint64, ok bool) {
	status, err := os.ReadFile(filepath.Join(procRoot, pid, "status"))
	if err != nil {
		return 0, 0, false
	}
	for line := range strings.SplitSeq(string(status), "\n") {
		if rest, found := strings.CutPrefix(line, "VmRSS:"); found {
			f := strings.Fields(rest)
			if len(f) >= 1 {
				kb, err := strconv.ParseUint(f[0], 10, 64)
				if err != nil {
					return 0, 0, false
				}
				mem = kb * 1024
			}
		}
	}
	stat, err := os.ReadFile(filepath.Join(procRoot, pid, "stat"))
	if err != nil {
		return 0, 0, false
	}
	// The name in brackets may hold spaces: the fields start after its ")".
	i := bytes.LastIndexByte(stat, ')')
	if i < 0 {
		return 0, 0, false
	}
	f := strings.Fields(string(stat[i+1:]))
	// After the name: state(3) ppid ... utime is field 14, stime 15, so
	// indexes 11 and 12 here.
	if len(f) < 13 {
		return 0, 0, false
	}
	u, err1 := strconv.ParseUint(f[11], 10, 64)
	s, err2 := strconv.ParseUint(f[12], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return mem, u + s, true
}

// procsNamed lists the processes whose name is one of names.
func procsNamed(names ...string) []string {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		comm, err := os.ReadFile(filepath.Join(procRoot, e.Name(), "comm"))
		if err != nil {
			continue
		}
		for _, n := range names {
			if strings.TrimSpace(string(comm)) == n {
				out = append(out, e.Name())
			}
		}
	}
	return out
}
