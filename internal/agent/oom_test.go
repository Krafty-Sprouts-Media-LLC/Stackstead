package agent_test

// The out-of-memory watch (#306, design 0016) on a fake /sys/fs/cgroup,
// /proc and kernel log: each sample's kills come out one sample late.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const svcWeb = "11111111-1111-1111-1111-111111111111"

// oomHost is a fake server: its containers, counters, memory and kernel log.
type oomHost struct {
	t       *testing.T
	cg, pr  string
	running []docker.Running
	kmsg    []string
	lost    bool
	vm      int64
	avail   int64 // kB, of 1,000,000
	now     time.Time
	w       *agent.OOMWatch
}

func newOOMHost(t *testing.T) *oomHost {
	t.Helper()
	dir := t.TempDir()
	h := &oomHost{t: t, cg: filepath.Join(dir, "cgroup"), pr: filepath.Join(dir, "proc"), avail: 500_000,
		now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	h.w = &agent.OOMWatch{
		Targets:    func(context.Context) ([]docker.Running, error) { return h.running, nil },
		CgroupRoot: h.cg, ProcRoot: h.pr,
		Kmsg: func() ([]string, bool) {
			l, lost := h.kmsg, h.lost
			h.kmsg, h.lost = nil, false
			return l, lost
		},
		Now: func() time.Time { return h.now },
	}
	h.write()
	return h
}

func (h *oomHost) write() {
	h.t.Helper()
	h.file(filepath.Join(h.pr, "vmstat"), fmt.Sprintf("pgfault 10\noom_kill %d\n", h.vm))
	h.file(filepath.Join(h.pr, "meminfo"), fmt.Sprintf("MemTotal:        1000000 kB\nMemFree:  1 kB\nMemAvailable:    %d kB\n", h.avail))
}

func (h *oomHost) file(p, s string) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

// add runs a container: v1 puts its memory controller on cgroup v1.
func (h *oomHost) add(r docker.Running, v1 bool) string {
	h.t.Helper()
	path := "/system.slice/docker-" + r.ID + ".scope"
	if v1 {
		path = "/docker/" + r.ID
		h.file(filepath.Join(h.pr, fmt.Sprint(r.Pid), "cgroup"), "12:pids:/docker/"+r.ID+"\n4:memory:"+path+"\n0::/\n")
	} else {
		h.file(filepath.Join(h.pr, fmt.Sprint(r.Pid), "cgroup"), "0::"+path+"\n")
	}
	h.running = append(h.running, r)
	h.counters(r.ID, v1, 0, 0)
	return path
}

func (h *oomHost) counters(id string, v1 bool, oom, kill int64) {
	h.t.Helper()
	if v1 {
		h.file(filepath.Join(h.cg, "memory", "docker", id, "memory.oom_control"), fmt.Sprintf("oom_kill_disable 0\nunder_oom 0\noom_kill %d\n", kill))
		return
	}
	h.file(filepath.Join(h.cg, "system.slice", "docker-"+id+".scope", "memory.events"), fmt.Sprintf("low 0\nhigh 0\nmax 9\noom %d\noom_kill %d\noom_group_kill 0\n", oom, kill))
}

// remove takes a container away, its cgroup with it.
func (h *oomHost) remove(id string) {
	h.t.Helper()
	for i, r := range h.running {
		if r.ID == id {
			h.running = append(h.running[:i], h.running[i+1:]...)
			break
		}
	}
	_ = os.RemoveAll(filepath.Join(h.cg, "system.slice", "docker-"+id+".scope"))
	_ = os.RemoveAll(filepath.Join(h.cg, "memory", "docker", id))
}

// line is a kernel log record of one kill.
func line(constraint, memcg, task string) string {
	return "3,1234,99887766,-;oom-kill:constraint=" + constraint + ",nodemask=(null),cpuset=x,mems_allowed=0,oom_memcg=" + memcg +
		",task_memcg=" + memcg + ",task=" + task + ",pid=4242,uid=33"
}

// sample takes one sample 15 seconds after the last.
func (h *oomHost) sample() []proto.OOMKill {
	h.t.Helper()
	h.write()
	h.now = h.now.Add(15 * time.Second)
	return h.w.Sample(context.Background())
}

// settled takes the sample that holds the kills, then the one that says them.
func (h *oomHost) settled() []proto.OOMKill {
	h.t.Helper()
	if got := h.sample(); len(got) != 0 {
		h.t.Fatalf("kills said a sample early: %+v", got)
	}
	return h.sample()
}

func want(t *testing.T, got []proto.OOMKill, w ...proto.OOMKill) {
	t.Helper()
	if len(w) == 0 && len(got) == 0 {
		return
	}
	if !reflect.DeepEqual(got, w) {
		t.Fatalf("kills:\n got %+v\nwant %+v", got, w)
	}
}

func web(pid int, mem int64) docker.Running {
	return docker.Running{ID: strings.Repeat("a", 60) + fmt.Sprint(pid), Name: "web-1", ServiceID: svcWeb, Pid: pid, Memory: mem}
}

func TestOOM_PartAtItsCapWithNames(t *testing.T) {
	h := newOOMHost(t)
	c := web(101, 1<<30)
	path := h.add(c, false)
	want(t, h.sample()) // baseline
	h.counters(c.ID, false, 1, 3)
	h.vm += 3
	h.kmsg = []string{line("CONSTRAINT_MEMCG", path, "php-fpm"), line("CONSTRAINT_MEMCG", path, "php-fpm")}
	got := h.settled()
	want(t, got,
		proto.OOMKill{ServiceID: svcWeb, Kills: 1, AtLimit: true},
		proto.OOMKill{ServiceID: svcWeb, Process: "php-fpm", Kills: 2, AtLimit: true})
}

func TestOOM_KernelLineArrivingASampleLateStillNames(t *testing.T) {
	h := newOOMHost(t)
	c := web(102, 1<<30)
	path := h.add(c, false)
	h.sample()
	h.counters(c.ID, false, 1, 1)
	h.vm++
	if got := h.sample(); len(got) != 0 {
		t.Fatalf("early: %+v", got)
	}
	h.kmsg = []string{line("CONSTRAINT_MEMCG", path, "php-fpm")}
	want(t, h.sample(), proto.OOMKill{ServiceID: svcWeb, Process: "php-fpm", Kills: 1, AtLimit: true})
}

func TestOOM_CounterResetCountsTheNewValue(t *testing.T) {
	h := newOOMHost(t)
	c := web(103, 1<<30)
	h.add(c, false)
	h.counters(c.ID, false, 4, 5)
	h.sample()
	h.counters(c.ID, false, 1, 2) // the cgroup was made again
	h.vm += 2
	want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Kills: 2, AtLimit: true})
}

