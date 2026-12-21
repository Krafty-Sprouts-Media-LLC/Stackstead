// Tests for the builder: the BuildKit container that holds a server's build
// limits, the slots builds take turns in, the free-space check, the message
// for a build that ran out of memory, and the build cache's clean-ups.
package agent_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const gib = int64(1) << 30

// fakeBuilderDocker is fakeDocker plus what only the builder needs.
type fakeBuilderDocker struct {
	*fakeDocker
	specs []proto.DesiredService // every builder container started, in order
	oom   bool                   // Docker says the builder ran out of memory

	imu    sync.Mutex
	images map[string]string // tag -> image ID
}

func (f *fakeBuilderDocker) LoadImage(context.Context, io.Reader) error { return nil }

// RemoveVolume removes a volume, as the driver does: one already gone is done (#2057).
func (f *fakeBuilderDocker) RemoveVolume(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.volumes, name)
	return nil
}

func (f *fakeBuilderDocker) hasVolume(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.volumes[name]
	return ok
}

func (f *fakeBuilderDocker) ImageID(_ context.Context, ref string) (string, error) {
	f.imu.Lock()
	defer f.imu.Unlock()
	id, ok := f.images[ref]
	if !ok {
		return "", errors.New("no such image: " + ref)
	}
	return id, nil
}

func (f *fakeBuilderDocker) SaveImage(_ context.Context, ref string) (io.ReadCloser, error) {
	return nil, errors.New("no such image: " + ref)
}

func (f *fakeBuilderDocker) TagImage(context.Context, string, string) error { return nil }

func (f *fakeBuilderDocker) PushImage(context.Context, string, string, proto.RegistryAuth) error {
	return nil
}

func (f *fakeBuilderDocker) LayerChains(context.Context) ([]string, error) { return nil, nil }

func (f *fakeBuilderDocker) addImage(tag, id string) {
	f.imu.Lock()
	defer f.imu.Unlock()
	if f.images == nil {
		f.images = map[string]string{}
	}
	f.images[tag] = id
}

func (f *fakeBuilderDocker) StartBuilder(_ context.Context, s proto.DesiredService, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.containers[name]; ok {
		return "", fmt.Errorf("name %s in use", name)
	}
	f.note("builder " + name)
	f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, Image: s.Image, State: "running", StartedAt: time.Now()}
	f.specs = append(f.specs, s)
	f.oom = false // a new container starts with a clean record
	return name, nil
}

func (f *fakeBuilderDocker) BuilderState(_ context.Context, name string) (proto.BuilderState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.containers[name]
	if !ok {
		return proto.BuilderState{}, nil
	}
	return proto.BuilderState{
		Exists: true, Running: c.State == "running", OutOfMemory: f.oom,
		Spec: f.specs[len(f.specs)-1].Labels[agent.LabelBuilderSpec],
	}, nil
}

func (f *fakeBuilderDocker) Dial(context.Context, string, []string) (net.Conn, error) {
	return nil, errors.New("there is no BuildKit in unit tests")
}

func (f *fakeBuilderDocker) started() []proto.DesiredService {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.specs)
}

func (f *fakeBuilderDocker) setOOM() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.oom = true
}

func (f *fakeBuilderDocker) exists(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.containers[name]
	return ok
}

// fakeKit is an in-memory build cache.
type fakeKit struct {
	mu     sync.Mutex
	used   int64
	prunes []time.Duration // the age each clean-up asked for, in order
}

func (k *fakeKit) Used(context.Context) (int64, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.used, nil
}

func (k *fakeKit) Prune(_ context.Context, olderThan time.Duration) (int64, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.prunes = append(k.prunes, olderThan)
	freed := k.used
	if olderThan > 0 {
		freed = k.used / 4 // only the old part goes
	}
	k.used -= freed
	return freed, nil
}

func (k *fakeKit) Close() error { return nil }

