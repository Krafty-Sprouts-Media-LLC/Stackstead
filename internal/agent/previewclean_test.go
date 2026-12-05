// #1306 review of #1393: a deleted preview's network, firewall rules and
// volumes go from the server, after its containers, and only when the
// state lists every preview.
package agent_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// cleaningDocker is fakeDocker that also removes previews' leftovers.
type cleaningDocker struct {
	*fakeDocker
	keptNets, keptVols, keptEnvs map[string]bool
	cleans                       int
	containersLeft               int
}

func (c *cleaningDocker) RemovePreviews(_ context.Context, nets, vols, envs map[string]bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cleans++
	c.keptNets, c.keptVols, c.keptEnvs = nets, vols, envs
	c.containersLeft = len(c.containers)
	return nil
}

func TestHeal_RemovesDeletedPreviewsAfterTheirContainers(t *testing.T) {
	f := &cleaningDocker{fakeDocker: newFakeDocker()}
	gone := svc("bbbbbbbb-0000", "pr:v1", 1)
	f.containers[proto.ContainerName(gone, 1)] = &proto.ContainerState{Name: proto.ContainerName(gone, 1), ServiceID: gone.ID, State: "running"}
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := desired(1)
	d.Volumes = []proto.Volume{{Name: "ss-vol-keep"}}
	// A state that does not list every preview removes none.
	if err := r.Apply(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if f.cleans != 0 {
		t.Fatal("previews were cleared by a state that does not list them all")
	}
	d.Revision, d.Previews, d.PreviewEnvironments = 2, true, []string{"env-pr-7"}
	if err := r.Apply(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if f.cleans == 0 || f.containersLeft != 0 || !f.keptVols["ss-vol-keep"] || !f.keptEnvs["env-pr-7"] {
		t.Fatalf("cleans %d, containers left then %d, kept volumes %v", f.cleans, f.containersLeft, f.keptVols)
	}
	for _, n := range d.Networks {
		if !f.keptNets[n.Name] {
			t.Fatalf("network %s not kept", n.Name)
		}
	}
}

// wallsDocker is fakeDocker whose preview networks can lose their walls.
type wallsDocker struct {
	*fakeDocker
	fail bool
}

func (w *wallsDocker) EnsureNetwork(ctx context.Context, name string, labels map[string]string) error {
	if labels[proto.LabelPreview] == "true" && w.fail {
		return errors.New("the walls can't be set")
	}
	return w.fakeDocker.EnsureNetwork(ctx, name, labels)
}

// Owner's review of #1401, 2: a preview whose walls can't be put back
// stops, instead of running unwalled; it starts again once they are.
func TestHeal_StopsAPreviewWhoseWallsFail(t *testing.T) {
	f := &wallsDocker{fakeDocker: newFakeDocker()}
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pv := svc("cccccccc-0000", "pr:v1", 1)
	pv.Preview, pv.Network = true, "ss-env-pr"
	app := svc("aaaaaaaa-0000", "web:v1", 1)
	d := desired(1, app, pv)
	d.Networks = append(d.Networks, proto.Network{Name: "ss-env-pr", Labels: map[string]string{proto.LabelPreview: "true"}})
	if err := r.Apply(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if len(f.names(pv.ID)) != 1 {
		t.Fatal("the walled preview does not run")
	}
	f.fail = true
	_ = r.Heal(context.Background())
	if got := f.names(pv.ID); len(got) != 0 {
		t.Fatalf("a preview runs without its walls: %v", got)
	}
	if len(f.names(app.ID)) != 1 {
		t.Fatal("an app that isn't a preview was stopped")
	}
	f.fail = false
	_ = r.Heal(context.Background())
	if len(f.names(pv.ID)) != 1 {
		t.Fatal("the preview did not start again once walled")
	}
}

// A lost wall starts a heal at once, not at the next interval.
func TestLoop_HealsAtOnceWhenWallsAreLost(t *testing.T) {
	f := newFakeDocker()
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(context.Background(), desired(1)); err != nil {
		t.Fatal(err)
	}
	var lost atomic.Int32
	r.WallsLost = func(context.Context) bool { return lost.Add(1) == 2 } // lost at the second look
	before := f.countCalls("network ss-env-1")
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	r.Loop(ctx, time.Hour)
	// The first heal at start, and one more for the lost wall.
	if got := f.countCalls("network ss-env-1") - before; got != 2 {
		t.Fatalf("heals %d, want 2", got)
	}
}