func TestOOM_ServerWideKillInAPartByCounters(t *testing.T) {
	h := newOOMHost(t)
	c := web(104, 0)
	h.add(c, false)
	h.sample()
	h.counters(c.ID, false, 0, 2) // oom_kill rose, oom did not
	h.vm += 2
	want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Kills: 2})
}

func TestOOM_CgroupV1(t *testing.T) {
	t.Run("the kernel line decides", func(t *testing.T) {
		h := newOOMHost(t)
		c := web(105, 1<<30)
		path := h.add(c, true)
		h.sample()
		h.counters(c.ID, true, 0, 1)
		h.vm++
		h.kmsg = []string{line("CONSTRAINT_NONE", path, "node")}
		want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Process: "node", Kills: 1})
	})
	t.Run("without it, a capped part with memory free is at its cap", func(t *testing.T) {
		h := newOOMHost(t)
		c := web(106, 1<<30)
		h.add(c, true)
		h.sample()
		h.counters(c.ID, true, 0, 1)
		h.vm++
		want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Kills: 1, AtLimit: true})
	})
	t.Run("without it, near full is server-wide", func(t *testing.T) {
		h := newOOMHost(t)
		c := web(107, 1<<30)
		h.add(c, true)
		h.sample()
		h.counters(c.ID, true, 0, 1)
		h.vm++
		h.avail = 30_000 // 3%
		want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Kills: 1})
	})
	t.Run("a job is always at its cap", func(t *testing.T) {
		h := newOOMHost(t)
		c := docker.Running{ID: strings.Repeat("b", 64), Job: "backup", OneOff: true, Pid: 108, Memory: 512 << 20}
		h.add(c, true)
		h.sample()
		h.counters(c.ID, true, 0, 1)
		h.vm++
		h.avail = 30_000
		want(t, h.settled(), proto.OOMKill{Job: "backup", Kills: 1, AtLimit: true})
	})
}

