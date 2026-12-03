// #1247: a delivery that cannot be a signed one from a sender that has a
// secret here is refused before its body is read, the body is capped at
// 1 MB, and the same signed delivery is taken once.
package api_test

import (
	"bufio"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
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

func TestSignedWebhook_BodyOverOneMBIsNotRead(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	id, _ := e.deployToken(t, owner, ws, svc)
	secret := e.webhookSecret(t, owner, ws, id)
	body := `{"action":"published","release":{"tag_name":"v4.1.0"},"pad":"` + strings.Repeat("x", 1<<20+100) + `"}`
	code, out := e.hook(t, "/hooks/deploy/"+svc, body, signGitHub(secret, "release", body))
	if code != 413 || out["deploymentId"] != nil {
		t.Fatalf("a signed delivery over 1 MB = %d %v, want 413", code, out)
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
