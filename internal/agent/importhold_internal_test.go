package agent

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// holdDocker runs containers in memory, enough to heal.
type holdDocker struct {
	*fakeDockerLite
	mu      sync.Mutex
	running map[string]proto.ContainerState // by name
	started []string
	// listed, when set, is told of the next list of every container, which
	// then waits for gate: a heal paused after it copied the held list.
	listed chan struct{}
	gate   chan struct{}
}

func (d *holdDocker) ListAll(context.Context) ([]proto.ContainerState, error) {
	d.mu.Lock()
	if d.listed != nil {
		listed, gate := d.listed, d.gate
		d.listed = nil
		d.mu.Unlock()
		close(listed)
		<-gate
		d.mu.Lock()
	}
	defer d.mu.Unlock()
	var out []proto.ContainerState
	for _, c := range d.running {
		out = append(out, c)
	}
	return out, nil
}

func (d *holdDocker) List(ctx context.Context, service string) ([]proto.ContainerState, error) {
	if service == "" {
		return d.ListAll(ctx)
	}
	all, _ := d.snapshot()
	var out []proto.ContainerState
	for _, c := range all {
		if c.ServiceID == service {
			out = append(out, c)
		}
	}
	return out, nil
}

func (d *holdDocker) snapshot() ([]proto.ContainerState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []proto.ContainerState
	for _, c := range d.running {
		out = append(out, c)
	}
	return out, nil
}

func (d *holdDocker) Start(_ context.Context, s proto.DesiredService, name string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.running[name] = proto.ContainerState{Name: name, ServiceID: s.ID, Image: s.Image, State: "running"}
	d.started = append(d.started, name)
	return name, nil
}

func (d *holdDocker) Stop(_ context.Context, id string, _ time.Duration) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.running[id]
	c.State = "exited"
	d.running[id] = c
	return nil
}

func (d *holdDocker) Remove(_ context.Context, id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.running, id)
	return nil
}

func (d *holdDocker) HasImage(context.Context, string) bool { return true }

func (d *holdDocker) Logs(context.Context, string, time.Time, bool) (<-chan proto.LogLine, error) {
	ch := make(chan proto.LogLine)
	close(ch)
	return ch, nil
}