func TestOOM_CopyGoneBeforeTheRead(t *testing.T) {
	for _, tc := range []struct {
		name     string
		capped   bool
		avail    int64
		kmsg     string
		want     proto.OOMKill
		withLine bool
	}{
		{name: "capped, memory free: its cap", capped: true, avail: 500_000, want: proto.OOMKill{ServiceID: svcWeb, Kills: 1, AtLimit: true}},
		{name: "capped, near full: server-wide", capped: true, avail: 10_000, want: proto.OOMKill{ServiceID: svcWeb, Kills: 1}},
		{name: "no cap: server-wide", avail: 500_000, want: proto.OOMKill{ServiceID: svcWeb, Kills: 1}},
		{name: "the kernel line decides before any guess", capped: true, avail: 500_000, withLine: true, kmsg: "CONSTRAINT_NONE",
			want: proto.OOMKill{ServiceID: svcWeb, Process: "node", Kills: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newOOMHost(t)
			var mem int64
			if tc.capped {
				mem = 1 << 30
			}
			c := web(110, mem)
			path := h.add(c, false)
			h.sample()
			// Killed at once and removed before the next read.
			h.w.OnOOM(docker.OOM{ID: c.ID, ServiceID: svcWeb, At: h.now.Add(5 * time.Second)})
			h.remove(c.ID)
			h.w.Exited(docker.Exit{ID: c.ID, ServiceID: svcWeb, At: h.now.Add(5 * time.Second), ExitCode: 137, OOMKilled: true})
			h.vm++
			h.avail = tc.avail
			if tc.withLine {
				h.kmsg = []string{line(tc.kmsg, path, "node")}
			}
			want(t, h.settled(), tc.want)
		})
	}
}

func TestOOM_CopyCaughtByTheEventRead(t *testing.T) {
	h := newOOMHost(t)
	c := web(111, 1<<30)
	h.add(c, false)
	h.sample()
	// The oom event reads the counters before the exit removes it.
	h.counters(c.ID, false, 1, 1)
	at := h.now.Add(3 * time.Second)
	h.w.OnOOM(docker.OOM{ID: c.ID, ServiceID: svcWeb, At: at})
	h.remove(c.ID)
	h.w.Exited(docker.Exit{ID: c.ID, ServiceID: svcWeb, At: at.Add(time.Second), ExitCode: 137, OOMKilled: true})
	h.vm++
	want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Kills: 1, AtLimit: true})
}

func TestOOM_JobGoneAtItsCap(t *testing.T) {
	h := newOOMHost(t)
	h.sample()
	id := strings.Repeat("c", 64)
	// Started and killed between two samples: never tracked.
	h.w.Exited(docker.Exit{ID: id, Job: "backup", OneOff: true, At: h.now.Add(4 * time.Second), ExitCode: 137, OOMKilled: true})
	h.vm++
	h.avail = 10_000 // near full makes no difference to a job
	want(t, h.settled(), proto.OOMKill{Job: "backup", Kills: 1, AtLimit: true})
}

