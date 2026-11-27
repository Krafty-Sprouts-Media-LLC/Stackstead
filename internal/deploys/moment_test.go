// A moment before the release step (Phase 9 point-in-time, task 4): each
// linked PostgreSQL database that keeps every change gets "Before deploy
// <commit>" before its snapshot and the release step; one that cannot be
// named never stops the deploy, and its step says so.
package deploys_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestPipeline_MomentBeforeReleaseStep(t *testing.T) {
	f := setup(t)
	h := newHelper()
	var mu sync.Mutex
	var named []string
	var fail error
	snapsBefore := -1
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Moment: func(_ context.Context, ws uuid.UUID, db services.Service, name string) error {
			mu.Lock()
			defer mu.Unlock()
			if ws != f.ws {
				t.Errorf("named in workspace %s", ws)
			}
			named = append(named, db.Name+": "+name)
			snapsBefore = h.count(proto.JobSnapshot)
			return fail
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	pg, _ := f.withDatabases(t)

	// No release step: no moment.
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %s: %s", d.Status, d.Reason)
	}
	if len(named) != 0 {
		t.Fatalf("named without a release step: %v", named)
	}

	g := f.group(t, []string{"php", "artisan", "migrate"}, f.web)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	// PostgreSQL only (it keeps every change from its first start), before
	// its snapshot and the release step.
	if len(named) != 1 || named[0] != "orders-db: Before deploy v2" || snapsBefore != 0 {
		t.Fatalf("named %v, snapshots before it %d", named, snapsBefore)
	}
	if st, _ := e.Steps().State(context.Background(), d.ID, "moment:"+pg.String()); st != deploys.StepSucceeded {
		t.Fatalf("moment step = %s", st)
	}

	// It cannot be named: the deploy goes on, and the step says so.
	mu.Lock()
	fail = errors.New("Its changes were not confirmed sent within 2 minutes, so the moment was not named")
	mu.Unlock()
	d = f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v3", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded || h.count(proto.JobRelease) != 2 {
		t.Fatalf("deploy = %s at %s: %s; releases %d", d.Status, d.FailedStep, d.Reason, h.count(proto.JobRelease))
	}
	if st, _ := e.Steps().State(context.Background(), d.ID, "moment:"+pg.String()); st != deploys.StepSkipped {
		t.Fatalf("moment step = %s", st)
	}
	if len(named) != 2 || named[1] != "orders-db: Before deploy v3" {
		t.Fatalf("named %v", named)
	}
}
