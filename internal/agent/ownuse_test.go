// What Stackstead itself uses on a server (#781): the helper, its web proxy
// and builder containers, and Docker's own processes, apart from the apps.
package agent

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ownDocker lists the proxy, the builder and an app, with their use.
type ownDocker struct{ *fakeDockerLite }

func (ownDocker) List(context.Context, string) ([]proto.ContainerState, error) {
	return []proto.ContainerState{
		{Name: "stackstead-proxy", ServiceID: ProxyServiceID, State: "running"},
		{Name: BuilderName, ServiceID: BuilderName, State: "running"},
		{Name: "ss-acme-web-1", ServiceID: "web", State: "running"},
	}, nil
}

func (ownDocker) Stats(_ context.Context, name string) (proto.ContainerStats, error) {
	switch name {
	case "stackstead-proxy":
		return proto.ContainerStats{CPUPct: 1.5, MemBytes: 40 << 20}, nil
	case BuilderName:
		return proto.ContainerStats{CPUPct: 0.5, MemBytes: 60 << 20}, nil
	}
	return proto.ContainerStats{CPUPct: 50, MemBytes: 900 << 20}, nil
}

// fakeProc writes /proc entries: pid's comm, its resident memory in kB and
// its CPU ticks (utime, stime).
func fakeProc(t *testing.T, root, pid, comm string, rssKB, utime, stime int) {
	t.Helper()
	dir := filepath.Join(root, pid)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "comm"), []byte(comm+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "status"), []byte("Name:\t"+comm+"\nVmRSS:\t   "+strconv.Itoa(rssKB)+" kB\n"), 0o644)
	// pid (comm) state ppid ... utime is field 14, stime 15.
	stat := pid + " (" + comm + ") S 1 1 1 0 -1 0 0 0 0 0 " + strconv.Itoa(utime) + " " + strconv.Itoa(stime) + " 0 0 20 0 1 0 0 0 0\n"
	_ = os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644)
}

func TestOwnUseCountsStackstead(t *testing.T) {
	root := t.TempDir()
	procRoot, procSelf, cpus = root, "7", 2
	t.Cleanup(func() { procRoot, procSelf, cpus = "/proc", "self", 0 })
	fakeProc(t, root, "7", "stackstead-agen", 30*1024, 100, 0)
	fakeProc(t, root, "20", "dockerd", 80*1024, 200, 0)
	fakeProc(t, root, "21", "containerd", 40*1024, 100, 0)
	fakeProc(t, root, "22", "containerd-shim", 10*1024, 0, 0) // one per running app
	fakeProc(t, root, "30", "node", 500*1024, 0, 0)           // an app's process: not Stackstead's

	r, err := NewReconciler(ownDocker{&fakeDockerLite{}}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	r.Now = func() time.Time { return now }
	// The proxy and the builder are measured with the apps, in one list of
	// Docker's: OwnUse asks Docker nothing more.
	if apps := r.Containers(context.Background()); len(apps) != 1 {
		t.Fatalf("apps = %+v", apps)
	}
	first := r.OwnUse(context.Background())
	want := map[string]uint64{"helper": 30 << 20, "proxy": 40 << 20, "builder": 60 << 20, "docker": 130 << 20}
	got := map[string]uint64{}
	for _, p := range first {
		got[p.Name] = p.MemBytes
		// No earlier reading of the processes: their CPU is not known yet,
		// so it is not sent (never as zero).
		if (p.Name == "helper" || p.Name == "docker") && p.CPUPct != nil {
			t.Fatalf("%s CPU on the first sample = %v", p.Name, *p.CPUPct)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("parts = %+v", first)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s = %d MB, want %d MB (%+v)", k, got[k]>>20, v>>20, first)
		}
	}
	// CPU: the containers' as Docker says; the processes' from their ticks
	// since the last sample, as a share of the whole server.
	now = now.Add(10 * time.Second)
	fakeProc(t, root, "7", "stackstead-agen", 30*1024, 200, 0) // 100 ticks = 1 s in 10 s on 2 CPUs: 5%
	fakeProc(t, root, "20", "dockerd", 80*1024, 300, 100)      // 200 ticks: 10%
	fakeProc(t, root, "21", "containerd", 40*1024, 100, 0)     // none
	read := func() map[string]float64 {
		r.Containers(context.Background())
		cpu := map[string]float64{}
		for _, p := range r.OwnUse(context.Background()) {
			if p.CPUPct != nil {
				cpu[p.Name] = *p.CPUPct
			}
		}
		return cpu
	}
	cpu := read()
	if cpu["helper"] != 5 || cpu["docker"] != 10 || cpu["proxy"] != 1.5 || cpu["builder"] != 0.5 {
		t.Fatalf("cpu = %v", cpu)
	}
	// dockerd restarted (a new process, its count from zero): its CPU since
	// the last sample is not known, so Docker's share is not sent, never a
	// drop to zero.
	now = now.Add(10 * time.Second)
	_ = os.RemoveAll(filepath.Join(root, "20"))
	fakeProc(t, root, "25", "dockerd", 80*1024, 5, 0)
	fakeProc(t, root, "21", "containerd", 40*1024, 300, 0) // 200 ticks: 10%
	cpu = read()
	if cpu["docker"] != 10 {
		t.Fatalf("after a restart, docker cpu = %v (only containerd's ticks count)", cpu)
	}
}