func TestOOM_ExitAfterTheReadBelongsToItsSample(t *testing.T) {
	h := newOOMHost(t)
	h.sample()
	id := strings.Repeat("d", 64)
	killed := h.now.Add(14 * time.Second)
	h.vm++
	h.sample() // the server's count rose before Docker's exit arrived
	h.w.Exited(docker.Exit{ID: id, Job: "files", OneOff: true, At: killed, ExitCode: 137, OOMKilled: true})
	want(t, h.sample(), proto.OOMKill{Job: "files", Kills: 1, AtLimit: true})
}

func TestOOM_BuilderAtItsCap(t *testing.T) {
	h := newOOMHost(t)
	c := docker.Running{ID: strings.Repeat("e", 64), Name: agent.BuilderName, ServiceID: agent.BuilderName, Pid: 120, Memory: 2 << 30}
	path := h.add(c, false)
	h.sample()
	h.counters(c.ID, false, 1, 1)
	h.vm++
	h.kmsg = []string{line("CONSTRAINT_MEMCG", path+"/buildkit/x", "node")}
	want(t, h.settled(), proto.OOMKill{Job: "builder", Process: "node", Kills: 1, AtLimit: true})
}

func TestOOM_AnotherProgramAtItsOwnCap(t *testing.T) {
	t.Run("with its kernel line", func(t *testing.T) {
		h := newOOMHost(t)
		h.sample()
		h.vm++
		h.avail = 10_000 // even near full, the line says its cap
		h.kmsg = []string{line("CONSTRAINT_MEMCG", "/system.slice/worker.service", "worker")}
		want(t, h.settled(), proto.OOMKill{Process: "worker", Kills: 1, AtLimit: true})
	})
	t.Run("without, while the server has memory", func(t *testing.T) {
		h := newOOMHost(t)
		h.sample()
		h.vm++
		want(t, h.settled(), proto.OOMKill{Kills: 1, AtLimit: true})
	})
	t.Run("without, near full: server-wide", func(t *testing.T) {
		h := newOOMHost(t)
		h.sample()
		h.vm++
		h.avail = 10_000
		want(t, h.settled(), proto.OOMKill{Kills: 1})
	})
	t.Run("the whole server, named", func(t *testing.T) {
		h := newOOMHost(t)
		h.sample()
		h.vm++
		h.kmsg = []string{line("CONSTRAINT_NONE", "/system.slice/redis.service", "redis-server")}
		want(t, h.settled(), proto.OOMKill{Process: "redis-server", Kills: 1})
	})
}

func TestOOM_NearFullCountsTheSampleBefore(t *testing.T) {
	h := newOOMHost(t)
	h.sample()
	h.avail = 10_000
	h.sample() // low here
	h.avail = 500_000
	h.vm++
	want(t, h.settled(), proto.OOMKill{Kills: 1})
}

func TestOOM_KernelLogOverrunKeepsTheCounts(t *testing.T) {
	h := newOOMHost(t)
	var logged []string
	h.w.Logf = func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }
	c := web(130, 1<<30)
	h.add(c, false)
	h.sample()
	h.counters(c.ID, false, 2, 2)
	h.vm += 2
	h.lost = true
	want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Kills: 2, AtLimit: true})
	if len(logged) != 1 || !strings.Contains(logged[0], "moved on") {
		t.Fatalf("logged %q", logged)
	}
}

func TestOOM_FirstReadsAreTheBaseline(t *testing.T) {
	h := newOOMHost(t)
	c := web(140, 1<<30)
	h.add(c, false)
	h.counters(c.ID, false, 7, 30)
	h.vm = 90
	want(t, h.sample())
	want(t, h.sample())
	want(t, h.sample())
}

func TestOOM_MissingSourcesSendNothing(t *testing.T) {
	dir := t.TempDir()
	w := &agent.OOMWatch{CgroupRoot: dir, ProcRoot: dir}
	for range 3 {
		if got := w.Sample(context.Background()); len(got) != 0 {
			t.Fatalf("kills from nothing: %+v", got)
		}
	}
}

