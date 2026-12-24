// Tests for the helper's desired state: healing, version changes, holds
// during deploys, image clean-up and scheduled jobs, against a fake Docker.
package agent_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeDocker is an in-memory Docker. It records the most copies of each
// service that ever ran at once.
type fakeDocker struct {
	mu         sync.Mutex
	containers map[string]*proto.ContainerState // by name
	maxRunning map[string]int
	calls      []string
	removed    []string // images removed
	execGate   chan struct{}
	execOut    string
	execCode   int
	execErr    error
	healthErr  error // returned by every Health call
	removeErr  error // returned by every Remove call, when set
	listening  []int
	stats      map[string]agent.ContainerStats // by name; Stats returns these
	said       map[string][]string             // by name; what Logs returns instead of one hello line
	volumes    map[string]map[string]string    // named volumes that exist, with their labels (#1902)
}

func newFakeDocker() *fakeDocker {
	return &fakeDocker{containers: map[string]*proto.ContainerState{}, maxRunning: map[string]int{}}
}

func (f *fakeDocker) note(s string) { f.calls = append(f.calls, s) }

func (f *fakeDocker) running(svc string) int {
	n := 0
	for _, c := range f.containers {
		if c.ServiceID == svc && c.State == "running" {
			n++
		}
	}
	return n
}

func (f *fakeDocker) Pull(_ context.Context, image string, _ *proto.RegistryAuth) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("pull " + image)
	return nil
}
func (f *fakeDocker) EnsureNetwork(_ context.Context, name string, _ map[string]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("network " + name)
	return nil
}

// EnsureVolume behaves as the real driver: a missing volume is made labelled,
// one Stackstead did not label is refused.
func (f *fakeDocker) EnsureVolume(_ context.Context, name string, labels map[string]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("volume " + name)
	if have, ok := f.volumes[name]; ok {
		if have[docker.LabelManaged] != "true" {
			return fmt.Errorf("volume %s: %w", name, docker.ErrNotManaged)
		}
		return nil
	}
	if f.volumes == nil {
		f.volumes = map[string]map[string]string{}
	}
	l := map[string]string{docker.LabelManaged: "true"}
	for k, v := range labels {
		l[k] = v
	}
	f.volumes[name] = l
	return nil
}
func (f *fakeDocker) Start(_ context.Context, s proto.DesiredService, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.containers[name]; ok {
		return "", fmt.Errorf("name %s in use", name)
	}
	f.note("start " + name)
	f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, Image: s.Image, State: "running", StartedAt: time.Now()}
	if n := f.running(s.ID); n > f.maxRunning[s.ID] {
		f.maxRunning[s.ID] = n
	}
	return name, nil
}
func (f *fakeDocker) Stop(_ context.Context, id string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("stop " + id)
	if c, ok := f.containers[id]; ok {
		c.State = "exited"
	}
	return nil
}
func (f *fakeDocker) Restart(_ context.Context, id string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("restart " + id)
	c, ok := f.containers[id]
	if !ok {
		return fmt.Errorf("no container %s", id)
	}
	c.State, c.StartedAt = "running", time.Now()
	return nil
}
func (f *fakeDocker) Remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("remove " + id)
	if f.removeErr != nil {
		return f.removeErr
	}
	delete(f.containers, id)
	return nil
}
func (f *fakeDocker) List(_ context.Context, serviceID string) ([]proto.ContainerState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []proto.ContainerState
	for _, c := range f.containers {
		if serviceID == "" || c.ServiceID == serviceID {
			out = append(out, *c)
		}
	}
	slices.SortFunc(out, func(a, b proto.ContainerState) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}
func (f *fakeDocker) Exec(ctx context.Context, image string, s proto.DesiredService, cmd []string, timeout time.Duration) (string, int, error) {
	f.mu.Lock()
	f.note("exec " + s.ID)
	// Docker makes a named volume a container mounts but does not have yet,
	// with no labels (#1902).
	for _, m := range s.Volumes {
		if _, ok := f.volumes[m.Volume]; !ok {
			if f.volumes == nil {
				f.volumes = map[string]map[string]string{}
			}
			f.volumes[m.Volume] = map[string]string{}
		}
	}
	gate := f.execGate
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-time.After(timeout):
			return "partial", -1, errors.New("the command did not finish within " + timeout.String())
		case <-ctx.Done():
			return "", -1, ctx.Err()
		}
	}
	return f.execOut, f.execCode, f.execErr
}
func (f *fakeDocker) RemoveImage(_ context.Context, image string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, image)
	return nil
}
func (f *fakeDocker) Usage(context.Context, string) (float64, int64, error) {
	return 1.5, 64 << 20, nil
}

