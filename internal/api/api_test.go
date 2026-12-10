// Tests for the HTTP API: setup, sign-in, 2FA, workspaces, invites, Activity and errors.
package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/pquerna/otp/totp"
)

type env struct {
	t    *testing.T
	srv  *httptest.Server
	deps api.Deps
	tok  string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, nil)
}

// newEnvWith is newEnv with a change to the dependencies before the server starts.
func newEnvWith(t *testing.T, change func(*api.Deps)) *env {
	t.Helper()
	api.ForgetCleaners() // a database at the same address must not reuse one
	pool := dbtest.New(t)
	box, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "master.key"))
	if err != nil {
		t.Fatal(err)
	}
	store := tenancy.NewStore(pool)
	d := api.Deps{
		Pool:      pool,
		Store:     store,
		Sessions:  auth.NewSessions(pool),
		TOTP:      auth.NewTOTP(box, pool),
		Limiter:   auth.NewLimiter(5, 15*time.Minute, time.Now),
		Setup:     auth.NewSetup(pool, store, t.TempDir(), "https://control.example.com", func(string, ...any) {}),
		Actions:   actions.NewRegistry(pool),
		Box:       box,
		PublicURL: "https://control.example.com",
		Now:       time.Now,
		Logf:      t.Logf,
	}
	if change != nil {
		change(&d)
	}
	tok, _, err := d.Setup.EnsureToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.NewRouter(d))
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, deps: d, tok: tok}
}

