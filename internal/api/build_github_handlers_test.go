// Tests for Build on GitHub (#1800), server side: where an app builds, the
// one deploy call for the whole app (every built part with its own image and
// the commit as its tag, ready-made parts left alone), and what the
// deployment records about the run.
package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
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

// fakeBranchGitHub is the GitHub an app that builds on GitHub is checked
// against: every comparison says the commit is behind the branch (on it),
// unless compare names another answer.
type fakeBranchGitHub struct {
	compare func(path string) (status string, found bool)
	asked   []string
}

type fakeTokenSource struct{}

func (fakeTokenSource) Token(context.Context, int64) (string, error) { return "ghs_test", nil }

func (f *fakeBranchGitHub) engine(t *testing.T) func(*deploys.EngineDeps) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.asked = append(f.asked, r.URL.Path)
		if strings.Contains(r.URL.Path, "/branches/") {
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]any{"sha": strings.Repeat("f", 40)}})
			return
		}
		if !strings.Contains(r.URL.Path, "/compare/") {
			http.NotFound(w, r)
			return
		}
		status, found := "behind", true
		if f.compare != nil {
			status, found = f.compare(r.URL.Path)
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": status})
	}))
	t.Cleanup(srv.Close)
	return func(d *deploys.EngineDeps) {
		d.GitHub = &deploys.GitHub{Client: &github.Client{API: srv.URL, Web: srv.URL, HTTP: srv.Client()}, Tokens: fakeTokenSource{}}
	}
}

// newBuildEnv is a server environment whose helper is healthy and whose
// GitHub answers like the fake.
func newBuildEnv(t *testing.T, gh *fakeBranchGitHub, change func(*api.Deps)) *env {
	t.Helper()
	if gh == nil {
		gh = &fakeBranchGitHub{}
	}
	return newServerEnvEngine(t, &healthyServer{}, change, gh.engine(t))
}