// A copy started since the last sample counts from 0: kills before its
// first read are its own, never left over as outside (review of #1357).
func TestOOM_NewCopyKilledBeforeItsFirstRead(t *testing.T) {
	h := newOOMHost(t)
	h.avail = 10_000 // near full: a leftover would be called server-wide
	h.sample()
	c := web(150, 1<<30)
	c.StartedAt = h.now.Add(2 * time.Second)
	path := h.add(c, false)
	h.counters(c.ID, false, 2, 2)
	h.vm += 2
	h.kmsg = []string{line("CONSTRAINT_MEMCG", path, "php-fpm"), line("CONSTRAINT_MEMCG", path, "php-fpm")}
	want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Process: "php-fpm", Kills: 2, AtLimit: true})
}

// A copy restarted in place keeps its id; its new cgroup counts from 0.
func TestOOM_RestartInPlaceCountsFromZero(t *testing.T) {
	h := newOOMHost(t)
	c := web(151, 1<<30)
	h.add(c, false)
	h.counters(c.ID, false, 1, 3)
	h.sample()
	h.running[0].Pid, h.running[0].StartedAt = 152, h.now.Add(3*time.Second)
	h.file(filepath.Join(h.pr, "152", "cgroup"), "0::/system.slice/docker-"+c.ID+".scope\n")
	h.counters(c.ID, false, 3, 3) // the new cgroup reached the old values
	h.vm += 3
	want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Kills: 3, AtLimit: true})
}

// A copy that lost several processes at its cap, then went: every one of its
// kernel lines is its own, none left over as outside.
func TestOOM_GoneCopyTakesAllItsLines(t *testing.T) {
	h := newOOMHost(t)
	c := web(153, 1<<30)
	path := h.add(c, false)
	h.sample()
	h.remove(c.ID)
	h.w.Exited(docker.Exit{ID: c.ID, ServiceID: svcWeb, At: h.now.Add(5 * time.Second), ExitCode: 137, OOMKilled: true})
	h.vm += 3
	h.avail = 10_000
	h.kmsg = []string{line("CONSTRAINT_MEMCG", path, "php-fpm"), line("CONSTRAINT_MEMCG", path, "php-fpm"), line("CONSTRAINT_MEMCG", path, "php-fpm")}
	want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Process: "php-fpm", Kills: 3, AtLimit: true})
}

// The web proxy has no cap: on cgroup v1 with no kernel line, near full is
// server-wide, unlike a job.
func TestOOM_ProxyIsNotAlwaysAtACap(t *testing.T) {
	h := newOOMHost(t)
	c := docker.Running{ID: strings.Repeat("f", 64), ServiceID: "stackstead-proxy", Pid: 160}
	h.add(c, true)
	h.sample()
	h.counters(c.ID, true, 0, 1)
	h.vm++
	h.avail = 10_000
	want(t, h.settled(), proto.OOMKill{Job: "proxy", Kills: 1})
}

// A kill between the server's count and the counters' read shows in the
// counters first: the next sample's count does not make it a second kill.
func TestOOM_KillBetweenTheReadsCountsOnce(t *testing.T) {
	h := newOOMHost(t)
	c := web(161, 1<<30)
	h.add(c, false)
	h.sample()
	h.counters(c.ID, false, 1, 1) // read with this sample; the count is not
	want(t, h.sample())
	h.vm++ // the count rises a sample later
	got := h.sample()
	want(t, got, proto.OOMKill{ServiceID: svcWeb, Kills: 1, AtLimit: true})
	want(t, h.sample())
}

// A main process in a child cgroup counts as its container.
func TestOOM_ChildCgroupCountsAsTheContainer(t *testing.T) {
	h := newOOMHost(t)
	c := docker.Running{ID: strings.Repeat("9", 64), Name: agent.BuilderName, ServiceID: agent.BuilderName, Pid: 170, Memory: 2 << 30}
	h.add(c, false)
	h.file(filepath.Join(h.pr, "170", "cgroup"), "0::/system.slice/docker-"+c.ID+".scope/init\n")
	h.sample()
	h.counters(c.ID, false, 1, 1)
	h.vm++
	want(t, h.settled(), proto.OOMKill{Job: "builder", Kills: 1, AtLimit: true})
}