func (k *fakeKit) pruned() []time.Duration {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.prunes)
}

// ownersLimits is what a 16 CPU, 32 GiB, 320 GiB server gets by default.
var ownersLimits = proto.BuildLimits{CPU: 8, MemoryBytes: 12 * gib, CacheBytes: 32 * gib, Slots: 3}

func newBuilder(limits proto.BuildLimits) (*agent.Builder, *fakeBuilderDocker, *fakeKit) {
	d := &fakeBuilderDocker{fakeDocker: newFakeDocker()}
	k := &fakeKit{used: 31 * gib}
	b := &agent.Builder{
		Driver: d, Limits: limits, Server: "edge-01",
		Disk: func() (int64, int64, error) { return 200 * gib, 320 * gib, nil },
		Kit:  func(context.Context) (agent.Kit, error) { return k, nil },
	}
	return b, d, k
}

// never fails the test if done closes within a short while.
func never(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
		t.Fatalf("%s, and it must wait", what)
	case <-time.After(150 * time.Millisecond):
	}
}

func soon(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not happen within 5 s", what)
	}
}

func TestBuilder_StartsTheContainerWithItsLimits(t *testing.T) {
	b, d, _ := newBuilder(ownersLimits)
	ctx := context.Background()
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	got := d.started()
	if len(got) != 1 {
		t.Fatalf("builder containers started = %d, want 1", len(got))
	}
	s := got[0]
	if s.ID != agent.BuilderName || s.Image != agent.BuildkitImage {
		t.Fatalf("builder = %s from %s, want %s from %s", s.ID, s.Image, agent.BuilderName, agent.BuildkitImage)
	}
	if s.CPU != 8 || s.MemoryBytes != 12*gib {
		t.Fatalf("limits on the container = %v CPUs, %d bytes; want 8 and 12 GiB", s.CPU, s.MemoryBytes)
	}
	if len(s.Volumes) != 1 || s.Volumes[0].Volume != "stackstead-buildkit" || s.Volumes[0].Path != "/var/lib/buildkit" {
		t.Fatalf("volumes = %+v, want stackstead-buildkit for BuildKit's state", s.Volumes)
	}
	if len(s.Files) != 1 || s.Files[0].Path != "/etc/buildkit/buildkitd.toml" || !strings.Contains(string(s.Files[0].Content), `maxUsedSpace = "34359738368"`) {
		t.Fatalf("files = %+v, want buildkitd.toml with the cache cap", s.Files)
	}
	if d.countCalls("volume stackstead-buildkit") != 1 {
		t.Fatalf("calls = %v, want the state volume made first", d.calls)
	}
	// Asking again changes nothing.
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(d.started()); n != 1 {
		t.Fatalf("after a second Ensure, containers started = %d, want still 1", n)
	}
}

func TestBuilder_RecreatedOnlyWhenIdle(t *testing.T) {
	b, d, _ := newBuilder(ownersLimits)
	ctx := context.Background()
	release, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// More memory, while a build runs: the running build keeps its builder.
	more := ownersLimits
	more.MemoryBytes = 16 * gib
	b.Set(&more, "edge-01")
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := b.Ensure(ctx); err != nil {
			t.Error(err)
		}
	}()
	never(t, "the builder was recreated while a build ran", done)
	if n := len(d.started()); n != 1 {
		t.Fatalf("containers started while a build runs = %d, want 1", n)
	}
	if d.countCalls("remove "+agent.BuilderName) != 0 {
		t.Fatal("the builder was removed while a build ran")
	}

	release()
	soon(t, "the recreate after the build finished", done)
	got := d.started()
	if len(got) != 2 || got[1].MemoryBytes != 16*gib {
		t.Fatalf("after the build finished: %d containers, want a second one with 16 GiB", len(got))
	}
	if d.countCalls("remove "+agent.BuilderName) != 1 {
		t.Fatalf("calls = %v, want the old builder removed once", d.calls)
	}

	// The number of slots is the helper's own business: no new container.
	fewer := more
	fewer.Slots = 1
	b.Set(&fewer, "edge-01")
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(d.started()); n != 2 {
		t.Fatalf("after changing only the slots, containers started = %d, want still 2", n)
	}
}

