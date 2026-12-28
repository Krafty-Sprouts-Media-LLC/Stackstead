// #2473: a part that updates its app gets a deploy token of its own, which
// deploys that app and nothing else, belongs to no person, and ends when the
// setting is switched off.
package api_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/selfupdate"
)

// ownToken is the token the part's settings give it now.
func (e *env) ownToken(t *testing.T, svc string) string {
	t.Helper()
	var key string
	if err := e.deps.Pool.QueryRow(context.Background(), `select settings->'selfUpdate'->>'key' from services where id = $1`, svc).Scan(&key); err != nil || key == "" {
		t.Fatalf("no key: %q %v", key, err)
	}
	return selfupdate.Token(e.deps.Box, uuid.MustParse(svc), key)
}

func TestSelfUpdate_DeploysItsOwnAppOnly(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, svc, g := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	set := func(id string, v any) (int, map[string]any) {
		return e.do(owner, "PATCH", base+"/services/"+id+"/settings", map[string]any{"settings": map[string]any{"selfUpdate": v}})
	}
	// Whatever key a caller sends, Stackstead makes its own.
	if code, out := set(svc, map[string]any{"variable": "TEME_STACKSTEAD_TOKEN", "key": "chosen"}); code != 200 {
		t.Fatalf("switch on = %d %v", code, out)
	}
	tok := e.ownToken(t, svc)
	if tok == selfupdate.Token(e.deps.Box, uuid.MustParse(svc), "chosen") {
		t.Fatal("the caller chose the key")
	}

	code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1.27.3"}`)
	if code != 200 {
		t.Fatalf("deploy = %d %v", code, out)
	}
	id := out["deploymentId"].(string)
	if code, got := e.ciGet(t, tok, "/api/v1/deploy/"+id); code != 200 || got["status"] != "succeeded" {
		t.Fatalf("read = %d %v", code, got)
	}

	// Put in a deploy group, the same token deploys the group: nobody makes a new one.
	if code, out := e.do(owner, "PUT", base+"/services/"+svc+"/group", map[string]any{"groupId": g}); code != 200 {
		t.Fatalf("set group = %d %v", code, out)
	}
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1.27.4"}`); code != 200 {
		t.Fatalf("deploy the group = %d %v", code, out)
	}

	// Teme asks whoami whether its token works (#2519): yes, for this group, and it is nobody's.
	if code, who := e.ciGet(t, tok, "/api/v1/whoami"); code != 200 || who["scope"] != "deploy" || who["targetId"] != g || who["workspaceId"] != ws || who["email"] != "" {
		t.Fatalf("whoami = %d %v", code, who)
	}

	// Another part of the workspace is out of its reach, by name or by reading.
	_, other := e.do(owner, "POST", base+"/environments/"+env+"/services", map[string]any{"name": "other", "image": "nginx"})
	otherID := other["id"].(string)
	if code, _ := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1","target":"`+otherID+`"}`); code != 404 {
		t.Fatalf("another part = %d, want 404", code)
	}
	if code, out := set(otherID, map[string]any{"variable": ""}); code != 200 {
		t.Fatalf("switch the other on = %d %v", code, out)
	}
	if code, _ := e.ciGet(t, e.ownToken(t, otherID), "/api/v1/deploy/"+id); code != 404 {
		t.Fatalf("another part's own token reads this deploy: %d", code)
	}

	// It signs nobody in, and never travels in an address.
	if code, _ := e.ciGet(t, tok, base+"/projects"); code != 401 {
		t.Fatalf("as a person = %d, want 401", code)
	}
	if code, _ := e.ci(t, "", "/hooks/deploy/"+g+"?t="+tok, `{"tag":"1.27.5"}`); code != 401 {
		t.Fatalf("in an address = %d, want 401", code)
	}

	// A changed variable keeps the token; off ends it at once; on again makes a new one.
	set(svc, map[string]any{"variable": "OTHER_NAME"})
	if e.ownToken(t, svc) != tok {
		t.Fatal("changing the variable changed the token")
	}
	if code, out := set(svc, nil); code != 200 {
		t.Fatalf("switch off = %d %v", code, out)
	}
	if code, _ := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1.27.6"}`); code != 401 {
		t.Fatalf("switched off = %d, want 401", code)
	}
	if code, _ := e.ciGet(t, tok, "/api/v1/whoami"); code != 401 {
		t.Fatalf("whoami, switched off = %d, want 401", code)
	}
	set(svc, map[string]any{"variable": "OTHER_NAME"})
	if e.ownToken(t, svc) == tok {
		t.Fatal("switched on again with the old token")
	}
	if code, _ := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1.27.6"}`); code != 401 {
		t.Fatalf("the old token = %d, want 401", code)
	}

	// Made up or changed, it is nothing.
	now := e.ownToken(t, svc)
	last := "a"
	if strings.HasSuffix(now, "a") {
		last = "b"
	}
	for _, bad := range []string{now[:len(now)-1] + last, "ss_d_0", "ss_d_0aaaa", now + "a"} {
		if code, _ := e.ci(t, bad, "/api/v1/deploy", `{"tag":"1"}`); code != 401 {
			t.Errorf("%q = %d, want 401", bad, code)
		}
	}

	if code, out := set(svc, map[string]any{"variable": "not a name"}); code != 422 {
		t.Fatalf("a bad name = %d %v", code, out)
	}
}

// A pull request's preview copies the settings, but never updates anything.
func TestSelfUpdate_NotForAPreview(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, svc, _ := e.project(t, owner, ws)
	e.do(owner, "PATCH", "/api/v1/workspaces/"+ws+"/services/"+svc+"/settings", map[string]any{"settings": map[string]any{"selfUpdate": map[string]any{"variable": "T"}}})
	tok := e.ownToken(t, svc)
	if _, err := e.deps.Pool.Exec(context.Background(), `update projects set production_env_id = null where production_env_id = $1`, env); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `update environments set pull_request = 7 where id = $1`, env); err != nil {
		t.Fatal(err)
	}
	if code, _ := e.ci(t, tok, "/api/v1/deploy", `{"tag":"1"}`); code != 401 {
		t.Fatalf("a preview's token = %d, want 401", code)
	}
}
