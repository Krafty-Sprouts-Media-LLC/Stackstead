// #11: a person whose account was made from a link passed on by hand
// confirms their address with a code the installation's mail sends them.
package api_test

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestConfirmEmailWithACode(t *testing.T) {
	fake := &inviteMail{}
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{notify.KindEmail: fake}, Logf: t.Logf}
	})
	owner, ws := e.admin()
	// Both join by a link passed on: there is no mail service yet.
	ann, _ := e.join(owner, ws, "ann@example.com", "developer")
	bea, _ := e.join(owner, ws, "bea@example.com", "developer")
	me := func(c *http.Client) map[string]any {
		t.Helper()
		_, out := e.do(c, "GET", "/api/v1/me", nil)
		return out["user"].(map[string]any)
	}
	if u := me(ann); u["emailConfirmed"] != false || u["canConfirmEmail"] != false {
		t.Fatalf("before there is mail: %v", u)
	}
	if code, out := e.do(ann, "POST", "/api/v1/me/email/code", nil); code != 422 {
		t.Fatalf("a code with no mail service = %d %v", code, out)
	}
	if code, out := e.do(owner, "PUT", "/api/v1/instance/notifications/mail", map[string]any{"host": "smtp.install.example", "port": "587",
		"tls": "starttls", "username": "inst", "secret": "install-password", "from": "stackstead@install.example"}); code != 200 {
		t.Fatalf("instance mail = %d %v", code, out)
	}
	if u := me(ann); u["canConfirmEmail"] != true {
		t.Fatalf("with mail: %v", u)
	}
	// A confirmed account is not sent one.
	if code, out := e.do(owner, "POST", "/api/v1/me/email/code", nil); code != 422 {
		t.Fatalf("a code for a confirmed account = %d %v", code, out)
	}
	digits := regexp.MustCompile(`\b\d{6}\b`)
	ask := func(c *http.Client, email string) string {
		t.Helper()
		if code, out := e.do(c, "POST", "/api/v1/me/email/code", nil); code != 200 {
			t.Fatalf("asking for a code = %d %v", code, out)
		}
		sent := fake.list()
		last := sent[len(sent)-1]
		got := digits.FindString(last.m.What)
		if last.to != email || last.ws || last.host != "smtp.install.example" || got == "" {
			t.Fatalf("the code's email: %+v", last)
		}
		return got
	}
	wrong := func(code string) string {
		if code == "000000" {
			return "111111"
		}
		return "000000"
	}
	try := func(c *http.Client, code string) int {
		t.Helper()
		status, _ := e.do(c, "POST", "/api/v1/me/email/confirm", map[string]any{"code": code})
		return status
	}

	code := ask(ann, "ann@example.com")
	// Someone else's code is not yours.
	beaCode := ask(bea, "bea@example.com")
	if beaCode != code && try(ann, beaCode) != 422 {
		t.Fatal("another person's code confirmed the address")
	}
	if try(ann, wrong(code)) != 422 || me(ann)["emailConfirmed"] != false {
		t.Fatal("a wrong code confirmed the address")
	}
	if try(ann, " "+code+" ") != 200 {
		t.Fatal("the right code was refused")
	}
	if u := me(ann); u["emailConfirmed"] != true || u["canConfirmEmail"] != false {
		t.Fatalf("after confirming: %v", u)
	}
	if try(ann, code) != 422 {
		t.Fatal("a code worked twice")
	}

	// Five wrong tries use a code up: the right one no longer works.
	for range 5 {
		if try(bea, wrong(beaCode)) != 422 {
			t.Fatal("a wrong code was taken")
		}
	}
	if try(bea, beaCode) != 422 || me(bea)["emailConfirmed"] != false {
		t.Fatal("the right code worked after five wrong tries")
	}
	// A new code works.
	if try(bea, ask(bea, "bea@example.com")) != 200 || me(bea)["emailConfirmed"] != true {
		t.Fatal("a new code did not confirm the address")
	}
}