func TestBuilder_SlotsLimitConcurrency(t *testing.T) {
	limits := ownersLimits
	limits.Slots = 2
	b, _, _ := newBuilder(limits)
	ctx := context.Background()

	var mu sync.Mutex
	now, most := 0, 0
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := b.Slot(ctx)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			now++
			most = max(most, now)
			mu.Unlock()
			time.Sleep(30 * time.Millisecond)
			mu.Lock()
			now--
			mu.Unlock()
			release()
		}()
	}
	wg.Wait()
	if most != 2 {
		t.Fatalf("most builds at once = %d, want 2", most)
	}

	// A build that waits for a slot gives up when it is cancelled.
	r1, _ := b.Slot(ctx)
	r2, _ := b.Slot(ctx)
	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, err := b.Slot(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting build after its deadline: err = %v, want deadline exceeded", err)
	}
	r1()
	r1() // releasing twice gives back one slot, not two
	r3, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	short2, cancel2 := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel2()
	if _, err := b.Slot(short2); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a third build got in after a double release: err = %v", err)
	}
	r2()
	r3()
}

// A server that has no build limits yet does not build, and says so.
func TestBuilder_NoLimitsNoBuilds(t *testing.T) {
	b, d, _ := newBuilder(ownersLimits)
	ctx := context.Background()
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	b.Set(nil, "edge-01")
	_, err := b.Slot(ctx)
	if err == nil || !strings.Contains(err.Error(), "edge-01 is not set up for builds yet") {
		t.Fatalf("err = %v, want a message that edge-01 is not set up for builds yet", err)
	}
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if d.exists(agent.BuilderName) {
		t.Fatal("the builder container is still there on a server that does not build")
	}
}

// A server where builds are turned off has no builder and refuses a build
// with a sentence that says where to build instead, not "not set up yet"
// (#780).
func TestBuilder_BuildsOffSaysSoAndRemovesTheBuilder(t *testing.T) {
	b, d, _ := newBuilder(ownersLimits)
	ctx := context.Background()
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if !d.exists(agent.BuilderName) {
		t.Fatal("no builder while builds are on")
	}
	if !d.hasVolume("stackstead-buildkit") {
		t.Fatal("no build cache volume while builds are on")
	}
	b.Set(nil, "edge-01")
	b.SetOff(true)
	_, err := b.Slot(ctx)
	if err == nil || !strings.Contains(err.Error(), "edge-01 does not build images") ||
		!strings.Contains(err.Error(), "GitHub Actions or on another server") || strings.Contains(err.Error(), "not set up") {
		t.Fatalf("err = %v, want edge-01 does not build images, and where to build instead", err)
	}
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if d.exists(agent.BuilderName) {
		t.Fatal("the builder container is still there where builds are off")
	}
	// Its cache goes with it: nothing builds from it while builds are off (#2057).
	if d.hasVolume("stackstead-buildkit") {
		t.Fatal("the build cache's volume is still there where builds are off")
	}
	// Turned on again with its limits, it builds.
	b.SetOff(false)
	b.Set(&ownersLimits, "edge-01")
	release, err := b.Slot(ctx)
	if err != nil {
		t.Fatalf("builds back on: %v", err)
	}
	release()
}

