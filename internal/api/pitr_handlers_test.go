package api_test

import (
	"context"
	"testing"
)

// A database's window to go back: none before anything was sent, and only
// for PostgreSQL databases this workspace sees.
func TestDatabasePITRWindow(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var env string
	_ = e.deps.Pool.QueryRow(ctx, `select e.id::text from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&env)
	var db string
	_ = e.deps.Pool.QueryRow(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, status, settings)
		values (gen_random_uuid(), $1, $2, 'database', 'pg', 'postgres', 'running', '{"database": {"engine": "postgres"}}') returning id::text`, ws, env).Scan(&db)

	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+db+"/pitr", nil)
	if code != 200 || out["on"] != false || out["from"] != nil || out["to"] != nil || out["sending"] != false {
		t.Fatalf("pitr = %d %v", code, out)
	}
	if g, ok := out["generations"].([]any); !ok || len(g) != 0 {
		t.Fatalf("generations = %v", out["generations"])
	}
	// An app has none.
	if code, _ := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc+"/pitr", nil); code != 422 {
		t.Fatalf("an app = %d, want 422", code)
	}
	// No moments yet (naming one is tested in internal/backups).
	code, out = e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+db+"/moments", nil)
	if m, ok := out["moments"].([]any); code != 200 || !ok || len(m) != 0 {
		t.Fatalf("moments = %d %v", code, out)
	}
}
