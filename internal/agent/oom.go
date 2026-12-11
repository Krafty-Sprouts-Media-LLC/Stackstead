// Out-of-memory kills the helper sees on its server (#306, design 0016):
// processes killed inside a part that carries on, and kills when the whole
// server runs out. Three sources, each read every sample:
//
//   - each tracked container's cgroup counters (memory.events on cgroup v2:
//     oom, oom_kill; memory.oom_control on v1: oom_kill only);
//   - the server's own count, /proc/vmstat oom_kill;
//   - the kernel log, /dev/kmsg, lines starting "oom-kill:".
//
// A kill is placed in this order: the counters (read at once on Docker's oom
// event too), the kernel line for the container, the paired oom and die
// events of a container already gone, and what is left of the server's
// count. Each sample's kills are settled one sample late, so their kernel
// lines and events have arrived. Only the counts and the process names are
// kept, never anything else from the kernel log.
package agent

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Stackstead's own pieces as the out-of-memory kills name them: the jobs
// (docker.LabelJob), the builder and the web proxy. None is a part.
const (
	oomJobBuilder = "builder"
	oomJobProxy   = "proxy"
)

// Points of the watch.
const (
	// nearFullPct: the server is near full when MemAvailable is under this
	// share of MemTotal, in a sample or the one before.
	nearFullPct = 5
	// oomRecent is how long a removed container's cgroup still names the
	// kernel lines read after it went.
	oomRecent = time.Minute
	// oomPaired is how close a counted kill must be to Docker's exit for the
	// exit to be that kill, not another.
	oomPaired = 10 * time.Second
)

// OOMWatch finds out-of-memory kills. Its zero value with Targets set
// works; the roots default to the server's own.
type OOMWatch struct {
	// Targets lists the running Stackstead containers.
	Targets func(ctx context.Context) ([]docker.Running, error)
	// CgroupRoot is /sys/fs/cgroup and ProcRoot /proc when empty.
	CgroupRoot, ProcRoot string
	// Kmsg reads the kernel log's new lines; lost is set when the ring
	// wrapped before they were read. Nil: no kernel log.
	Kmsg func() (lines []string, lost bool)
	// Capped says whether a part has a memory cap, for one whose container
	// was never tracked. Nil: none known.
	Capped func(serviceID string) bool
	Now    func() time.Time
	Logf   func(string, ...any)

	mu      sync.Mutex
	finals  []proto.PeakFinal     // the last peaks of runs that ended (#1795)
	tracked map[string]*oomTarget // by container id
	recent  []*oomTarget          // removed in the last oomRecent
	open    oomRound              // kills seen since the last sample
	prev    *oomRound             // the last sample's, settled at the next
	n       int                   // the open round's number
	lines   []kmsgLine            // kernel lines not yet placed
	vm      int64                 // the server's count at the last read
	vmRead  bool
	low     bool      // the last sample's memory was under nearFullPct
	last    time.Time // when the last sample was taken
	// surplus is kills the counters explained beyond the server's count:
	// a kill between the server's count and the counters' read shows in
	// the counters one sample before the count, so it is taken off the
	// next sample's leftover.
	surplus int64
	said    map[string]bool
}

// oomTarget is one tracked container.
type oomTarget struct {
	id, service, job string
	capped           bool
	pid              int
	path             string // its cgroup, as the kernel log names it
	v1               bool   // its memory controller is cgroup v1
	oom, kill        int64  // its counters at the last read
	read             bool   // the counters were read once (the baseline)
	lastKill         time.Time
	readAt           time.Time // when its counters were last read
	gone             time.Time
	peak             int64     // its highest working set since TakePeak (#1795)
	name             string    // its container name, which the samples go by
	started          time.Time // when this run started: a restart in place keeps the id
	pstart           uint64    // its process's start time (/proc/<pid>/stat), to tell a reused pid
}