func TestBuilder_RefusesWhenDiskNearlyFull(t *testing.T) {
	limits := ownersLimits
	limits.Slots = 1
	b, _, _ := newBuilder(limits)
	ctx := context.Background()
	free, total := 14*gib/10, 320*gib
	b.Disk = func() (int64, int64, error) { return free, total, nil }

	want := "edge-01 has 1.4 GB free; builds need at least 2 GB. Clear the build cache from the server's page, or free space."
	if err := b.FreeSpaceOK(); err == nil || err.Error() != want {
		t.Fatalf("err = %v\nwant  %s", err, want)
	}
	// A build is refused before it starts, and does not keep its slot.
	if _, err := b.Slot(ctx); err == nil || err.Error() != want {
		t.Fatalf("Slot err = %v\nwant       %s", err, want)
	}
	free = 3 * gib
	release, err := b.Slot(ctx)
	if err != nil {
		t.Fatalf("with 3 GB free: %v", err)
	}
	release()

	// On a small disk the floor is 10% of it, not 2 GB.
	free, total = 14*gib/10, 10*gib
	if err := b.FreeSpaceOK(); err != nil {
		t.Fatalf("1.4 GB free of 10 GB: %v, want fine (the floor is 1 GB)", err)
	}
	free = gib / 2
	if err := b.FreeSpaceOK(); err == nil || !strings.Contains(err.Error(), "edge-01 has 0.5 GB free; builds need at least 1 GB.") {
		t.Fatalf("0.5 GB free of 10 GB: err = %v", err)
	}
	// A disk that cannot be measured does not stop builds.
	b.Disk = func() (int64, int64, error) { return 0, 0, errors.New("no such device") }
	if err := b.FreeSpaceOK(); err != nil {
		t.Fatalf("unreadable disk: %v, want no refusal", err)
	}
}

func TestBuilder_OutOfMemoryMessageNamesTheSetting(t *testing.T) {
	b, d, _ := newBuilder(ownersLimits)
	ctx := context.Background()

	// A build that fails for its own reasons keeps its own error.
	r0, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	own := errors.New("npm run build exited with code 1")
	if got := b.Explain(ctx, own); got != own {
		t.Fatalf("an ordinary failure became %v", got)
	}
	r0()

	r1, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	d.setOOM() // Docker killed a process in the builder for memory
	want := "The build ran out of memory (12 GB for builds on edge-01). Raise build memory in the server's settings, or build fewer images at once."
	for i := range 2 {
		got := b.Explain(ctx, errors.New("process did not complete successfully: exit code: 137"))
		if got == nil || got.Error() != want {
			t.Fatalf("build %d: err = %v\nwant %s", i+1, got, want)
		}
	}
	if strings.Contains(want, "—") {
		t.Fatal("the message has an em dash")
	}
	if b.Explain(ctx, nil) != nil {
		t.Fatal("a build that worked got an error")
	}

	// The next build gets a fresh builder, once the failed ones are done.
	next := make(chan struct{})
	go func() {
		defer close(next)
		r, err := b.Slot(ctx)
		if err != nil {
			t.Error(err)
			return
		}
		r()
	}()
	never(t, "the next build started in the builder that ran out of memory", next)
	r1()
	r2()
	soon(t, "the next build", next)
	if n := len(d.started()); n != 2 {
		t.Fatalf("builder containers started = %d, want 2 (a fresh one after running out of memory)", n)
	}
	if got := b.Explain(ctx, own); got != own {
		t.Fatalf("in the fresh builder an ordinary failure became %v", got)
	}
}

