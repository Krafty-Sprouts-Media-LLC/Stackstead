// Tests for deploying from CI: the call waits for the result, a failure
// fails the call with the reason, a deploy token works only for its target,
// CI deploys change only the image, and the webhook form follows rotation.
package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// post sends a CI-style request: a token, JSON, maybe a run link.
func (e *env) ci(t *testing.T, token, path, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Stackstead-CI-Run", "https://github.com/org/app/actions/runs/4512")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return res.StatusCode, out
}

func (e *env) deployToken(t *testing.T, c *http.Client, ws, target string) (id, token string) {
	t.Helper()
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "github", "scope": "deploy", "targetId": target})
	if code != 200 {
		t.Fatalf("deploy token = %d %v", code, out)
	}
	return out["id"].(string), out["token"].(string)
}

func TestDeployEndpoint_WaitsAndReturnsResult(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1.27.3"}`)
	// The link opens the deployment's own page in the dashboard.
	if code != 200 || out["status"] != "succeeded" || !strings.HasSuffix(out["url"].(string), "/deployments/"+out["deploymentId"].(string)) || strings.Contains(out["url"].(string), "/w/") {
		t.Fatalf("deploy = %d %v", code, out)
	}
	_, s := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc, nil)
	if s["tag"] != "1.27.3" {
		t.Fatalf("service tag = %v", s["tag"])
	}
	raw := e.raw(owner, "/api/v1/workspaces/"+ws+"/services/"+svc+"/triggers")
	if !strings.Contains(raw, `"source":"CI"`) || !strings.Contains(raw, "runs/4512") {
		t.Fatalf("trigger log = %s", raw)
	}
	if !strings.Contains(e.raw(owner, "/api/v1/workspaces/"+ws+"/activity"), "from CI") {
		t.Fatal("the CI deploy is not in Activity")
	}
}

func TestDeployEndpoint_FailureIs422WithReason(t *testing.T) {
	e := newServerEnv(t) // no helper connected: the deploy fails
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v2"}`)
	er, _ := out["error"].(map[string]any)
	if code != 422 || er["code"] != "deploy_failed" || !strings.Contains(er["message"].(string), "not connected") || out["deploymentId"] == nil {
		t.Fatalf("failed deploy = %d %v", code, out)
	}
	code, out = e.ci(t, tok, "/api/v1/deploy?wait=false", `{"tag":"v3"}`)
	if code != 202 || out["deploymentId"] == nil {
		t.Fatalf("no wait = %d %v", code, out)
	}
	// The v3 deploy fails as soon as it runs (no helper), so it may already
	// be over: wait for that, rather than race it (it flaked on CI).
	v3 := out["deploymentId"].(string)
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		_, got := e.ciGet(t, tok, "/api/v1/deploy/"+v3)
		if got["status"] == "failed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("v3 never failed: %v", got)
		}
	}
	// With a deploy running, a caller hears 409 deploy_running whatever
	// else is wrong with its request (#1341): here, no tag, which alone is
	// the 422 "Give the image tag".
	ctx := context.Background()
	running := uuid.New()
	if _, err := e.deps.Pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, tag, status, started_at)
		select $2, workspace_id, environment_id, id, array[id], 'dashboard', 'v4', 'running', now() from services where id = $1`, svc, running); err != nil {
		t.Fatal(err)
	}
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{}`); code != 409 || out["error"].(map[string]any)["code"] != "deploy_running" {
		t.Fatalf("deploy without a tag while v4 runs = %d %v, want 409 deploy_running", code, out)
	}
	if _, err := e.deps.Pool.Exec(ctx, `update deployments set status = 'failed', finished_at = now() where id = $1`, running); err != nil {
		t.Fatal(err)
	}
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{}`); code != 422 || out["error"].(map[string]any)["code"] != "invalid" {
		t.Fatalf("deploy without a tag, nothing running = %d %v, want 422 invalid", code, out)
	}
}

func TestDeployEndpoint_TokenForOtherTargetIs404(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, env, svc, group := e.project(t, owner, ws)
	_, other := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/services", map[string]any{"name": "other", "image": "nginx"})
	_, tok := e.deployToken(t, owner, ws, svc)
	for _, target := range []string{other["id"].(string), group, uuid.NewString()} {
		if code, out := e.ci(t, tok, "/api/v1/deploy", `{"target":"`+target+`","tag":"v2"}`); code != 404 {
			t.Fatalf("deploy token on another target = %d %v, want 404", code, out)
		}
	}
	if code, _ := e.ci(t, "", "/api/v1/deploy", `{"tag":"v2"}`); code != 401 {
		t.Fatalf("no token = %d, want 401", code)
	}
}

func TestDeployEndpoint_ChangesOnlyImage(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v1"}`); code != 200 {
		t.Fatalf("first deploy = %d %v", code, out)
	}
	e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/variables", map[string]any{"name": "STAGED", "value": "x"})
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v2"}`); code != 200 {
		t.Fatalf("second deploy = %d %v", code, out)
	}
	if raw := e.raw(owner, "/api/v1/workspaces/"+ws+"/environments/"+env+"/staged"); !strings.Contains(raw, `"STAGED"`) {
		t.Fatalf("the CI deploy took a staged change: %s", raw)
	}
}

