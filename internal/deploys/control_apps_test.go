// #1448: a deploy to the control server's own machine takes an instance
// admin's word first.
package deploys_test

import (
	"context"
	"slices"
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
	// The same refusal for the server itself, for a move, an import or a
	// restore onto it (#1462).
	if err := e.MayDeployServer(ctx, f.pool, server); err == nil || !strings.Contains(err.Error(), "the machine the control server itself runs on") {
		t.Fatalf("MayDeployServer for the control machine = %v", err)
	}
	if err := e.MayDeployServer(ctx, f.pool, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatalf("MayDeployServer for another server = %v", err)
	}
	// Its helper offline: the mark its hello left keeps the guard shut (#1462).
	control = false
	if _, err := f.pool.Exec(ctx, `update servers set control_machine = true where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	if err := e.MayDeployServer(ctx, f.pool, server); err == nil {
		t.Fatal("a marked control machine whose helper is offline took apps")
	}
	if _, err := f.pool.Exec(ctx, `update servers set control_machine = false where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	control = true
	req := deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, WorkspaceID: f.ws, Actor: dev}
	_, err = e.Deploy(ctx, req)
	if err == nil || !strings.Contains(err.Error(), "the machine the control server itself runs on") || !strings.Contains(err.Error(), "instance admin") || !strings.Contains(err.Error(), "roll back") {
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

// A push to an environment on the control machine, not allowed, is said in
// the push's outcome, and the push's other environments still deploy.
func TestPushToTheControlMachineIsSaidAndTheRestDeploys(t *testing.T) {
	var control, control2 uuid.UUID
	g := setupGit(t, func(d *deploys.EngineDeps) {
		d.ControlMachine = func(id uuid.UUID) bool { return id == control || id == control2 }
	})
	ctx := context.Background()
	// Staging runs on the control server's own machine; production does not.
	control = uuid.Must(uuid.NewV7())
	if _, err := g.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'control-01')`, control, g.ws); err != nil {
		t.Fatal(err)
	}
	staging := g.environment(t, "staging", "main")
	if _, err := g.pool.Exec(ctx, `update environments set server_id = $2 where id = $1`, staging, control); err != nil {
		t.Fatal(err)
	}
	preview := g.service(t, staging, "preview")
	g.fromGit(t, preview, nil)

	ids, outcome := g.onPush(t, "d-1", push(commit('a')))
	if len(ids) != 1 || !strings.Contains(outcome, "queued 1 deployment") || !strings.Contains(outcome, "not deployed: control-01 is the machine the control server itself runs on") {
		t.Fatalf("ids %v, outcome %q", ids, outcome)
	}
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusSucceeded || d.EnvironmentID != g.env {
		t.Fatalf("the other environment's deployment: %+v", d)
	}
	var n int
	if err := g.pool.QueryRow(ctx, `select count(*) from deployments where environment_id = $1`, staging).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the refused environment has %d deployments, %v", n, err)
	}
	// Only the control machine's environment: nothing is queued, and why is said.
	if _, err := g.pool.Exec(ctx, `update services set source = jsonb_set(source, '{active}', '"registry"') where id = $1`, g.web); err != nil {
		t.Fatal(err)
	}
	ids, outcome = g.onPush(t, "d-2", push(commit('b')))
	if len(ids) != 0 || !strings.HasPrefix(outcome, "not deployed: control-01 is the machine") {
		t.Fatalf("only the control machine: ids %v, outcome %q", ids, outcome)
	}
	// A second environment on the same machine is refused with the same
	// words: they are said once (#1462 item 14).
	qa := g.environment(t, "qa", "main")
	if _, err := g.pool.Exec(ctx, `update environments set server_id = $2 where id = $1`, qa, control); err != nil {
		t.Fatal(err)
	}
	g.fromGit(t, g.service(t, qa, "qa-app"), nil)
	_, outcome = g.onPush(t, "d-3", push(commit('c')))
	if n := strings.Count(outcome, "is the machine the control server itself runs on"); n != 1 {
		t.Fatalf("the refusal is said %d times: %q", n, outcome)
	}
	// A second marked machine: each refusal is named, once each (review of
	// #1585: the test before passed with the old first-refusal-only code).
	control2 = uuid.Must(uuid.NewV7())
	if _, err := g.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'control-02')`, control2, g.ws); err != nil {
		t.Fatal(err)
	}
	other := g.environment(t, "other", "main")
	if _, err := g.pool.Exec(ctx, `update environments set server_id = $2 where id = $1`, other, control2); err != nil {
		t.Fatal(err)
	}
	g.fromGit(t, g.service(t, other, "other-app"), nil)
	_, outcome = g.onPush(t, "d-4", push(commit('d')))
	for _, name := range []string{"control-01 is the machine", "control-02 is the machine"} {
		if n := strings.Count(outcome, name); n != 1 {
			t.Fatalf("%q is said %d times: %q", name, n, outcome)
		}
	}
}

// #1462 item 3: the checks before a deploy say the control machine's
// refusal, so the Deploy dialog never looks clear and then refuses.
func TestCheckSaysTheControlMachineRefusal(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var server uuid.UUID
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: newHelper(),
		ControlMachine: func(id uuid.UUID) bool { return id == server }})
	if err != nil {
		t.Fatal(err)
	}
	req := deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, WorkspaceID: f.ws, Actor: dev}
	probs, err := e.Check(ctx, req)
	if err != nil || len(probs) != 1 || probs[0].Warning || !strings.Contains(probs[0].What, "the machine the control server itself runs on") || !strings.HasPrefix(probs[0].ToDo, "An instance admin allows it in Servers, ") || probs[0].Matters == "" {
		t.Fatalf("check = %+v %v", probs, err)
	}
	if _, err := f.pool.Exec(ctx, `update servers set control_apps = true where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	if probs, err := e.Check(ctx, req); err != nil || slices.ContainsFunc(probs, func(p deploys.Problem) bool { return strings.Contains(p.What, "control server") }) {
		t.Fatalf("check once allowed = %+v %v", probs, err)
	}
}
