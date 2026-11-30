// Tests for "Forgot your password?" (Review Focus 2 and 3): one answer for
// every request, no mail for an unknown address, a link that works once and
// for 30 minutes, earlier self links cancelled but not an admin's, rate
// limits, two-step still asked afterwards, and only the installation's mail.
package api_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// resetMail records each email and signals it.
type resetMail struct {
	mu   sync.Mutex
	sent []sentReset
	got  chan struct{}
}

type sentReset struct {
	host, to string
	ws       bool
	m        notify.Message
}

func newResetMail() *resetMail { return &resetMail{got: make(chan struct{}, 32)} }

func (f *resetMail) Send(_ context.Context, c notify.Channel, _ string, m notify.Message) error {
	f.mu.Lock()
	f.sent = append(f.sent, sentReset{host: c.Config["host"], to: c.Config["to"], ws: c.WorkspaceID != nil, m: m})
	f.mu.Unlock()
	f.got <- struct{}{}
	return nil
}

func (f *resetMail) wait(t *testing.T) sentReset {
	t.Helper()
	select {
	case <-f.got:
	case <-time.After(5 * time.Second):
		t.Fatal("no email sent")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sent[len(f.sent)-1]
}

func (f *resetMail) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

const forgotSays = "If that address has an account, a link is on its way."

func forgotEnv(t *testing.T, limit int) (*env, *resetMail) {
	fake := newResetMail()
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
		if limit > 0 {
			d.ForgotLimiter = auth.NewLimiter(limit, time.Hour, time.Now)
		}
	})
	return e, fake
}

func (e *env) forgot(email string) {
	e.t.Helper()
	code, out := e.do(e.client(), "POST", "/api/v1/auth/forgot", map[string]any{"email": email})
	if code != 200 || out["message"] != forgotSays {
		e.t.Fatalf("forgot %s = %d %v", email, code, out)
	}
}

func tokenOf(link string) string { return link[strings.LastIndex(link, "/")+1:] }

func (e *env) selfActivity() int {
	e.t.Helper()
	var n int
	if err := e.deps.Pool.QueryRow(context.Background(), `select count(*) from activity where action = 'auth.password_link_self' and summary = 'Asked for a password link by email'`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestForgotPassword(t *testing.T) {
	e, fake := forgotEnv(t, 100)
	admin, ws := e.admin()
	_, adaID := e.join(admin, ws, "ada@example.com", "developer")

	// No installation mail service, only the workspace's: not offered, and
	// nothing is ever sent through the workspace's server (Review Focus 3).
	if code, out := e.do(admin, "PUT", "/api/v1/workspaces/"+ws+"/notifications/mail", map[string]any{"host": "smtp.workspace.example", "port": "587",
		"tls": "starttls", "username": "w", "secret": "workspace-password", "from": "alerts@example.com"}); code != 200 {
		t.Fatalf("workspace mail = %d %v", code, out)
	}
	if _, out := e.do(e.client(), "GET", "/api/v1/setup/status", nil); out["forgot"] != false {
		t.Fatalf("offered without the installation's mail: %v", out)
	}
	e.forgot("ada@example.com")
	var links int
	_ = e.deps.Pool.QueryRow(context.Background(), `select count(*) from password_resets`).Scan(&links)
	if links != 0 || e.selfActivity() != 0 {
		t.Fatalf("a link without the installation's mail: %d links, %d activity", links, e.selfActivity())
	}

	// The installation's mail service: offered, and used.
	if code, out := e.do(admin, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "i", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	if _, out := e.do(e.client(), "GET", "/api/v1/setup/status", nil); out["forgot"] != true {
		t.Fatalf("not offered with the installation's mail: %v", out)
	}

	// An unknown address: the same answer, no mail, no link, no Activity.
	e.forgot("nobody@example.com")
	e.forgot("not-an-address")

	// A real account (any case): the email, only through the installation's.
	e.forgot("ADA@example.com")
	m := fake.wait(t)
	if m.host != "smtp.install.example" || m.ws || m.to != "ada@example.com" || m.m.Subject != "Set a new password for Stackstead" ||
		!strings.Contains(m.m.Todo, "It works once, for 30 minutes. If you did not ask for it, ignore this email.") ||
		!strings.HasPrefix(m.m.Link, "https://control.example.com/reset/") {
		t.Fatalf("email = %+v", m)
	}
	if fake.count() != 1 || e.selfActivity() != 1 {
		t.Fatalf("emails %d, activity %d: the unknown addresses got something", fake.count(), e.selfActivity())
	}
	var mins float64
	if err := e.deps.Pool.QueryRow(context.Background(), `select extract(epoch from expires_at - created_at) / 60 from password_resets where kind = 'self'`).Scan(&mins); err != nil || mins < 29.9 || mins > 30.1 {
		t.Fatalf("self link lasts %v minutes (%v)", mins, err)
	}
	first := tokenOf(m.m.Link)

	// An admin's 1-hour link, then a second request: the first self link is
	// cancelled, the admin's is not. Using the admin's then ends the second.
	_, out := e.do(admin, "POST", "/api/v1/admin/users/"+adaID+"/password-link", nil)
	adminToken := tokenOf(out["link"].(string))
	e.forgot("ada@example.com")
	second := tokenOf(fake.wait(t).m.Link)
	if c, _ := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": first, "password": "first link password"}); c != 422 {
		t.Fatalf("the cancelled link = %d, want 422", c)
	}
	if c, out := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": adminToken, "password": "admin link password"}); c != 200 {
		t.Fatalf("the admin's link after a self request = %d %v", c, out)
	}
	if c, _ := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": adminToken, "password": "used link again"}); c != 422 {
		t.Fatalf("a used link = %d, want 422", c)
	}
	// The reset ended the other unused link too (#89).
	if c, _ := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": second, "password": "second link password"}); c != 422 {
		t.Fatalf("a self link after a reset = %d, want 422", c)
	}

	// An expired self link does nothing.
	e.forgot("ada@example.com")
	third := tokenOf(fake.wait(t).m.Link)
	if _, err := e.deps.Pool.Exec(context.Background(), `update password_resets set expires_at = now() - interval '1 second' where kind = 'self' and used_at is null`); err != nil {
		t.Fatal(err)
	}
	if c, _ := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": third, "password": "expired link password"}); c != 422 {
		t.Fatalf("an expired link = %d, want 422", c)
	}
	// The link is never in Activity.
	var all string
	_ = e.deps.Pool.QueryRow(context.Background(), `select coalesce(string_agg(summary || coalesce(detail::text, ''), ' '), '') from activity`).Scan(&all)
	for _, tok := range []string{first, second, third} {
		if strings.Contains(all, tok) {
			t.Fatal("a password link in Activity")
		}
	}
}

