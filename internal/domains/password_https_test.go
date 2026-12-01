// Tests for #1185: an address that asks for a password is reached only over
// HTTPS; the restore copy's password counts everywhere the app's does; and
// the switch "No password on this address" goes when the app's password
// does.
package domains_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

// passwordOf is which password host asks for, as the API shows it, and
// whether the app has a password at all.
func (f *fixture) passwordOf(t *testing.T, host string) (string, bool) {
	t.Helper()
	kinds, app, err := domains.Passwords(context.Background(), f.pool, f.web, f.domains(t))
	if err != nil {
		t.Fatal(err)
	}
	return kinds[f.idOf(t, host)], app
}

// An address that asks for a password always sends plain HTTP to HTTPS
// first, whatever its Force HTTPS; one without a password keeps its choice.
func TestPasswordAddressIsAlwaysHTTPS(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "plain.example.com", "forceHttps": false, "wwwRedirect": true})
	if r := f.routes(t)["plain.example.com"]; r.ForceHTTPS {
		t.Fatalf("plain.example.com on an app without a password = %+v, want its own choice (no Force HTTPS)", r)
	}
	// The app gets a password later: the open address now asks for it, so
	// it is reached only over HTTPS, its www twin too.
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "team.example.com", "role": "serves",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	r := f.routes(t)
	for _, h := range []string{"plain.example.com", "www.plain.example.com", "team.example.com", tempHost} {
		if r[h].BasicAuth == nil || !r[h].ForceHTTPS {
			t.Fatalf("%s asks for a password over plain HTTP: %+v", h, r[h])
		}
	}
	// Made public on purpose, it keeps its own choice again.
	f.must(t, admin, "domain.no_password", map[string]any{"id": f.idOf(t, "plain.example.com"), "on": true})
	if r := f.routes(t)["plain.example.com"]; r.BasicAuth != nil || r.ForceHTTPS {
		t.Fatalf("plain.example.com without a password = %+v, want its own choice", r)
	}
}

// Force HTTPS cannot be turned off for an address that would ask for a
// password: its own, or the app's. The reason says why.
func TestForceHTTPSOffRefusedWithAPassword(t *testing.T) {
	f := setup(t)
	_, err := f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "team.example.com", "forceHttps": false,
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	if err == nil || !strings.Contains(err.Error(), "password") || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("own password without Force HTTPS: err = %v, want a refusal that says why", err)
	}
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "team.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	_, err = f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "side.example.com", "role": "serves", "forceHttps": false})
	if err == nil || !strings.Contains(err.Error(), "password") || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("the app's password without Force HTTPS: err = %v, want a refusal that says why", err)
	}
	if len(f.domains(t)) != 1 {
		t.Fatalf("a refused address was saved: %+v", f.domains(t))
	}
}

// A restore copy's password counts for which password its addresses ask
// for, and for the switch, as it does for its routes.
func TestRestoreCopyPasswordCountsInTheAPI(t *testing.T) {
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
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "copy.example.com", "role": "serves"})
	exec(`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values ($1, $2, 's', 'https://s3.example.com', 'b', 'k', '\x00')`, st, f.ws)
	exec(`update services set restore_of = $2 where id = $1`, f.web, orig)
	exec(`insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, username, password_hash)
		values ($1, $2, $3, $4, now(), '{volumes}', 'ready', jsonb_build_object($5::text, $6::text), 'restore', '$2a$10$hash')`,
		uuid.Must(uuid.NewV7()), f.ws, orig, st, orig.String(), f.web.String())
	if kind, app := f.passwordOf(t, "copy.example.com"); kind != domains.PasswordApp || !app {
		t.Fatalf("copy.example.com = %q (app has one: %v), want %q and true", kind, app, domains.PasswordApp)
	}
	f.must(t, admin, "domain.no_password", map[string]any{"id": f.idOf(t, "copy.example.com"), "on": true})
	if kind, _ := f.passwordOf(t, "copy.example.com"); kind != domains.PasswordNone {
		t.Fatalf("copy.example.com with the switch on = %q, want %q", kind, domains.PasswordNone)
	}
}

// When the app's last password goes, the switch goes with it, so adding a
// password later protects every address again, as it does on an app that
// never had one.
func TestNoPasswordSwitchClearedWhenThePasswordGoes(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	team := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "team.example.com", "role": "serves",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	open := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "open.example.com", "role": "serves"})
	f.must(t, admin, "domain.no_password", map[string]any{"id": open["id"], "on": true})
	f.must(t, admin, "domain.remove", map[string]any{"id": team["id"]})
	for _, d := range f.domains(t) {
		if d.NoPassword {
			t.Fatalf("%s keeps the switch after the app's password went", d.Host)
		}
	}
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "team.example.com", "role": "serves",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	protected(t, "open.example.com", f.routes(t)["open.example.com"])

	// While another password remains, the switch stays.
	g := setup(t)
	g.must(t, admin, "domain.add", map[string]any{"serviceId": g.web, "host": "shop.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	staff := g.must(t, admin, "domain.add", map[string]any{"serviceId": g.web, "host": "staff.example.com", "role": "serves",
		"basicAuth": map[string]any{"username": "staff", "password": "another long one"}})
	gopen := g.must(t, admin, "domain.add", map[string]any{"serviceId": g.web, "host": "open.example.com", "role": "serves"})
	g.must(t, admin, "domain.no_password", map[string]any{"id": gopen["id"], "on": true})
	g.must(t, admin, "domain.remove", map[string]any{"id": staff["id"]})
	if r := g.routes(t)["open.example.com"]; r.BasicAuth != nil {
		t.Fatalf("open.example.com lost its switch while the app still has a password: %+v", r)
	}
}

