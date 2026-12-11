// Tests for Build on GitHub (#1800), server side: where an app builds, the
// one deploy call for the whole app (every built part with its own image and
// the commit as its tag, ready-made parts left alone), and what the
// deployment records about the run.
package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const sha = "0123456789abcdef0123456789abcdef01234567"
const runLink = "https://github.com/acme/booking/actions/runs/9876"

// buildApp is an app whose production environment has web and worker built
// from acme/booking (worker is a target of one Dockerfile) and a cache that
// is a ready-made image.
type buildApp struct {
	owner              *http.Client
	ws, base           string
	project, env       string
	web, worker, cache string
}

func (e *env) buildApp(t *testing.T) buildApp {
	t.Helper()
	owner, ws := e.admin()
	project, env, web, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	_, worker := e.do(owner, "POST", base+"/environments/"+env+"/services", map[string]any{"name": "worker", "image": "nginx"})
	_, cache := e.do(owner, "POST", base+"/environments/"+env+"/services", map[string]any{"name": "cache", "image": "redis", "tag": "7"})
	git := func(extra string) string {
		return `{"active":"git","git":{"installationId":7,"repoId":11,"fullName":"Acme/booking","dockerfile":"Dockerfile","context":"."` + extra + `}}`
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`update projects set production_env_id = $2 where id = $1`, []any{project, env}},
		{`update services set source = $2 where id = $1`, []any{web, git("")}},
		{`update services set source = $2 where id = $1`, []any{worker["id"], git(`,"target":"light"`)}},
	} {
		if _, err := e.deps.Pool.Exec(context.Background(), q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	return buildApp{owner: owner, ws: ws, base: base, project: project, env: env, web: web, worker: worker["id"].(string), cache: cache["id"].(string)}
}

func (a buildApp) live(t *testing.T, e *env, id string) (image, tag string) {
	t.Helper()
	if err := e.deps.Pool.QueryRow(context.Background(), `select coalesce(live_image, ''), coalesce(live_tag, '') from services where id = $1`, id).Scan(&image, &tag); err != nil {
		t.Fatal(err)
	}
	return
}

func TestAppBuildWhereIsInTheAppAndChangesThroughAnAction(t *testing.T) {
	e := newServerEnv(t)
	a := e.buildApp(t)
	list := func() map[string]any {
		_, out := e.do(a.owner, "GET", a.base+"/projects", nil)
		return out["projects"].([]any)[0].(map[string]any)
	}
	if p := list(); p["buildWhere"] != "server" || p["buildWorkflowSetUp"] != false {
		t.Fatalf("an existing app = %v, want it to build on the server", p)
	}
	if code, out := e.do(a.owner, "PUT", a.base+"/projects/"+a.project+"/build-where", map[string]any{"where": "github"}); code != 200 || out["where"] != "github" {
		t.Fatalf("switch = %d %v", code, out)
	}
	if p := list(); p["buildWhere"] != "github" {
		t.Fatalf("app = %v", p)
	}
	if !strings.Contains(e.raw(a.owner, a.base+"/activity"), "to build on GitHub") {
		t.Fatal("the switch is not in Activity")
	}
	if code, out := e.do(a.owner, "PUT", a.base+"/projects/"+a.project+"/build-where", map[string]any{"where": "server"}); code != 200 || out["where"] != "server" {
		t.Fatalf("switch back = %d %v", code, out)
	}
}

// One call deploys every built part with its own image and the sha as its
// tag; the ready-made part is not touched.
func TestAppTokenDeploysEveryBuiltPartWithItsOwnImage(t *testing.T) {
	e := newHealthyEnv(t)
	a := e.buildApp(t)
	e.do(a.owner, "PUT", a.base+"/projects/"+a.project+"/build-where", map[string]any{"where": "github"})
	_, tok := e.deployToken(t, a.owner, a.ws, a.project)

	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"`+sha+`","run":"`+runLink+`"}`)
	ids, _ := out["deploymentIds"].([]any)
	if code != 200 || out["status"] != "succeeded" || len(ids) != 2 {
		t.Fatalf("deploy = %d %v, want two deployments (web and worker) that succeeded", code, out)
	}
	for id, name := range map[string]string{a.web: "booking-web", a.worker: "booking-worker"} {
		if image, tag := a.live(t, e, id); image != "ghcr.io/acme/"+name || tag != sha {
			t.Fatalf("%s runs %s:%s, want ghcr.io/acme/%s:%s", name, image, tag, name, sha)
		}
	}
	if image, tag := a.live(t, e, a.cache); image != "" || tag != "" {
		t.Fatalf("the ready-made cache was deployed: %s:%s", image, tag)
	}

	// The deployments say they were built on GitHub, and by which run.
	var n int
	if err := e.deps.Pool.QueryRow(context.Background(), `select count(*) from deployments where built_on = 'github' and ci_run = $1 and trigger = 'ci'`, runLink).Scan(&n); err != nil || n != 2 {
		t.Fatalf("deployments built on GitHub with the run = %d, %v", n, err)
	}
	if !strings.Contains(e.raw(a.owner, a.base+"/activity"), "built on GitHub") {
		t.Fatal("the deploy is not in Activity as built on GitHub")
	}

	// The token reads what it deployed, and the list has them.
	for _, id := range ids {
		if code, got := e.ciGet(t, tok, "/api/v1/deploy/"+id.(string)); code != 200 || got["status"] != "succeeded" {
			t.Fatalf("read %v = %d %v", id, code, got)
		}
	}
	if code, raw := e.ciGetRaw(t, tok, "/api/v1/deploy"); code != 200 || strings.Count(raw, `"startedBy":"thisToken"`) != 2 {
		t.Fatalf("list = %d %s", code, raw)
	}
	// The dashboard's list of the app's deploys says it too: one entry, built
	// on GitHub, with the run, and the deployment's own page the same.
	_, list := e.do(a.owner, "GET", a.base+"/environments/"+a.env+"/deploys", nil)
	entries, _ := list["deploys"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["builtOn"] != "github" || entries[0].(map[string]any)["ciRun"] != runLink {
		t.Fatalf("deploys = %v", list)
	}
	if _, one := e.do(a.owner, "GET", a.base+"/deployments/"+ids[0].(string), nil); one["builtOn"] != "github" || one["ciRun"] != runLink {
		t.Fatalf("deployment = %v", one)
	}
}

func TestAppDeployRefusedWhileTheAppBuildsOnItsServer(t *testing.T) {
	e := newHealthyEnv(t)
	a := e.buildApp(t)
	_, tok := e.deployToken(t, a.owner, a.ws, a.project)
	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"`+sha+`"}`)
	if code != 409 || errCode(out) != "builds_on_server" {
		t.Fatalf("deploy of an app that builds on its server = %d %v, want 409 builds_on_server", code, out)
	}
}

