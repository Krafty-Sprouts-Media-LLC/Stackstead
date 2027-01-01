package api_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// mailbox is an email sender that keeps what it is given.
type mailbox struct {
	mu   sync.Mutex
	sent []string // "to|subject"
	fail error
}

func (m *mailbox) Send(_ context.Context, c notify.Channel, _ string, msg notify.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.sent = append(m.sent, c.Config["to"]+"|"+msg.Subject)
	return nil
}

func newTwoStepOffEnv(t *testing.T) (*env, *mailbox) {
	t.Helper()
	box := &mailbox{}
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, PublicURL: "https://control.example.com",
			Senders: map[string]notify.Sender{notify.KindEmail: box}}
	})
	return e, box
}

func TestDisable2FA(t *testing.T) {
	e, box := newTwoStepOffEnv(t)
	ctx := context.Background()
	c, ws := e.admin()
	if _, err := e.deps.Pool.Exec(ctx, `insert into notification_mail (id, workspace_id, host, port, tls, from_addr) values ($1, $2, 'smtp.example.com', 587, 'starttls', 'a@example.com')`,
		uuid.New(), ws); err != nil {
		t.Fatal(err)
	}
	// A developer in the workspace who is not an owner is not told.
	_, out := e.do(c, "POST", "/api/v1/me/2fa/begin", map[string]any{})
	url := out["otpauthUrl"].(string)
	secret := url[strings.Index(url, "secret=")+7:]
	if i := strings.IndexByte(secret, '&'); i >= 0 {
		secret = secret[:i]
	}
	old, _ := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	if code, out := e.do(c, "POST", "/api/v1/me/2fa/confirm", map[string]any{"code": old}); code != 200 {
		t.Fatalf("confirm = %d %v", code, out)
	}
	now, _ := totp.GenerateCode(secret, time.Now())

	// A second session, signed in fully elsewhere, and a personal key.
	c2 := e.client()
	if code, out := e.do(c2, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"}); code != 200 {
		t.Fatalf("login = %d %v", code, out)
	}
	if code, out := e.do(c2, "POST", "/api/v1/auth/2fa", map[string]any{"code": now}); code != 200 {
		t.Fatalf("second session's code = %d %v", code, out)
	}
	next, _ := totp.GenerateCode(secret, time.Now().Add(30*time.Second))

	// Nothing missing, and the code is never checked after a wrong password:
	// the same code still works after it.
	if code, _ := e.do(c, "POST", "/api/v1/me/2fa/disable", map[string]any{"password": "a long password"}); code != 422 {
		t.Fatalf("no code = %d, want 422", code)
	}
	if code, out := e.do(c, "POST", "/api/v1/me/2fa/disable", map[string]any{"password": "wrong password", "code": next}); code != 422 || !strings.Contains(errMessage(out), "password") {
		t.Fatalf("wrong password = %d %v, want 422", code, out)
	}
	if code, out := e.do(c, "POST", "/api/v1/me/2fa/disable", map[string]any{"password": "a long password", "code": now}); code != 422 {
		t.Fatalf("used code = %d %v, want 422", code, out)
	}
	if code, out := e.do(c, "POST", "/api/v1/me/2fa/disable", map[string]any{"password": "a long password", "code": next}); code != 200 {
		t.Fatalf("disable = %d %v", code, out)
	}

	// Off; this session stays, the other is signed out.
	if code, me := e.do(c, "GET", "/api/v1/me", nil); code != 200 || me["user"].(map[string]any)["totpEnabled"] != false {
		t.Fatalf("me after = %d %v", code, me)
	}
	if code, _ := e.do(c2, "GET", "/api/v1/me", nil); code != 401 {
		t.Fatalf("other session after = %d, want 401", code)
	}
	if code, _ := e.do(c, "POST", "/api/v1/me/2fa/disable", map[string]any{"password": "a long password", "code": next}); code != 422 {
		t.Fatalf("disable while off = %d, want 422", code)
	}

	// One Activity line in the workspace, one notice to its owner, at once.
	var lines int
	if err := e.deps.Pool.QueryRow(ctx, `select count(*) from activity where action = 'user.disable_2fa' and workspace_id = $1`, ws).Scan(&lines); err != nil || lines != 1 {
		t.Fatalf("workspace activity lines = %d (%v), want 1", lines, err)
	}
	var queued int
	if err := e.deps.Pool.QueryRow(ctx, `select count(*) from notification_outbox where channel_id is null and level = 'security' and recipient = 'k@example.com' and mail_scope = $1`, ws).Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("queued notices = %d (%v), want 1", queued, err)
	}
	if err := e.deps.Notify.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if len(box.sent) != 1 || box.sent[0] != "k@example.com|Two-step sign-in turned off" {
		t.Fatalf("sent = %v", box.sent)
	}
}

