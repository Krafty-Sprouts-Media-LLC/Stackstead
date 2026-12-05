// #1306 review of #1393: a deleted preview's network, firewall rules and
// volumes go from the server, after its containers, and only when the
// state lists every preview.
package agent_test

import (
	"context"
	"testing"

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
