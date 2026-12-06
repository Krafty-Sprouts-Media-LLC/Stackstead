// #1448: a deploy to the control server's own machine takes an instance
// admin's word first.
package deploys_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

func TestDeployToTheControlMachineNeedsAnAdminsWord(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var server uuid.UUID
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	control := true
	h := newHelper()
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		ControlMachine: func(id uuid.UUID) bool { return control && id == server }})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	req := deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, WorkspaceID: f.ws, Actor: dev}
	_, err = e.Deploy(ctx, req)
	if err == nil || !strings.Contains(err.Error(), "the machine the control server itself runs on") || !strings.Contains(err.Error(), "instance admin") {
		t.Fatalf("a deploy to the control machine, not allowed: %v", err)
	}
	var n int
	if err := f.pool.QueryRow(ctx, `select count(*) from deployments`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused deploy left %d deployments, %v", n, err)
	}
	if len(h.kinds()) != 0 {
		t.Fatalf("the helper was asked for %v", h.kinds())
	}
	// Allowed by an instance admin: it deploys.
	if _, err := f.pool.Exec(ctx, `update servers set control_apps = true where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("allowed: %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	// Any other server needs no such word.
	if _, err := f.pool.Exec(ctx, `update servers set control_apps = false where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	control = false
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v3", Trigger: deploys.TriggerDashboard}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("another server: %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
}
