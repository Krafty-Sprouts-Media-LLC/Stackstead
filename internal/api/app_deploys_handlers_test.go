// Tests for an app's deploys over HTTP (#901): each deploy once with a result
// per part, a partly failed one, the filters, and the trigger log with its
// parts and the registry's last check.
package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAppDeploys_OneEntryPerDeployWithItsParts(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, envID, web, group := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	_, w := e.do(owner, "POST", base+"/environments/"+envID+"/services", map[string]any{"name": "worker", "image": "nginx"})
	worker := w["id"].(string)
	ctx, pool := context.Background(), e.deps.Pool
	now := time.Now()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	snap := func(svc, tag string) string {
		return `{"` + svc + `": {"image": "nginx", "tag": "` + tag + `", "settings": {}}}`
	}
	// Worker went live on v1 on its own; then a deploy of both: web went
	// live on v2, worker failed its health check and kept v1.
	first, batch, dWeb, dWorker := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	exec(`insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, tag, snapshot, created_at, finished_at)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'succeeded', 'v1', $5, $6, $6)`, first, ws, envID, worker, snap(worker, "v1"), now.Add(-10*time.Minute))
	exec(`insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, tag, snapshot, created_at, finished_at, batch_id, started_by)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'registry', 'succeeded', 'latest', $5, $6, $6, $7, 'Registry watch')`, dWeb, ws, envID, web, snap(web, "latest@sha256:9f2e7aa0"), now.Add(-5*time.Minute), batch)
	exec(`insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, tag, snapshot, created_at, finished_at, batch_id, failed_step, reason)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'registry', 'failed', 'latest', $5, $6, $6, $7, 'start:'||$4::text, E'did not answer\n\nIts last output:\nError: connect ECONNREFUSED')`,
		dWorker, ws, envID, worker, snap(worker, "latest@sha256:9f2e7aa0"), now.Add(-4*time.Minute), batch)
	exec(`insert into deployment_steps (deployment_id, key, state, message) values ($1, 'start:'||$2::text, 'failed', 'worker failed its health check')`, dWorker, worker)

	code, out := e.do(owner, "GET", base+"/environments/"+envID+"/deploys", nil)
	list, _ := out["deploys"].([]any)
	if code != 200 || len(list) != 2 {
		t.Fatalf("deploys = %d %v", code, out)
	}
	d := list[0].(map[string]any)
	if d["id"] != batch.String() || d["state"] != "partial" || d["live"] != true || len(d["deploymentIds"].([]any)) != 2 {
		t.Fatalf("deploy %v", d)
	}
	parts := map[string]map[string]any{}
	for _, p := range d["parts"].([]any) {
		parts[p.(map[string]any)["name"].(string)] = p.(map[string]any)
	}
	if p := parts["web"]; p["state"] != "live" || p["version"].(map[string]any)["tag"] != "latest" || p["version"].(map[string]any)["digest"] != "sha256:9f2e7aa0" || p["before"] != nil {
		t.Fatalf("web %v", p)
	}
	before, _ := parts["worker"]["before"].(map[string]any)
	if p := parts["worker"]; p["state"] != "failed" || p["reason"] != "worker failed its health check" || before["deployId"] != first.String() || before["version"].(map[string]any)["tag"] != "v1" {
		t.Fatalf("worker %v", p)
	}
	if lines := parts["worker"]["lastLines"].([]any); len(lines) != 1 || lines[0] != "Error: connect ECONNREFUSED" {
		t.Fatalf("worker's last lines %v", lines)
	}
	live := out["live"].(map[string]any)
	if live[worker].(map[string]any)["deployId"] != first.String() || out["liveDeployId"] != batch.String() {
		t.Fatalf("live %v %v", live, out["liveDeployId"])
	}

	if _, out := e.do(owner, "GET", base+"/environments/"+envID+"/deploys?state=failed", nil); len(out["deploys"].([]any)) != 1 {
		t.Fatalf("failed filter %v", out)
	}
	if _, out := e.do(owner, "GET", base+"/environments/"+envID+"/deploys?part="+web, nil); len(out["deploys"].([]any)) != 1 {
		t.Fatalf("web filter %v", out)
	}
	if code, _ := e.do(owner, "GET", base+"/environments/"+envID+"/deploys?state=lost", nil); code != 422 {
		t.Fatalf("an unknown state = %d", code)
	}
	if code, _ := e.do(owner, "GET", base+"/environments/"+uuid.NewString()+"/deploys", nil); code != 404 {
		t.Fatalf("an unknown environment = %d", code)
	}

	// The trigger log: a line for each, naming the part; the registry's
	// check that found nothing new is only its last-checked time.
	exec(`update deploy_groups set watch_pattern = 'latest', image_repo = 'ghcr.io/org/telema' where id = $1`, group)
	exec(`insert into trigger_events (id, workspace_id, service_id, at, source, outcome, reason, deployment_id) values
		($1, $2, $3, $5, 'registry', 'deployed', 'deployed latest', $6), ($4, $2, $7, $5, 'registry', 'failed', 'failed at start', $8)`,
		uuid.Must(uuid.NewV7()), ws, web, uuid.Must(uuid.NewV7()), now.Add(-3*time.Minute), dWeb, worker, dWorker)
	exec(`insert into trigger_events (id, workspace_id, group_id, at, source, outcome, reason) values ($1, $2, $3, $4, 'registry', 'nothing new', 'latest has not changed')`,
		uuid.Must(uuid.NewV7()), ws, group, now.Add(-time.Minute))
	code, out = e.do(owner, "GET", base+"/environments/"+envID+"/triggers", nil)
	lines, _ := out["triggers"].([]any)
	if code != 200 || len(lines) != 2 {
		t.Fatalf("triggers = %d %v", code, out)
	}
	for _, l := range lines {
		m := l.(map[string]any)
		ps := m["parts"].([]any)
		if m["deployId"] != batch.String() || len(ps) != 1 {
			t.Fatalf("line %v", m)
		}
	}
	reg, _ := out["registry"].([]any)
	if len(reg) != 1 || reg[0].(map[string]any)["pattern"] != "latest" || reg[0].(map[string]any)["checkedAt"] == nil || reg[0].(map[string]any)["everySeconds"] != float64(60) {
		t.Fatalf("registry %v", reg)
	}
}
