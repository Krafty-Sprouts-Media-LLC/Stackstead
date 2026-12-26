package deploys_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

// #2277: a list the database cut off midway is an error, never a shorter
// list: the helper stops every app that is not in what it is told to run.
func TestDesired_ACutOffListIsNeverSent(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy: %s %s", d.Status, d.Reason)
	}
	for _, of := range []string{"from environments e", "s.restore_of is not null"} {
		q := &dbtest.Cut{Querier: f.pool, Of: of}
		if d, err := e.BuildDesired(ctx, q, f.serverID(t)); !q.Hit || !errors.Is(err, dbtest.ErrCut) {
			t.Fatalf("%q cut off (asked: %v): %d services, %v", of, q.Hit, len(d.Services), err)
		}
	}
}
