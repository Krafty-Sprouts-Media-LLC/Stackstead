// Tests for connecting GitHub through the API: an instance admin creates the
// app (GitHub redirects back with a code and the state), a workspace admin
// installs it (GitHub redirects back with the installation), and the
// workspace lists it. Only instance admins create the app, and a state
// cannot be used by someone else.
package api_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

func fakeGitHubAPI(t *testing.T) *httptest.Server {
	t.Helper()
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /app-manifests/{code}/conversions", func(w http.ResponseWriter, r *http.Request) {
		pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 9001, "slug": "stackstead-panel", "client_id": "Iv1.abc", "client_secret": "cs",
			"webhook_secret": "ws", "pem": string(pemKey), "owner": map[string]any{"login": "harbourpine"}})
	})
	mux.HandleFunc("GET /app/installations/42", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 42, "account": map[string]any{"login": "harbourpine", "type": "Organization"}})
	})
	// Installation 43 is real, but belongs to an account the person cannot reach.
	mux.HandleFunc("GET /app/installations/43", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 43, "account": map[string]any{"login": "someone-else", "type": "Organization"}})
	})
	mux.HandleFunc("POST /app/installations/43/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "ghs_y", "expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["code"] != "good-code" {
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "bad_verification_code"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_person"})
	})
	mux.HandleFunc("GET /user/installations", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"installations": []any{map[string]any{"id": 42}}})
	})
	mux.HandleFunc("GET /user/installations/42/repositories", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"repositories": []any{map[string]any{"id": 7, "permissions": map[string]any{"admin": true}}}})
	})
	mux.HandleFunc("POST /app/installations/42/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "ghs_x", "expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
	})
	mux.HandleFunc("GET /installation/repositories", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"repositories": []any{map[string]any{"id": 7, "full_name": "harbourpine/booking", "default_branch": "main", "private": true}}})
	})
	// The app's webhook (#1657): it starts at another control server's address.
	hookURL := "https://old.example/hooks/github"
	mux.HandleFunc("GET /app/hook/config", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"url": hookURL, "content_type": "json"})
	})
	mux.HandleFunc("PATCH /app/hook/config", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		hookURL, _ = in["url"].(string)
		_ = json.NewEncoder(w).Encode(in)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// get sends a GET without following redirects, as a browser arriving from GitHub would see it.
func (e *env) get(c *http.Client, path string) *http.Response {
	e.t.Helper()
	nc := *c
	nc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := nc.Get(e.srv.URL + path)
	if err != nil {
		e.t.Fatal(err)
	}
	_ = res.Body.Close()
	return res
}

func stateOf(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state")
}

func TestGitHub_ConnectAndInstallThroughTheAPI(t *testing.T) {
	gh := fakeGitHubAPI(t)
	e := newEnv(t)
	e.srv.Close()
	e.deps.Actions = actions.NewRegistry(e.deps.Pool) // NewRouter registers the actions again
	e.deps.GitHubClient = &github.Client{API: gh.URL, Web: gh.URL, HTTP: gh.Client()}
	e.srv = httptest.NewServer(api.NewRouter(e.deps))
	t.Cleanup(e.srv.Close)
	owner, ws := e.admin()
	dev, _ := e.join(owner, ws, "dev@example.com", "admin") // a workspace admin, not an instance admin

	if code, _ := e.do(dev, "POST", "/api/v1/admin/github/connect", map[string]any{}); code != 403 {
		t.Fatalf("connect by a non-instance-admin = %d, want 403", code)
	}
	code, out := e.do(owner, "POST", "/api/v1/admin/github/connect", map[string]any{"org": "harbourpine"})
	if code != 200 || !strings.HasPrefix(out["url"].(string), "https://github.com/organizations/harbourpine/settings/apps/new?state=") {
		t.Fatalf("connect = %d %v", code, out)
	}
	state := stateOf(t, out["url"].(string))
	// Someone else cannot finish it.
	if res := e.get(dev, "/api/v1/github/manifest?code=abc&state="+state); res.StatusCode == http.StatusSeeOther && strings.Contains(res.Header.Get("Location"), "created") {
		t.Fatal("another person finished the setup")
	}
	code, out = e.do(owner, "POST", "/api/v1/admin/github/connect", map[string]any{})
	if code != 200 {
		t.Fatalf("connect again = %d %v", code, out)
	}
	res := e.get(owner, "/api/v1/github/manifest?code=abc&state="+stateOf(t, out["url"].(string)))
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/github?step=created" {
		t.Fatalf("manifest callback = %d %s", res.StatusCode, res.Header.Get("Location"))
	}

	code, out = e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/github/install", map[string]any{})
	if code != 200 || !strings.HasPrefix(out["url"].(string), "https://github.com/apps/stackstead-panel/installations/new?state=") {
		t.Fatalf("install link = %d %v", code, out)
	}
	// The installation number in the address can be made up (#157): one the
	// person cannot reach on GitHub is refused, and so is a return without
	// GitHub's code. Neither links anything.
	installLink := func() string {
		t.Helper()
		code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/github/install", map[string]any{})
		if code != 200 {
			t.Fatalf("install link = %d %v", code, out)
		}
		return stateOf(t, out["url"].(string))
	}
	for _, q := range []string{"installation_id=43&setup_action=install&code=good-code", "installation_id=42&setup_action=install", "installation_id=42&setup_action=install&code=stale"} {
		res = e.get(owner, "/api/v1/github/installed?"+q+"&state="+installLink())
		loc := res.Header.Get("Location")
		if res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/github?step=failed&ref=") || strings.Contains(loc, "message") {
			t.Fatalf("%s: callback = %d %s, want a refusal carrying only a reference", q, res.StatusCode, loc)
		}
		// The reason is kept for the person who was setting GitHub up, and only for them (#185).
		ref := strings.TrimPrefix(loc, "/github?step=failed&ref=")
		if code, out := e.do(owner, "GET", "/api/v1/github/failures/"+ref, nil); code != 200 || out["message"] == "" {
			t.Fatalf("%s: reason = %d %v", q, code, out)
		}
		if code, _ := e.do(dev, "GET", "/api/v1/github/failures/"+ref, nil); code != 404 {
			t.Fatalf("%s: someone else read the reason: %d", q, code)
		}
	}
	if _, st := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/github", nil); len(st["installations"].([]any)) != 0 {
		t.Fatalf("a refused return still linked an installation: %v", st["installations"])
	}
	res = e.get(owner, "/api/v1/github/installed?installation_id=42&setup_action=install&code=good-code&state="+stateOf(t, out["url"].(string)))
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/github?step=installed&ws="+ws {
		t.Fatalf("installed callback = %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	code, out = e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/github", nil)
	insts, _ := out["installations"].([]any)
	if code != 200 || out["connected"] != true || len(insts) != 1 || insts[0].(map[string]any)["accountLogin"] != "harbourpine" {
		t.Fatalf("github = %d %v", code, out)
	}
}

