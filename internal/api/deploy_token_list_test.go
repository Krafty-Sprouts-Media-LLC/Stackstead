// #1339: a deploy token lists its own target's recent deployments, newest
// first, saying only what kind of starter each had.
package api_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func (e *env) ciGetRaw(t *testing.T, token, path string) (int, string) {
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
	return res.StatusCode, string(b)
}

func TestDeployToken_ListsItsTargetsDeployments(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	_, other := e.deployToken(t, owner, ws, svc)
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"v1"}`); code != 200 {
		t.Fatalf("deploy with the token = %d %v", code, out)
	}
	if code, out := e.ci(t, other, "/api/v1/deploy", `{"tag":"v2"}`); code != 200 {
		t.Fatalf("deploy with another token = %d %v", code, out)
	}
	code, byHand := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/services/"+svc+"/deploy", map[string]any{"tag": "v3"})
	if code != 200 {
		t.Fatalf("deploy by hand = %d %v", code, byHand)
	}

	code, out := e.ciGet(t, tok, "/api/v1/deploy")
	items, _ := out["deployments"].([]any)
	if code != 200 || len(items) != 3 {
		t.Fatalf("list = %d %v", code, out)
	}
	want := []struct{ tag, by string }{{"v3", "person"}, {"v2", "anotherToken"}, {"v1", "thisToken"}}
	for i, w := range want {
		d := items[i].(map[string]any)
		if d["tag"] != w.tag || d["startedBy"] != w.by || d["deploymentId"] == nil || d["status"] == nil || d["startedAt"] == nil {
			t.Fatalf("item %d = %v, want tag %s started by %s", i, d, w.tag, w.by)
		}
		if _, ok := d["finishedAt"]; !ok {
			t.Fatalf("item %d has no finishedAt: %v", i, d)
		}
	}
	if items[0].(map[string]any)["deploymentId"] != byHand["deploymentId"] {
		t.Fatalf("newest = %v, want the deploy by hand %v", items[0], byHand["deploymentId"])
	}
	// Who started it is a kind only: never a person's email or a token's name.
	_, raw := e.ciGetRaw(t, tok, "/api/v1/deploy")
	if strings.Contains(raw, "@") || strings.Contains(raw, "github") || strings.Contains(raw, "Token ") {
		t.Fatalf("the list names who started a deploy: %s", raw)
	}

	// A restore is Stackstead's own doing; a rollback or promote is a
	// person's (review of #1345).
	for _, k := range []struct{ trigger, want string }{{"restore", "automatic"}, {"rollback", "person"}, {"promote", "person"}} {
		if _, err := e.deps.Pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, tag, status, created_at)
			select gen_random_uuid(), workspace_id, environment_id, id, array[id], $2, 'k', 'succeeded', now() + interval '1 hour' from services where id = $1`, svc, k.trigger); err != nil {
			t.Fatal(err)
		}
		_, out := e.ciGet(t, tok, "/api/v1/deploy?limit=1")
		if got := out["deployments"].([]any)[0].(map[string]any)["startedBy"]; got != k.want {
			t.Fatalf("%s started by %v, want %s", k.trigger, got, k.want)
		}
		if _, err := e.deps.Pool.Exec(context.Background(), `delete from deployments where tag = 'k'`); err != nil {
			t.Fatal(err)
		}
	}

	// The limit: default 20, capped at 50; nonsense is refused.
	if code, out := e.ciGet(t, tok, "/api/v1/deploy?limit=2"); code != 200 || len(out["deployments"].([]any)) != 2 {
		t.Fatalf("limit=2 = %d %v", code, out)
	}
	if code, out := e.ciGet(t, tok, "/api/v1/deploy?limit=500"); code != 200 || len(out["deployments"].([]any)) != 3 {
		t.Fatalf("limit=500 = %d %v", code, out)
	}
	for _, bad := range []string{"0", "-1", "ten"} {
		if code, out := e.ciGet(t, tok, "/api/v1/deploy?limit="+bad); code != 422 {
			t.Fatalf("limit=%s = %d %v, want 422", bad, code, out)
		}
	}

	// Another target's token sees none of them, and naming this target is 404
	// (not 403), so ids can't be probed.
	_, part := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/services", map[string]any{"name": "other", "image": "nginx"})
	_, otherTarget := e.deployToken(t, owner, ws, part["id"].(string))
	if code, out := e.ciGet(t, otherTarget, "/api/v1/deploy"); code != 200 || len(out["deployments"].([]any)) != 0 {
		t.Fatalf("another target's list = %d %v", code, out)
	}
	for _, q := range []string{"?target=" + svc, "?target=" + uuid.NewString(), "?target=nonsense"} {
		if code, out := e.ciGet(t, otherTarget, "/api/v1/deploy"+q); code != 404 {
			t.Fatalf("another target's token with %s = %d %v, want 404", q, code, out)
		}
	}
	if code, out := e.ciGet(t, tok, "/api/v1/deploy?target="+svc); code != 200 || len(out["deployments"].([]any)) != 3 {
		t.Fatalf("own target named = %d %v", code, out)
	}
	if code, _ := e.ciGet(t, "", "/api/v1/deploy"); code != 401 {
		t.Fatalf("no token = %d, want 401", code)
	}
	_, made := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	if code, _ := e.ciGet(t, made["token"].(string), "/api/v1/deploy"); code != 401 {
		t.Fatalf("personal token = %d, want 401", code)
	}
}