// A part held stopped after a conversion's copy (review of #1485, blocker 1)
// is not started by a heal, nor after the helper restarts; the desired
// state dropping it (the switch) ends the hold, and so does an undo's
// release, after which a heal starts it again.
func TestImportHoldKeepsTheOldPartStopped(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	d := &holdDocker{fakeDockerLite: &fakeDockerLite{}, running: map[string]proto.ContainerState{}}
	r, err := NewReconciler(d, dir)
	if err != nil {
		t.Fatal(err)
	}
	old := proto.DesiredService{ID: "old-db", Name: "shopdb", Image: "mariadb:11.4", Replicas: 1}
	web := proto.DesiredService{ID: "web", Name: "shop", Image: "wordpress:6", Replicas: 1}
	if err := r.Apply(ctx, proto.Desired{Revision: 1, Services: []proto.DesiredService{old, web}}); err != nil {
		t.Fatal(err)
	}
	name, err := r.runningContainer(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.holdImportStopped(old.ID); err != nil {
		t.Fatal(err)
	}
	_ = d.Stop(ctx, name, 0)
	_ = r.Heal(ctx)
	if _, err := r.runningContainer(ctx, old.ID); err == nil {
		t.Fatal("a heal started the held part")
	}
	// The helper restarts: the hold was saved.
	r2, err := NewReconciler(d, dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = r2.Heal(ctx)
	if _, err := r2.runningContainer(ctx, old.ID); err == nil || !r2.importHeldStopped(old.ID) {
		t.Fatal("the hold did not last a helper restart")
	}
	// An undo lets it run again.
	if err := r2.releaseImportHold(old.ID); err != nil {
		t.Fatal(err)
	}
	_ = r2.Heal(ctx)
	if _, err := r2.runningContainer(ctx, old.ID); err != nil {
		t.Fatal("not started again after the hold ended")
	}
	// The switch: the desired state drops the part, and the hold goes.
	if err := r2.holdImportStopped(old.ID); err != nil {
		t.Fatal(err)
	}
	if err := r2.Apply(ctx, proto.Desired{Revision: 2, Services: []proto.DesiredService{web}}); err != nil {
		t.Fatal(err)
	}
	if r2.importHeldStopped(old.ID) {
		t.Fatal("the hold outlived the part's removal from the desired state")
	}
}

// A heal that copied the held list before the import held the part (the
// periodic heal, or an Apply for another app's deploy) must not find the
// copy stopped and start a fresh, writable one (review of #1485, round 3):
// the hold and the stop wait for the heal to finish.
func TestImportStopWaitsForARunningHeal(t *testing.T) {
	ctx := context.Background()
	d := &holdDocker{fakeDockerLite: &fakeDockerLite{}, running: map[string]proto.ContainerState{}}
	r, err := NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := proto.DesiredService{ID: "old-db", Name: "shopdb", Image: "mariadb:11.4", Replicas: 1}
	if err := r.Apply(ctx, proto.Desired{Revision: 1, Services: []proto.DesiredService{old}}); err != nil {
		t.Fatal(err)
	}
	name, err := r.runningContainer(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	starts := len(d.started)

	d.mu.Lock()
	d.listed, d.gate = make(chan struct{}), make(chan struct{})
	listed, gate := d.listed, d.gate
	d.mu.Unlock()
	healed := make(chan struct{})
	go func() {
		defer close(healed)
		_ = r.Heal(ctx)
	}()
	<-listed // the heal has its held list, without the part
	stopped := make(chan string)
	go func() { stopped <- r.stopHeldForImport(ctx, old.ID, name, noLastCheck) }()
	select {
	case msg := <-stopped:
		t.Fatalf("the import stopped the part during a heal (%q)", msg)
	case <-time.After(200 * time.Millisecond):
	}
	close(gate)
	<-healed
	if msg := <-stopped; msg != "" {
		t.Fatal(msg)
	}
	_ = r.Heal(ctx)
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.started) != starts {
		t.Fatalf("a heal started a fresh copy of the held part: %v", d.started[starts:])
	}
	if c := d.running[name]; c.State != "exited" {
		t.Fatalf("the old copy is %q, want stopped", c.State)
	}
	if !r.importHeldStopped(old.ID) {
		t.Fatal("the part is not held")
	}
}

// noLastCheck is a last check that always passes.
func noLastCheck(context.Context) string { return "" }

// The last check runs with the hold on, just before the stop (review of PR
// 1523): when it fails, the old copy keeps running and the hold is let go,
// so the app keeps its database.
func TestImportStopRefusesAfterAFailedLastCheck(t *testing.T) {
	ctx := context.Background()
	d := &holdDocker{fakeDockerLite: &fakeDockerLite{}, running: map[string]proto.ContainerState{}}
	r, err := NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := proto.DesiredService{ID: "old-db", Name: "shopdb", Image: "mysql:8.4", Replicas: 1}
	if err := r.Apply(ctx, proto.Desired{Revision: 1, Services: []proto.DesiredService{old}}); err != nil {
		t.Fatal(err)
	}
	name, err := r.runningContainer(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	heldDuringCheck := false
	msg := r.stopHeldForImport(ctx, old.ID, name, func(context.Context) string {
		heldDuringCheck = r.importHeldStopped(old.ID)
		return "restarted"
	})
	if msg != "restarted" {
		t.Fatalf("got %q, want the last check's answer", msg)
	}
	if !heldDuringCheck {
		t.Fatal("the last check ran before the hold")
	}
	if r.importHeldStopped(old.ID) {
		t.Fatal("the hold outlived a failed last check")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if c := d.running[name]; c.State == "exited" {
		t.Fatal("the old copy was stopped after a failed last check")
	}
}

// releaseDocker is holdDocker with the import driver's other calls, which a
// release-only job never makes.
type releaseDocker struct{ *holdDocker }

func (releaseDocker) ExecIn(context.Context, string, []string, io.Reader, io.Writer) (string, error) {
	return "", errors.New("a release-only job ran a command")
}
func (releaseDocker) RunOnce(context.Context, docker.OneShot, io.Reader, io.Writer) (string, error) {
	return "", errors.New("a release-only job ran a one-shot")
}
func (releaseDocker) VolumeHolders(context.Context, string) ([]docker.VolumeHolder, error) {
	return nil, nil
}
func (releaseDocker) EnsureVolume(context.Context, string, map[string]string) error { return nil }
func (releaseDocker) RemoveVolume(context.Context, string) error                    { return nil }
func (releaseDocker) VolumeDir(context.Context, string) (string, error)             { return "", nil }

// #1574: a release-only job lets a held part run again with no root
// password and no command in its container: an owner made it writable.
func TestReleaseOnlyLetsTheHeldPartRun(t *testing.T) {
	ctx := context.Background()
	hd := &holdDocker{fakeDockerLite: &fakeDockerLite{}, running: map[string]proto.ContainerState{}}
	r, err := NewReconciler(releaseDocker{hd}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := proto.DesiredService{ID: "old-db", Name: "shopdb", Image: "mariadb:11.4", Replicas: 1}
	if err := r.Apply(ctx, proto.Desired{Revision: 1, Services: []proto.DesiredService{old}}); err != nil {
		t.Fatal(err)
	}
	name, err := r.runningContainer(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.holdImportStopped(old.ID); err != nil {
		t.Fatal(err)
	}
	_ = hd.Stop(ctx, name, 0)
	res := r.mysqlImport(ctx, proto.Job{ID: "j", Kind: proto.JobMySQLImport,
		MySQLImport: &proto.MySQLImportJob{Part: old.ID, Writable: true, ReleaseOnly: true}})
	if !res.OK {
		t.Fatalf("release-only: %s", res.Message)
	}
	if r.importHeldStopped(old.ID) {
		t.Fatal("still held")
	}
	if _, err := r.runningContainer(ctx, old.ID); err != nil {
		t.Fatal("not started again after the release")
	}
}
