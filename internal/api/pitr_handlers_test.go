package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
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

// Why there is no window yet can say what held the server: the app's name only
// to someone who sees that app.
func TestDatabasePITRWhyNoneNamesNoHiddenApp(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}}); code != 200 {
		t.Fatalf("set projects = %d %v", code, out)
	}
	ctx := context.Background()
	var env, hidden string
	_ = e.deps.Pool.QueryRow(ctx, `select e.id::text from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&env)
	_ = e.deps.Pool.QueryRow(ctx, `select name from services where id = $1`, svc).Scan(&hidden)
	var oenv string
	if err := e.deps.Pool.QueryRow(ctx, `select id::text from environments where project_id = $1 limit 1`, other["id"]).Scan(&oenv); err != nil {
		if err := e.deps.Pool.QueryRow(ctx, `insert into environments (id, workspace_id, project_id, name, server_id) select gen_random_uuid(), workspace_id, $1, 'production', server_id from environments where id = $2 returning id::text`, other["id"], env).Scan(&oenv); err != nil {
			t.Fatal(err)
		}
	}
	var db, st, gen string
	_ = e.deps.Pool.QueryRow(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, status, settings)
		values (gen_random_uuid(), $1, $2, 'database', 'pg', 'postgres', 'running', '{"database": {"engine": "postgres"}}') returning id::text`, ws, oenv).Scan(&db)
	s := backups.Storage{WorkspaceID: uuid.MustParse(ws), Name: "b2", Endpoint: "https://s3.example.com", Bucket: "b", Region: "eu", AccessKeyID: "AKIA", SecretSealed: []byte("sealed")}
	if err := backups.SaveStorage(ctx, e.deps.Pool, &s); err != nil {
		t.Fatal(err)
	}
	st = s.ID.String()
	now := time.Now()
	if err := e.deps.Pool.QueryRow(ctx, `insert into pitr_generations (id, workspace_id, service_id, storage_id, timeline, prefix, start_reason, started_at)
		values (gen_random_uuid(), $1, $2, $3, '1', 'p', 'on', $4) returning id::text`, ws, db, st, now.Add(-time.Hour)).Scan(&gen); err != nil {
		t.Fatal(err)
	}
	reason := "Skipped: " + hidden + "'s backup had been running on main-01 since 03:00 UTC, so this base backup could not start."
	if _, err := e.deps.Pool.Exec(ctx, `insert into pitr_base_backups (id, workspace_id, service_id, generation_id, trigger, status, reason, queued_at, finished_at)
		values (gen_random_uuid(), $1, $2, $3, 'now', 'skipped', $4, $5, $5)`, ws, db, gen, reason, now.Add(-30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	why := func(c *http.Client) string {
		code, out := e.do(c, "GET", base+"/services/"+db+"/pitr", nil)
		w, _ := out["whyNone"].(string)
		if code != 200 || w == "" {
			t.Fatalf("pitr = %d %v; want a whyNone", code, out)
		}
		return w
	}
	if got := why(c); !strings.Contains(got, hidden+"'s backup") {
		t.Fatalf("admin reads %q; want the name", got)
	}
	got := why(dev)
	if strings.Contains(got, hidden) || !strings.Contains(got, "Skipped: another app's backup had been running on main-01") {
		t.Fatalf("limited developer reads %q", got)
	}
}