// GitHub's deliveries come to one address with no session: the signature is
// what lets them in.
func TestGitHub_WebhookAddressTakesOnlySignedDeliveries(t *testing.T) {
	gh := fakeGitHubAPI(t)
	e := newEnv(t)
	e.srv.Close()
	e.deps.Actions = actions.NewRegistry(e.deps.Pool)
	e.deps.GitHubClient = &github.Client{API: gh.URL, Web: gh.URL, HTTP: gh.Client()}
	e.srv = httptest.NewServer(api.NewRouter(e.deps))
	t.Cleanup(e.srv.Close)
	owner, _ := e.admin()

	body := []byte(`{"zen":"Keep it logically awesome."}`)
	mac := hmac.New(sha256.New, []byte("ws"))
	mac.Write(body)
	good := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	deliver := func(signature string) int {
		t.Helper()
		req, _ := http.NewRequest("POST", e.srv.URL+"/hooks/github", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-GitHub-Event", "ping")
		req.Header.Set("X-GitHub-Delivery", "ping-1")
		req.Header.Set("X-GitHub-Hook-Installation-Target-Id", "9001")
		req.Header.Set("X-Hub-Signature-256", signature)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	if code := deliver(good); code != 401 {
		t.Fatalf("a delivery before GitHub is connected answered %d, want 401", code)
	}
	code, out := e.do(owner, "POST", "/api/v1/admin/github/connect", map[string]any{})
	if code != 200 {
		t.Fatalf("connect = %d %v", code, out)
	}
	if res := e.get(owner, "/api/v1/github/manifest?code=abc&state="+stateOf(t, out["url"].(string))); res.Header.Get("Location") != "/github?step=created" {
		t.Fatalf("manifest callback = %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if code := deliver("sha256=" + strings.Repeat("0", 64)); code != 401 {
		t.Fatalf("a delivery with the wrong signature answered %d, want 401", code)
	}
	if code := deliver(good); code != 200 {
		t.Fatalf("a signed delivery answered %d, want 200", code)
	}
}

// #1657: Send pushes here is for instance admins who give their password
// again; it points the app's webhook at this control server.
func TestHookPointNeedsInstanceAdminAndReauth(t *testing.T) {
	gh := fakeGitHubAPI(t)
	e := newEnv(t)
	e.srv.Close()
	e.deps.Actions = actions.NewRegistry(e.deps.Pool)
	e.deps.GitHubClient = &github.Client{API: gh.URL, Web: gh.URL, HTTP: gh.Client()}
	e.srv = httptest.NewServer(api.NewRouter(e.deps))
	t.Cleanup(e.srv.Close)
	owner, ws := e.admin()
	dev, _ := e.join(owner, ws, "dev@example.com", "admin")
	_, out := e.do(owner, "POST", "/api/v1/admin/github/connect", map[string]any{})
	if res := e.get(owner, "/api/v1/github/manifest?code=abc&state="+stateOf(t, out["url"].(string))); res.Header.Get("Location") != "/github?step=created" {
		t.Fatalf("manifest = %s", res.Header.Get("Location"))
	}
	path := "/api/v1/admin/github/hook/point"
	if code, _ := e.do(dev, "POST", path, map[string]any{"password": "a long password"}); code != 403 {
		t.Fatalf("a workspace admin = %d, want 403", code)
	}
	if code, out := e.do(owner, "POST", path, map[string]any{}); code == 200 {
		t.Fatalf("no password = %d %v", code, out)
	}
	if code, out := e.do(owner, "POST", path, map[string]any{"password": "not it"}); code == 200 {
		t.Fatalf("a wrong password = %d %v", code, out)
	}
	code, out := e.do(owner, "POST", path, map[string]any{"password": "a long password"})
	to, _ := out["hookUrl"].(string)
	if code != 200 || !strings.HasSuffix(to, "/hooks/github") {
		t.Fatalf("send pushes here = %d %v", code, out)
	}
	res, err := http.Get(gh.URL + "/app/hook/config")
	if err != nil {
		t.Fatal(err)
	}
	var now map[string]any
	_ = json.NewDecoder(res.Body).Decode(&now)
	_ = res.Body.Close()
	if now["url"] != to {
		t.Fatalf("GitHub sends to %v, want %s", now["url"], to)
	}
	var said string
	_ = e.deps.Pool.QueryRow(t.Context(), `select summary from activity where action = 'github.hook.point'`).Scan(&said)
	if !strings.Contains(said, "it sent them to https://old.example/hooks/github") {
		t.Fatalf("activity = %q", said)
	}
	// The page reads where GitHub sends pushes, and the callback note until Done.
	_, st := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/github", nil)
	app, _ := st["app"].(map[string]any)
	if app["hookIsHere"] != true || app["hookUrl"] != to || app["callbackDone"] != false || !strings.HasSuffix(app["callbackUrl"].(string), "/api/v1/github/installed") {
		t.Fatalf("status = %v", app)
	}
	if code, _ := e.do(dev, "POST", "/api/v1/admin/github/callback-done", map[string]any{}); code != 403 {
		t.Fatalf("callback done by a workspace admin = %d", code)
	}
	if code, out := e.do(owner, "POST", "/api/v1/admin/github/callback-done", map[string]any{}); code != 200 {
		t.Fatalf("callback done = %d %v", code, out)
	}
	_, st = e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/github", nil)
	if st["app"].(map[string]any)["callbackDone"] != true {
		t.Fatalf("status after Done = %v", st["app"])
	}
}