func (e *env) buildApp(t *testing.T) buildApp {
	t.Helper()
	owner, ws := e.admin()
	project, env, web, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	_, worker := e.do(owner, "POST", base+"/environments/"+env+"/services", map[string]any{"name": "worker", "image": "nginx"})
	_, cache := e.do(owner, "POST", base+"/environments/"+env+"/services", map[string]any{"name": "cache", "image": "redis", "tag": "7"})
	git := func(extra string) string {
		return `{"active":"git","git":{"installationId":7,"repoId":4242,"fullName":"Acme/booking","dockerfile":"Dockerfile","context":"."` + extra + `}}`
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into github_installations (id, workspace_id, installation_id, account_login, account_type) values (gen_random_uuid(), $1, 7, 'Acme', 'Organization')`, []any{ws}},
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

// The workflow's one call deploys every built part with its own image, the
// sha and digest as its tag; the ready-made part is not touched.
func TestAppDeployRecordsTheRunAndStartsReadyMadePartsOnTheFirstRunOnly(t *testing.T) {
	e, signer := newOIDCEnv(t, nil, nil)
	a := e.githubApp(t)
	code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha))
	ids, _ := out["deploymentIds"].([]any)
	// The first run also starts the never-deployed cache, first (#1841).
	if code != 200 || out["status"] != "succeeded" || len(ids) != 3 {
		t.Fatalf("deploy = %d %v, want three deployments (cache, web and worker) that succeeded", code, out)
	}
	for id, name := range map[string]string{a.web: "booking/web", a.worker: "booking/worker"} {
		if image, tag := a.live(t, e, id); image != "ghcr.io/acme/"+name || tag != sha+"@"+workflowDigest {
			t.Fatalf("%s runs %s:%s", name, image, tag)
		}
	}
	cacheImage, cacheTag := a.live(t, e, a.cache)
	if cacheImage == "" {
		t.Fatalf("the ready-made cache was not started by the app's first run")
	}
	// The next run leaves it as it is.
	if code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha)); code != 200 {
		t.Fatalf("second deploy = %d %v", code, out)
	} else if ids, _ := out["deploymentIds"].([]any); len(ids) != 2 {
		t.Fatalf("second deploy made %d deployments, want web and worker only", len(ids))
	}
	if image, tag := a.live(t, e, a.cache); image != cacheImage || tag != cacheTag {
		t.Fatalf("the cache changed on the second run: %s:%s", image, tag)
	}
	if !strings.Contains(e.raw(a.owner, a.base+"/activity"), "built on GitHub") {
		t.Fatal("the deploy is not in Activity as built on GitHub")
	}
	// The dashboard's list of the app's deploys says it too: an entry for
	// each run, built on GitHub, with the run, and the deployment's own page
	// the same (a built part's, not the database's).
	_, list := e.do(a.owner, "GET", a.base+"/environments/"+a.env+"/deploys", nil)
	entries, _ := list["deploys"].([]any)
	if len(entries) != 2 || entries[0].(map[string]any)["builtOn"] != "github" || entries[0].(map[string]any)["ciRun"] != runLink {
		t.Fatalf("deploys = %v", list)
	}
	if _, one := e.do(a.owner, "GET", a.base+"/deployments/"+out["deploymentId"].(string), nil); one["builtOn"] != "github" || one["ciRun"] != runLink {
		t.Fatalf("deployment = %v", one)
	}
}

func TestAppDeployRefusedWhileTheAppBuildsOnItsServer(t *testing.T) {
	e, signer := newOIDCEnv(t, nil, nil)
	e.buildApp(t)
	// The app is not set to build on GitHub, so no app matches the workflow.
	if code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha)); code != 403 {
		t.Fatalf("deploy of an app that builds on its server = %d %v, want 403", code, out)
	}
}

func TestAppDeployFailureFailsTheCall(t *testing.T) {
	signer := newRunSigner(t)
	e := newServerEnvEngine(t, nil, func(d *api.Deps) { d.OIDC = signer.oidc() }, (&fakeBranchGitHub{}).engine(t)) // no helper connected: the deploy fails
	e.githubApp(t)
	code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha))
	if code != 422 || errCode(out) != "deploy_failed" || out["deploymentId"] == nil {
		t.Fatalf("failed deploy = %d %v", code, out)
	}
}

// An app is not a target of a deploy token, and an older token for a part of
// an app built on GitHub cannot deploy that part.
func TestDeployTokensDoNotDeployAnAppBuiltOnGitHub(t *testing.T) {
	e, _ := newOIDCEnv(t, nil, nil)
	a := e.buildApp(t)
	if code, out := e.do(a.owner, "POST", "/api/v1/workspaces/"+a.ws+"/tokens", map[string]any{"name": "github", "scope": "deploy", "targetId": a.project}); code < 400 {
		t.Fatalf("a token for an app = %d %v, want a refusal", code, out)
	}
	_, svcTok := e.deployToken(t, a.owner, a.ws, a.web)
	e.do(a.owner, "PUT", a.base+"/projects/"+a.project+"/build-where", map[string]any{"where": "github"})
	code, out := e.ci(t, svcTok, "/api/v1/deploy", `{"tag":"`+sha+`"}`)
	if code != 409 || errCode(out) != "builds_on_github" {
		t.Fatalf("a service token on an app built on GitHub = %d %v, want 409 builds_on_github", code, out)
	}
}

func TestRunLinkIsKeptAsALinkOnly(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	for _, bad := range []string{"javascript:alert(1)", "not a link", "ftp://x.example.com/run", "http://x.example.com/run", "https://x.example.com/a b"} {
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

// fakeGitHub is the GitHub App as set-up sees it: what it lacks, and what it
// was asked to put in the repository.
type fakeGitHub struct {
	missing string
	err     error
	calls   []github.WorkflowPull
}

func (f *fakeGitHub) Missing(context.Context, int64) (string, error) { return f.missing, nil }

func (f *fakeGitHub) PublishWorkflow(_ context.Context, _ int64, _ string, in github.WorkflowPull) (github.WorkflowPullResult, error) {
	f.calls = append(f.calls, in)
	if f.err != nil {
		return github.WorkflowPullResult{}, f.err
	}
	return github.WorkflowPullResult{URL: "https://github.com/Acme/booking/pull/3", Number: 3}, nil
}

func TestBuildWorkflowIsShownAndSetUpIsAnEndpoint(t *testing.T) {
	gh := &fakeGitHub{}
	e := newBuildEnv(t, nil, func(d *api.Deps) { d.BuildPublisher = gh })
	a := e.buildApp(t)
	url := a.base + "/projects/" + a.project
	// The workflow can be read before it is added, whichever way the app builds.
	code, wf := e.do(a.owner, "GET", url+"/build/workflow", nil)
	content, _ := wf["content"].(string)
	if code != 200 || wf["path"] != ".github/workflows/stackstead-booking.yml" || wf["repo"] != "Acme/booking" || wf["setUp"] != false ||
		!strings.Contains(content, "ghcr.io/acme/booking/web") || !strings.Contains(content, "ghcr.io/acme/booking/worker") || strings.Contains(content, "booking/cache") {
		t.Fatalf("workflow = %d %v", code, wf)
	}
	// It cannot be set up while the app builds on its server.
	if code, out := e.do(a.owner, "POST", url+"/build/github", map[string]any{}); code != 422 {
		t.Fatalf("set-up while building on the server = %d %v", code, out)
	}
	e.do(a.owner, "PUT", url+"/build-where", map[string]any{"where": "github"})
	code, out := e.do(a.owner, "POST", url+"/build/github", map[string]any{})
	if code != 200 || out["pullRequestUrl"] != "https://github.com/Acme/booking/pull/3" || out["branch"] != "stackstead/build-on-github-booking" {
		t.Fatalf("set-up = %d %v", code, out)
	}
	// No secret or token is made: the answer has neither, and GitHub was given none.
	if _, has := out["secretName"]; has || len(gh.calls) != 1 {
		t.Fatalf("set-up answer %v, GitHub was given %+v", out, gh.calls)
	}
	var tokensMade int
	if err := e.deps.Pool.QueryRow(t.Context(), `select count(*) from api_tokens`).Scan(&tokensMade); err != nil || tokensMade != 0 {
		t.Fatalf("%d API tokens were made, %v", tokensMade, err)
	}
	if _, wf := e.do(a.owner, "GET", url+"/build/workflow", nil); wf["setUp"] != true || wf["pullRequestUrl"] != "https://github.com/Acme/booking/pull/3" {
		t.Fatalf("workflow after set-up = %v", wf)
	}
}

func TestBuildSetUpNeedsTheAppsPermissionsAndAPerson(t *testing.T) {
	gh := &fakeGitHub{missing: "workflows: write"}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.BuildPublisher = gh })
	a := e.buildApp(t)
	url := a.base + "/projects/" + a.project
	e.do(a.owner, "PUT", url+"/build-where", map[string]any{"where": "github"})
	code, out := e.do(a.owner, "POST", url+"/build/github", map[string]any{})
	if code != 422 || !strings.Contains(errMessage(out), "workflows: write") || len(gh.calls) != 0 {
		t.Fatalf("set-up without the permission = %d %v (calls %d)", code, out, len(gh.calls))
	}
	// A viewer reads no workflow and changes nothing.
	viewer, _ := e.join(a.owner, a.ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "GET", url+"/build/workflow", nil); code != 403 {
		t.Fatalf("viewer reads the workflow = %d", code)
	}
	if code, _ := e.do(viewer, "POST", url+"/build/github", map[string]any{}); code != 403 {
		t.Fatalf("viewer sets up = %d", code)
	}
}

// A ready-made part that shares a deploy group with built parts goes out
// with the group but keeps the image it runs now, even when another image is
// staged for it: the workflow built nothing for it.
func TestReadyMadePartInAGroupKeepsItsLiveImage(t *testing.T) {
	e, signer := newOIDCEnv(t, nil, nil)
	a := e.githubApp(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.deps.Pool.Exec(context.Background(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	group := uuid.NewString()
	exec(`insert into deploy_groups (id, workspace_id, environment_id, name) select $1, workspace_id, id, 'all' from environments where id = $2`, group, a.env)
	exec(`update services set group_id = $1 where id = any($2)`, group, []string{a.web, a.worker, a.cache})
	// The cache runs redis:6 now, and valkey/valkey:7 is staged for it.
	exec(`update services set image = 'valkey/valkey', tag = '7', live_image = 'redis', live_tag = '6', live_settings = settings where id = $1`, a.cache)
	if code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha)); code != 200 {
		t.Fatalf("deploy = %d %v", code, out)
	}
	if image, tag := a.live(t, e, a.cache); image != "redis" || tag != "6" {
		t.Fatalf("the ready-made cache runs %s:%s, want redis:6 as before", image, tag)
	}
	if image, tag := a.live(t, e, a.web); image != "ghcr.io/acme/booking/web" || tag != sha+"@"+workflowDigest {
		t.Fatalf("web runs %s:%s", image, tag)
	}
}

// The older header is a convenience, not part of the call: a value that is
// not a link is left out, and the deploy goes ahead without it.
func TestLegacyRunHeaderIsDroppedWhenItIsNotALink(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	post := func(header string) int {
		req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/deploy", strings.NewReader(`{"tag":"v1"}`))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Stackstead-CI-Run", header)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	if code := post("javascript:alert(1)"); code != 200 {
		t.Fatalf("a bad run header = %d, want the deploy to go ahead", code)
	}
	var run *string
	if err := e.deps.Pool.QueryRow(context.Background(), `select ci_run from deployments where trigger = 'ci'`).Scan(&run); err != nil || run != nil {
		t.Fatalf("ci_run = %v, %v, want none", run, err)
	}
}