func TestWebhook_RotatedTokenStopsWorking(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, tok := e.deployToken(t, owner, ws, svc)
	if code, out := e.ci(t, "", "/hooks/deploy/"+svc+"?t="+tok, `{"tag":"v5"}`); code != 200 {
		t.Fatalf("webhook = %d %v", code, out)
	}
	_, rot := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens/"+id+"/rotate", nil)
	if code, _ := e.ci(t, "", "/hooks/deploy/"+svc+"?t="+tok, `{"tag":"v6"}`); code != 401 {
		t.Fatalf("old webhook token = %d, want 401", code)
	}
	if code, _ := e.ci(t, "", "/hooks/deploy/"+svc+"?t="+rot["token"].(string), `{"tag":"v6"}`); code != 200 {
		t.Fatalf("rotated webhook token = %d", code)
	}
}

// A token in the webhook address can leak through logs, so only a deploy token
// (one target, deploys only) is accepted there; a personal token is not (#111).
func TestWebhook_PersonalTokenRefusedInTheAddress(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, made := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	tok := made["token"].(string)
	code, out := e.ci(t, "", "/hooks/deploy/"+svc+"?t="+tok, `{"tag":"v5"}`)
	if code != 401 || !strings.Contains(out["error"].(map[string]any)["message"].(string), "Authorization header") {
		t.Fatalf("personal token in the address = %d %v, want 401 pointing at the header", code, out)
	}
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v5","target":"`+svc+`"}`); code != 200 {
		t.Fatalf("the same token in the header = %d %v, want 200", code, out)
	}
}

// A deploy token acts with its creator's current access: once they leave
// the workspace or become a viewer, it stops working (issue #95).
func TestDeployToken_FollowsItsCreatorsAccess(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	dev, devID := e.join(owner, ws, "dev@example.com", "developer")
	_, tok := e.deployToken(t, dev, ws, svc)
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v1"}`); code != 200 {
		t.Fatalf("while a developer = %d %v", code, out)
	}
	e.do(owner, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+devID, map[string]any{"role": "viewer"})
	if code, _ := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v2"}`); code != 401 {
		t.Fatalf("after becoming a viewer = %d, want 401", code)
	}
	e.do(owner, "DELETE", "/api/v1/workspaces/"+ws+"/members/"+devID, nil)
	if code, _ := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v3"}`); code != 401 {
		t.Fatalf("after leaving = %d, want 401", code)
	}
}

// A deploy token made for one service never deploys more than it was made
// for: when that service is in a deploy group (which deploys together), the
// token is refused with a message naming the group.
func TestDeployToken_ForServiceInGroupIsRefused(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, g := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	if code, out := e.do(owner, "PUT", "/api/v1/workspaces/"+ws+"/services/"+svc+"/group", map[string]any{"groupId": g}); code != 200 {
		t.Fatalf("set group = %d %v", code, out)
	}
	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1.27.3"}`)
	if code != 422 || !strings.Contains(errMessage(out), "deploy group booking") {
		t.Fatalf("deploy = %d %v", code, out)
	}
	_, s := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc, nil)
	if s["tag"] == "1.27.3" {
		t.Fatal("the refused token deployed anyway")
	}
}

// A deploy token follows its creator's project limits too: once they are
// limited to other projects, it stops deploying this one (issue #136).
func TestDeployToken_FollowsItsCreatorsProjects(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, other := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/projects", map[string]any{"name": "Shop"})
	dev, devID := e.join(owner, ws, "dev@example.com", "developer")
	_, tok := e.deployToken(t, dev, ws, svc)
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v1"}`); code != 200 {
		t.Fatalf("before the limit = %d %v", code, out)
	}
	if code, out := e.do(owner, "PUT", "/api/v1/workspaces/"+ws+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}}); code != 200 {
		t.Fatalf("limit = %d %v", code, out)
	}
	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v2"}`)
	if code != 401 || !strings.Contains(errMessage(out), "no longer deploy") {
		t.Fatalf("after the limit = %d %v, want 401", code, out)
	}
}

