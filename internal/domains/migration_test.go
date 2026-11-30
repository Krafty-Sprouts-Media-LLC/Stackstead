// Tests for migration 00082 (#1089): today's domains keep working, and each
// app's first own domain (one without a path) becomes its main address.
package domains_test

import (
	"context"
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