// client returns a fresh browser-like client with its own cookie jar.
func (e *env) client() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func (e *env) do(c *http.Client, method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	// Like the dashboard: every change is marked as JSON, with or without a body.
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var out map[string]any
	raw, _ := io.ReadAll(res.Body)
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

func errCode(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

func errMessage(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	s, _ := e["message"].(string)
	return s
}

// admin completes setup and returns the signed-in admin's client and workspace id.
func (e *env) admin() (*http.Client, string) {
	e.t.Helper()
	c := e.client()
	code, out := e.do(c, "POST", "/api/v1/setup", map[string]any{"token": e.tok, "email": "k@example.com", "password": "a long password", "workspaceName": "Harbour & Pine Studio"})
	if code != 201 {
		e.t.Fatalf("setup = %d %v", code, out)
	}
	_, me := e.do(c, "GET", "/api/v1/me", nil)
	ws := me["workspaces"].([]any)[0].(map[string]any)["id"].(string)
	return c, ws
}

func TestSetupFlow_StatusThenComplete(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	if code, out := e.do(c, "GET", "/api/v1/setup/status", nil); code != 200 || out["needed"] != true {
		t.Fatalf("status before = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", "/api/v1/setup", map[string]any{"token": "wrong", "email": "k@example.com", "password": "a long password", "workspaceName": "W"}); code != 403 {
		t.Fatalf("wrong token = %d %v", code, out)
	}
	e.admin()
	if code, out := e.do(c, "GET", "/api/v1/setup/status", nil); code != 200 || out["needed"] != false {
		t.Fatalf("status after = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", "/api/v1/setup", map[string]any{"token": e.tok, "email": "x@example.com", "password": "a long password", "workspaceName": "W"}); code != 409 || errCode(out) != "setup_done" {
		t.Fatalf("second setup = %d %v", code, out)
	}
}

func TestSetup_SignsInAsInstanceAdmin(t *testing.T) {
	e := newEnv(t)
	c, _ := e.admin()
	_, me := e.do(c, "GET", "/api/v1/me", nil)
	u := me["user"].(map[string]any)
	if u["instanceAdmin"] != true || u["email"] != "k@example.com" {
		t.Fatalf("me = %v", me)
	}
	ws := me["workspaces"].([]any)[0].(map[string]any)
	if ws["role"] != "owner" || ws["name"] != "Harbour & Pine Studio" {
		t.Fatalf("workspace = %v", ws)
	}
}

func TestLogin_WrongPasswordGeneric401(t *testing.T) {
	e := newEnv(t)
	e.admin()
	c := e.client()
	code1, out1 := e.do(c, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "not the password"})
	code2, out2 := e.do(c, "POST", "/api/v1/auth/login", map[string]any{"email": "nobody@example.com", "password": "not the password"})
	want := "That email and password don't match. Check for typos, or ask your workspace owner to reset access."
	if code1 != 401 || code2 != 401 || errMessage(out1) != want || errMessage(out2) != want {
		t.Fatalf("wrong password = %d %v; unknown email = %d %v", code1, out1, code2, out2)
	}
	if code, out := e.do(c, "POST", "/api/v1/auth/login", map[string]any{"email": "K@EXAMPLE.com", "password": "a long password"}); code != 200 || out["mfaRequired"] != false {
		t.Fatalf("right password = %d %v", code, out)
	}
	if code, _ := e.do(c, "GET", "/api/v1/me", nil); code != 200 {
		t.Fatalf("me after login = %d", code)
	}
}

func TestLogin_LockoutAfterFive(t *testing.T) {
	e := newEnv(t)
	e.admin()
	c := e.client()
	for i := 0; i < 5; i++ {
		e.do(c, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "wrong password"})
	}
	code, out := e.do(c, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"})
	if code != 429 || errMessage(out) != "Too many attempts. Wait 15 minutes, then try again." {
		t.Fatalf("6th attempt = %d %v", code, out)
	}
}

// Spreading guesses over many addresses must not give unlimited tries at one
// account: a per-account cap applies on top of the per-address one.
func TestLogin_AccountCapAcrossAddresses(t *testing.T) {
	e := newEnv(t)
	e.admin()
	login := func(ip, password string) int {
		b, _ := json.Marshal(map[string]any{"email": "k@example.com", "password": password})
		req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = ip + ":40000"
		rec := httptest.NewRecorder()
		e.srv.Config.Handler.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < api.AccountLoginLimit; i++ {
		if code := login(fmt.Sprintf("10.0.%d.%d", i/250, i%250+1), "wrong password"); code != 401 {
			t.Fatalf("attempt %d = %d, want 401", i+1, code)
		}
	}
	if code := login("192.0.2.99", "a long password"); code != 429 {
		t.Fatalf("attempt from a fresh address after %d failures = %d, want 429", api.AccountLoginLimit, code)
	}
}

// Someone filling the account cap from elsewhere must not lock the owner out
// on a network they signed in from before.
func TestLogin_AccountCapSparesKnownAddress(t *testing.T) {
	e := newEnv(t)
	e.admin()
	login := func(ip, password string) int {
		b, _ := json.Marshal(map[string]any{"email": "k@example.com", "password": password})
		req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = ip + ":40000"
		rec := httptest.NewRecorder()
		e.srv.Config.Handler.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := login("198.51.100.7", "a long password"); code != 200 {
		t.Fatalf("first sign-in from home = %d", code)
	}
	for i := 0; i < api.AccountLoginLimit; i++ {
		login(fmt.Sprintf("10.1.%d.%d", i/250, i%250+1), "wrong password")
	}
	if code := login("198.51.100.7", "a long password"); code != 200 {
		t.Fatalf("sign-in from the known address after the cap filled = %d, want 200", code)
	}
	if code := login("203.0.113.5", "a long password"); code != 429 {
		t.Fatalf("sign-in from a new address after the cap filled = %d, want 429", code)
	}
}

func TestLogin_With2FARequiresCode(t *testing.T) {
	e := newEnv(t)
	c, _ := e.admin()
	code, out := e.do(c, "POST", "/api/v1/me/2fa/begin", map[string]any{})
	if code != 200 {
		t.Fatalf("begin = %d %v", code, out)
	}
	url := out["otpauthUrl"].(string)
	secret := url[strings.Index(url, "secret=")+7:]
	if i := strings.IndexByte(secret, '&'); i >= 0 {
		secret = secret[:i]
	}
	// Enrol with the previous 30-second window, so the current window is still
	// unused for the sign-in below (codes cannot be used twice).
	now, _ := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	if code, out := e.do(c, "POST", "/api/v1/me/2fa/confirm", map[string]any{"code": now}); code != 200 {
		t.Fatalf("confirm = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", "/api/v1/me/2fa/begin", map[string]any{}); code != 422 {
		t.Fatalf("begin while enabled = %d %v (must not silently turn 2FA off)", code, out)
	}

	c2 := e.client()
	if code, out := e.do(c2, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"}); code != 200 || out["mfaRequired"] != true {
		t.Fatalf("login = %d %v", code, out)
	}
	if code, _ := e.do(c2, "GET", "/api/v1/me", nil); code != 401 {
		t.Fatalf("me before code = %d, want 401", code)
	}
	if code, _ := e.do(c2, "POST", "/api/v1/auth/2fa", map[string]any{"code": "000000"}); code != 422 && now != "000000" {
		t.Fatalf("wrong code = %d, want 422", code)
	}
	code2, _ := totp.GenerateCode(secret, time.Now())
	if code, out := e.do(c2, "POST", "/api/v1/auth/2fa", map[string]any{"code": code2}); code != 200 {
		t.Fatalf("2fa = %d %v", code, out)
	}
	if code, _ := e.do(c2, "GET", "/api/v1/me", nil); code != 200 {
		t.Fatalf("me after code = %d", code)
	}
}

func TestLogout_EndsSession(t *testing.T) {
	e := newEnv(t)
	c, _ := e.admin()
	e.do(c, "POST", "/api/v1/auth/logout", map[string]any{})
	if code, _ := e.do(c, "GET", "/api/v1/me", nil); code != 401 {
		t.Fatalf("me after logout = %d", code)
	}
}

func TestWorkspaceRoute_NonMember404(t *testing.T) {
	e := newEnv(t)
	adminC, _ := e.admin()
	_, out := e.do(adminC, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	okID := out["workspace"].(map[string]any)["id"].(string)
	if code, out := e.do(adminC, "GET", "/api/v1/workspaces/"+okID+"/activity", nil); code != 404 || errCode(out) != "not_found" {
		t.Fatalf("admin reading client activity = %d %v", code, out)
	}
	if code, _ := e.do(adminC, "GET", "/api/v1/workspaces/not-a-uuid/activity", nil); code != 404 {
		t.Fatalf("bad id = %d", code)
	}
}

func TestAdminWorkspaces_NonAdmin403(t *testing.T) {
	e := newEnv(t)
	adminC, _ := e.admin()
	_, out := e.do(adminC, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	token := out["inviteUrl"].(string)[strings.LastIndex(out["inviteUrl"].(string), "/")+1:]
	chidi := e.client()
	if code, out := e.do(chidi, "POST", "/api/v1/invites/accept", map[string]any{"token": token, "password": "chidi long password"}); code != 200 {
		t.Fatalf("accept = %d %v", code, out)
	}
	if code, out := e.do(chidi, "GET", "/api/v1/admin/workspaces", nil); code != 403 || errCode(out) != "forbidden" {
		t.Fatalf("non-admin list = %d %v", code, out)
	}
}

func TestAdminCreateWorkspace_AdminNotMemberAndInviteWorks(t *testing.T) {
	e := newEnv(t)
	adminC, _ := e.admin()
	code, out := e.do(adminC, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	if code != 200 || !strings.HasPrefix(out["inviteUrl"].(string), "https://control.example.com/invite/") {
		t.Fatalf("create = %d %v", code, out)
	}
	_, me := e.do(adminC, "GET", "/api/v1/me", nil)
	if n := len(me["workspaces"].([]any)); n != 1 {
		t.Fatalf("admin is in %d workspaces, want 1 (not the client's)", n)
	}
	_, list := e.do(adminC, "GET", "/api/v1/admin/workspaces", nil)
	if n := len(list["workspaces"].([]any)); n != 2 {
		t.Fatalf("admin list = %d workspaces", n)
	}
	url := out["inviteUrl"].(string)
	token := url[strings.LastIndex(url, "/")+1:]
	chidi := e.client()
	if code, info := e.do(chidi, "GET", "/api/v1/invites/"+token, nil); code != 200 || info["workspace"] != "Okafor Bakeries" || info["role"] != "owner" || info["hasAccount"] != false {
		t.Fatalf("invite info = %d %v", code, info)
	}
	if code, out := e.do(chidi, "POST", "/api/v1/invites/accept", map[string]any{"token": token, "password": "short"}); code != 422 {
		t.Fatalf("short password accept = %d %v", code, out)
	}
	code, acc := e.do(chidi, "POST", "/api/v1/invites/accept", map[string]any{"token": token, "password": "chidi long password"})
	if code != 200 || acc["signedIn"] != true {
		t.Fatalf("accept = %d %v", code, acc)
	}
	_, cme := e.do(chidi, "GET", "/api/v1/me", nil)
	w := cme["workspaces"].([]any)[0].(map[string]any)
	// The dashboard addresses a workspace by its short name (#1721), so the
	// accept answer carries the same one /me gives.
	if got := acc["workspace"].(map[string]any); got["slug"] == "" || got["slug"] == nil || got["slug"] != w["slug"] {
		t.Fatalf("accept workspace = %v, /me = %v", got, w)
	}
	if w["name"] != "Okafor Bakeries" || w["role"] != "owner" {
		t.Fatalf("chidi workspaces = %v", cme)
	}
}

func TestInvite_AdminCannotInviteOwner(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	_, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "ada@x.example", "role": "admin"})
	url := out["inviteUrl"].(string)
	ada := e.client()
	e.do(ada, "POST", "/api/v1/invites/accept", map[string]any{"token": url[strings.LastIndex(url, "/")+1:], "password": "ada long password"})
	if code, out := e.do(ada, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "z@x.example", "role": "owner"}); code != 403 {
		t.Fatalf("admin inviting owner = %d %v", code, out)
	}
	if code, out := e.do(ada, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "z@x.example", "role": "viewer"}); code != 200 {
		t.Fatalf("admin inviting viewer = %d %v", code, out)
	}
	if code, out := e.do(ada, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "z@x.example", "role": "boss"}); code != 422 {
		t.Fatalf("bad role = %d %v", code, out)
	}
}

func TestActivity_ListsOwnWorkspaceOnly(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "ada@x.example", "role": "viewer"})
	e.do(owner, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	code, out := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/activity", nil)
	if code != 200 {
		t.Fatalf("activity = %d %v", code, out)
	}
	items := out["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["summary"] != "Invited ada@x.example as Viewer" {
		t.Fatalf("items = %v", items)
	}
}

func TestStateChange_RequiresJSONContentType(t *testing.T) {
	e := newEnv(t)
	res, err := http.Post(e.srv.URL+"/api/v1/auth/login", "text/plain", strings.NewReader(`{"email":"a","password":"b"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 415 {
		t.Fatalf("text/plain POST = %d, want 415", res.StatusCode)
	}
}

// A bodyless POST (what a form or a no-cors fetch from another subdomain can
// send) is refused too, so it cannot trigger leave, reset-2fa or logout.
func TestStateChange_BodylessRequestNeedsJSONContentType(t *testing.T) {
	e := newEnv(t)
	res, err := http.Post(e.srv.URL+"/api/v1/auth/logout", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 415 {
		t.Fatalf("bodyless POST without Content-Type = %d, want 415", res.StatusCode)
	}
}

func TestErrors_InternalHidesDetail(t *testing.T) {
	rec := httptest.NewRecorder()
	api.WriteError(rec, errors.New("pq: password authentication failed for user secret"), t.Logf)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	e := out["error"].(map[string]any)
	if rec.Code != 500 || e["code"] != "internal" || e["message"] != "Something went wrong on the control server. It has been logged." || e["detail"] != nil {
		t.Fatalf("internal error = %d %v", rec.Code, out)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatal("internal error leaked its cause")
	}
}

// inviteToken pulls the token out of an invite URL.
func inviteToken(out map[string]any) string {
	u := out["inviteUrl"].(string)
	return u[strings.LastIndex(u, "/")+1:]
}

func TestInvite_ExistingAccountMustBeSignedInAsInvitee(t *testing.T) {
	e := newEnv(t)
	kingsley, _ := e.admin()
	_, out := e.do(kingsley, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	chidi := e.client()
	_, acc := e.do(chidi, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(out), "password": "chidi long password"})
	okID := acc["workspace"].(map[string]any)["id"].(string)

	_, inv := e.do(chidi, "POST", "/api/v1/workspaces/"+okID+"/invites", map[string]any{"email": "K@example.com", "role": "viewer"})
	tok := inviteToken(inv)

	if code, out := e.do(e.client(), "POST", "/api/v1/invites/accept", map[string]any{"token": tok}); code != 401 {
		t.Fatalf("anonymous accept for existing account = %d %v, want 401", code, out)
	}
	if code, out := e.do(chidi, "POST", "/api/v1/invites/accept", map[string]any{"token": tok}); code != 403 {
		t.Fatalf("someone else accepting = %d %v, want 403", code, out)
	}
	if code, out := e.do(kingsley, "POST", "/api/v1/invites/accept", map[string]any{"token": tok}); code != 200 || out["signedIn"] != false {
		t.Fatalf("invitee accepting = %d %v", code, out)
	}
	_, me := e.do(kingsley, "GET", "/api/v1/me", nil)
	if n := len(me["workspaces"].([]any)); n != 2 {
		t.Fatalf("kingsley now in %d workspaces, want 2", n)
	}
}

func TestInvite_RefusesExistingMember(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "K@EXAMPLE.com", "role": "viewer"})
	if code != 422 || !strings.Contains(errMessage(out), "already in this workspace") {
		t.Fatalf("inviting an existing member = %d %v", code, out)
	}
}

func TestLogin_2FACodeCannotBeReplayed(t *testing.T) {
	e := newEnv(t)
	c, _ := e.admin()
	_, out := e.do(c, "POST", "/api/v1/me/2fa/begin", map[string]any{})
	url := out["otpauthUrl"].(string)
	secret := url[strings.Index(url, "secret=")+7:]
	if i := strings.IndexByte(secret, '&'); i >= 0 {
		secret = secret[:i]
	}
	confirmCode, _ := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	if code, out := e.do(c, "POST", "/api/v1/me/2fa/confirm", map[string]any{"code": confirmCode}); code != 200 {
		t.Fatalf("confirm = %d %v", code, out)
	}
	code, _ := totp.GenerateCode(secret, time.Now())
	first, second := e.client(), e.client()
	for _, cl := range []*http.Client{first, second} {
		e.do(cl, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"})
	}
	if st, out := e.do(first, "POST", "/api/v1/auth/2fa", map[string]any{"code": code}); st != 200 {
		t.Fatalf("first use = %d %v", st, out)
	}
	if st, out := e.do(second, "POST", "/api/v1/auth/2fa", map[string]any{"code": code}); st != 422 {
		t.Fatalf("replayed code = %d %v, want 422", st, out)
	}
}

// #45: a new made-up email each time does not get a fresh allowance: one
// address may try AddressLimit sign-ins, whatever the emails, then 429.
func TestLogin_AddressCapAcrossEmails(t *testing.T) {
	e := newEnv(t)
	e.admin()
	login := func(email string) int {
		b, _ := json.Marshal(map[string]any{"email": email, "password": "wrong password"})
		req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.7:40000"
		rec := httptest.NewRecorder()
		e.srv.Config.Handler.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < api.AddressLimit; i++ {
		if code := login(fmt.Sprintf("made-up-%d@example.com", i)); code != 401 {
			t.Fatalf("attempt %d = %d, want 401", i+1, code)
		}
	}
	if code := login("one-more@example.com"); code != 429 {
		t.Fatalf("attempt %d from one address with a new email = %d, want 429", api.AddressLimit+1, code)
	}
}

// #1073 review: an IPv6 network's /64 shares one allowance.
func TestLogin_AddressCapCoversAnIPv6Network(t *testing.T) {
	e := newEnv(t)
	e.admin()
	login := func(ip, email string) int {
		b, _ := json.Marshal(map[string]any{"email": email, "password": "wrong password"})
		req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "[" + ip + "]:40000"
		rec := httptest.NewRecorder()
		e.srv.Config.Handler.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < api.AddressLimit; i++ {
		if code := login(fmt.Sprintf("2001:db8:1:2::%x", i+1), fmt.Sprintf("made-up-%d@example.com", i)); code != 401 {
			t.Fatalf("attempt %d = %d, want 401", i+1, code)
		}
	}
	if code := login("2001:db8:1:2::ffff", "one-more@example.com"); code != 429 {
		t.Fatalf("a new address in the same /64 = %d, want 429", code)
	}
}
