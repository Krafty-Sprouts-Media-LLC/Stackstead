// #111: the deploy webhook takes the provider's signed form, so no token
// travels in the address: GitHub's X-Hub-Signature-256 (an HMAC of the body
// with a webhook secret made for one deploy token) and GitLab's
// X-Gitlab-Token. A missing or wrong signature is refused with no detail.
// Old webhook addresses (?t=) keep working, and the token is marked so the
// dashboard can say which still use them.
package api_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// hook sends a webhook delivery with the given headers.
func (e *env) hook(t *testing.T, path, body string, headers map[string]string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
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

// signGitHub signs body as GitHub does: sha256= and the hex HMAC-SHA256 of the
// raw body with the webhook's secret.
func signGitHub(secret, event, body string) map[string]string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(body))
	return map[string]string{"X-GitHub-Event": event, "X-GitHub-Delivery": "72d3162e-cc78-11e3-81ab-4c9367dc0958",
		"User-Agent": "GitHub-Hookshot/044aadd", "X-Hub-Signature-256": "sha256=" + hex.EncodeToString(m.Sum(nil))}
}

// webhookSecret makes a webhook secret for a deploy token (shown once).
func (e *env) webhookSecret(t *testing.T, c *http.Client, ws, id string) string {
	t.Helper()
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens/"+id+"/webhook-secret", nil)
	if code != 200 || out["secret"] == nil {
		t.Fatalf("webhook secret = %d %v", code, out)
	}
	return out["secret"].(string)
}

