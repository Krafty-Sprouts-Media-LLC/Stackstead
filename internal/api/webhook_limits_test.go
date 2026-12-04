// #1247: a delivery that cannot be a signed one from a sender that has a
// secret here is refused before its body is read, the body is capped (25 MB
// for a signed GitHub delivery, #1249; 1 MB otherwise), and the same signed
// delivery is taken once.
package api_test

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
)

// hookUnread sends headers that announce a large body, and only its first
// bytes: an answer comes only if the server refuses without reading the body.
func (e *env) hookUnread(t *testing.T, path string, headers map[string]string) (int, bool) {
	t.Helper()
	u, _ := url.Parse(e.srv.URL)
	conn, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	var req strings.Builder
	req.WriteString("POST " + path + " HTTP/1.1\r\nHost: " + u.Host + "\r\nContent-Type: application/json\r\nContent-Length: 900000\r\n")
	for k, v := range headers {
		req.WriteString(k + ": " + v + "\r\n")
	}
	req.WriteString("\r\n" + `{"action":"published"`) // and nothing more
	if _, err := conn.Write([]byte(req.String())); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return 0, false // no answer: the server is waiting for the body
	}
	_ = res.Body.Close()
	return res.StatusCode, true
}

func TestSignedWebhook_RefusedBeforeTheBodyIsRead(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, plain := e.project(t, owner, ws) // plain: a group, no token with a webhook secret
	id, _ := e.deployToken(t, owner, ws, svc)
	_ = e.webhookSecret(t, owner, ws, id)
	good := "sha256=" + strings.Repeat("ab", 32)
	for name, c := range map[string]struct {
		target  string
		headers map[string]string
	}{
		"event only":      {svc, map[string]string{"X-GitHub-Event": "release"}},
		"not sha256":      {svc, map[string]string{"X-GitHub-Event": "release", "X-Hub-Signature-256": "sha1=" + strings.Repeat("ab", 20)}},
		"short":           {svc, map[string]string{"X-GitHub-Event": "release", "X-Hub-Signature-256": "sha256=abcd"}},
		"not hex":         {svc, map[string]string{"X-GitHub-Event": "release", "X-Hub-Signature-256": "sha256=" + strings.Repeat("zz", 32)}},
		"no secret there": {plain, map[string]string{"X-GitHub-Event": "release", "X-Hub-Signature-256": good}},
		"no such target":  {"0190f5c2-0000-7000-8000-000000000001", map[string]string{"X-GitHub-Event": "release", "X-Hub-Signature-256": good}},
		"bad, no event":   {svc, map[string]string{"X-Hub-Signature-256": "nonsense"}},
	} {
		code, answered := e.hookUnread(t, "/hooks/deploy/"+c.target, c.headers)
		if !answered || code != 401 {
			t.Fatalf("%s: answered %v with %d: the body was read before the refusal", name, answered, code)
		}
	}
}

// bigRelease is a GitHub release event with n assets, each as large as a
// real one (1,684 bytes each in Stackstead's own v1.5.8 release, 2026-12-03).
func bigRelease(tag string, n int) string {
	asset := `{"url":"https://api.github.com/repos/acme/web/releases/assets/123456789","id":123456789,"node_id":"RA_kwDOAbCdEfGhIjKlMnOpQrStUvWx","name":"web-linux-amd64-%04d.tar.gz","label":"","uploader":{"login":"github-actions[bot]","id":41898282,"node_id":"MDM6Qm90NDE4OTgyODI=","avatar_url":"https://avatars.githubusercontent.com/in/15368?v=4","gravatar_id":"","url":"https://api.github.com/users/github-actions%%5Bbot%%5D","html_url":"https://github.com/apps/github-actions","followers_url":"https://api.github.com/users/github-actions%%5Bbot%%5D/followers","following_url":"https://api.github.com/users/github-actions%%5Bbot%%5D/following{/other_user}","gists_url":"https://api.github.com/users/github-actions%%5Bbot%%5D/gists{/gist_id}","starred_url":"https://api.github.com/users/github-actions%%5Bbot%%5D/starred{/owner}{/repo}","subscriptions_url":"https://api.github.com/users/github-actions%%5Bbot%%5D/subscriptions","organizations_url":"https://api.github.com/users/github-actions%%5Bbot%%5D/orgs","repos_url":"https://api.github.com/users/github-actions%%5Bbot%%5D/repos","events_url":"https://api.github.com/users/github-actions%%5Bbot%%5D/events{/privacy}","received_events_url":"https://api.github.com/users/github-actions%%5Bbot%%5D/received_events","type":"Bot","user_view_type":"public","site_admin":false},"content_type":"application/gzip","state":"uploaded","size":12345678,"digest":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","download_count":0,"created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-01T10:00:00Z","browser_download_url":"https://github.com/acme/web/releases/download/v4.1.0/web-linux-amd64-%04d.tar.gz"}`
	parts := make([]string, n)
	for i := range n {
		parts[i] = fmt.Sprintf(asset, i, i)
	}
	return `{"action":"published","release":{"tag_name":"` + tag + `","body":"` + strings.Repeat("Notes. ", 1000) + `","assets":[` + strings.Join(parts, ",") + `]}}`
}