// What the counters explained beyond the count is carried one sample only:
// a later kill outside the apps is still told (second review of #1357).
func TestOOM_SurplusLastsOneSample(t *testing.T) {
	h := newOOMHost(t)
	c := web(180, 1<<30)
	h.add(c, false)
	h.sample()
	h.counters(c.ID, false, 1, 1) // the count does not rise: a surplus of 1
	h.sample()
	for range 3 {
		h.sample()
	}
	h.vm++
	h.avail = 10_000
	want(t, h.settled(), proto.OOMKill{Kills: 1})
}

// A copy restarted in place whose new cgroup Docker's oom event already read
// is not counted again from 0.
func TestOOM_RestartReadByTheEventCountsOnce(t *testing.T) {
	h := newOOMHost(t)
	c := web(181, 1<<30)
	h.add(c, false)
	h.counters(c.ID, false, 3, 3)
	h.sample()
	started := h.now.Add(2 * time.Second)
	h.running[0].Pid, h.running[0].StartedAt = 182, started
	h.file(filepath.Join(h.pr, "182", "cgroup"), "0::/system.slice/docker-"+c.ID+".scope\n")
	h.counters(c.ID, false, 1, 1)
	h.w.OnOOM(docker.OOM{ID: c.ID, ServiceID: svcWeb, At: started.Add(3 * time.Second)})
	h.vm++
	want(t, h.settled(), proto.OOMKill{ServiceID: svcWeb, Kills: 1, AtLimit: true})
}

// A copy that died, restarted in place and lost more next sample: each
// sample's kills are counted once, with their own names.
func TestOOM_DiedThenRestartedInPlace(t *testing.T) {
	h := newOOMHost(t)
	c := web(183, 1<<30)
	path := h.add(c, false)
	h.sample()
	// Killed and gone before any read.
	_ = os.RemoveAll(filepath.Join(h.cg, "system.slice", "docker-"+c.ID+".scope"))
	h.w.Exited(docker.Exit{ID: c.ID, ServiceID: svcWeb, At: h.now.Add(4 * time.Second), ExitCode: 137, OOMKilled: true})
	h.vm++
	h.kmsg = []string{line("CONSTRAINT_MEMCG", path, "php-fpm")}
	// Restarted in place before the read.
	h.running[0].Pid, h.running[0].StartedAt = 184, h.now.Add(6*time.Second)
	h.file(filepath.Join(h.pr, "184", "cgroup"), "0::"+path+"\n")
	h.counters(c.ID, false, 0, 0)
	want(t, h.sample())
	// The next sample: two workers of the new copy at its cap.
	h.counters(c.ID, false, 1, 2)
	h.vm += 2
	h.kmsg = []string{line("CONSTRAINT_MEMCG", path, "php-fpm"), line("CONSTRAINT_MEMCG", path, "php-fpm")}
	want(t, h.sample(), proto.OOMKill{ServiceID: svcWeb, Process: "php-fpm", Kills: 1, AtLimit: true})
	want(t, h.sample(), proto.OOMKill{ServiceID: svcWeb, Process: "php-fpm", Kills: 2, AtLimit: true})
}

// Kills between the two reads in two samples in a row are each counted once.
func TestOOM_KillsBetweenTheReadsTwiceInARow(t *testing.T) {
	h := newOOMHost(t)
	c := web(190, 1<<30)
	h.add(c, false)
	h.sample()
	h.counters(c.ID, false, 1, 1)
	want(t, h.sample())
	h.vm++
	h.counters(c.ID, false, 2, 2)
	want(t, h.sample(), proto.OOMKill{ServiceID: svcWeb, Kills: 1, AtLimit: true})
	h.vm++
	want(t, h.sample(), proto.OOMKill{ServiceID: svcWeb, Kills: 1, AtLimit: true})
	want(t, h.sample())
}
