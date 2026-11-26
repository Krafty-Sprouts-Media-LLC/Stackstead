// Tests for invitations by email: sent through the workspace's mail service
// first, else the installation's; links only when neither is set up; a
// failed send still makes the invite and says why.
package api_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// inviteMail records each email sent, and refuses addresses with "refuse".
type inviteMail struct {
	mu   sync.Mutex
	sent []sentInvite
}

type sentInvite struct {
	host, to, secret string
	ws               bool
	m                notify.Message
}

func (f *inviteMail) Send(_ context.Context, c notify.Channel, secret string, m notify.Message) error {
	if strings.Contains(c.Config["to"], "refuse") {
		return errors.New("the mail server said 550 mailbox unavailable")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sentInvite{host: c.Config["host"], to: c.Config["to"], secret: secret, ws: c.WorkspaceID != nil, m: m})
	return nil
}

func (f *inviteMail) list() []sentInvite {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentInvite(nil), f.sent...)
}

func TestInvitationsByEmail(t *testing.T) {
	fake := &inviteMail{}
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	c, ws := e.admin()
	invite := func(email string) map[string]any {
		t.Helper()
		code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": email, "role": "developer"})
		if code != 200 || !strings.Contains(asString(out["inviteUrl"]), "/invite/") {
			t.Fatalf("invite %s = %d %v", email, code, out)
		}
		return out
	}
	lastActivity := func() string {
		t.Helper()
		var s string
		if err := e.deps.Pool.QueryRow(context.Background(), `select summary from activity where action = 'member.invite' order by at desc, id desc limit 1`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// Neither mail service: the link only, as before.
	out := invite("ann@example.com")
	if out["emailed"] != false || out["emailError"] != nil || len(fake.list()) != 0 {
		t.Fatalf("no mail service: %v, sent %v", out, fake.list())
	}
	if a := lastActivity(); a != "Invited ann@example.com as Developer" {
		t.Fatalf("activity = %q", a)
	}

	// The installation's mail service only: used.
	if code, out := e.do(c, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "inst", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	out = invite("bea@example.com")
	sent := fake.list()
	if out["emailed"] != true || len(sent) != 1 || sent[0].host != "smtp.install.example" || sent[0].ws || sent[0].to != "bea@example.com" {
		t.Fatalf("installation's mail: %v, sent %+v", out, sent)
	}
	if !strings.Contains(sent[0].m.Link, asString(out["inviteUrl"])) || !strings.Contains(sent[0].m.Subject, "invited") {
		t.Fatalf("message = %+v", sent[0].m)
	}
	if a := lastActivity(); a != "Invited bea@example.com as Developer, by email" {
		t.Fatalf("activity = %q", a)
	}

	// The workspace's own mail service wins (Review Focus 3).
	if code, out := e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/notifications/mail", map[string]any{"host": "smtp.zeptomail.com", "port": "587",
		"tls": "starttls", "username": "emailapikey", "secret": "workspace-password", "from": "alerts@example.com"}); code != 200 {
		t.Fatalf("workspace mail = %d %v", code, out)
	}
	out = invite("cy@example.com")
	sent = fake.list()
	if out["emailed"] != true || len(sent) != 2 || sent[1].host != "smtp.zeptomail.com" || !sent[1].ws || sent[1].secret != "workspace-password" {
		t.Fatalf("workspace's mail: %v, sent %+v", out, sent)
	}

	// A failed send still makes the invite, and says why.
	out = invite("refuse@example.com")
	if out["emailed"] != false || asString(out["emailError"]) != "Could not send the email: the mail server said 550 mailbox unavailable. Pass on the link." {
		t.Fatalf("failed send: %v", out)
	}
	var pending int
	if err := e.deps.Pool.QueryRow(context.Background(), `select count(*) from invites where email = 'refuse@example.com'`).Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("invite after a failed send: %d %v", pending, err)
	}
	a := lastActivity()
	if !strings.Contains(a, "could not be sent") || strings.Contains(a, "550") {
		t.Fatalf("activity = %q", a)
	}
	// No password ever comes back.
	for _, s := range []string{"workspace-password", "install-password"} {
		if strings.Contains(asString(out["emailError"]), s) {
			t.Fatal("a password in the answer")
		}
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
