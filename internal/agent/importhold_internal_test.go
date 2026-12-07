package agent

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// holdDocker runs containers in memory, enough to heal.
type holdDocker struct {
	*fakeDockerLite
	mu      sync.Mutex
	running map[string]proto.ContainerState // by name
	started []string
}

func (d *holdDocker) ListAll(context.Context) ([]proto.ContainerState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []proto.ContainerState
	for _, c := range d.running {
		out = append(out, c)
	}
	return out, nil
}

func (d *holdDocker) List(ctx context.Context, service string) ([]proto.ContainerState, error) {
	all, _ := d.ListAll(ctx)
	var out []proto.ContainerState
	for _, c := range all {
		if c.ServiceID == service {
			out = append(out, c)
		}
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
