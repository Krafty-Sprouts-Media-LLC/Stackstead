package agent_test

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
)

// netCleaningDocker is fakeDocker that also removes unused networks.
type netCleaningDocker struct {
	*fakeDocker
	kept  map[string]bool
	calls int
}

func (c *netCleaningDocker) RemoveIdleNetworks(_ context.Context, keep map[string]bool, _ time.Time) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.kept = keep
	return nil, nil
}

// #2026: every pass removes the networks of environments and restores the
// state no longer lists, keeping every network it does list.
func TestHeal_RemovesNetworksTheStateNoLongerLists(t *testing.T) {
	f := &netCleaningDocker{fakeDocker: newFakeDocker()}
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := desired(1)
	if len(d.Networks) == 0 {
		t.Fatal("the test state lists no network")
	}
	if err := r.Apply(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if f.calls == 0 {
		t.Fatal("the pass removed no unused network")
	}
	for _, n := range d.Networks {
		if !f.kept[n.Name] {
			t.Fatalf("network %s, which the state lists, was not kept", n.Name)
		}
	}
}