func TestBuilder_ClearCacheWaitsForRunningBuilds(t *testing.T) {
	b, d, k := newBuilder(ownersLimits)
	ctx := context.Background()
	release, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var freed int64
	cleared := make(chan struct{})
	go func() {
		defer close(cleared)
		var err error
		if freed, err = b.Clear(ctx); err != nil {
			t.Error(err)
		}
	}()
	never(t, "the cache was cleared while a build ran", cleared)
	if got := k.pruned(); len(got) != 0 {
		t.Fatalf("clean-ups while a build ran = %v, want none", got)
	}

	// A build that arrives while the clean-up waits goes after it.
	late := make(chan struct{})
	go func() {
		defer close(late)
		r, err := b.Slot(ctx)
		if err != nil {
			t.Error(err)
			return
		}
		if got := k.pruned(); len(got) != 1 {
			t.Errorf("the late build started before the clean-up: clean-ups = %v", got)
		}
		r()
	}()
	never(t, "a new build started ahead of the waiting clean-up", late)

	release()
	soon(t, "the clean-up", cleared)
	soon(t, "the late build", late)
	if freed != 31*gib {
		t.Fatalf("freed = %d, want 31 GiB", freed)
	}
	if got := k.pruned(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("clean-ups = %v, want one of every age", got)
	}
	// Only the build cache goes: no image is removed and the builder stays.
	d.mu.Lock()
	removed, calls := slices.Clone(d.removed), slices.Clone(d.calls)
	d.mu.Unlock()
	if len(removed) != 0 || slices.Contains(calls, "remove "+agent.BuilderName) {
		t.Fatalf("clearing the cache removed images %v or the builder (calls %v)", removed, calls)
	}
	if got := b.Used(ctx); got != 0 {
		t.Fatalf("cache in use after clearing = %d, want 0", got)
	}
}

func TestBuilder_ClearCacheJob(t *testing.T) {
	b, d, k := newBuilder(ownersLimits)
	rec := newReconciler(t, d.fakeDocker, t.TempDir())
	rec.Builder = b
	res := rec.RunJob(context.Background(), proto.Job{ID: "j1", Kind: proto.JobClearCache, Timeout: time.Minute})
	if !res.OK || res.FreedBytes != 31*gib {
		t.Fatalf("result = %+v, want OK with 31 GiB freed", res)
	}
	if got := k.pruned(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("clean-ups = %v, want one of every age", got)
	}

	// A helper that cannot build says so instead of failing oddly.
	rec.Builder = nil
	res = rec.RunJob(context.Background(), proto.Job{ID: "j2", Kind: proto.JobClearCache, Timeout: time.Minute})
	if res.OK || !strings.Contains(res.Message, "not set up for builds") {
		t.Fatalf("without a builder: %+v, want a plain refusal", res)
	}
}

// A retry asks whether an image built before is still on the server, and
// what its ID is, before using it instead of building it again.
func TestBuilder_ImageJobAnswersTheImageID(t *testing.T) {
	b, d, _ := newBuilder(ownersLimits)
	rec := newReconciler(t, d.fakeDocker, t.TempDir())
	rec.Builder = b
	d.addImage("stackstead/web:production-aaaaaaa-d0190cccc", "sha256:feed")
	res := rec.RunJob(context.Background(), proto.Job{ID: "j1", Kind: proto.JobImage, Service: proto.DesiredService{Image: "stackstead/web:production-aaaaaaa-d0190cccc"}, Timeout: time.Minute})
	if !res.OK || res.Digest != "sha256:feed" {
		t.Fatalf("result = %+v, want OK with sha256:feed", res)
	}
	res = rec.RunJob(context.Background(), proto.Job{ID: "j2", Kind: proto.JobImage, Service: proto.DesiredService{Image: "stackstead/web:gone"}, Timeout: time.Minute})
	if res.OK || res.Digest != "" {
		t.Fatalf("a missing image: %+v, want not OK", res)
	}
}