// deployDone waits for a deployment the webhook queued to finish.
func (e *env) deployDone(t *testing.T, c *http.Client, ws, id string) map[string]any {
	t.Helper()
	for range 100 {
		_, d := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/deployments/"+id, nil)
		if d["status"] != "queued" && d["status"] != "running" {
			return d
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("deployment %s never finished", id)
	return nil
}

// tokenRow is one token as the dashboard's list shows it.
func (e *env) tokenRow(t *testing.T, c *http.Client, ws, id string) map[string]any {
	t.Helper()
	_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/tokens", nil)
	for _, x := range out["tokens"].([]any) {
		if m := x.(map[string]any); m["id"] == id {
			return m
		}
	}
	t.Fatalf("token %s not listed: %v", id, out)
	return nil
}

func TestSignedWebhook_GitHubReleaseDeploysItsTag(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	if row := e.tokenRow(t, owner, ws, id); row["hasWebhookSecret"] != true {
		t.Fatalf("the list does not say the token has a webhook secret: %v", row)
	}
	body := `{"action":"published","release":{"tag_name":"v4.1.0","html_url":"https://github.com/org/app/releases/tag/v4.1.0"},"repository":{"full_name":"org/app"}}`
	// GitHub gives up on a delivery after 10 seconds: the answer comes at once.
	code, out := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(secret, "release", body))
	if code != 202 || out["status"] != "queued" || out["deploymentId"] == nil {
		t.Fatalf("signed release = %d %v", code, out)
	}
	_, d := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/deployments/"+out["deploymentId"].(string), nil)
	if d["tag"] != "v4.1.0" {
		t.Fatalf("deployed tag = %v", d["tag"])
	}
}

func TestSignedWebhook_RefusedWithNoDetail(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	body := `{"action":"published","release":{"tag_name":"v4.1.0"}}`

	wrong := signGitHub("not-the-secret", "release", body)
	tampered := signGitHub(secret, "release", body)
	missing := signGitHub(secret, "release", body)
	delete(missing, "X-Hub-Signature-256")
	malformed := signGitHub(secret, "release", body)
	malformed["X-Hub-Signature-256"] = "sha1=abc"
	gitlabWrong := map[string]string{"X-Gitlab-Event": "Tag Push Hook", "X-Gitlab-Token": "not-the-secret"}

	var messages []string
	for name, c := range map[string]struct {
		body    string
		headers map[string]string
	}{
		"wrong secret":   {body, wrong},
		"changed body":   {strings.Replace(body, "v4.1.0", "v6.6.6", 1), tampered},
		"no signature":   {body, missing},
		"malformed":      {body, malformed},
		"GitLab, wrong":  {`{"object_kind":"tag_push","ref":"refs/tags/v1"}`, gitlabWrong},
		"another target": {body, signGitHub(secret, "release", body)},
	} {
		path := "/hooks/deploy/" + svc
		if name == "another target" {
			path = "/hooks/deploy/0190f5c2-0000-7000-8000-000000000001"
		}
		code, out := e.hook(t, path, c.body, c.headers)
		er, _ := out["error"].(map[string]any)
		if code != 401 || er == nil || out["deploymentId"] != nil {
			t.Fatalf("%s: %d %v, want 401", name, code, out)
		}
		if _, has := er["detail"]; has {
			t.Fatalf("%s: the refusal says why: %v", name, er)
		}
		messages = append(messages, er["message"].(string))
	}
	for _, m := range messages {
		if m != messages[0] {
			t.Fatalf("refusals differ, so they tell a sender what was wrong: %q", messages)
		}
	}
}

func TestSignedWebhook_PingAndEventsWithNothingToDeploy(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	ping := `{"zen":"Keep it logically awesome.","hook_id":1}`
	if code, out := e.hook(t, "/hooks/deploy/"+svc, ping, signGitHub(secret, "ping", ping)); code != 200 || out["deploymentId"] != nil {
		t.Fatalf("ping = %d %v", code, out)
	}
	for _, c := range []struct{ event, body string }{
		{"push", `{"ref":"refs/heads/main","after":"9f1c","deleted":false}`},
		{"push", `{"ref":"refs/tags/v2","after":"0000000000000000000000000000000000000000","deleted":true}`},
		{"release", `{"action":"edited","release":{"tag_name":"v2"}}`},
		{"issues", `{"action":"opened"}`},
	} {
		code, out := e.hook(t, "/hooks/deploy/"+svc, c.body, signGitHub(secret, c.event, c.body))
		if code != 202 || out["status"] != "ignored" || out["deploymentId"] != nil {
			t.Fatalf("%s %s = %d %v, want ignored", c.event, c.body, code, out)
		}
	}
	// A pushed tag deploys that tag.
	push := `{"ref":"refs/tags/v2.0.1","after":"9f1c","deleted":false,"created":true}`
	if code, out := e.hook(t, "/hooks/deploy/"+svc, push, signGitHub(secret, "push", push)); code != 202 || out["status"] != "queued" {
		t.Fatalf("tag push = %d %v", code, out)
	}
}

// GitHub can send form-encoded deliveries: the signature covers the raw body,
// and the event is in its payload field.
func TestSignedWebhook_GitHubFormEncoded(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	body := "payload=" + url.QueryEscape(`{"action":"published","release":{"tag_name":"v7.0.0"}}`)
	h := signGitHub(secret, "release", body)
	h["Content-Type"] = "application/x-www-form-urlencoded"
	if code, out := e.hook(t, "/hooks/deploy/"+svc, body, h); code != 202 || out["status"] != "queued" {
		t.Fatalf("form-encoded release = %d %v", code, out)
	}
}

func TestSignedWebhook_GitLabTokenTagPush(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	body := `{"object_kind":"tag_push","ref":"refs/tags/v3.2.0","before":"0000000000000000000000000000000000000000","after":"82b3d5ae"}`
	h := map[string]string{"X-Gitlab-Event": "Tag Push Hook", "X-Gitlab-Token": secret}
	code, out := e.hook(t, "/hooks/deploy/"+svc, body, h)
	if code != 202 || out["status"] != "queued" {
		t.Fatalf("GitLab tag push = %d %v", code, out)
	}
	_, d := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/deployments/"+out["deploymentId"].(string), nil)
	if d["tag"] != "v3.2.0" {
		t.Fatalf("deployed tag = %v", d["tag"])
	}
	e.deployDone(t, owner, ws, out["deploymentId"].(string))
	release := `{"object_kind":"release","action":"create","tag":"v3.3.0"}`
	h["X-Gitlab-Event"] = "Release Hook"
	if code, out := e.hook(t, "/hooks/deploy/"+svc, release, h); code != 202 || out["status"] != "queued" {
		t.Fatalf("GitLab release = %d %v", code, out)
	}
	deleted := `{"object_kind":"tag_push","ref":"refs/tags/v3.2.0","after":"0000000000000000000000000000000000000000"}`
	h["X-Gitlab-Event"] = "Tag Push Hook"
	if code, out := e.hook(t, "/hooks/deploy/"+svc, deleted, h); code != 202 || out["status"] != "ignored" {
		t.Fatalf("GitLab tag deleted = %d %v", code, out)
	}
}

// A revoked token's webhook secret stops working with it; a new secret
// replaces the old one at once.
func TestSignedWebhook_SecretFollowsTheToken(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	old := e.webhookSecret(t, owner, ws, id)
	fresh := e.webhookSecret(t, owner, ws, id)
	body := `{"action":"published","release":{"tag_name":"v1"}}`
	if code, _ := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(old, "release", body)); code != 401 {
		t.Fatalf("the replaced secret = %d, want 401", code)
	}
	if code, _ := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(fresh, "release", body)); code != 202 {
		t.Fatalf("the new secret = %d, want 202", code)
	}
	e.do(owner, "DELETE", "/api/v1/workspaces/"+ws+"/tokens/"+id, nil)
	if code, _ := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(fresh, "release", body)); code != 401 {
		t.Fatalf("a revoked token's secret = %d, want 401", code)
	}
	// Only a deploy token has one.
	_, made := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "personal"})
	if code, _ := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens/"+made["id"].(string)+"/webhook-secret", nil); code == 200 {
		t.Fatal("a personal token got a webhook secret")
	}
}