// oomCount is kills found in one container's counters.
type oomCount struct {
	t     *oomTarget
	kills int64
	// atCap is what the counters say on cgroup v2: oom rose with oom_kill.
	// On v1 they cannot say (v1 is set on t).
	atCap bool
}

// oomRound is what one sample saw.
type oomRound struct {
	n        int
	counts   []oomCount
	gone     []oomGone // containers gone before their kill could be read
	at       time.Time // when it closed
	vm       int64     // the server's count rose by this
	vmKnown  bool
	nearFull bool
}

// oomGone is a container whose kill Docker told but no counter showed.
type oomGone struct {
	t  *oomTarget
	at time.Time // Docker's exit
}

// kmsgLine is one "oom-kill:" line of the kernel log.
type kmsgLine struct {
	n          int    // the round open when it was read
	constraint string // CONSTRAINT_MEMCG, CONSTRAINT_NONE, ...
	memcg      string // task_memcg: whose cgroup the process was in
	task       string // the process name
}

// atCap reports whether a kernel line says a kill at a cap.
func (l kmsgLine) atCap() bool { return l.constraint == "CONSTRAINT_MEMCG" }

func (w *OOMWatch) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

func (w *OOMWatch) cgroupRoot() string { return cmp.Or(w.CgroupRoot, "/sys/fs/cgroup") }
func (w *OOMWatch) procRoot() string   { return cmp.Or(w.ProcRoot, "/proc") }

// sayOnce logs a missing source once.
func (w *OOMWatch) sayOnce(key, format string, args ...any) {
	if w.said == nil {
		w.said = map[string]bool{}
	}
	if w.said[key] || w.Logf == nil {
		return
	}
	w.said[key] = true
	w.Logf(format, args...)
}

// OnOOM is Docker's oom event: the container's counters are read at once,
// before its exit removes it, and the kernel log with them.
func (w *OOMWatch) OnOOM(e docker.OOM) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.readKmsg()
	if t := w.tracked[e.ID]; t != nil {
		w.readCounters(t, e.At)
		if !w.processIs(t.pid, t.pstart) {
			return
		}
		if ws, ok := workingSet(filepath.Join(w.cgroupRoot(), t.path), t.v1); ok {
			t.peak = max(t.peak, ws) // its memory at the end: the cgroup goes with its exit (#1795)
		}
	}
}