func TestForgotPasswordKeepsTwoStep(t *testing.T) {
	e, fake := forgotEnv(t, 100)
	c, _ := e.admin()
	_, out := e.do(c, "POST", "/api/v1/me/2fa/begin", map[string]any{})
	url := out["otpauthUrl"].(string)
	secret := url[strings.Index(url, "secret=")+7:]
	secret = secret[:strings.IndexAny(secret+"&", "&")]
	code, _ := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	if st, out := e.do(c, "POST", "/api/v1/me/2fa/confirm", map[string]any{"code": code}); st != 200 {
		t.Fatalf("enrol = %d %v", st, out)
	}
	if st, out := e.do(c, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "i", "secret": "p", "from": "stackstead@install.example"}); st != 200 {
		t.Fatalf("instance mail = %d %v", st, out)
	}
	e.forgot("k@example.com")
	tok := tokenOf(fake.wait(t).m.Link)
	if st, out := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": tok, "password": "a fresh new password"}); st != 200 {
		t.Fatalf("reset = %d %v", st, out)
	}
	// Every earlier session is signed out, and two-step is still asked.
	if st, _ := e.do(c, "GET", "/api/v1/me", nil); st != 401 {
		t.Fatalf("old session = %d, want 401", st)
	}
	if st, out := e.do(e.client(), "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a fresh new password"}); st != 200 || out["mfa_required"] != true {
		t.Fatalf("sign in after the reset = %d %v, want two-step asked", st, out)
	}
}

func TestForgotPasswordRateLimited(t *testing.T) {
	e, fake := forgotEnv(t, 0) // the default: ForgotLimit an hour
	c, ws := e.admin()
	e.join(c, ws, "ada@example.com", "developer")
	if st, out := e.do(c, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "i", "secret": "p", "from": "stackstead@install.example"}); st != 200 {
		t.Fatalf("instance mail = %d %v", st, out)
	}
	for i := 0; i < api.ForgotLimit; i++ {
		e.forgot("k@example.com")
		fake.wait(t)
	}
	// The 6th in a minute: the same answer, nothing sent, no new link.
	e.forgot("k@example.com")
	e.forgot("ada@example.com") // a real account, but the same IP is past its limit too
	time.Sleep(200 * time.Millisecond)
	if fake.count() != api.ForgotLimit || e.selfActivity() != api.ForgotLimit {
		t.Fatalf("past the limit: %d emails, %d activity", fake.count(), e.selfActivity())
	}
}

// The answer comes before any lookup: with the tables it writes locked, a
// request for an address with an account still answers at once, the same
// as one without; the link is made and sent once the lock goes.
func TestForgotPasswordAnswersBeforeLookup(t *testing.T) {
	e, fake := forgotEnv(t, 100)
	admin, ws := e.admin()
	e.join(admin, ws, "ada@example.com", "developer")
	if code, out := e.do(admin, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "i", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	ctx := context.Background()
	lock, err := e.deps.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.Exec(ctx, `lock table users, password_resets in access exclusive mode`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	e.forgot("ada@example.com")
	e.forgot("nobody@example.com")
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("answered after %v: the request waited on the lookup", d)
	}
	if fake.count() != 0 {
		t.Fatal("sent while the tables were locked")
	}
	_ = lock.Rollback(ctx)
	if m := fake.wait(t); m.to != "ada@example.com" {
		t.Fatalf("email = %+v", m)
	}
}