// A service that builds from Git deploys on push, so a CI deploy call for
// it, or for a deploy group it is in, is refused (design 8).
func TestCI_GitBuiltServiceRefusedWith409(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, g := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	_, gtok := e.deployToken(t, owner, ws, g)
	git := func(active string) {
		t.Helper()
		if _, err := e.deps.Pool.Exec(context.Background(), `update services set source = jsonb_build_object('active', $2::text, 'git',
			jsonb_build_object('installationId', 42, 'repoId', 7, 'fullName', 'harbourpine/booking')) where id = $1`, svc, active); err != nil {
			t.Fatal(err)
		}
	}
	git("git")
	const want = "web builds from Git, so it deploys on push. Remove the Stackstead deploy step from your workflow, or switch the service back to an image from a registry."
	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1.27.3"}`)
	if er, _ := out["error"].(map[string]any); code != 409 || er["code"] != "builds_from_git" || er["message"] != want {
		t.Fatalf("deploy = %d %v", code, out)
	}
	// The webhook form is the same call.
	if code, out := e.ci(t, "", "/hooks/deploy/"+svc+"?t="+tok, `{"tag":"1.27.3"}`); code != 409 {
		t.Fatalf("webhook = %d %v", code, out)
	}
	// A deploy group with a Git-built service in it is refused the same way.
	if code, out := e.do(owner, "PUT", "/api/v1/workspaces/"+ws+"/services/"+svc+"/group", map[string]any{"groupId": g}); code != 200 {
		t.Fatalf("set group = %d %v", code, out)
	}
	if code, out := e.ci(t, gtok, "/api/v1/deploy", `{"tag":"1.27.3"}`); code != 409 || errMessage(out) != want {
		t.Fatalf("group deploy = %d %v", code, out)
	}
	var n int
	_ = e.deps.Pool.QueryRow(context.Background(), `select count(*) from deployments`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d deployments were started", n)
	}
	// The Git source being saved but not active refuses nothing.
	git("registry")
	if code, out := e.ci(t, gtok, "/api/v1/deploy?wait=false", `{"tag":"1.27.3"}`); code != 202 {
		t.Fatalf("with the registry source active = %d %v", code, out)
	}
}

// A deploy from CI while another deploy of the same service is under way is
// refused (#977) with its own answer (#1341): 409, code deploy_running, and
// the running deployment's id, so a caller can follow that one instead. The
// webhook answers the same. A malformed request keeps 422 invalid.
func TestCI_RefusedWhileADeployRuns(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	ctx := context.Background()
	running := uuid.New()
	if _, err := e.deps.Pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, tag, status, started_at)
		select $2, workspace_id, environment_id, id, array[id], 'dashboard', 'v1', 'running', now() from services where id = $1`, svc, running); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/deploy", "/api/v1/deploy?wait=false", "/hooks/deploy/" + svc} {
		code, out := e.ci(t, tok, path, `{"tag":"v2"}`)
		er, _ := out["error"].(map[string]any)
		if code != 409 || er["code"] != "deploy_running" || !strings.Contains(errMessage(out), "already running") ||
			er["deploymentId"] != running.String() || out["deploymentId"] != running.String() ||
			!strings.HasSuffix(fmt.Sprint(out["url"]), "/deployments/"+running.String()) {
			t.Fatalf("%s = %d %v", path, code, out)
		}
	}
	// Malformed requests keep 422 invalid while the deploy runs: a body that
	// is not JSON, and a personal token that does not say what to deploy.
	// The id given can be read back with the same token (review of #1344).
	if code, got := e.ciGet(t, tok, "/api/v1/deploy/"+running.String()); code != 200 || got["status"] != "running" {
		t.Fatalf("reading the running deploy back = %d %v", code, got)
	}
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":`); code != 422 || out["error"].(map[string]any)["code"] != "invalid" {
		t.Fatalf("broken body while a deploy runs = %d %v, want 422 invalid", code, out)
	}
	_, made := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	if code, out := e.ci(t, made["token"].(string), "/api/v1/deploy", `{"tag":"v2"}`); code != 422 || out["error"].(map[string]any)["code"] != "invalid" {
		t.Fatalf("no target while a deploy runs = %d %v, want 422 invalid", code, out)
	}
	// A personal token that names the target is refused the same way (409).
	if code, out := e.ci(t, made["token"].(string), "/api/v1/deploy", `{"target":"`+svc+`","tag":"v2"}`); code != 409 || out["deploymentId"] != running.String() {
		t.Fatalf("personal token while a deploy runs = %d %v, want 409", code, out)
	}
	var n int
	_ = e.deps.Pool.QueryRow(ctx, `select count(*) from deployments`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d deployments, want only the one already running", n)
	}
}