// Exited is Docker's exit of a container. One killed for memory whose kill
// no counter showed (it was gone before the read) is placed by its paired
// events, after its kernel line if one comes.
func (w *OOMWatch) Exited(e docker.Exit) {
	if !e.OOMKilled {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	t := w.tracked[e.ID]
	if t == nil {
		for _, r := range w.recent {
			if r.id == e.ID {
				t = r
			}
		}
	}
	if t != nil {
		w.readCounters(t, e.At)
		if !t.lastKill.IsZero() && e.At.Sub(t.lastKill) <= oomPaired && t.lastKill.Sub(e.At) <= oomPaired {
			return // its counters showed the kill
		}
	} else {
		t = &oomTarget{id: e.ID, service: e.ServiceID, job: oomJob(e.ServiceID, e.Job)}
		if t.job == "" && w.Capped != nil {
			t.capped = w.Capped(e.ServiceID)
		}
	}
	w.open.gone = append(w.open.gone, oomGone{t: t, at: e.At})
}

// PartCapped reports whether a part in the desired state has a memory cap.
func (r *Reconciler) PartCapped(serviceID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.desired.Services {
		if s.ID == serviceID {
			return s.MemoryBytes > 0
		}
	}
	return false
}

// alwaysAtCap: Stackstead's own jobs and the builder run under tight caps,
// so a kill in one not placed otherwise is at its cap. The web proxy has no
// cap, and is placed like a part.
func (t *oomTarget) alwaysAtCap() bool { return t.job != "" && t.job != oomJobProxy }

// guess places a kill with no counter or kernel line to say: at its cap
// for a job, else server-wide when the server was near full, else at its
// cap if it has one (a part with no cap can only be killed server-wide).
func (t *oomTarget) guess(nearFull bool) bool { return t.alwaysAtCap() || !nearFull && t.capped }

// oomJob is which of Stackstead's own pieces a container is, "" for a part.
func oomJob(serviceID, job string) string {
	switch {
	case job != "":
		return job
	case serviceID == BuilderName:
		return oomJobBuilder
	case isProxy(serviceID):
		return oomJobProxy
	}
	return ""
}

// Sample reads every source once and returns the kills of the sample before.
func (w *OOMWatch) Sample(ctx context.Context) []proto.OOMKill {
	var running []docker.Running
	var listed bool
	// Taken before the list, so a container that starts while Docker is
	// asked counts from 0 at its first read in the next sample.
	listedAt := w.now()
	if w.Targets != nil {
		var err error
		running, err = w.Targets(ctx)
		listed = err == nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	low, lowKnown := w.memoryLow()
	nearFull := lowKnown && (low || w.low)
	w.low = lowKnown && low
	w.readKmsg()
	// The server's count is read before the counters: a kill between the
	// two shows in the counters first, and settle carries it over.
	if v, ok := w.readVMStat(); ok {
		if w.vmRead {
			w.open.vmKnown = true
			if v >= w.vm {
				w.open.vm = v - w.vm
			}
		}
		w.vm, w.vmRead = v, true
	}
	if listed {
		w.follow(running, now)
	}
	for _, t := range w.tracked {
		w.readCounters(t, now)
	}
	w.open.nearFull = nearFull
	closed := w.open
	closed.n, closed.at = w.n, now
	w.n++
	w.open = oomRound{}
	var out []proto.OOMKill
	if w.prev != nil {
		// A container gone in a kill before the last sample's read, whose
		// exit came after it, belongs with that sample's count.
		closed.gone = slices.DeleteFunc(closed.gone, func(g oomGone) bool {
			if g.at.After(w.prev.at) {
				return false
			}
			w.prev.gone = append(w.prev.gone, g)
			return true
		})
		out = w.settle(w.prev)
	}
	w.prev = &closed
	w.last = listedAt
	// Lines no round took by now are dropped.
	w.lines = slices.DeleteFunc(w.lines, func(l kmsgLine) bool { return l.n < closed.n })
	return out
}

// follow keeps the tracked containers matching what runs: new ones get
// their cgroup, changed ones (a restart) a new one, and gone ones are kept
// a minute so a late kernel line still finds its owner.
func (w *OOMWatch) follow(running []docker.Running, now time.Time) {
	if w.tracked == nil {
		w.tracked = map[string]*oomTarget{}
	}
	seen := map[string]bool{}
	for _, r := range running {
		seen[r.ID] = true
		t := w.tracked[r.ID]
		if t != nil && t.pid == r.Pid {
			continue
		}
		path, v1, err := w.cgroupOf(r.Pid, r.ID)
		if err != nil {
			w.sayOnce("cgroup", "Out-of-memory watch: could not find a container's cgroup (%v); its kills are counted from Docker's events and the server's count.", err)
			continue
		}
		nt := &oomTarget{id: r.ID, service: r.ServiceID, job: oomJob(r.ServiceID, r.Job), capped: r.Memory > 0, pid: r.Pid, path: path, v1: v1,
			name: r.Name, started: r.StartedAt}
		nt.pstart, _ = procStart(w.procRoot(), r.Pid)
		if t != nil {
			w.endRun(t) // a restart in place: the run before keeps its peak
		}
		if t != nil && t.path == path && !r.StartedAt.IsZero() && t.readAt.After(r.StartedAt) {
			// Docker's events already read the new cgroup since it started:
			// keep what they read, or those kills count twice.
			nt.oom, nt.kill, nt.read, nt.lastKill, nt.readAt = t.oom, t.kill, t.read, t.lastKill, t.readAt
		} else if !w.last.IsZero() && r.StartedAt.After(w.last) {
			// Started (or restarted in place, with a new cgroup) since the
			// last sample: its counters began at 0, so a kill before this
			// first read still counts.
			nt.read = true
		} else if t != nil && t.path == path {
			// Running since before the last sample: keep what was read.
			nt.oom, nt.kill, nt.read, nt.lastKill, nt.readAt = t.oom, t.kill, t.read, t.lastKill, t.readAt
		}
		w.tracked[r.ID] = nt
	}
	for id, t := range w.tracked {
		if !seen[id] {
			w.readCounters(t, now) // its last kill, when the cgroup is still there
			w.endRun(t)
			t.gone = now
			w.recent = append(w.recent, t)
			delete(w.tracked, id)
		}
	}
	w.recent = slices.DeleteFunc(w.recent, func(t *oomTarget) bool { return now.Sub(t.gone) > oomRecent })
}

// cgroupOf is a process's memory cgroup, from /proc/<pid>/cgroup: the
// memory controller's line on cgroup v1, else the unified "0::" one.
//
// A main process that moved itself into a child cgroup (BuildKit, docker in
// docker: ".../docker-<id>.scope/init") is taken up to the container's own,
// where its limit is and where the oom counter rises.
func (w *OOMWatch) cgroupOf(pid int, id string) (string, bool, error) {
	b, err := os.ReadFile(filepath.Join(w.procRoot(), strconv.Itoa(pid), "cgroup"))
	if err != nil {
		return "", false, err
	}
	unified := ""
	for line := range strings.SplitSeq(string(b), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		if parts[0] == "0" && parts[1] == "" {
			unified = parts[2]
			continue
		}
		if slices.Contains(strings.Split(parts[1], ","), "memory") {
			return containerCgroup(parts[2], id), true, nil
		}
	}
	if unified == "" {
		return "", false, os.ErrNotExist
	}
	return containerCgroup(unified, id), false, nil
}

// containerCgroup cuts a cgroup path after the part that names container
// id (docker-<id>.scope, or <id>), so a child cgroup counts as its container.
func containerCgroup(path, id string) string {
	if len(id) < 12 {
		return path
	}
	segs := strings.Split(path, "/")
	for i, seg := range segs {
		if strings.Contains(seg, id) {
			return strings.Join(segs[:i+1], "/")
		}
	}
	return path
}

// readCounters reads a container's counters and adds what rose to the
// open round. The first read is the baseline; a counter that went down
// means its cgroup was made again, and the new value is what rose.
func (w *OOMWatch) readCounters(t *oomTarget, at time.Time) {
	var file string
	if t.v1 {
		file = filepath.Join(w.cgroupRoot(), "memory", t.path, "memory.oom_control")
	} else {
		file = filepath.Join(w.cgroupRoot(), t.path, "memory.events")
	}
	vals, err := readKeyed(file)
	if err != nil {
		return // gone: its paired events place a kill
	}
	kill, ok := vals["oom_kill"]
	if !ok {
		w.sayOnce("oom_kill", "Out-of-memory watch: this kernel's %s has no oom_kill counter; kills are counted from Docker's events and the server's count.", filepath.Base(file))
		return
	}
	oom := vals["oom"]
	if !t.read {
		t.oom, t.kill, t.read, t.readAt = oom, kill, true, at
		return
	}
	dk, do := kill-t.kill, oom-t.oom
	if kill < t.kill {
		dk = kill
	}
	if oom < t.oom {
		do = oom
	}
	t.oom, t.kill, t.readAt = oom, kill, at
	if dk <= 0 {
		return
	}
	t.lastKill = at
	w.open.counts = append(w.open.counts, oomCount{t: t, kills: dk, atCap: do > 0})
}

// memoryLow reports whether MemAvailable is under nearFullPct of MemTotal.
func (w *OOMWatch) memoryLow() (low, known bool) {
	vals, err := readKeyed(filepath.Join(w.procRoot(), "meminfo"))
	if err != nil {
		w.sayOnce("meminfo", "Out-of-memory watch: could not read the server's memory (%v); kills with no other sign are not called server-wide.", err)
		return false, false
	}
	total, ok1 := vals["MemTotal:"]
	avail, ok2 := vals["MemAvailable:"]
	if !ok1 || !ok2 || total <= 0 {
		return false, false
	}
	return avail*100 < total*nearFullPct, true
}

// readVMStat is the server's own count of out-of-memory kills.
func (w *OOMWatch) readVMStat() (int64, bool) {
	vals, err := readKeyed(filepath.Join(w.procRoot(), "vmstat"))
	if err != nil {
		w.sayOnce("vmstat", "Out-of-memory watch: could not read the server's kill count (%v); kills outside Stackstead's containers are not seen.", err)
		return 0, false
	}
	v, ok := vals["oom_kill"]
	return v, ok
}

// readKeyed reads a file of "name value" lines.
func readKeyed(file string) (map[string]int64, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		if v, err := strconv.ParseInt(f[1], 10, 64); err == nil {
			out[f[0]] = v
		}
	}
	return out, nil
}

// readKeyed1 reads a file holding one number, such as memory.current.
func readKeyed1(file string) (int64, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
}

// readKmsg takes the kernel log's new oom-kill lines.
func (w *OOMWatch) readKmsg() {
	if w.Kmsg == nil {
		return
	}
	raw, lost := w.Kmsg()
	if lost {
		w.sayOnce("kmsg-lost", "Out-of-memory watch: the kernel log moved on before it was read; some kills are counted without their process names.")
	}
	for _, s := range raw {
		if l, ok := parseOOMLine(s); ok {
			l.n = w.n
			w.lines = append(w.lines, l)
		}
	}
}

// parseOOMLine reads a kernel log record's "oom-kill:" line: the record's
// text after its "prio,seq,time,flags;" head, or the text alone.
func parseOOMLine(s string) (kmsgLine, bool) {
	if i := strings.IndexByte(s, ';'); i >= 0 && !strings.HasPrefix(s, "oom-kill:") {
		s = s[i+1:]
	}
	s, _, _ = strings.Cut(s, "\n")
	rest, ok := strings.CutPrefix(s, "oom-kill:")
	if !ok {
		return kmsgLine{}, false
	}
	var l kmsgLine
	for f := range strings.SplitSeq(rest, ",") {
		k, v, ok := strings.Cut(f, "=")
		if !ok {
			continue
		}
		switch k {
		case "constraint":
			l.constraint = v
		case "task_memcg":
			l.memcg = v
		case "task":
			l.task = v
		}
	}
	return l, l.constraint != ""
}

// owns reports whether a kernel line's process was in t's container.
func (t *oomTarget) owns(memcg string) bool {
	if memcg == "" {
		return false
	}
	if t.path != "" && t.path != "/" && (memcg == t.path || strings.HasPrefix(memcg, t.path+"/")) {
		return true
	}
	// A container never tracked: its cgroup names its id, under either
	// driver (docker-<id>.scope, /docker/<id>).
	return len(t.id) >= 12 && strings.Contains(memcg, t.id)
}

// owner is the container a kernel line's process was in, tracked or
// removed in the last minute; nil for one outside them.
func (w *OOMWatch) owner(memcg string) *oomTarget {
	for _, t := range w.tracked {
		if t.owns(memcg) {
			return t
		}
	}
	for _, t := range w.recent {
		if t.owns(memcg) {
			return t
		}
	}
	return nil
}

// take removes and returns up to n kernel lines of t's container, read in
// or before round upTo.
func (w *OOMWatch) take(t *oomTarget, n int64, upTo int) []kmsgLine {
	var out []kmsgLine
	w.lines = slices.DeleteFunc(w.lines, func(l kmsgLine) bool {
		if int64(len(out)) < n && l.n <= upTo && t.owns(l.memcg) {
			out = append(out, l)
			return true
		}
		return false
	})
	return out
}

// oomKey is one entry of what is sent.
type oomKey struct {
	service, job, process string
	atCap                 bool
}

// settle places a round's kills, with the kernel lines read up to now.
func (w *OOMWatch) settle(r *oomRound) []proto.OOMKill {
	upTo := r.n + 1
	got := map[oomKey]int64{}
	add := func(t *oomTarget, process string, atCap bool, n int64) {
		k := oomKey{process: process, atCap: atCap}
		if t != nil {
			k.service, k.job = t.service, t.job
			if k.job != "" {
				k.service = ""
			}
		}
		got[k] += n
	}
	var explained int64
	// 1. The counters, and the kernel lines for them.
	for _, c := range r.counts {
		lines := w.take(c.t, c.kills, upTo)
		for _, l := range lines {
			add(c.t, l.task, l.atCap(), 1)
		}
		if rest := c.kills - int64(len(lines)); rest > 0 {
			atCap := c.atCap
			if c.t.v1 {
				atCap = c.t.guess(r.nearFull)
			}
			add(c.t, "", atCap, rest)
		}
		explained += c.kills
	}
	// 2 and 3. Containers gone before the read: the kernel line, else the
	// paired events (a job is always at its cap; a part is server-wide when
	// the server was near full, else at its cap if it has one).
	for _, g := range r.gone {
		t := g.t
		// Every line of its own is its kill: a copy at its cap often loses
		// several processes before it dies.
		// Lines read after this sample may be a restarted copy's own (the
		// same id): at most one of them is taken, for a line read late.
		lines := w.take(t, 1<<30, r.n)
		if len(lines) == 0 {
			lines = w.take(t, 1, upTo)
		}
		if len(lines) > 0 {
			for _, l := range lines {
				add(t, l.task, l.atCap(), 1)
			}
			explained += int64(len(lines))
		} else {
			add(t, "", t.guess(r.nearFull), 1)
			explained++
		}
	}
	// 4. What is left of the server's count: outside every known container.
	// The surplus lives one sample: what this sample's counters explained
	// beyond its count is taken off the next sample's leftover only.
	carry := w.surplus
	w.surplus = 0
	if r.vmKnown {
		// Bounded by this sample's own kills, so it never builds up.
		w.surplus = min(explained, max(0, explained+carry-r.vm))
	}
	if left := r.vm - explained - carry; r.vmKnown && left > 0 {
		// Lines read with this sample first, then the next one's. A line of
		// a known container read with this sample is that container's (its
		// first read was only a baseline, or it was gone), with its own
		// constraint; one read later may be its next kill, counted then.
		for _, until := range []int{r.n, upTo} {
			w.lines = slices.DeleteFunc(w.lines, func(l kmsgLine) bool {
				if left == 0 || l.n > until {
					return false
				}
				owner := w.owner(l.memcg)
				if owner != nil && l.n > r.n {
					return false
				}
				add(owner, l.task, l.atCap(), 1)
				left--
				return true
			})
		}
		if left > 0 {
			// No kernel line: server-wide only when the server was near full.
			add(nil, "", !r.nearFull, left)
		}
	}
	out := make([]proto.OOMKill, 0, len(got))
	for k, n := range got {
		out = append(out, proto.OOMKill{ServiceID: k.service, Job: k.job, Process: k.process, Kills: n, AtLimit: k.atCap})
	}
	slices.SortFunc(out, func(a, b proto.OOMKill) int {
		return cmp.Or(cmp.Compare(a.ServiceID, b.ServiceID), cmp.Compare(a.Job, b.Job), cmp.Compare(a.Process, b.Process),
			cmp.Compare(boolInt(a.AtLimit), boolInt(b.AtLimit)))
	})
	return out
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
