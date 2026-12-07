// #11: an emailed invitation's link goes to the address only, and proves
// the account made from it; a link passed on by hand does not.
package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestEmailedInvitesProveTheAddress(t *testing.T) {
	fake := &inviteMail{}
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	owner, ws := e.admin()
	invite := func(c *http.Client, email, role string) map[string]any {
		t.Helper()
		code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": email, "role": role})
		if code != 200 {
			t.Fatalf("invite %s = %d %v", email, code, out)
		}
		return out
	}
	accept := func(token, email string) *http.Client {
		t.Helper()
		c := e.client()
		if code, out := e.do(c, "POST", "/api/v1/invites/accept", map[string]any{"token": token, "password": email + " long password"}); code != 200 {
			t.Fatalf("accept for %s = %d %v", email, code, out)
		}
		return c
	}
	confirmed := func(email string) bool {
		t.Helper()
		_, out := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/members", nil)
		for _, m := range out["members"].([]any) {
			if m := m.(map[string]any); m["email"] == email {
				return m["emailConfirmed"] == true
			}
		}
		t.Fatalf("%s is not a member: %v", email, out)
		return false
	}
	pending := func(email string) map[string]any {
		t.Helper()
		_, out := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/invites", nil)
		for _, p := range out["invites"].([]any) {
			if p := p.(map[string]any); p["email"] == email {
				return p
			}
		}
		t.Fatalf("no open invite for %s: %v", email, out)
		return nil
	}

	// The one who set Stackstead up is counted as confirmed.
	if _, me := e.do(owner, "GET", "/api/v1/me", nil); me["user"].(map[string]any)["emailConfirmed"] != true {
		t.Fatalf("the first account: %v", me)
	}

	// No mail service: the link is passed on, and the account made from it
	// is not confirmed.
	out := invite(owner, "ann@example.com", "admin")
	if pending("ann@example.com")["emailedAt"] != nil {
		t.Fatal("a link that was shown counts as emailed")
	}
	ann := accept(inviteToken(out), "ann@example.com")
	if confirmed("ann@example.com") {
		t.Fatal("an account made from a link passed on by hand is confirmed")
	}
	if _, me := e.do(ann, "GET", "/api/v1/me", nil); me["user"].(map[string]any)["emailConfirmed"] != false {
		t.Fatalf("their own view: %v", me)
	}
	// A password link they asked for by email proves the address.
	ctx := context.Background()
	tok, _, ok, err := e.deps.Store.NewSelfLink(ctx, e.deps.Pool, "ann@example.com")
	if err != nil || !ok {
		t.Fatalf("self link: %v %v", ok, err)
	}
	if _, err := e.deps.Store.UsePasswordLink(ctx, e.deps.Pool, tok, "x"); err != nil {
		t.Fatal(err)
	}
	if !confirmed("ann@example.com") {
		t.Fatal("using an emailed password link did not confirm the address")
	}

	// A link made while there is no mail, then sent again once there is.
	out = invite(owner, "bea@example.com", "owner")
	old := inviteToken(out)
	if code, out := e.do(owner, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "inst", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	id := pending("bea@example.com")["id"].(string)
	// An Owner's invitation is only an owner's to send again: sending
	// again can show its new link.
	if code, out := e.do(ann, "POST", "/api/v1/workspaces/"+ws+"/invites/"+id+"/resend", nil); code != 403 {
		t.Fatalf("an admin sending an Owner's invitation again = %d %v", code, out)
	}
	code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/invites/"+id+"/resend", nil)
	sent := fake.list()
	if code != 200 || out["emailed"] != true || out["inviteUrl"] != nil || len(sent) != 1 || sent[0].to != "bea@example.com" {
		t.Fatalf("send again = %d %v, sent %+v", code, out, sent)
	}
	if code, _ := e.do(e.client(), "GET", "/api/v1/invites/"+old, nil); code == 200 {
		t.Fatal("the earlier link still works after sending again")
	}
	if pending("bea@example.com")["emailedAt"] == nil {
		t.Fatal("the invite sent again does not say it was emailed")
	}
	accept(tokenOf(sent[0].m.Link), "bea@example.com")
	if !confirmed("bea@example.com") {
		t.Fatal("an account made from an emailed invitation is not confirmed")
	}

	// A send that fails shows the link, and the account is not confirmed.
	out = invite(owner, "refuse@example.com", "viewer")
	if out["emailed"] != false || asString(out["inviteUrl"]) == "" {
		t.Fatalf("a failed send: %v", out)
	}
	accept(inviteToken(out), "refuse@example.com")
	if confirmed("refuse@example.com") {
		t.Fatal("an account made from a shown link is confirmed")
	}

	// A new workspace's owner is invited by email too.
	code, out = e.do(owner, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	sent = fake.list()
	if code != 200 || out["emailed"] != true || out["inviteUrl"] != nil || sent[len(sent)-1].to != "chidi@okafor.example" {
		t.Fatalf("a new workspace's owner = %d %v, sent %+v", code, out, sent)
	}

	// The workspace's own mail service is its admins' to choose and read:
	// what it sends is not shown to the inviter, and proves nothing.
	if code, out := e.do(owner, "PUT", "/api/v1/workspaces/"+ws+"/notifications/mail", map[string]any{"host": "smtp.zeptomail.com", "port": "587",
		"tls": "starttls", "username": "emailapikey", "secret": "workspace-password", "from": "alerts@example.com"}); code != 200 {
		t.Fatalf("workspace mail = %d %v", code, out)
	}
	out = invite(owner, "cy@example.com", "developer")
	sent = fake.list()
	last := sent[len(sent)-1]
	if out["emailed"] != true || out["inviteUrl"] != nil || !last.ws || last.to != "cy@example.com" || pending("cy@example.com")["emailedAt"] == nil {
		t.Fatalf("through the workspace's mail: %v, sent %+v", out, last)
	}
	accept(tokenOf(last.m.Link), "cy@example.com")
	if confirmed("cy@example.com") {
		t.Fatal("an invitation a workspace's own mail sent confirmed the address")
	}
}
