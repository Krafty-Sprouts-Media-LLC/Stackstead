// Tests for invitations by email: sent through the workspace's mail service
// first, else the installation's; links only when neither is set up; a
// failed send still makes the invite and says why.
package api_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// inviteMail records each email sent, and refuses addresses with "refuse".
// With pool set, it also records whether the invite was already saved
// (committed) when the email went.
type inviteMail struct {
	mu      sync.Mutex
	sent    []sentInvite
	pool    *pgxpool.Pool
	unsaved int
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
	saved := true
	if f.pool != nil {
		_ = f.pool.QueryRow(context.Background(), `select exists (select 1 from invites where email = $1)`, c.Config["to"]).Scan(&saved)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !saved {
		f.unsaved++
	}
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
		fake.pool = d.Pool
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	c, ws := e.admin()
	invite := func(email string) map[string]any {
		t.Helper()
		code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": email, "role": "developer"})
		if code != 200 {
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
	if out["emailed"] != false || out["emailError"] != nil || len(fake.list()) != 0 || !strings.Contains(asString(out["inviteUrl"]), "/invite/") {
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
	// Emailed, the link goes to the address only (#11).
	if out["inviteUrl"] != nil || !strings.Contains(sent[0].m.Link, "/invite/") || !strings.Contains(sent[0].m.Subject, "invited") {
		t.Fatalf("message = %+v", sent[0].m)
	}
	if a := lastActivity(); a != "Emailed the invitation to bea@example.com" {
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
	if out["emailed"] != false || asString(out["emailError"]) != "Could not send the email: the mail server said 550 mailbox unavailable. Pass on the link." || !strings.Contains(asString(out["inviteUrl"]), "/invite/") {
		t.Fatalf("failed send: %v", out)
	}
	var pending int
	if err := e.deps.Pool.QueryRow(context.Background(), `select count(*) from invites where email = 'refuse@example.com'`).Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("invite after a failed send: %d %v", pending, err)
	}
	a := lastActivity()
	if a != "Could not email the invitation to refuse@example.com; the link is to pass on" {
		t.Fatalf("activity = %q", a)
	}
	// Every email went after its invite was saved (outside its transaction).
	if fake.unsaved != 0 {
		t.Fatalf("%d emails went before their invite was saved", fake.unsaved)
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

// An invitation goes to exactly one bare address: a list, a display name or
// anything around the address is refused, so no one can send to many at once.
func TestInviteOneAddressOnly(t *testing.T) {
	fake := &inviteMail{}
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	c, ws := e.admin()
	if code, out := e.do(c, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "inst", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	for _, bad := range []string{"a@x.com, b@y.com", "a@x.com;b@y.com", "Sam <a@x.com>", "a@x.com\r\nBcc: b@y.com", "a@x.com b@y.com", "a@b@c.com", "nobody"} {
		code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": bad, "role": "developer"})
		if code != 422 {
			t.Errorf("%q = %d %v", bad, code, out)
		}
	}
	if n := len(fake.list()); n != 0 {
		t.Fatalf("%d emails sent", n)
	}
	// Spaces around one address are fine; the bare address is stored and sent.
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "  dee@example.com ", "role": "developer"})
	if code != 200 || out["emailed"] != true {
		t.Fatalf("one address = %d %v", code, out)
	}
	var stored string
	_ = e.deps.Pool.QueryRow(context.Background(), `select email from invites where email like '%dee@%'`).Scan(&stored)
	if sent := fake.list(); len(sent) != 1 || sent[0].to != "dee@example.com" || stored != "dee@example.com" {
		t.Fatalf("sent %+v, stored %q", sent, stored)
	}
}

// Through the installation's mail a workspace sends at most
// InstallationInvitesPerHour invitations an hour; the rest keep their link.
func TestInstallationMailInviteLimit(t *testing.T) {
	fake := &inviteMail{}
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	c, ws := e.admin()
	if code, out := e.do(c, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "inst", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	for i := range notify.InstallationInvitesPerHour {
		code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": fmt.Sprintf("p%d@example.com", i), "role": "viewer"})
		if code != 200 || out["emailed"] != true {
			t.Fatalf("invite %d = %d %v", i, code, out)
		}
	}
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "one-more@example.com", "role": "viewer"})
	if code != 200 || out["emailed"] != false || !strings.Contains(asString(out["emailError"]), "in the last hour") || asString(out["inviteUrl"]) == "" {
		t.Fatalf("over the limit = %d %v", code, out)
	}
	if n := len(fake.list()); n != notify.InstallationInvitesPerHour {
		t.Fatalf("%d sent", n)
	}
}

// #1455 item 1: "Send again" counts against the hour too, so one
// invitation sent again and again is not unlimited mail.
func TestInstallationMailInviteLimitCountsSendAgain(t *testing.T) {
	fake := &inviteMail{}
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	c, ws := e.admin()
	if code, out := e.do(c, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "inst", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "p@example.com", "role": "viewer"})
	if code != 200 || out["emailed"] != true {
		t.Fatalf("invite = %d %v", code, out)
	}
	for i := range notify.InstallationInvitesPerHour + 3 {
		// Its id is its link's hash, new with every send: read it again.
		_, list := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/invites", nil)
		invites, _ := list["invites"].([]any)
		if len(invites) != 1 {
			t.Fatalf("invites = %v", list)
		}
		id := asString(invites[0].(map[string]any)["id"])
		if code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites/"+id+"/resend", nil); code != 200 {
			t.Fatalf("send again %d = %d %v", i, code, out)
		}
	}
	if n := len(fake.list()); n != notify.InstallationInvitesPerHour {
		t.Fatalf("%d sent with Send again, want at most %d", n, notify.InstallationInvitesPerHour)
	}
}

// #1455 item 7: an Owner's invitation never goes through the workspace's
// own mail service, whose admins can read the link: the installation's
// mail sends it, or the link is passed on by hand.
func TestOwnerInvitationSkipsTheWorkspacesMail(t *testing.T) {
	fake := &inviteMail{}
	e := newEnvWith(t, func(d *api.Deps) {
		fake.pool = d.Pool
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	c, ws := e.admin()
	if code, out := e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/notifications/mail", map[string]any{"host": "smtp.zeptomail.com", "port": "587",
		"tls": "starttls", "username": "emailapikey", "secret": "workspace-password", "from": "alerts@example.com"}); code != 200 {
		t.Fatalf("workspace mail = %d %v", code, out)
	}
	// Only the workspace's mail: the link is passed on by hand.
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "own@example.com", "role": "owner"})
	if code != 200 || out["emailed"] != false || len(fake.list()) != 0 || !strings.Contains(asString(out["inviteUrl"]), "/invite/") {
		t.Fatalf("owner invite with the workspace's mail only = %d %v, sent %+v", code, out, fake.list())
	}
	// With the installation's mail too: that one sends it.
	if code, out := e.do(c, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "inst", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	code, out = e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "own2@example.com", "role": "owner"})
	sent := fake.list()
	if code != 200 || out["emailed"] != true || len(sent) != 1 || sent[0].ws || sent[0].host != "smtp.install.example" {
		t.Fatalf("owner invite = %d %v, sent %+v", code, out, sent)
	}
	// Other roles still use the workspace's own.
	if code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "dev@example.com", "role": "developer"}); code != 200 || out["emailed"] != true {
		t.Fatalf("developer invite = %d %v", code, out)
	}
	if sent := fake.list(); len(sent) != 2 || !sent[1].ws {
		t.Fatalf("developer invite sent %+v", sent)
	}
}

