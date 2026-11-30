// Tests that every way of starting a session counts as a sign-in (issue 39),
// that the sign-in answer is camelCase (issue 20), and that a session owing
// its two-step code is told apart from no session (issue 33).
package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"

	"github.com/pquerna/otp/totp"
)

// enable2FA turns two-step sign-in on for the signed-in client.
func enable2FA(t *testing.T, e *env, c *http.Client) {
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
}

// lastLogin says whether the person with this email has a sign-in recorded.
func (e *env) lastLogin(email string) bool {
	e.t.Helper()
	var set bool
	if err := e.deps.Pool.QueryRow(context.Background(), `select last_login_at is not null from users where email = $1`, email).Scan(&set); err != nil {
		e.t.Fatal(err)
	}
	return set
}

// loginFrom signs in from ip and returns the status.
func (e *env) loginFrom(ip, email, password string) int {
	b, _ := json.Marshal(map[string]any{"email": email, "password": password})
	req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip + ":40000"
	rec := httptest.NewRecorder()
	e.srv.Config.Handler.ServeHTTP(rec, req)
	return rec.Code
}

// Setup signs the first admin in: Members shows a sign-in, and their own
// address counts as known, so others' guesses cannot lock them out of it.
func TestSetup_RecordsTheSignIn(t *testing.T) {
	e := newEnv(t)
	e.admin()
	if !e.lastLogin("k@example.com") {
		t.Fatal("setup signed the admin in but Last sign-in is Never")
	}
	for i := range api.AccountLoginLimit {
		e.loginFrom(fmt.Sprintf("10.3.%d.%d", i/250, i%250+1), "k@example.com", "wrong password")
	}
	if st := e.loginFrom("127.0.0.1", "k@example.com", "a long password"); st != 200 {
		t.Fatalf("sign-in from the address setup ran from, after the account cap filled = %d, want 200", st)
	}
}

func TestInviteAccept_NewAccountRecordsTheSignIn(t *testing.T) {
	e := newEnv(t)
	adminC, _ := e.admin()
	_, out := e.do(adminC, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	if st, out := e.do(e.client(), "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(out), "password": "chidi long password"}); st != 200 || out["signedIn"] != true {
		t.Fatalf("accept = %d %v", st, out)
	}
	if !e.lastLogin("chidi@okafor.example") {
		t.Fatal("accepting the invite signed them in but Last sign-in is Never")
	}
	for i := range api.AccountLoginLimit {
		e.loginFrom(fmt.Sprintf("10.4.%d.%d", i/250, i%250+1), "chidi@okafor.example", "wrong password")
	}
	if st := e.loginFrom("127.0.0.1", "chidi@okafor.example", "chidi long password"); st != 200 {
		t.Fatalf("sign-in from the address the invite was accepted from = %d, want 200", st)
	}
}

func TestLogin_AnswersMfaRequiredInCamelCase(t *testing.T) {
	e := newEnv(t)
	e.admin()
	_, out := e.do(e.client(), "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"})
	if v, ok := out["mfaRequired"]; !ok || v != false {
		t.Fatalf("login answer = %v, want mfaRequired false", out)
	}
	if _, ok := out["mfa_required"]; ok {
		t.Fatalf("login answer still has mfa_required: %v", out)
	}
}

func TestMe_CodeOwedIsMfaPending(t *testing.T) {
	e := newEnv(t)
	c, _ := e.admin()
	enable2FA(t, e, c)
	c2 := e.client()
	if st, out := e.do(c2, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"}); st != 200 || out["mfaRequired"] != true {
		t.Fatalf("login = %d %v", st, out)
	}
	if st, out := e.do(c2, "GET", "/api/v1/me", nil); st != 401 || errCode(out) != "mfa_pending" {
		t.Fatalf("me while the code is owed = %d %v, want 401 mfa_pending", st, out)
	}
	if st, out := e.do(e.client(), "GET", "/api/v1/me", nil); st != 401 || errCode(out) != "unauthenticated" {
		t.Fatalf("me with no session = %d %v, want 401 unauthenticated", st, out)
	}
}
