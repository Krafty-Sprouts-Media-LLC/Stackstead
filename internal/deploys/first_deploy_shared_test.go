// Tests that a part's first deploy from CI, the registry or Git does not make
// the environment's staged shared variables live for every part (#1653).
package deploys_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestFirstDeploy_DoesNotMakeSharedChangesLive(t *testing.T) {
	firstDeployKeepsSharedStaged(t, func(worker uuid.UUID) deploys.Request {
		return deploys.Request{ServiceID: &worker, Tag: "v1", Trigger: deploys.TriggerCI, Source: "https://github.com/org/web/actions/runs/1"}
	})
}

// A conversion's or a restore's new part is deployed with the staged
// changes included (serve.go's Deploy hook); as its first deploy it leaves
// the shared ones staged all the same (#1653).
func TestFirstDeploy_OfARestoreLeavesSharedChangesStaged(t *testing.T) {
	firstDeployKeepsSharedStaged(t, func(worker uuid.UUID) deploys.Request {
		return deploys.Request{ServiceIDs: []uuid.UUID{worker}, IncludeStaged: true, Trigger: deploys.TriggerRestore, Actor: dev}
	})
}

func firstDeployKeepsSharedStaged(t *testing.T, req func(worker uuid.UUID) deploys.Request) {
	t.Helper()
	f := setup(t)
	ctx := context.Background()
	e, h := newEngine(t, f)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "REGION", "value": "old"})
	gone := f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "GONE", "value": "x"})["id"].(uuid.UUID)
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	// Staged by the owner, not deployed: a change, a deletion and a new one.
	// Only the new one, which no part has live, goes live with the first deploy,
	// so the part keeps it when it restarts.
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "REGION", "value": "new"})
	f.must(t, dev, "variable.delete", map[string]any{"id": gone})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "ADDED", "value": "a"})
	worker := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "worker", "image": "ghcr.io/org/web", "tag": "v1"})["id"].(uuid.UUID)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": worker, "name": "MINE", "value": "m"})

	d := f.deploy(t, e, req(worker))
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %s %s", d.Status, d.Reason)
	}
	var env map[string]string
	for _, ds := range h.lastDesired().Services {
		if ds.ID == worker.String() {
			env = ds.Env
		}
	}
	if env["REGION"] != "old" || env["GONE"] != "x" || env["MINE"] != "m" || env["ADDED"] != "a" {
		t.Errorf("the new part got %v; want what runs now for shared values, its own staged ones, and a shared one nobody has live yet", env)
	}
	for _, c := range []struct {
		part uuid.UUID
		name string
		want string
	}{{f.web, "REGION", "old"}, {f.web, "GONE", "x"}, {f.web, "ADDED", "a"}, {worker, "MINE", "m"}, {worker, "REGION", "old"}} {
		r, err := variables.Resolve(ctx, f.pool, f.box, f.ws, c.part, nil, variables.Live)
		if err != nil {
			t.Fatal(err)
		}
		if r.Env[c.name] != c.want {
			t.Errorf("live %s for %s = %q, want %q", c.name, c.part, r.Env[c.name], c.want)
		}
	}
	// What the owner staged is still staged, for the owner's own deploy.
	r, err := variables.Resolve(ctx, f.pool, f.box, f.ws, f.web, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if r.Env["REGION"] != "new" || r.Env["ADDED"] != "a" || r.Env["GONE"] != "" {
		t.Errorf("staged = REGION %q, ADDED %q, GONE %q; want new, a, and gone", r.Env["REGION"], r.Env["ADDED"], r.Env["GONE"])
	}
}
