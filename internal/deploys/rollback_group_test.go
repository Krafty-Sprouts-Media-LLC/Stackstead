// Tests for rolling back to a deploy made while the part was in another
// deploy group (#892): the snapshot runs for the part's current group, or the
// part alone, never refused for a group the part left.
package deploys_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestRollback_ToADeployMadeInAGroupThePartLeft(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	old := f.group(t, nil, f.web)
	v1 := f.deploy(t, e, deploys.Request{GroupID: &old, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if v1.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %s %s", v1.Status, v1.Reason)
	}
	// The part leaves the group (which is now empty) and joins another.
	f.must(t, dev, "service.set_group", map[string]any{"serviceId": f.web, "groupId": nil})
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	other := f.must(t, dev, "group.create", map[string]any{"environmentId": f.env, "name": "second", "imageRepo": "ghcr.io/org/web"})["id"].(uuid.UUID)
	f.must(t, dev, "service.set_group", map[string]any{"serviceId": f.web, "groupId": other})

	out := f.must(t, dev, "deploy.rollback", map[string]any{"deploymentId": v1.ID})
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("rollback = %+v, %v", d, err)
	}
	if !slices.Contains(d.ServiceIDs, f.web) {
		t.Fatalf("rolled back %v, want web", d.ServiceIDs)
	}
	if ds := h.lastDesired().Services[0]; ds.Image != "ghcr.io/org/web:v1" {
		t.Fatalf("rolled back to %s", ds.Image)
	}
}

// A part that left the group is still rolled back with the others: the group
// is kept only when every part of the snapshot that still exists is in it
// (#927).
func TestRollback_RollsBackAPartThatLeftTheGroup(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	api := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "api", "image": "ghcr.io/org/web", "tag": "v1", "settings": map[string]any{"port": 3001}})["id"].(uuid.UUID)
	g := f.group(t, nil, f.web, api)
	v1 := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if v1.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %s %s", v1.Status, v1.Reason)
	}
	// web leaves the group, then both move on to v2.
	f.must(t, dev, "service.set_group", map[string]any{"serviceId": f.web, "groupId": nil})
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})

	out := f.must(t, dev, "deploy.rollback", map[string]any{"deploymentId": v1.ID})
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("rollback = %+v, %v", d, err)
	}
	if !slices.Contains(d.ServiceIDs, f.web) || !slices.Contains(d.ServiceIDs, api) {
		t.Fatalf("rolled back %v, want both web and api", d.ServiceIDs)
	}
}

func TestRollback_SaysWhenEverythingInTheDeployIsGone(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	old := f.group(t, nil, f.web)
	v1 := f.deploy(t, e, deploys.Request{GroupID: &old, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	admin := dev
	admin.Role = tenancy.RoleAdmin
	f.must(t, admin, "service.delete", map[string]any{"serviceId": f.web})
	raw, _ := json.Marshal(map[string]any{"deploymentId": v1.ID})
	_, err := f.reg.Execute(context.Background(), "deploy.rollback", actions.Call{Actor: dev, WorkspaceID: f.ws, Input: raw})
	if err == nil || !strings.Contains(err.Error(), "deleted") {
		t.Fatalf("rollback of a deploy whose parts are all deleted = %v, want it to say they were deleted", err)
	}
}

func TestTriggerLog_RegistryChecksThatChangeNothingKeepOneLine(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	g := f.group(t, nil, f.web)
	log := func(outcome, reason string, at time.Time) {
		t.Helper()
		if err := deploys.LogTrigger(ctx, f.pool, deploys.TriggerEvent{WorkspaceID: f.ws, GroupID: &g, Source: "registry", Outcome: outcome, Reason: reason, At: at}); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now().Add(-time.Hour)
	log(deploys.OutcomeNothingNew, "latest has not changed", start)
	log(deploys.OutcomeNothingNew, "latest has not changed", start.Add(time.Minute))
	log(deploys.OutcomeDeployed, "deploying latest, which now points at a new image", start.Add(2*time.Minute))
	log(deploys.OutcomeNothingNew, "latest has not changed", start.Add(3*time.Minute))
	log(deploys.OutcomeFailed, "registry check failed", start.Add(4*time.Minute))
	got, err := deploys.Triggers(ctx, f.pool, f.ws, &g, nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	var nothing, other int
	for _, e := range got {
		if e.Outcome == deploys.OutcomeNothingNew {
			nothing++
			if !e.At.After(start.Add(2 * time.Minute)) {
				t.Fatalf("the one line says %s, want the time of the last check", e.At)
			}
		} else {
			other++
		}
	}
	if nothing != 1 || other != 2 {
		t.Fatalf("trigger log = %+v, want one nothing-new line and the deploy and the failure", got)
	}
}
