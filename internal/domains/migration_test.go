// Tests for migration 00082 (#1089): today's domains keep working, and each
// app's first own domain (one without a path) becomes its main address.
package domains_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestMigration_FirstOwnDomainBecomesMain(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 81); err != nil {
		t.Fatal(err)
	}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	server, project, env, web, api, bare := id(), id(), id(), id(), id(), id()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, server, ws.ID)
	exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, project, ws.ID)
	exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env, ws.ID, project, server)
	for _, s := range []struct {
		id   uuid.UUID
		name string
	}{{web, "web"}, {api, "api"}, {bare, "bare"}} {
		exec(`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'app', $4, 'nginx', '1', '{"port":80}')`,
			s.id, ws.ID, env, s.name)
	}
	dom := func(svc uuid.UUID, host, prefix string, age int) {
		var p any
		if prefix != "" {
			p = prefix
		}
		exec(`insert into domains (id, workspace_id, service_id, host, path_prefix, created_at) values ($1, $2, $3, $4, $5, now() - make_interval(mins => $6))`,
			id(), ws.ID, svc, host, p, age)
	}
	dom(web, "shop.example.com", "", 30)
	dom(web, "www.shop.example.com", "", 20)
	dom(api, "example.com", "/api", 30) // a path: cannot be main
	dom(api, "api.example.com", "", 10)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"shop.example.com": "main", "www.shop.example.com": "serves", "example.com": "serves", "api.example.com": "main"}
	for host, role := range want {
		var got string
		if err := pool.QueryRow(ctx, `select role from domains where host = $1`, host).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != role {
			t.Errorf("%s = %s, want %s", host, got, role)
		}
	}
	var temp string
	if err := pool.QueryRow(ctx, `select temporary_role from services where id = $1`, bare).Scan(&temp); err != nil {
		t.Fatal(err)
	}
	if temp != "redirect" {
		t.Errorf("temporary_role = %q, want redirect", temp)
	}
}

// #1181, migration 00084: an address that serves a password-protected app
// without a password of its own is protected from the upgrade on, and
// Activity names each one, so nobody is surprised.
func TestMigration_ServingAddressesTakeTheAppPassword(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 83); err != nil {
		t.Fatal(err)
	}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	server, project, env, web, api, team := id(), id(), id(), id(), id(), id()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, server, ws.ID)
	exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, project, ws.ID)
	exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env, ws.ID, project, server)
	for _, s := range []struct {
		id   uuid.UUID
		name string
	}{{web, "web"}, {api, "api"}, {team, "team"}} {
		exec(`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'app', $4, 'nginx', '1', '{"port":80}')`,
			s.id, ws.ID, env, s.name)
	}
	dom := func(svc uuid.UUID, host, role, user string) {
		var u, h any
		if user != "" {
			u, h = user, "$2a$10$hash"
		}
		exec(`insert into domains (id, workspace_id, service_id, host, role, basic_auth_user, basic_auth_hash) values ($1, $2, $3, $4, $5, $6, $7)`,
			id(), ws.ID, svc, host, role, u, h)
	}
	// web: a protected main, an open address that serves, one that redirects.
	dom(web, "shop.example.com", "main", "team")
	dom(web, "open.example.com", "serves", "")
	dom(web, "old.example.com", "redirect", "")
	// api: no password anywhere; nothing changes.
	dom(api, "api.example.com", "main", "")
	dom(api, "api2.example.com", "serves", "")
	// team: an open main beside a protected address that serves.
	dom(team, "team.example.com", "main", "")
	dom(team, "staff.example.com", "serves", "staff")
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `select summary from activity where workspace_id = $1 and action = 'domain.password_covers' order by summary`, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		got = append(got, s)
	}
	rows.Close()
	if len(got) != 2 || !strings.HasPrefix(got[0], "open.example.com") || !strings.HasPrefix(got[1], "team.example.com") {
		t.Fatalf("activity = %q, want open.example.com and team.example.com named", got)
	}
	var off int
	_ = pool.QueryRow(ctx, `select count(*) from domains where no_password`).Scan(&off)
	if off != 0 {
		t.Fatalf("%d addresses have no password after the upgrade, want none", off)
	}
}

// #1185: migration 00086 names the addresses of a restore's test copy that
// began to ask for the restore's password, which 00084 did not read; one
// already named, made public, or with a password of its own is left out.
func TestMigration_RestoreCopyAddressesNamed(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 85); err != nil {
		t.Fatal(err)
	}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	server, project, env, orig, copied, plain, st := id(), id(), id(), id(), id(), id(), id()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, server, ws.ID)
	exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, project, ws.ID)
	exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env, ws.ID, project, server)
	for _, s := range []struct {
		id   uuid.UUID
		name string
	}{{orig, "web"}, {copied, "web-restored"}, {plain, "api"}} {
		exec(`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'app', $4, 'nginx', '1', '{"port":80}')`,
			s.id, ws.ID, env, s.name)
	}
	exec(`update services set restore_of = $2 where id = $1`, copied, orig)
	exec(`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values ($1, $2, 's', 'https://s3.example.com', 'b', 'k', '\x00')`, st, ws.ID)
	exec(`insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, username, password_hash)
		values ($1, $2, $3, $4, now(), '{volumes}', 'ready', jsonb_build_object($5::text, $6::text), 'restore', '$2a$10$hash')`,
		id(), ws.ID, orig, st, orig.String(), copied.String())
	dom := func(svc uuid.UUID, host, role string, open bool) uuid.UUID {
		d := id()
		exec(`insert into domains (id, workspace_id, service_id, host, role, no_password) values ($1, $2, $3, $4, $5, $6)`, d, ws.ID, svc, host, role, open)
		return d
	}
	dom(copied, "copy.example.com", "main", false)
	dom(copied, "copy-old.example.com", "redirect", false)
	dom(copied, "copy-open.example.com", "serves", true)
	named := dom(copied, "copy-named.example.com", "serves", false)
	exec(`insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary)
		values ($1, 'system', 'Stackstead', 'domain.password_covers', 'domain', $2, 'copy-named.example.com was named before')`, ws.ID, named.String())
	dom(plain, "api.example.com", "main", false) // not a copy: nothing to say
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `select summary from activity where workspace_id = $1 and action = 'domain.password_covers' order by summary`, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		got = append(got, s)
	}
	rows.Close()
	if len(got) != 2 || !strings.HasPrefix(got[0], "copy-named.example.com was named before") || !strings.HasPrefix(got[1], "copy.example.com now asks for the restore's password") {
		t.Fatalf("activity = %q, want copy.example.com named once, and nothing else new", got)
	}
}