func TestAppDeployFailureFailsTheCall(t *testing.T) {
	e := newServerEnv(t) // no helper connected: the deploy fails
	a := e.buildApp(t)
	e.do(a.owner, "PUT", a.base+"/projects/"+a.project+"/build-where", map[string]any{"where": "github"})
	_, tok := e.deployToken(t, a.owner, a.ws, a.project)
	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"`+sha+`"}`)
	if code != 422 || errCode(out) != "deploy_failed" || out["deploymentId"] == nil {
		t.Fatalf("failed deploy = %d %v", code, out)
	}
}

func TestAppTokenDeploysThatAppOnly(t *testing.T) {
	e := newHealthyEnv(t)
	a := e.buildApp(t)
	e.do(a.owner, "PUT", a.base+"/projects/"+a.project+"/build-where", map[string]any{"where": "github"})
	_, tok := e.deployToken(t, a.owner, a.ws, a.project)
	_, other := e.do(a.owner, "POST", a.base+"/projects", map[string]any{"name": "Other"})
	for _, target := range []string{other["id"].(string), a.web} {
		if code, out := e.ci(t, tok, "/api/v1/deploy", `{"target":"`+target+`","tag":"v2"}`); code != 404 {
			t.Fatalf("app token on another target = %d %v, want 404", code, out)
		}
	}
	// A token of the service alone still cannot deploy the app.
	_, svcTok := e.deployToken(t, a.owner, a.ws, a.web)
	if code, out := e.ci(t, svcTok, "/api/v1/deploy", `{"target":"`+a.project+`","tag":"v2"}`); code != 404 {
		t.Fatalf("service token on the app = %d %v, want 404", code, out)
	}
}

func TestRunLinkIsKeptAsALinkOnly(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	for _, bad := range []string{"javascript:alert(1)", "not a link", "ftp://x.example.com/run", "https://x.example.com/a b"} {
		body, _ := json.Marshal(map[string]string{"tag": "v1", "run": bad})
		if code, out := e.ci(t, tok, "/api/v1/deploy", string(body)); code != 422 || errCode(out) != "invalid" {
			t.Fatalf("run %q = %d %v, want 422 invalid", bad, code, out)
		}
	}
	// A service's CI deploy keeps the run too, and is not "built on GitHub".
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v1","run":"`+runLink+`"}`); code != 200 {
		t.Fatalf("deploy = %d %v", code, out)
	}
	var builtOn, run *string
	if err := e.deps.Pool.QueryRow(context.Background(), `select built_on, ci_run from deployments where trigger = 'ci'`).Scan(&builtOn, &run); err != nil || builtOn != nil || run == nil || *run != runLink {
		t.Fatalf("built_on = %v, ci_run = %v, %v", builtOn, run, err)
	}
}