// #1249 item 2: a release with many assets is larger than 1 MB; signed, it
// is read and deploys. (GitHub allows 1,000 assets: about 1.7 MB.)
func TestSignedWebhook_ALargeSignedReleaseDeploys(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	body := bigRelease("v4.1.0", 1000)
	if len(body) < 3<<19 {
		t.Fatalf("the release is only %d bytes", len(body))
	}
	code, out := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(secret, "release", body))
	if code != 202 || out["deploymentId"] == nil {
		t.Fatalf("a signed release of %d bytes = %d %v, want 202", len(body), code, out)
	}
}

// Over GitHub's own cap (25 MB), nothing is read.
func TestSignedWebhook_BodyOverGitHubsCapIsNotRead(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	body := `{"action":"published","release":{"tag_name":"v4.1.0"},"pad":"` + strings.Repeat("x", 25<<20) + `"}`
	code, out := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(secret, "release", body))
	if code != 413 || out["deploymentId"] != nil {
		t.Fatalf("a signed delivery over 25 MB = %d %v, want 413", code, out)
	}
}

// A GitLab delivery, whose token proves nothing about a large body's
// purpose, stays capped at 1 MB.
func TestGitLabWebhook_BodyOverOneMBIsNotRead(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	body := `{"object_kind":"tag_push","ref":"refs/tags/v4.1.0","pad":"` + strings.Repeat("x", 1<<20+100) + `"}`
	code, _ := e.hook(t, "/hooks/deploy/"+svc, body, map[string]string{"X-Gitlab-Token": secret, "X-Gitlab-Event": "Tag Push Hook"})
	if code != 413 {
		t.Fatalf("a GitLab delivery over 1 MB = %d, want 413", code)
	}
}

func TestSignedWebhook_TheSameDeliveryDeploysOnce(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	body := `{"action":"published","release":{"tag_name":"v4.1.0"}}`
	h := signGitHub(secret, "release", body)
	code, out := e.hook(t, "/hooks/deploy/"+svc, body, h)
	if code != 202 || out["deploymentId"] == nil {
		t.Fatalf("first = %d %v", code, out)
	}
	e.deployDone(t, owner, ws, out["deploymentId"].(string))
	// Sent again, with another delivery id: the signed body is the same.
	h["X-GitHub-Delivery"] = "99999999-cc78-11e3-81ab-4c9367dc0958"
	code, out = e.hook(t, "/hooks/deploy/"+svc, body, h)
	if code != 200 || out["status"] != "ignored" || out["deploymentId"] != nil {
		t.Fatalf("the same delivery again = %d %v, want 200 ignored", code, out)
	}
	// Another delivery (another body) still deploys.
	body2 := `{"action":"published","release":{"tag_name":"v4.2.0"}}`
	code, out = e.hook(t, "/hooks/deploy/"+svc, body2, signGitHub(secret, "release", body2))
	if code != 202 || out["deploymentId"] == nil {
		t.Fatalf("a new delivery = %d %v", code, out)
	}
}

