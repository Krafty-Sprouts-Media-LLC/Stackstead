// Tests for the workspace's list of deployments.
package api_test

import (
	"context"
	"testing"
	"time"
)

// The workspace's deployments: newest first, kept to the projects the
// caller is in, and filtered by status.
func TestDeploymentsAPI_WorkspaceListIsScoped(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws

	deployIn := func(project string) (projectID, svcID, depID string) {
		_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": project})
		_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
		_, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": project + "-web", "image": "nginx", "tag": "1"})
		code, out := e.do(owner, "POST", base+"/services/"+svc["id"].(string)+"/deploy", map[string]any{"tag": "1.27"})
		if code != 200 {
			t.Fatalf("deploy in %s = %d %v", project, code, out)
		}
		return p["id"].(string), svc["id"].(string), out["deploymentId"].(string)
	}
	booking, _, first := deployIn("booking")
	_, _, second := deployIn("shop")

	code, list := e.do(owner, "GET", base+"/deployments", nil)
	items, _ := list["deployments"].([]any)
	if code != 200 || len(items) != 2 {
		t.Fatalf("owner's list = %d %v", code, list)
	}
	newest := items[0].(map[string]any)
	if newest["id"] != second || newest["projectName"] != "shop" || newest["environmentName"] != "production" {
		t.Fatalf("newest = %v", newest)
	}
	if names, _ := newest["serviceNames"].([]any); len(names) != 1 || names[0] != "shop-web" {
		t.Fatalf("service names = %v", newest["serviceNames"])
	}

	dev, devID := e.join(owner, ws, "dev@example.com", "developer")
	e.do(owner, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{booking}})
	_, list = e.do(dev, "GET", base+"/deployments", nil)
	if items, _ := list["deployments"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != first {
		t.Fatalf("limited member's list = %v", list)
	}

	// No helper is connected: both deploys fail at their first step.
	for range 100 {
		_, list = e.do(owner, "GET", base+"/deployments?status=failed", nil)
		if items, _ := list["deployments"].([]any); len(items) == 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if items, _ := list["deployments"].([]any); len(items) != 2 {
		t.Fatalf("failed = %v", list)
	}
	if _, list = e.do(owner, "GET", base+"/deployments?status=running", nil); len(list["deployments"].([]any)) != 0 {
		t.Fatalf("running = %v", list)
	}
	if code, _ := e.do(owner, "GET", base+"/deployments?status=sideways", nil); code != 422 {
		t.Fatalf("unknown status = %d, want 422", code)
	}
}

// A database's deploy names its engine, so the list can say "PostgreSQL 18",
// not an engine version beside the app's name (#1042 item 7).
func TestDeploymentsAPI_ListNamesTheEngineOfADatabase(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, env, web, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(owner, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	for _, id := range []string{web, db} {
		if code, out := e.do(owner, "POST", base+"/services/"+id+"/deploy", map[string]any{}); code != 200 {
			t.Fatalf("deploy %s = %d %v", id, code, out)
		}
	}
	_, list := e.do(owner, "GET", base+"/deployments", nil)
	engines := map[string]string{}
	for _, it := range list["deployments"].([]any) {
		m := it.(map[string]any)
		ids, _ := m["serviceIds"].([]any)
		es, _ := m["serviceEngines"].([]any)
		if len(ids) == 1 && len(es) == 1 {
			engines[ids[0].(string)] = es[0].(string)
		}
	}
	if engines[db] != "PostgreSQL" || engines[web] != "" {
		t.Fatalf("engines = %v (database %s, app %s)", engines, db, web)
	}
}

// #1199: a failed deployment says how each of its parts did, so a part that
// started, or kept its version, is never called failed. failed: its own
// start failed; notStarted: nothing runs for it and it never ran; a part that
// runs an earlier version is not listed.
func TestDeploymentsAPI_FailedDeploySaysWhichPartFailed(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, env, web, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(owner, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	ids := map[string]string{}
	for _, id := range []string{web, db} {
		code, out := e.do(owner, "POST", base+"/services/"+id+"/deploy", map[string]any{})
		if code != 200 {
			t.Fatalf("deploy %s = %d %v", id, code, out)
		}
		ids[id] = out["deploymentId"].(string)
	}
	states := func() map[string]any {
		t.Helper()
		out := map[string]any{}
		for range 100 {
			_, list := e.do(owner, "GET", base+"/deployments?status=failed", nil)
			items, _ := list["deployments"].([]any)
			if len(items) == 2 {
				for _, it := range items {
					m := it.(map[string]any)
					ps, _ := m["partStates"].(map[string]any)
					for k, v := range ps {
						out[k] = v
					}
				}
				return out
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("the deploys did not fail")
		return nil
	}
	ctx := t.Context()
	// No helper: both fail before any part starts, and neither ever ran.
	if got := states(); got[web] != "notStarted" || got[db] != "notStarted" {
		t.Fatalf("part states = %v, want both notStarted", got)
	}
	// web's own start failed; the database ran before, so it kept its version.
	if _, err := e.deps.Pool.Exec(ctx, `insert into deployment_steps (deployment_id, key, state, message) values ($1, 'start:'||$2, 'failed', 'exited 1')`, ids[web], web); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(ctx, `update services set live_image = 'postgres', live_tag = '18' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	got := states()
	if got[web] != "failed" {
		t.Fatalf("web = %v, want failed", got[web])
	}
	if _, listed := got[db]; listed {
		t.Fatalf("db = %v, want not listed: it runs its earlier version", got[db])
	}
}

// #1218: how a part did is read as it was at the time of the deploy. A part
// that first went live in a later deploy still reads "notStarted" on the old
// failed one, not left out as if it kept a version then.
func TestDeploymentsAPI_PartStatesAreAsAtTheDeploy(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, env, web, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	code, out := e.do(owner, "POST", base+"/services/"+web+"/deploy", map[string]any{})
	if code != 200 {
		t.Fatalf("deploy = %d %v", code, out)
	}
	failed := out["deploymentId"].(string)
	state := func() any {
		t.Helper()
		for range 100 {
			_, list := e.do(owner, "GET", base+"/deployments?status=failed", nil)
			for _, it := range list["deployments"].([]any) {
				m := it.(map[string]any)
				if m["id"] == failed {
					ps, _ := m["partStates"].(map[string]any)
					return ps[web]
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("the deploy did not fail")
		return nil
	}
	if got := state(); got != "notStarted" {
		t.Fatalf("web = %v, want notStarted", got)
	}
	// A later deploy goes live: web runs now, but it did not then.
	ctx := t.Context()
	if _, err := e.deps.Pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, created_at, finished_at)
		values (gen_random_uuid(), $1, $2, $3, array[$3::uuid], 'dashboard', 'succeeded', now() + interval '1 minute', now() + interval '2 minutes')`, ws, env, web); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(ctx, `update services set live_image = 'ghcr.io/x/web', live_tag = 'v2' where id = $1`, web); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != "notStarted" {
		t.Fatalf("web on the old failed deploy = %v, want notStarted: it ran nothing then", got)
	}
}

// A deployment a push started says which branch the push was to (the branch
// its environment follows); any other deployment says none.
func TestDeploymentsAPI_ListNamesThePushedBranch(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "shop"})
	_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": "shop-web", "image": "nginx", "tag": "1"})
	_, out := e.do(owner, "POST", base+"/services/"+svc["id"].(string)+"/deploy", map[string]any{"tag": "1.27"})
	dep := out["deploymentId"].(string)
	ctx := context.Background()
	if _, err := e.deps.Pool.Exec(ctx, `update environments set git_branch = 'release' where id = $1`, env["id"]); err != nil {
		t.Fatal(err)
	}
	branch := func() any {
		_, list := e.do(owner, "GET", base+"/deployments", nil)
		return list["deployments"].([]any)[0].(map[string]any)["branch"]
	}
	if got := branch(); got != "" {
		t.Fatalf("a deploy from the dashboard names branch %v", got)
	}
	if _, err := e.deps.Pool.Exec(ctx, `update deployments set trigger = 'git' where id = $1`, dep); err != nil {
		t.Fatal(err)
	}
	if got := branch(); got != "release" {
		t.Fatalf("a push's deploy names branch %v", got)
	}
}
