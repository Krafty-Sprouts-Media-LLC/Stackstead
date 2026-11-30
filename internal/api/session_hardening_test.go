// Tests for session and sign-in hardening from the Phase 1 review (issue 46):
// sign-in replaces the incoming session, passing two-step sign-in rotates the
// token, and the sign-in address is only remembered (and the limit reset)
// once two-step sign-in passes.
package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"

	"github.com/pquerna/otp/totp"
)

// turnOn2FA turns two-step sign-in on for the signed-in client and returns
// the secret. It confirms with the previous 30-second code, so the current
// one is still free.
func turnOn2FA(t *testing.T, e *env, c *http.Client) string {
	t.Helper()
	_, out := e.do(c, "POST", "/api/v1/me/2fa/begin", map[string]any{})
	u := out["otpauthUrl"].(string)
	secret := u[strings.Index(u, "secret=")+7:]
	if i := strings.IndexByte(secret, '&'); i >= 0 {
		secret = secret[:i]
	}
	code, _ := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	if st, out := e.do(c, "POST", "/api/v1/me/2fa/confirm", map[string]any{"code": code}); st != 200 {
		t.Fatalf("confirm = %d %v", st, out)
	}
	return secret
}

// sessionCookie is the client's session token for the test server.
func (e *env) sessionCookie(c *http.Client) string {
	u, _ := url.Parse(e.srv.URL)
	for _, k := range c.Jar.Cookies(u) {
		if k.Name == auth.CookieName {
			return k.Value
		}
	}
	return ""
}

// withToken is a client that sends only this session token.
func (e *env) withToken(tok string) *http.Client {
	c := e.client()
	u, _ := url.Parse(e.srv.URL)
	c.Jar.SetCookies(u, []*http.Cookie{{Name: auth.CookieName, Value: tok, Path: "/"}})
	return c
}

func TestLogin_2FARotatesTheSessionToken(t *testing.T) {
	e := newEnv(t)
	c, _ := e.admin()
	secret := turnOn2FA(t, e, c)

	c2 := e.client()
	if st, out := e.do(c2, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"}); st != 200 {
		t.Fatalf("login = %d %v", st, out)
	}
	pending := e.sessionCookie(c2)
	code, _ := totp.GenerateCode(secret, time.Now())
	if st, out := e.do(c2, "POST", "/api/v1/auth/2fa", map[string]any{"code": code}); st != 200 {
		t.Fatalf("2fa = %d %v", st, out)
	}
	if now := e.sessionCookie(c2); now == "" || now == pending {
		t.Fatal("the session token did not change when two-step sign-in passed")
	}
	if st, _ := e.do(c2, "GET", "/api/v1/me", nil); st != 200 {
		t.Fatalf("me with the new token = %d", st)
	}
	// The token seen before the code (by a shoulder-surfer, a shared machine)
	// no longer works.
	if st, _ := e.do(e.withToken(pending), "POST", "/api/v1/auth/logout", map[string]any{}); st != 401 {
		t.Fatalf("old token after 2fa = %d, want 401", st)
	}
}

func TestLogin_ReplacesTheIncomingSession(t *testing.T) {
	e := newEnv(t)
	c, _ := e.admin()
	before := e.sessionCookie(c)
	if st, out := e.do(c, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"}); st != 200 {
		t.Fatalf("login = %d %v", st, out)
	}
	if after := e.sessionCookie(c); after == before {
		t.Fatal("sign-in kept the same token")
	}
	if st, _ := e.do(e.withToken(before), "GET", "/api/v1/me", nil); st != 401 {
		t.Fatalf("the session this browser had before signing in still works: %d", st)
	}
}

// Knowing the password but not the code must not make an address "known"
// (skipping the account-wide cap) or reset the per-address count.
func TestLogin_PasswordStepAloneRemembersNothing(t *testing.T) {
	e := newEnv(t)
	c, _ := e.admin()
	turnOn2FA(t, e, c)
	login := func(ip, password string) int {
		b, _ := json.Marshal(map[string]any{"email": "k@example.com", "password": password})
		req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = ip + ":40000"
		rec := httptest.NewRecorder()
		e.srv.Config.Handler.ServeHTTP(rec, req)
		return rec.Code
	}
	// Four wrong, then the right password (code still owed): the fifth try
	// does not wipe the count, so a sixth is refused.
	for range 4 {
		login("198.51.100.7", "wrong password")
	}
	if st := login("198.51.100.7", "a long password"); st != 200 {
		t.Fatalf("password step = %d", st)
	}
	if st := login("198.51.100.7", "wrong password"); st != 429 {
		t.Fatalf("after the password step alone, the next try = %d, want 429 (count not reset)", st)
	}

	// The password step from 203.0.113.5 does not make it known: once the
	// account cap fills from elsewhere, it is refused like any new address.
	if st := login("203.0.113.5", "a long password"); st != 200 {
		t.Fatalf("password step = %d", st)
	}
	for i := range api.AccountLoginLimit {
		login(fmt.Sprintf("10.2.%d.%d", i/250, i%250+1), "wrong password")
	}
	if st := login("203.0.113.5", "a long password"); st != 429 {
		t.Fatalf("address that only passed the password step = %d, want 429", st)
	}
}
