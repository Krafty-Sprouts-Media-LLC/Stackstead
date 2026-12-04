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

// fakeProc writes /proc entries: pid's comm and its resident memory in kB.
func fakeProc(t *testing.T, root, pid, comm string, rssKB int) {
	t.Helper()
	dir := filepath.Join(root, pid)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "comm"), []byte(comm+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "status"), []byte("Name:\t"+comm+"\nVmRSS:\t   "+strconv.Itoa(rssKB)+" kB\n"), 0o644)
}

func TestOwnUseCountsStackstead(t *testing.T) {
	root := t.TempDir()
	procRoot, procSelf = root, "7"
	t.Cleanup(func() { procRoot, procSelf = "/proc", "self" })
	fakeProc(t, root, "7", "stackstead-agen", 30*1024)
	fakeProc(t, root, "20", "dockerd", 80*1024)
	fakeProc(t, root, "21", "containerd", 40*1024)
	fakeProc(t, root, "22", "containerd-shim", 10*1024) // one per running app
	fakeProc(t, root, "30", "node", 500*1024)           // an app's process: not Stackstead's

	r, err := NewReconciler(ownDocker{&fakeDockerLite{}}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The proxy and the builder are measured with the apps, in one list of
	// Docker's: OwnUse asks Docker nothing more.
	if apps := r.Containers(context.Background()); len(apps) != 1 {
		t.Fatalf("apps = %+v", apps)
	}
	parts := r.OwnUse(context.Background())
	want := map[string]uint64{"helper": 30 << 20, "proxy": 40 << 20, "builder": 60 << 20, "docker": 130 << 20}
	got := map[string]uint64{}
	for _, p := range parts {
		got[p.Name] = p.MemBytes
	}
	if len(got) != len(want) {
		t.Fatalf("parts = %+v", parts)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s = %d MB, want %d MB (%+v)", k, got[k]>>20, v>>20, parts)
		}
	}
}

// Docker's processes are found once and kept: /proc is listed again only
// when one of them is gone (or its number now names another process), or
// when the number of running copies changed (a copy has a shim of its own).
func TestOwnUseFindsDockerOnce(t *testing.T) {
	root := t.TempDir()
	procRoot, procSelf = root, "7"
	t.Cleanup(func() { procRoot, procSelf = "/proc", "self" })
	fakeProc(t, root, "7", "stackstead-agen", 10*1024)
	fakeProc(t, root, "20", "dockerd", 80*1024)
	r, err := NewReconciler(ownDocker{&fakeDockerLite{}}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	r.Now = func() time.Time { return now }
	scans := 0
	listProcs = func() []os.DirEntry { scans++; return readProcDir() }
	t.Cleanup(func() { listProcs = readProcDir })
	docker := func() uint64 {
		for _, p := range r.OwnUse(context.Background()) {
			if p.Name == "docker" {
				return p.MemBytes >> 20
			}
		}
		return 0
	}
	r.Containers(context.Background())
	if got := docker(); got != 80 || scans != 1 {
		t.Fatalf("first: docker %d MB, %d scans", got, scans)
	}
	// Nothing changed: the kept numbers are read, /proc is not listed.
	if got := docker(); got != 80 || scans != 1 {
		t.Fatalf("again: docker %d MB, %d scans", got, scans)
	}
	// containerd started, but no kept process is gone: not looked for until
	// a kept one goes, the copies change, or five minutes pass.
	fakeProc(t, root, "21", "containerd", 40*1024)
	if docker(); scans != 1 {
		t.Fatalf("%d scans with nothing gone", scans)
	}
	// dockerd's number now names another process: looked for again.
	fakeProc(t, root, "20", "node", 500*1024)
	fakeProc(t, root, "25", "dockerd", 70*1024)
	if got := docker(); got != 110 || scans != 2 {
		t.Fatalf("after dockerd moved: docker %d MB, %d scans", got, scans)
	}
	// A kept process is gone: looked for again.
	_ = os.RemoveAll(filepath.Join(root, "21"))
	if got := docker(); got != 70 || scans != 3 {
		t.Fatalf("after containerd stopped: docker %d MB, %d scans", got, scans)
	}
	// A copy started (its shim is new): looked for again.
	fakeProc(t, root, "30", "containerd-shim", 10*1024)
	r.Driver = moreDocker{ownDocker{&fakeDockerLite{}}}
	r.Containers(context.Background())
	if got := docker(); got != 80 || scans != 4 {
		t.Fatalf("after a copy started: docker %d MB, %d scans", got, scans)
	}
	// The owner's own container (not counted as a copy) starts a shim: found
	// within five minutes.
	fakeProc(t, root, "31", "containerd-shim", 10*1024)
	now = now.Add(4 * time.Minute)
	if got := docker(); got != 80 || scans != 4 {
		t.Fatalf("within five minutes: docker %d MB, %d scans", got, scans)
	}
	now = now.Add(time.Minute)
	if got := docker(); got != 90 || scans != 5 {
		t.Fatalf("after five minutes: docker %d MB, %d scans", got, scans)
	}
	// A copy stopped: looked for again.
	r.Driver = ownDocker{&fakeDockerLite{}}
	r.Containers(context.Background())
	if docker(); scans != 6 {
		t.Fatalf("after a copy stopped: %d scans", scans)
	}
}

// Docker not running yet when the helper starts: looked for again at each
// sample until it is found.
func TestOwnUseFindsDockerStartedLater(t *testing.T) {
	root := t.TempDir()
	procRoot, procSelf = root, "7"
	t.Cleanup(func() { procRoot, procSelf = "/proc", "self" })
	fakeProc(t, root, "7", "stackstead-agen", 10*1024)
	r, err := NewReconciler(ownDocker{&fakeDockerLite{}}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range r.OwnUse(context.Background()) {
		if p.Name == "docker" {
			t.Fatalf("docker before it runs: %+v", p)
		}
	}
	fakeProc(t, root, "20", "dockerd", 80*1024)
	found := false
	for _, p := range r.OwnUse(context.Background()) {
		found = found || (p.Name == "docker" && p.MemBytes == 80<<20)
	}
	if !found {
		t.Fatal("dockerd started later is not found")
	}
}

// moreDocker has one more running copy than ownDocker.
type moreDocker struct{ ownDocker }

func (d moreDocker) List(ctx context.Context, p string) ([]proto.ContainerState, error) {
	l, err := d.ownDocker.List(ctx, p)
	return append(l, proto.ContainerState{Name: "ss-acme-worker-1", ServiceID: "worker", State: "running"}), err
}