// An old webhook address keeps deploying (never break a deploy that runs
// today), and the token says so until it is rotated, which retires the value
// that was in the address.
func TestWebhookAddress_StillWorksAndIsMarked(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, tok := e.deployToken(t, owner, ws, svc)
	if row := e.tokenRow(t, owner, ws, id); row["addressUsedAt"] != nil {
		t.Fatalf("a new token is marked: %v", row)
	}
	if code, out := e.ci(t, "", "/hooks/deploy/"+svc+"?t="+tok, `{"tag":"v5"}`); code != 200 {
		t.Fatalf("webhook address = %d %v", code, out)
	}
	if row := e.tokenRow(t, owner, ws, id); row["addressUsedAt"] == nil {
		t.Fatalf("the token is not marked as used in an address: %v", row)
	}
	// The header form does not mark it.
	id2, tok2 := e.deployToken(t, owner, ws, svc)
	e.ci(t, tok2, "/hooks/deploy/"+svc, `{"tag":"v6"}`)
	if row := e.tokenRow(t, owner, ws, id2); row["addressUsedAt"] != nil {
		t.Fatalf("the header form marked the token: %v", row)
	}
	e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/tokens/"+id+"/rotate", nil)
	if row := e.tokenRow(t, owner, ws, id); row["addressUsedAt"] != nil {
		t.Fatalf("rotating did not clear the mark: %v", row)
	}
}

// #111 review: an old GitLab webhook made with ?t= keeps deploying even when
// GitLab also sends a secret token of its own.
func TestWebhookAddress_GitLabWithItsOwnSecretTokenStillWorks(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	body := `{"object_kind":"release","action":"create","tag":"v8.0.0"}`
	h := map[string]string{"X-Gitlab-Event": "Release Hook", "X-Gitlab-Token": "something-of-theirs"}
	if code, out := e.hook(t, "/hooks/deploy/"+svc+"?t="+tok, body, h); code != 200 {
		t.Fatalf("old GitLab address = %d %v", code, out)
	}
}

// #111 review: a pre-release deploys nothing; an expired token's secret and
// one whose maker can no longer deploy are refused.
func TestSignedWebhook_PrereleaseExpiryAndCreatorAccess(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	pre := `{"action":"published","release":{"tag_name":"v9.0.0-rc.1","prerelease":true}}`
	if code, out := e.hook(t, "/hooks/deploy/"+svc, pre, signGitHub(secret, "release", pre)); code != 202 || out["status"] != "ignored" {
		t.Fatalf("pre-release = %d %v", code, out)
	}
	body := `{"action":"published","release":{"tag_name":"v9.0.0"}}`
	ctx := context.Background()
	if _, err := e.deps.Pool.Exec(ctx, `update memberships set role = 'viewer' where user_id = (select user_id from api_tokens where id = $1)`, id); err != nil {
		t.Fatal(err)
	}
	if code, out := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(secret, "release", body)); code != 401 || out["deploymentId"] != nil {
		t.Fatalf("maker is a viewer now = %d %v", code, out)
	}
	if _, err := e.deps.Pool.Exec(ctx, `update memberships set role = 'owner' where user_id = (select user_id from api_tokens where id = $1)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(ctx, `update api_tokens set expires_at = now() - interval '1 minute' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if code, _ := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(secret, "release", body)); code != 401 {
		t.Fatalf("expired token's secret = %d, want 401", code)
	}
}