func (f *fakeDocker) Stats(_ context.Context, id string) (agent.ContainerStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stats[id], nil
}

func (f *fakeDocker) Health(_ context.Context, id string, _ proto.HealthCheck, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("health " + id)
	return f.healthErr
}

func (f *fakeDocker) Listening(context.Context, string) ([]int, error) { return f.listening, nil }

func (f *fakeDocker) Address(context.Context, string) (string, error) { return "127.0.0.1", nil }

func (f *fakeDocker) Logs(ctx context.Context, id string, _ time.Time, follow bool) (<-chan proto.LogLine, error) {
	f.mu.Lock()
	said := f.said[id]
	f.mu.Unlock()
	ch := make(chan proto.LogLine, 4+len(said))
	if said == nil {
		ch <- proto.LogLine{At: time.Now(), Stream: "stdout", Text: "hello from " + id, Container: id}
	}
	for _, t := range said {
		ch <- proto.LogLine{At: time.Now(), Stream: "stdout", Text: t, Container: id}
	}
	if !follow {
		close(ch)
		return ch, nil
	}
	go func() { <-ctx.Done(); close(ch) }()
	return ch, nil
}

func (f *fakeDocker) names(svc string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for n, c := range f.containers {
		if c.ServiceID == svc && c.State == "running" {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func (f *fakeDocker) countCalls(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func svc(id, image string, replicas int) proto.DesiredService {
	return proto.DesiredService{ID: id, Name: id, Image: image, Network: "ss-env-1", Replicas: replicas, StopGrace: time.Second}
}

func desired(rev int64, svcs ...proto.DesiredService) proto.Desired {
	return proto.Desired{Revision: rev, Networks: []proto.Network{{Name: "ss-env-1"}}, Services: svcs}
}

func newReconciler(t *testing.T, f *fakeDocker, dir string) *agent.Reconciler {
	t.Helper()
	r, err := agent.NewReconciler(f, dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestReconcile_StartsMissingAndRemovesUnwanted(t *testing.T) {
	f := newFakeDocker()
	gone := svc("bbbbbbbb-0000", "old:v1", 1)
	f.containers[proto.ContainerName(gone, 1)] = &proto.ContainerState{Name: proto.ContainerName(gone, 1), ServiceID: gone.ID, State: "running"}
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 2)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	want := []string{proto.ContainerName(web, 1), proto.ContainerName(web, 2)}
	if got := f.names(web.ID); !slices.Equal(got, want) {
		t.Fatalf("web copies = %v, want %v", got, want)
	}
	if got := f.names(gone.ID); len(got) != 0 || f.countCalls("remove "+proto.ContainerName(gone, 1)) != 1 {
		t.Fatalf("removed service still has copies %v (calls %v)", got, f.calls)
	}
	if f.countCalls("network ss-env-1") == 0 {
		t.Fatal("the environment network was not made")
	}
}

func TestReconcile_RestartsCrashedContainers(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 2)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.containers[proto.ContainerName(web, 2)].State = "exited"
	f.mu.Unlock()
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.names(web.ID); len(got) != 2 {
		t.Fatalf("after healing, running copies = %v", got)
	}
}

func TestReconcile_SurvivesRestartFromSavedState(t *testing.T) {
	dir := t.TempDir()
	f := newFakeDocker()
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := newReconciler(t, f, dir).Apply(context.Background(), desired(3, web)); err != nil {
		t.Fatal(err)
	}
	// The server rebooted and its containers are gone; the brain is unreachable.
	f2 := newFakeDocker()
	r2 := newReconciler(t, f2, dir)
	if r2.Revision() != 3 {
		t.Fatalf("saved revision = %d, want 3", r2.Revision())
	}
	if err := r2.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f2.names(web.ID); len(got) != 1 {
		t.Fatalf("after restart, copies = %v", got)
	}
}

func TestReconcile_SameRevisionIsNoOp(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(ctx, desired(5, web)); err != nil {
		t.Fatal(err)
	}
	starts := f.countCalls("start ")
	if err := r.Apply(ctx, desired(5, web)); err != nil {
		t.Fatal(err)
	}
	// An older revision arriving late is ignored, not applied.
	if err := r.Apply(ctx, desired(4, svc("aaaaaaaa-0000", "web:v0", 1))); err != nil {
		t.Fatal(err)
	}
	if got := f.countCalls("start "); got != starts || r.Revision() != 5 {
		t.Fatalf("starts %d -> %d, revision %d", starts, got, r.Revision())
	}
}

func TestReconcile_NewVersionReplacesOldAfterStarting(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	v1 := svc("aaaaaaaa-0000", "web:v1", 2)
	v2 := svc("aaaaaaaa-0000", "web:v2", 2)
	_ = r.Apply(ctx, desired(1, v1))
	if err := r.Apply(ctx, desired(2, v2)); err != nil {
		t.Fatal(err)
	}
	want := []string{proto.ContainerName(v2, 1), proto.ContainerName(v2, 2)}
	if got := f.names(v1.ID); !slices.Equal(got, want) {
		t.Fatalf("copies = %v, want %v", got, want)
	}
	// The old copies were stopped only after the new ones started.
	if f.maxRunning[v1.ID] != 4 {
		t.Fatalf("most copies at once = %d, want 4 (overlap)", f.maxRunning[v1.ID])
	}
}

func TestReconcile_OneCopyAtATimeNeverRunsTwo(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	v1 := svc("aaaaaaaa-0000", "sqlite-app:v1", 2) // asks for 2, gets 1
	v1.OneCopyAtATime = true
	v2 := v1
	v2.Image = "sqlite-app:v2"
	_ = r.Apply(ctx, desired(1, v1))
	_ = r.Apply(ctx, desired(2, v2))
	_ = r.Heal(ctx)
	if got := f.names(v1.ID); !slices.Equal(got, []string{proto.ContainerName(v2, 1)}) {
		t.Fatalf("copies = %v", got)
	}
	if f.maxRunning[v1.ID] != 1 {
		t.Fatalf("most copies at once = %d, want 1", f.maxRunning[v1.ID])
	}
}

func TestReconcile_LeavesHeldServiceAlone(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	now := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return now }
	ctx := context.Background()
	v1 := svc("aaaaaaaa-0000", "web:v1", 1)
	_ = r.Apply(ctx, desired(1, v1))
	// A deploy started a copy of the next version before the switch.
	v2 := svc("aaaaaaaa-0000", "web:v2", 1)
	r.Hold(v2, time.Minute)
	if _, err := f.Start(ctx, v2, proto.ContainerName(v2, 1)); err != nil {
		t.Fatal(err)
	}
	_ = r.Heal(ctx)
	if got := f.names(v1.ID); len(got) != 2 {
		t.Fatalf("held service was changed: %v", got)
	}
	// The control server never switched (it died mid-deploy): when the hold
	// ends, the unfinished copy goes and the current version keeps serving.
	now = now.Add(2 * time.Minute)
	_ = r.Heal(ctx)
	if got := f.names(v1.ID); !slices.Equal(got, []string{proto.ContainerName(v1, 1)}) {
		t.Fatalf("after the hold, copies = %v", got)
	}
}

func TestReconcile_KeepsRollbackImages(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	for i, img := range []string{"web:v1", "web:v2", "web:v3"} {
		_ = r.Apply(ctx, desired(int64(i+1), svc("aaaaaaaa-0000", img, 1)))
	}
	d := desired(4, svc("aaaaaaaa-0000", "web:v3", 1))
	d.KeepImages = []string{"web:v2"}
	_ = r.Apply(ctx, d)
	if err := r.CollectImages(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.removed, []string{"web:v1"}) {
		t.Fatalf("removed images = %v, want only web:v1", f.removed)
	}
}

// hasImageDocker is a fake Docker that already has some images.
type hasImageDocker struct {
	*fakeDocker
	had map[string]bool
}

func (f hasImageDocker) HasImage(_ context.Context, ref string) bool { return f.had[ref] }

// #586: an image that was on the server before Stackstead first pulled it
// is other software's, and the clean-up leaves it.
func TestReconcile_LeavesOtherSoftwaresImages(t *testing.T) {
	f := newFakeDocker()
	d := hasImageDocker{fakeDocker: f, had: map[string]bool{"postgres:16": true}}
	dir := t.TempDir()
	r, err := agent.NewReconciler(d, dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for i, img := range []string{"postgres:16", "web:v1"} {
		s := svc("aaaaaaaa-000"+strconv.Itoa(i), img, 1)
		if res := r.RunJob(ctx, proto.Job{ID: "p" + strconv.Itoa(i), Kind: proto.JobPull, Service: s}); !res.OK {
			t.Fatal(res.Message)
		}
		_ = r.Apply(ctx, desired(int64(i+1), s))
	}
	_ = r.Apply(ctx, desired(3, svc("aaaaaaaa-0009", "web:v2", 1)))
	// A helper restart keeps what it learned.
	if r, err = agent.NewReconciler(d, dir); err != nil {
		t.Fatal(err)
	}
	if err := r.CollectImages(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.removed, []string{"web:v1"}) {
		t.Fatalf("removed images = %v, want only web:v1", f.removed)
	}
}

// #2192: an app stopped whole ends its parts before its database.
func TestReconcile_StopsAnAppsDatabaseLast(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	data, web, worker := svc("aaaaaaaa-0001", "postgres:18", 1), svc("bbbbbbbb-0002", "web:v1", 1), svc("cccccccc-0003", "worker:v1", 1)
	data.ManagedDatabase = true
	if err := r.Apply(ctx, desired(1, data, web, worker)); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if err := r.Apply(ctx, desired(2)); err != nil {
		t.Fatal(err)
	}
	var stops []string
	for _, c := range f.calls {
		if name, ok := strings.CutPrefix(c, "stop "); ok {
			stops = append(stops, name)
		}
	}
	if len(stops) != 3 || !strings.Contains(stops[2], "aaaa") {
		t.Fatalf("stopped in the order %v, want the database last", stops)
	}
}

func TestSchedule_SkipsWhilePreviousRuns(t *testing.T) {
	f := newFakeDocker()
	f.execGate = make(chan struct{})
	f.execOut = "done"
	r := newReconciler(t, f, t.TempDir())
	now := time.Date(2026, 11, 6, 3, 0, 30, 0, time.UTC)
	var mu sync.Mutex
	r.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	setNow := func(t time.Time) { mu.Lock(); now = t; mu.Unlock() }
	ctx := context.Background()
	job := svc("cccccccc-0000", "app:v1", 1)
	job.Schedule = "* * * * *"
	job.Command = []string{"php", "artisan", "schedule:run"}
	_ = r.Apply(ctx, desired(1, job))
	if got := f.names(job.ID); len(got) != 0 {
		t.Fatalf("a scheduled job is kept running: %v", got)
	}
	setNow(now.Add(time.Minute)) // 03:01:30, the 03:01 run is due
	r.RunDue(ctx)
	waitUntil(t, func() bool { return f.countCalls("exec "+job.ID) == 1 })
	setNow(now.Add(time.Minute)) // 03:02:30, still running
	r.RunDue(ctx)
	close(f.execGate)
	waitUntil(t, func() bool { return len(r.PendingRuns()) == 2 })
	runs := r.PendingRuns()
	if runs[0].Outcome != proto.RunSkipped || !strings.Contains(runs[0].Output, "previous run is still going") {
		t.Fatalf("first report = %+v, want a skipped run", runs[0])
	}
	if runs[1].Outcome != proto.RunSucceeded || runs[1].Output != "done" || runs[1].ServiceID != job.ID {
		t.Fatalf("second report = %+v", runs[1])
	}
	if f.countCalls("exec "+job.ID) != 1 {
		t.Fatal("a second run started while the first was going")
	}
}

func TestSchedule_RunsQueuedWhileOffline(t *testing.T) {
	dir := t.TempDir()
	f := newFakeDocker()
	f.execCode = 2
	r := newReconciler(t, f, dir)
	now := time.Date(2026, 11, 6, 3, 0, 30, 0, time.UTC)
	r.Now = func() time.Time { return now }
	ctx := context.Background()
	job := svc("cccccccc-0000", "app:v1", 1)
	job.Schedule = "* * * * *"
	_ = r.Apply(ctx, desired(1, job))
	now = now.Add(time.Minute)
	r.RunDue(ctx)
	waitUntil(t, func() bool { return len(r.PendingRuns()) == 1 })
	// The helper restarts before it could report the run: the run is still there.
	r2 := newReconciler(t, f, dir)
	runs := r2.PendingRuns()
	if len(runs) != 1 || runs[0].Outcome != proto.RunFailed || runs[0].ExitCode != 2 {
		t.Fatalf("runs after restart = %+v", runs)
	}
	if err := r2.AckRuns(1); err != nil {
		t.Fatal(err)
	}
	if len(newReconciler(t, f, dir).PendingRuns()) != 0 {
		t.Fatal("acknowledged runs came back")
	}
}

func TestReconcile_ActualReportsWhatRuns(t *testing.T) {
	f := newFakeDocker()
	f.listening = []int{80}
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	_ = r.Apply(context.Background(), desired(9, web))
	a := r.Actual(context.Background())
	if a.Revision != 9 || len(a.Services) != 1 || len(a.Services[0].Containers) != 1 {
		t.Fatalf("Actual = %+v", a)
	}
	if c := a.Services[0].Containers[0]; c.MemoryBytes != 64<<20 || c.CPUPercent != 1.5 {
		t.Fatalf("usage missing: %+v", c)
	}
	// The ports it really listens on (issue 454).
	if c := a.Services[0].Containers[0]; len(c.ListensOn) != 1 || c.ListensOn[0] != 80 {
		t.Fatalf("listening ports missing: %+v", c)
	}
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within 5 s")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The proxy container is managed by the proxy, not by the desired services:
// healing must never stop it.
func TestReconcile_LeavesProxyAlone(t *testing.T) {
	f := newFakeDocker()
	f.containers[agent.ProxyServiceID] = &proto.ContainerState{Name: agent.ProxyServiceID, ServiceID: agent.ProxyServiceID, State: "running"}
	r := newReconciler(t, f, t.TempDir())
	if err := r.Apply(context.Background(), desired(1, svc("aaaaaaaa-0000", "web:v1", 1))); err != nil {
		t.Fatal(err)
	}
	if f.countCalls("stop "+agent.ProxyServiceID) != 0 || f.countCalls("remove "+agent.ProxyServiceID) != 0 {
		t.Fatalf("healing touched the proxy: %v", f.calls)
	}
	for _, s := range r.Actual(context.Background()).Services {
		if s.ID == agent.ProxyServiceID {
			t.Fatal("the proxy is reported as an unwanted service")
		}
	}
}

// Schedules are read in UTC whatever the server's own time zone, as the
// dashboard shows them and the control server judges missed runs.
func TestSchedule_ReadInUTC(t *testing.T) {
	f := newFakeDocker()
	f.execOut = "done"
	r := newReconciler(t, f, t.TempDir())
	berlin := time.FixedZone("CET", 3600)
	now := time.Date(2026, 11, 6, 0, 59, 30, 0, time.UTC).In(berlin)
	var mu sync.Mutex
	r.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	ctx := context.Background()
	job := svc("cccccccc-0000", "app:v1", 1)
	job.Schedule = "0 1 * * *" // 01:00 UTC, 02:00 on the server's clock
	job.Command = []string{"true"}
	_ = r.Apply(ctx, desired(1, job))
	mu.Lock()
	now = now.Add(time.Minute) // 01:00:30 UTC
	mu.Unlock()
	r.RunDue(ctx)
	waitUntil(t, func() bool { return f.countCalls("exec "+job.ID) == 1 })
	// The command ran; the run is recorded (and its file saved into the state
	// directory) only after that. Wait for the record, or the directory can be
	// removed while that save is still writing into it.
	waitUntil(t, func() bool { return len(r.PendingRuns()) == 1 })
}

// restartProxy is a web proxy that counts restarts and loads.
type restartProxy struct {
	restarts, applies int
	last              proto.ProxyConfig
}

func (p *restartProxy) Apply(_ context.Context, c proto.ProxyConfig) error {
	p.applies++
	p.last = c
	return nil
}

func (p *restartProxy) Restart(context.Context) error {
	p.restarts++
	return nil
}

// Restart it (issue 455): the proxy is restarted and loads the routes the
// server has now.
func TestJobProxyRestartRestartsAndReloads(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	p := &restartProxy{}
	r.Proxy = p
	d := desired(1)
	d.Proxy = proto.ProxyConfig{Routes: []proto.Route{{Hosts: []string{"a.example.com"}, Upstreams: []string{"127.0.0.1:3000"}}}}
	if err := r.Apply(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	before := p.applies
	res := r.RunJob(context.Background(), proto.Job{ID: "j", Kind: proto.JobProxyRestart, Timeout: time.Minute})
	if !res.OK || p.restarts != 1 || p.applies != before+1 || len(p.last.Routes) != 1 {
		t.Fatalf("result %+v, restarts %d, applies %d", res, p.restarts, p.applies-before)
	}
}

func TestJobProxyRestartWithoutRoutesSaysSo(t *testing.T) {
	r := newReconciler(t, newFakeDocker(), t.TempDir())
	p := &restartProxy{}
	r.Proxy = p
	res := r.RunJob(context.Background(), proto.Job{ID: "j", Kind: proto.JobProxyRestart, Timeout: time.Minute})
	if res.OK || p.restarts != 0 || !strings.Contains(res.Message, "not needed") {
		t.Fatalf("result %+v", res)
	}
}

// A schedule whose date never comes (30 February) is never due: its next
// time is no time at all, which must not read as "already past".
func TestSchedule_ADateThatNeverComesNeverRuns(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	now := time.Date(2026, 11, 6, 0, 59, 30, 0, time.UTC)
	var mu sync.Mutex
	r.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	ctx := context.Background()
	job := svc("dddddddd-0000", "app:v1", 1)
	job.Schedule = "0 0 30 2 *"
	job.Command = []string{"true"}
	_ = r.Apply(ctx, desired(1, job))
	for range 5 {
		mu.Lock()
		now = now.Add(time.Second)
		mu.Unlock()
		r.RunDue(ctx)
	}
	time.Sleep(100 * time.Millisecond)
	if n := f.countCalls("exec " + job.ID); n != 0 || len(r.PendingRuns()) != 0 {
		t.Fatalf("a schedule that never comes ran %d times, with %d runs recorded", n, len(r.PendingRuns()))
	}
}

// #1902: a scheduled run can be the first to touch the app's volumes, so it
// makes them, labelled, before its container is made.
func TestSchedule_RunMakesTheVolumesFirst(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	now := time.Date(2026, 11, 6, 3, 0, 30, 0, time.UTC)
	r.Now = func() time.Time { return now }
	ctx := context.Background()
	job := svc("cccccccc-0000", "app:v1", 1)
	job.Schedule = "* * * * *"
	job.Command = []string{"php", "artisan", "schedule:run"}
	job.Volumes = []proto.Mount{{Volume: "ss-vol-aaaa-uploads", Path: "/app/uploads"}}
	_ = r.Apply(ctx, desired(1, job))
	now = now.Add(time.Minute)
	r.RunDue(ctx)
	waitUntil(t, func() bool { return len(r.PendingRuns()) == 1 })
	f.mu.Lock()
	got := f.volumes["ss-vol-aaaa-uploads"]
	f.mu.Unlock()
	if got["stackstead.managed"] != "true" {
		t.Fatalf("volume labels = %v, want it made labelled before the run", got)
	}
}