// get sends a CI-style GET with a token.
func (e *env) ciGet(t *testing.T, token, path string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return res.StatusCode, out
}

// #735: a deploy token reads the deployments it may start, and no others.
func TestDeployToken_ReadsItsOwnDeployment(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1.27.3"}`)
	if code != 200 {
		t.Fatalf("deploy = %d %v", code, out)
	}
	id := out["deploymentId"].(string)
	code, got := e.ciGet(t, tok, "/api/v1/deploy/"+id)
	parts, _ := got["parts"].([]any)
	if code != 200 || got["status"] != "succeeded" || len(parts) != 1 || parts[0].(map[string]any)["tag"] != "1.27.3" {
		t.Fatalf("read = %d %v", code, got)
	}
	// Another target's token, or none, sees nothing.
	_, other := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/services", map[string]any{"name": "other", "image": "nginx"})
	_, otherTok := e.deployToken(t, owner, ws, other["id"].(string))
	if code, _ := e.ciGet(t, otherTok, "/api/v1/deploy/"+id); code != 404 {
		t.Fatalf("another target's token = %d, want 404", code)
	}
	if code, _ := e.ciGet(t, "", "/api/v1/deploy/"+id); code != 401 {
		t.Fatalf("no token = %d, want 401", code)
	}
}

// The webhook takes its token in the Authorization header first, so it stays
// out of logs; the address form is the fallback for tools without headers. A
// header that is present is not overridden by the address (#111).
func TestWebhook_HeaderFirst(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	if code, out := e.ci(t, tok, "/hooks/deploy/"+svc, `{"tag":"v7"}`); code != 200 {
		t.Fatalf("webhook with the header = %d %v, want 200", code, out)
	}
	_, made := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	if code, out := e.ci(t, made["token"].(string), "/hooks/deploy/"+svc, `{"tag":"v8"}`); code != 200 {
		t.Fatalf("personal token in the header of the webhook = %d %v, want 200", code, out)
	}
	if code, _ := e.ci(t, "ss_d_wrong", "/hooks/deploy/"+svc+"?t="+tok, `{"tag":"v9"}`); code != 401 {
		t.Fatalf("a bad header with a good address token = %d, want 401", code)
	}
}

// A running deploy the token can't read (one part's deploy, for a token made
// for the part's deploy group) is still 409 deploy_running, but without its
// id or page; one the token can read gives them (review of #1344).
func TestCI_RunningIDOnlyWhenTheTokenCanReadIt(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, _, svc, g := e.project(t, owner, ws)
	if code, out := e.do(owner, "PUT", "/api/v1/workspaces/"+ws+"/services/"+svc+"/group", map[string]any{"groupId": g}); code != 200 {
		t.Fatalf("set group = %d %v", code, out)
	}
	_, tok := e.deployToken(t, owner, ws, g)
	ctx := context.Background()
	insert := func(groupID, serviceID any) uuid.UUID {
		t.Helper()
		id := uuid.New()
		if _, err := e.deps.Pool.Exec(ctx, `delete from deployments`); err != nil {
			t.Fatal(err)
		}
		if _, err := e.deps.Pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, group_id, service_id, service_ids, trigger, tag, status, started_at)
			select $1, workspace_id, environment_id, $2, $3, array[id], 'dashboard', 'v1', 'running', now() from services where id = $4`, id, groupID, serviceID, svc); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insert(nil, svc) // the part alone, from the dashboard
	code, out := e.ci(t, tok, "/api/v1/deploy?wait=false", `{"tag":"v2"}`)
	er, _ := out["error"].(map[string]any)
	if code != 409 || er["code"] != "deploy_running" || er["deploymentId"] != nil || out["deploymentId"] != nil || out["url"] != nil {
		t.Fatalf("a deploy the token can't read = %d %v, want 409 without its id", code, out)
	}
	whole := insert(g, nil) // the whole group
	code, out = e.ci(t, tok, "/api/v1/deploy?wait=false", `{"tag":"v2"}`)
	if code != 409 || out["deploymentId"] != whole.String() {
		t.Fatalf("the group's own deploy = %d %v, want its id", code, out)
	}
	if code, got := e.ciGet(t, tok, "/api/v1/deploy/"+whole.String()); code != 200 {
		t.Fatalf("reading it back = %d %v", code, got)
	}
}