// Docker 27 and older: layers unused for 14 days go nightly at 04:00, once a
// night, and never while a build runs.
func TestBuilder_AgePruneNightlyOnOldDocker(t *testing.T) {
	ctx := context.Background()
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 11, day, hour, minute, 0, 0, time.Local) }

	b, _, k := newBuilder(ownersLimits)
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	b.Tick(ctx, at(9, 4, 0))
	time.Sleep(100 * time.Millisecond)
	if got := k.pruned(); len(got) != 0 {
		t.Fatalf("on a current Docker: clean-ups = %v, want none (the builder's own rules do it)", got)
	}

	b.OldDocker = true
	b.Tick(ctx, at(9, 3, 59))
	time.Sleep(100 * time.Millisecond)
	if got := k.pruned(); len(got) != 0 {
		t.Fatalf("at 03:59: clean-ups = %v, want none", got)
	}
	release, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b.Tick(ctx, at(9, 4, 0))
	b.Tick(ctx, at(9, 4, 0))
	b.Tick(ctx, at(9, 4, 1))
	time.Sleep(150 * time.Millisecond)
	if got := k.pruned(); len(got) != 0 {
		t.Fatalf("while a build runs: clean-ups = %v, want none", got)
	}
	release()
	waitUntil(t, func() bool { return len(k.pruned()) == 1 })
	b.Tick(ctx, at(9, 4, 30))
	time.Sleep(100 * time.Millisecond)
	if got := k.pruned(); len(got) != 1 || got[0] != 14*24*time.Hour {
		t.Fatalf("clean-ups that night = %v, want one for layers unused for 14 days", got)
	}
	b.Tick(ctx, at(10, 4, 0))
	waitUntil(t, func() bool { return len(k.pruned()) == 2 })
}

// The reconciler leaves the builder's container to the builder, tells it the
// limits the control server sent, and reports the size of the build cache.
func TestBuilder_ReconcilerLeavesItToTheBuilder(t *testing.T) {
	b, d, _ := newBuilder(proto.BuildLimits{})
	ctx := context.Background()
	rec := newReconciler(t, d.fakeDocker, t.TempDir())
	rec.Builder = b

	want := desired(1, svc("web", "app:1", 1))
	want.Builds = &ownersLimits
	want.ServerName = "edge-07"
	if err := rec.Apply(ctx, want); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return len(d.started()) == 1 })
	if got := d.started()[0]; got.MemoryBytes != 12*gib {
		t.Fatalf("builder memory = %d, want the 12 GiB the control server sent", got.MemoryBytes)
	}
	if err := rec.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	if !d.exists(agent.BuilderName) {
		t.Fatal("healing removed the builder")
	}
	a := rec.Actual(ctx)
	for _, s := range a.Services {
		if s.ID == agent.BuilderName {
			t.Fatalf("the builder is reported as a service: %+v", a.Services)
		}
	}
	waitUntil(t, func() bool { return rec.Actual(ctx).CacheUsedBytes == 31*gib })

	// Messages name the server the control server said this is.
	b.Disk = func() (int64, int64, error) { return gib, 320 * gib, nil }
	if err := b.FreeSpaceOK(); err == nil || !strings.HasPrefix(err.Error(), "edge-07 has 1 GB free") {
		t.Fatalf("err = %v, want it to name edge-07", err)
	}

	// A server that stops building loses its builder container.
	stop := desired(2, svc("web", "app:1", 1))
	if err := rec.Apply(ctx, stop); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return !d.exists(agent.BuilderName) })
}

func TestBuilder_OldDockerFromVersion(t *testing.T) {
	for version, want := range map[string]bool{
		"27.5.1": true, "26.1.4": true, "20.10.24+dfsg1": true,
		"28.0.0": false, "29.7.2": false, "29.0.0-rc.1": false,
		"": true, "dev": true, // unknown: the extra nightly clean-up does no harm
	} {
		if got := agent.OldDocker(version); got != want {
			t.Errorf("OldDocker(%q) = %v, want %v", version, got, want)
		}
	}
}

