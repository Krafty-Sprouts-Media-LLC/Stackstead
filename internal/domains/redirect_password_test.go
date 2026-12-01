// Tests for #1174: every route that still carries the app's upstreams keeps
// the app's password, even when it redirects, so a helper that does not know
// RedirectTo (1.5.8, during a rollout) asks for the password before serving
// the app there instead of serving it open.
package domains_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var developer = actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleDeveloper}

// domains are the web app's own domains as stored.
func (f *fixture) domains(t *testing.T) []domains.Domain {
	t.Helper()
	own, err := domains.OfService(context.Background(), f.pool, f.web)
	if err != nil {
		t.Fatal(err)
	}
	return own
}

// idOf is the id of an own domain.
func (f *fixture) idOf(t *testing.T, host string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `select id from domains where host = $1`, host).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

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

// #1181: an app's password covers every address that shows it. An address
// that serves the app without a password of its own asks for the app's.
func TestServingAddressTakesTheAppPassword(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "open.example.com", "role": "serves", "wwwRedirect": true})
	r := f.routes(t)
	protected(t, "open.example.com", r["open.example.com"])
	protected(t, "www.open.example.com", r["www.open.example.com"])
	if got := domains.PasswordOf(f.domains(t), "open.example.com"); got != domains.PasswordApp {
		t.Fatalf("password of open.example.com = %q, want %q", got, domains.PasswordApp)
	}

	// A main address without one asks for the password another address has.
	g := setup(t)
	g.must(t, admin, "domain.add", map[string]any{"serviceId": g.web, "host": "main.example.com"})
	g.must(t, admin, "domain.add", map[string]any{"serviceId": g.web, "host": "team.example.com", "role": "serves",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	protected(t, "main.example.com", g.routes(t)["main.example.com"])
}

// The main address keeps its own password; one with no password anywhere
// stays open.
func TestMainAddressKeepsItsOwnPassword(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "staff.example.com", "role": "serves",
		"basicAuth": map[string]any{"username": "staff", "password": "another long one"}})
	r := f.routes(t)
	if r["shop.example.com"].BasicAuth == nil || r["shop.example.com"].BasicAuth.Username != "team" {
		t.Fatalf("main = %+v, want its own password", r["shop.example.com"])
	}
	if r["staff.example.com"].BasicAuth == nil || r["staff.example.com"].BasicAuth.Username != "staff" {
		t.Fatalf("staff = %+v, want its own password", r["staff.example.com"])
	}
	g := setup(t)
	g.must(t, admin, "domain.add", map[string]any{"serviceId": g.web, "host": "open.example.com"})
	g.must(t, admin, "domain.add", map[string]any{"serviceId": g.web, "host": "also.example.com", "role": "serves"})
	for h, rt := range g.routes(t) {
		if rt.BasicAuth != nil {
			t.Fatalf("%s asks for a password on an app without one: %+v", h, rt)
		}
	}
}

// The switch "No password on this address" makes one serving address
// public on purpose, and Activity says so; off again, it asks once more.
func TestNoPasswordSwitchOpensOneAddress(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	open := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "open.example.com", "role": "serves"})
	old := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "old.example.com"})

	f.must(t, admin, "domain.no_password", map[string]any{"id": open["id"], "on": true})
	r := f.routes(t)
	if r["open.example.com"].BasicAuth != nil {
		t.Fatalf("open.example.com with the switch on = %+v, want no password", r["open.example.com"])
	}
	protected(t, "shop.example.com", r["shop.example.com"])
	if got := domains.PasswordOf(f.domains(t), "open.example.com"); got != domains.PasswordNone {
		t.Fatalf("password of open.example.com = %q, want %q", got, domains.PasswordNone)
	}
	var n int
	_ = f.pool.QueryRow(context.Background(), `select count(*) from activity where action = 'domain.no_password'
		and summary like '%open.example.com%' and summary like '%without a password%'`).Scan(&n)
	if n != 1 {
		t.Fatalf("activity for the switch = %d, want 1", n)
	}
	f.must(t, admin, "domain.no_password", map[string]any{"id": open["id"], "on": false})
	protected(t, "open.example.com", f.routes(t)["open.example.com"])

	// It is for an address that shows the app: one with its own password,
	// or one that redirects, is refused.
	for _, id := range []any{f.idOf(t, "shop.example.com"), old["id"]} {
		if _, err := f.exec(admin, "domain.no_password", map[string]any{"id": id, "on": true}); err == nil {
			t.Fatalf("the switch was turned on for %v", id)
		}
	}
	// A developer cannot make an address public.
	if _, err := f.exec(developer, "domain.no_password", map[string]any{"id": open["id"], "on": true}); err == nil {
		t.Fatal("a developer turned the password off")
	}
}

// Security review of #1183: a restore's test copy is behind the password
// the restore showed once, and that password covers every address of the
// copy too, a redirecting one included.
func TestRestoreCopyPasswordCoversItsAddresses(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var env uuid.UUID
	_ = f.pool.QueryRow(ctx, `select environment_id from services where id = $1`, f.web).Scan(&env)
	orig := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "orig", "image": "nginx", "tag": "1.27", "settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	st := uuid.Must(uuid.NewV7())
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values ($1, $2, 's', 'https://s3.example.com', 'b', 'k', '\x00')`, st, f.ws)
	exec(`update services set restore_of = $2 where id = $1`, f.web, orig)
	exec(`insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, username, password_hash)
		values ($1, $2, $3, $4, now(), '{volumes}', 'ready', jsonb_build_object($5::text, $6::text), 'restore', '$2a$10$hash')`,
		uuid.Must(uuid.NewV7()), f.ws, orig, st, orig.String(), f.web.String())
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "copy.example.com", "role": "serves"})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "old.example.com", "role": "redirect"})
	// The copy's routes as the server's desired state builds them.
	list, err := domains.Routes(ctx, f.pool, f.srv, []proto.DesiredService{{ID: f.web.String(), Name: "web"}})
	if err != nil {
		t.Fatal(err)
	}
	r := map[string]proto.Route{}
	for _, rt := range list {
		for _, h := range rt.Hosts {
			r[h] = rt
		}
	}
	if len(r) < 3 {
		t.Fatalf("routes = %+v, want the copy's Stackstead address and its two domains", r)
	}
	for h, rt := range r {
		if rt.BasicAuth == nil || rt.BasicAuth.Username != "restore" {
			t.Fatalf("%s on a restore copy = %+v, want the restore's password", h, rt)
		}
	}
}

// Security review of #1183: the switch is refused on an app without a
// password (it would leave the address public once one is added), and an
// address that becomes a redirect loses it, so it is never public again
// without someone choosing that.
func TestNoPasswordSwitchOnlyWhenItMeansSomething(t *testing.T) {
	f := setup(t)
	open := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "open.example.com"})
	if _, err := f.exec(admin, "domain.no_password", map[string]any{"id": open["id"], "on": true}); err == nil {
		t.Fatal("the switch was turned on for an app without a password")
	}
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "team.example.com", "role": "serves",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	side := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "side.example.com", "role": "serves"})
	f.must(t, admin, "domain.no_password", map[string]any{"id": side["id"], "on": true})
	f.must(t, admin, "domain.set_role", map[string]any{"id": side["id"], "role": "redirect"})
	f.must(t, admin, "domain.set_role", map[string]any{"id": side["id"], "role": "serves"})
	protected(t, "side.example.com", f.routes(t)["side.example.com"])
}