// hookStalled opens a delivery that announces a large body, sends a little
// of it, and then nothing: it holds a place among the large deliveries
// until the server gives up on it.
func (e *env) hookStalled(t *testing.T, path string, headers map[string]string) net.Conn {
	t.Helper()
	u, _ := url.Parse(e.srv.URL)
	conn, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	var req strings.Builder
	req.WriteString("POST " + path + " HTTP/1.1\r\nHost: " + u.Host + "\r\nContent-Type: application/json\r\nContent-Length: 2000000\r\n")
	for k, v := range headers {
		req.WriteString(k + ": " + v + "\r\n")
	}
	req.WriteString("\r\n" + `{"action":"published"`)
	if _, err := conn.Write([]byte(req.String())); err != nil {
		t.Fatal(err)
	}
	return conn
}

// #1249 review: senders that stall cannot hold the large-delivery places:
// a large delivery waiting for one is answered "busy" at once, and once the
// stalled ones are given up, a large delivery deploys again.
func TestSignedWebhook_StalledSendersCannotHoldTheWayForever(t *testing.T) {
	defer api.SetHookWaits(300*time.Millisecond, 2*time.Second)()
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	forged := map[string]string{"X-GitHub-Event": "release", "X-Hub-Signature-256": "sha256=" + strings.Repeat("ab", 32)}
	e.hookStalled(t, "/hooks/deploy/"+svc, forged)
	e.hookStalled(t, "/hooks/deploy/"+svc, forged)
	time.Sleep(200 * time.Millisecond) // both hold a place now
	body := bigRelease("v4.1.0", 1000)
	start := time.Now()
	code, out := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(secret, "release", body))
	if code != 503 || time.Since(start) > 3*time.Second {
		t.Fatalf("a large delivery behind two stalled ones = %d %v after %v, want 503 at once", code, out, time.Since(start))
	}
	time.Sleep(2500 * time.Millisecond) // the stalled ones are given up
	code, out = e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(secret, "release", body))
	if code != 202 || out["deploymentId"] == nil {
		t.Fatalf("after the stalled senders were given up = %d %v, want 202", code, out)
	}
}

// A body announced over the cap is refused without reading it.
func TestSignedWebhook_AnnouncedOverTheCapIsRefusedUnread(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	_ = e.webhookSecret(t, owner, ws, id)
	u, _ := url.Parse(e.srv.URL)
	conn, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	req := "POST /hooks/deploy/" + svc + " HTTP/1.1\r\nHost: " + u.Host + "\r\nContent-Type: application/json\r\nContent-Length: 30000000\r\nX-GitHub-Event: release\r\nX-Hub-Signature-256: sha256=" + strings.Repeat("ab", 32) + "\r\n\r\n{"
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil || res.StatusCode != 413 {
		t.Fatalf("a body announced at 30 MB: %v %v, want 413 unread", res, err)
	}
}

// #1249 review of #1264: large deliveries take places per target, so a
// sender stalling one app's webhook cannot keep another app's large
// deliveries out.
func TestSignedWebhook_OneTargetsStalledSendersDoNotBlockAnother(t *testing.T) {
	defer api.SetHookWaits(300*time.Millisecond, 2*time.Second)()
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, envID, svcA, _ := e.project(t, owner, ws)
	idA, _ := e.deployToken(t, owner, ws, svcA)
	_ = e.webhookSecret(t, owner, ws, idA)
	_, made := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+envID+"/services", map[string]any{"name": "shop", "image": "nginx"})
	svcB := made["id"].(string)
	idB, _ := e.deployToken(t, owner, ws, svcB)
	secretB := e.webhookSecret(t, owner, ws, idB)
	forged := map[string]string{"X-GitHub-Event": "release", "X-Hub-Signature-256": "sha256=" + strings.Repeat("ab", 32)}
	e.hookStalled(t, "/hooks/deploy/"+svcA, forged)
	e.hookStalled(t, "/hooks/deploy/"+svcA, forged)
	for deadline := time.Now().Add(5 * time.Second); api.HookPlacesInUse() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("setup: no stalled sender holds svcA's place")
		}
	}
	body := bigRelease("v4.2.0", 1000)
	code, out := e.hook(t, "/hooks/deploy/"+svcB, body, signGitHub(secretB, "release", body))
	if code != 202 || out["deploymentId"] == nil {
		t.Fatalf("another app's large delivery while one app's senders stall = %d %v, want 202", code, out)
	}
}
