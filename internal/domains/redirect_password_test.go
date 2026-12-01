// Tests for #1174: every route that still carries the app's upstreams keeps
// the app's password, even when it redirects, so a helper that does not know
// RedirectTo (1.5.8, during a rollout) asks for the password before serving
// the app there instead of serving it open.
package domains_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// protected fails the test unless route r has the team password.
func protected(t *testing.T, host string, r proto.Route) {
	t.Helper()
	if len(r.Upstreams) == 0 {
		t.Fatalf("%s carries no upstreams; the test expects the routes an older helper would serve: %+v", host, r)
	}
	if r.BasicAuth == nil || r.BasicAuth.Username != "team" || r.BasicAuth.PasswordHash == "" {
		t.Fatalf("%s carries the app's upstreams but no password: %+v", host, r)
	}
}

// The Stackstead address that redirects to a password-protected main domain
// keeps the password.
func TestRedirectKeepsPassword_StacksteadAddress(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	f.certified(t, "shop.example.com")
	r := f.routes(t)
	if r[tempHost].RedirectTo != "shop.example.com" {
		t.Fatalf("Stackstead address = %+v, want a redirect", r[tempHost])
	}
	protected(t, tempHost, r[tempHost])
}

// An own domain with a password that is set to redirect keeps it.
func TestRedirectKeepsPassword_OwnDomain(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "old.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	f.certified(t, "shop.example.com", "old.example.com")
	r := f.routes(t)
	if r["old.example.com"].RedirectTo != "shop.example.com" {
		t.Fatalf("old.example.com = %+v, want a redirect", r["old.example.com"])
	}
	protected(t, "old.example.com", r["old.example.com"])
}

// The www twin of a password-protected domain carries the password, both
// when it sends visitors to its own domain and when it goes straight to the
// main address.
func TestRedirectKeepsPassword_WWWTwin(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com", "wwwRedirect": true,
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "old.example.com", "wwwRedirect": true,
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	f.certified(t, "shop.example.com", "old.example.com")
	r := f.routes(t)
	if r["www.shop.example.com"].RedirectTo != "shop.example.com" || r["www.old.example.com"].RedirectTo != "shop.example.com" {
		t.Fatalf("twins = %+v / %+v", r["www.shop.example.com"], r["www.old.example.com"])
	}
	protected(t, "www.shop.example.com", r["www.shop.example.com"])
	protected(t, "www.old.example.com", r["www.old.example.com"])
}

// Security review of #1177: a domain set to redirect, added without a
// password of its own, carries the main address's password. Otherwise it
// serves the app open wherever it does not redirect: on an older helper, and
// on any helper while the main address has no working certificate.
func TestRedirectWithoutOwnPasswordTakesTheMainOne(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "alt.example.com", "wwwRedirect": true})
	if f.roleOf(t, "alt.example.com") != "redirect" {
		t.Fatal("alt.example.com is not a redirect")
	}
	// No certificate on the main address yet: alt serves the app.
	r := f.routes(t)
	if r["alt.example.com"].RedirectTo != "" {
		t.Fatalf("alt redirects before the main address works: %+v", r["alt.example.com"])
	}
	protected(t, "alt.example.com", r["alt.example.com"])
	protected(t, "www.alt.example.com", r["www.alt.example.com"])
	// With it, alt redirects and still carries the password.
	f.certified(t, "shop.example.com", "alt.example.com")
	r = f.routes(t)
	if r["alt.example.com"].RedirectTo != "shop.example.com" {
		t.Fatalf("alt = %+v", r["alt.example.com"])
	}
	protected(t, "alt.example.com", r["alt.example.com"])
	protected(t, "www.alt.example.com", r["www.alt.example.com"])
}

// A domain that serves the app too keeps what was set on it: no password of
// its own is no password, as before.
func TestServesDomainKeepsItsOwnChoice(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "open.example.com", "role": "serves"})
	if r := f.routes(t); r["open.example.com"].BasicAuth != nil {
		t.Fatalf("a serving domain without a password got one: %+v", r["open.example.com"])
	}
}
