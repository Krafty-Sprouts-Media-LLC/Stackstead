// Tests for ApplyFirstDeploy (#1653): a part's first deploy puts its own
// variables live and leaves the shared changes staged.
package variables_test

import (
	"context"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestApplyFirstDeploy_LeavesSharedChangesStaged(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.set(t, map[string]any{"name": "REGION", "value": "old"})
	gone := f.set(t, map[string]any{"name": "GONE", "value": "x"})
	f.set(t, map[string]any{"name": "MINE", "value": "own-old", "serviceId": f.worker})
	if err := variables.ApplyNext(ctx, f.pool, f.ws, f.env); err != nil {
		t.Fatal(err)
	}
	f.set(t, map[string]any{"name": "REGION", "value": "new"})
	f.set(t, map[string]any{"name": "ADDED", "value": "a"})
	f.set(t, map[string]any{"name": "MINE", "value": "own-new", "serviceId": f.worker})
	f.must(t, as(tenancy.RoleDeveloper), "variable.delete", map[string]any{"id": gone})

	refs, deleted, err := variables.Refs(ctx, f.pool, f.ws, f.worker)
	if err != nil {
		t.Fatal(err)
	}
	if err := variables.ApplyFirstDeploy(ctx, f.pool, f.ws, refs, deleted); err != nil {
		t.Fatal(err)
	}
	live := f.resolve(t, f.worker, variables.Live, nil).Env
	for n, want := range map[string]string{"REGION": "old", "GONE": "x", "ADDED": "a", "MINE": "own-new"} {
		if live[n] != want {
			t.Errorf("live %s = %q, want %q", n, live[n], want)
		}
	}
	next := f.resolve(t, f.worker, variables.Next, nil).Env
	if next["REGION"] != "new" || next["GONE"] != "" {
		t.Errorf("staged REGION %q, GONE %q; want new and gone", next["REGION"], next["GONE"])
	}
}