func TestDisable2FA_OwnLimit(t *testing.T) {
	e, _ := newTwoStepOffEnv(t)
	c, _ := e.admin()
	_, out := e.do(c, "POST", "/api/v1/me/2fa/begin", map[string]any{})
	url := out["otpauthUrl"].(string)
	secret := url[strings.Index(url, "secret=")+7:]
	if i := strings.IndexByte(secret, '&'); i >= 0 {
		secret = secret[:i]
	}
	old, _ := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	if code, out := e.do(c, "POST", "/api/v1/me/2fa/confirm", map[string]any{"code": old}); code != 200 {
		t.Fatalf("confirm = %d %v", code, out)
	}
	for i := 0; i < 5; i++ {
		if code, _ := e.do(c, "POST", "/api/v1/me/2fa/disable", map[string]any{"password": "wrong password", "code": "123456"}); code != 422 {
			t.Fatalf("try %d = %d, want 422", i, code)
		}
	}
	if code, _ := e.do(c, "POST", "/api/v1/me/2fa/disable", map[string]any{"password": "a long password", "code": "123456"}); code != 429 {
		t.Fatalf("after the limit = %d, want 429", code)
	}
	// Sign-in's own code step is untouched: a new sign-in can still finish.
	now, _ := totp.GenerateCode(secret, time.Now())
	c2 := e.client()
	if code, out := e.do(c2, "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"}); code != 200 {
		t.Fatalf("login = %d %v", code, out)
	}
	if code, out := e.do(c2, "POST", "/api/v1/auth/2fa", map[string]any{"code": now}); code != 200 {
		t.Fatalf("sign-in code step after this action's limit = %d %v, want 200", code, out)
	}
}

// An instance admin who resets someone's two-step sign-in is told on: the
// owners of their workspaces get a notice.
func TestReset2FATellsOwners(t *testing.T) {
	e, _ := newTwoStepOffEnv(t)
	c, ws := e.admin()
	if _, err := e.deps.Pool.Exec(t.Context(), `insert into notification_mail (id, workspace_id, host, port, tls, from_addr) values ($1, $2, 'smtp.example.com', 587, 'starttls', 'a@example.com')`,
		uuid.New(), ws); err != nil {
		t.Fatal(err)
	}
	ada := uuid.New()
	if _, err := e.deps.Pool.Exec(t.Context(), `with u as (insert into users (id, email, password_hash, totp_enabled) values ($1, 'ada@example.com', 'x', true) returning id)
		insert into memberships (workspace_id, user_id, role) select $2, $1, 'developer' from u`, ada, ws); err != nil {
		t.Fatal(err)
	}
	if code, out := e.do(c, "POST", "/api/v1/admin/users/"+ada.String()+"/reset-2fa", nil); code != 200 {
		t.Fatalf("reset = %d %v", code, out)
	}
	var what string
	if err := e.deps.Pool.QueryRow(t.Context(), `select message::text from notification_outbox where channel_id is null and level = 'security' and recipient = 'k@example.com'`).Scan(&what); err != nil || !strings.Contains(what, "ada@example.com was reset by k@example.com") {
		t.Fatalf("notice = %s, %v", what, err)
	}
}