// #1455 item 5: workspace.create's "Emailed the invitation" record sits beside
// "Created workspace", which has no workspace, not in the new workspace's
// Activity.
func TestWorkspaceCreateInviteRecordHasNoWorkspace(t *testing.T) {
	fake := &inviteMail{}
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	c, _ := e.admin()
	if code, out := e.do(c, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "inst", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"}); code != 200 || out["emailed"] != true {
		t.Fatalf("create = %d %v", code, out)
	}
	for _, action := range []string{"workspace.create"} {
		var withWS, total int
		if err := e.deps.Pool.QueryRow(context.Background(),
			`select count(*) filter (where workspace_id is not null), count(*) from activity where action = $1`, action).Scan(&withWS, &total); err != nil {
			t.Fatal(err)
		}
		if total != 2 || withWS != 0 {
			t.Fatalf("%s records: %d, with a workspace: %d (want 2, 0)", action, total, withWS)
		}
	}
}

// Sent all at once, a workspace's invitations do not pass the limit together.
func TestInstallationMailInviteLimitAtOnce(t *testing.T) {
	fake := &inviteMail{}
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	c, ws := e.admin()
	if code, out := e.do(c, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "inst", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	var wg sync.WaitGroup
	for i := range 2 * notify.InstallationInvitesPerHour {
		wg.Go(func() {
			_, _, _ = e.deps.Notify.SendInvite(t.Context(), e.deps.Pool, uuid.MustParse(ws), notify.Invite{To: fmt.Sprintf("p%d@example.com", i), Link: "https://x", Role: "viewer"})
		})
	}
	wg.Wait()
	if n := len(fake.list()); n != notify.InstallationInvitesPerHour {
		t.Fatalf("%d sent", n)
	}
}