// The build cache is measured only after a build ended, never on a timer:
// a server that never builds never opens BuildKit, and one that built opens
// it once after the build (#889).
func TestBuilder_MeasuresOnlyAfterABuild(t *testing.T) {
	b, _, _ := newBuilder(ownersLimits)
	var mu sync.Mutex
	opens := 0
	k := &fakeKit{used: 5 * gib}
	b.Kit = func(context.Context) (agent.Kit, error) {
		mu.Lock()
		defer mu.Unlock()
		opens++
		return k, nil
	}
	count := func() int { mu.Lock(); defer mu.Unlock(); return opens }
	ctx := context.Background()
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	b.Used(ctx) // the first answer after the helper starts measures once
	time.Sleep(100 * time.Millisecond)
	start := count()
	for range 5 {
		b.Used(ctx)
		time.Sleep(30 * time.Millisecond)
	}
	if got := count(); got != start {
		t.Fatalf("measured %d times with no build, want none after the start", got-start)
	}
	release, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	release()
	for range 5 {
		b.Used(ctx)
		time.Sleep(30 * time.Millisecond)
	}
	if got := count(); got != start+1 {
		t.Fatalf("measured %d times after one build, want 1", got-start)
	}
}

// A helper that restarts with the builder already running reports the cache
// it finds, not 0 B until the next build (#929).
func TestBuilder_MeasuresOnceAfterTheHelperRestarts(t *testing.T) {
	b, d, k := newBuilder(ownersLimits)
	ctx := context.Background()
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	// A new helper process over the same, current builder.
	b2 := &agent.Builder{Driver: d, Limits: ownersLimits, Server: "edge-01", Disk: b.Disk,
		Kit: func(context.Context) (agent.Kit, error) { return k, nil }}
	if err := b2.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	b2.Used(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for b2.Used(ctx) != 31*gib {
		if time.Now().After(deadline) {
			t.Fatalf("cache in use after a restart = %d, want 31 GiB", b2.Used(ctx))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// gateKit measures through hooks, so a test decides what a measurement sees
// and when it finishes.
type gateKit struct {
	fakeKit
	opened  chan struct{} // a measurement began
	release chan struct{} // lets the first measurement go on
	err     error
}

func (k *gateKit) Used(ctx context.Context) (int64, error) {
	n, _ := k.fakeKit.Used(ctx) // read first: a late finish still reports what it saw
	if k.opened != nil {
		select {
		case k.opened <- struct{}{}:
			<-k.release // only the first one waits
		default:
		}
	}
	if k.err != nil {
		return 0, k.err
	}
	return n, nil
}

// A build that ends while a measurement runs makes that measurement out of
// date: its size is dropped, and the cache is measured again, so the size
// never stays at the one from before the build (#957).
func TestBuilder_AMeasurementOverlappingABuildIsNotKept(t *testing.T) {
	b, _, _ := newBuilder(ownersLimits)
	k := &gateKit{fakeKit: fakeKit{used: 5 * gib}}
	b.Kit = func(context.Context) (agent.Kit, error) { return k, nil }
	ctx := context.Background()
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	// A build ends: the cache will be measured on the next answer.
	release, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	release()
	k.opened, k.release = make(chan struct{}, 1), make(chan struct{})
	b.Used(ctx) // starts a measurement that reads 5 GiB and waits
	select {
	case <-k.opened:
	case <-time.After(3 * time.Second):
		t.Fatal("the measurement never began")
	}
	// While it waits, a build runs and grows the cache, then ends.
	r2, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	k.mu.Lock()
	k.used = 9 * gib
	k.mu.Unlock()
	r2()
	k.opened = nil
	close(k.release) // the old measurement ends with the old reading
	deadline := time.Now().Add(3 * time.Second)
	for b.Used(ctx) != 9*gib {
		if time.Now().After(deadline) {
			t.Fatalf("cache in use = %d, want 9 GiB: the size from before the build was kept", b.Used(ctx))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A measurement that fails is not tried again on every metrics tick: it
// waits out a back-off, so BuildKit is not reopened a minute after minute
// (#957).
func TestBuilder_AFailedMeasurementBacksOff(t *testing.T) {
	b, _, _ := newBuilder(ownersLimits)
	var mu sync.Mutex
	opens := 0
	k := &gateKit{fakeKit: fakeKit{used: 5 * gib}}
	b.Kit = func(context.Context) (agent.Kit, error) {
		mu.Lock()
		defer mu.Unlock()
		opens++
		return k, nil
	}
	b.MeasureBackoff = 300 * time.Millisecond
	count := func() int { mu.Lock(); defer mu.Unlock(); return opens }
	ctx := context.Background()
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	release, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	release()
	k.err = errors.New("buildkit is not answering")
	start := count()
	for range 8 {
		b.Used(ctx)
		time.Sleep(20 * time.Millisecond)
	}
	if got := count() - start; got != 1 {
		t.Fatalf("opened BuildKit %d times while it fails, want 1", got)
	}
	time.Sleep(400 * time.Millisecond)
	k.err = nil
	b.Used(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for b.Used(ctx) != 5*gib {
		if time.Now().After(deadline) {
			t.Fatal("never measured again after the back-off")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A build that ends clears the wait after a failed measurement: the cache
// changed, so it is measured at once, not after the 5 minutes (#1014).
func TestBuilder_ABuildThatEndsClearsTheBackOff(t *testing.T) {
	b, _, _ := newBuilder(ownersLimits)
	// Kits are swapped, never changed, so the background measurement and the
	// test share no field.
	var mu sync.Mutex
	var k agent.Kit = &gateKit{fakeKit: fakeKit{used: 5 * gib}}
	b.Kit = func(context.Context) (agent.Kit, error) {
		mu.Lock()
		defer mu.Unlock()
		return k, nil
	}
	use := func(next agent.Kit) { mu.Lock(); k = next; mu.Unlock() }
	b.MeasureBackoff = time.Hour
	ctx := context.Background()
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	release, err := b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	release()
	use(&gateKit{fakeKit: fakeKit{used: 5 * gib}, err: errors.New("buildkit is not answering")})
	b.Used(ctx)
	time.Sleep(100 * time.Millisecond)             // the failed measurement now holds measuring off for an hour
	use(&gateKit{fakeKit: fakeKit{used: 9 * gib}}) // what the cache holds after the next build
	release, err = b.Slot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	release()
	deadline := time.Now().Add(3 * time.Second)
	for b.Used(ctx) != 9*gib {
		if time.Now().After(deadline) {
			t.Fatal("a new size waited for the back-off after a build ended")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// #2057: a cache left from before builds were turned off (no builder, its
// volume still there) goes at the next Ensure, and Clear removes it too,
// rather than refusing because builds are off.
func TestBuilder_BuildsOffRemovesALeftCache(t *testing.T) {
	b, d, _ := newBuilder(ownersLimits)
	ctx := context.Background()
	b.Set(nil, "biokpo")
	b.SetOff(true)
	d.mu.Lock()
	if d.volumes == nil {
		d.volumes = map[string]map[string]string{}
	}
	d.volumes["stackstead-buildkit"] = map[string]string{"stackstead.managed": "true"}
	d.mu.Unlock()
	if _, err := b.Clear(ctx); err != nil {
		t.Fatalf("Clear with builds off: %v", err)
	}
	if d.hasVolume("stackstead-buildkit") {
		t.Fatal("Clear left the cache's volume")
	}
	d.mu.Lock()
	d.volumes["stackstead-buildkit"] = map[string]string{"stackstead.managed": "true"}
	d.mu.Unlock()
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if d.hasVolume("stackstead-buildkit") {
		t.Fatal("Ensure left the cache's volume where builds are off")
	}
	// Not set up yet (no limits, not turned off): the cache stays.
	b2, d2, _ := newBuilder(ownersLimits)
	b2.Set(nil, "biokpo")
	d2.mu.Lock()
	if d2.volumes == nil {
		d2.volumes = map[string]map[string]string{}
	}
	d2.volumes["stackstead-buildkit"] = map[string]string{"stackstead.managed": "true"}
	d2.mu.Unlock()
	if err := b2.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if !d2.hasVolume("stackstead-buildkit") {
		t.Fatal("a helper still waiting for its limits removed the cache")
	}
}
