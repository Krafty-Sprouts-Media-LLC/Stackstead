// Tests for an app's map (v6): its parts in one environment, their state and
// samples, whether visitors reach them, and which part reaches which.
package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

// mapSetup makes Booking with web on main-01 and returns the paths and ids.
func mapSetup(t *testing.T, e *env, c *http.Client, ws string) (base, project, envID, web string) {
	t.Helper()
	project, envID, web, _ = e.project(t, c, ws)
	return "/api/v1/workspaces/" + ws, project, envID, web
}

func mapParts(t *testing.T, out map[string]any) map[string]map[string]any {
	t.Helper()
	ps, _ := out["parts"].([]any)
	byName := map[string]map[string]any{}
	for _, p := range ps {
		m := p.(map[string]any)
		byName[m["name"].(string)] = m
	}
	return byName
}

func TestAppMapParts(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	ctx := context.Background()
	db := uuid.NewString()
	_, _ = e.deps.Pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, status) values ($1, $2, $3, 'database', 'pg', 'postgres', 'running')`, db, ws, envID)
	_, _ = e.deps.Pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, db, web)
	_, _ = e.deps.Pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '3000') where id = $1`, web)
	_, _ = e.deps.Pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, 'shop.example.com')`, uuid.NewString(), ws, web)
	var server string
	_ = e.deps.Pool.QueryRow(ctx, `select server_id::text from environments where id = $1`, envID).Scan(&server)
	_, _ = e.deps.Pool.Exec(ctx, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 7, 300, 512)`, web, server, time.Now())
	code, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if code != 200 {
		t.Fatalf("map = %d %v", code, out)
	}
	env, _ := out["environment"].(map[string]any)
	if env["id"] != envID || env["name"] != "production" || env["serverName"] != "main-01" {
		t.Fatalf("environment = %v", out["environment"])
	}
	ps := mapParts(t, out)
	w, d := ps["web"], ps["pg"]
	if w == nil || d == nil {
		t.Fatalf("parts = %v", out["parts"])
	}
	if w["public"] != true || w["port"] != 3000.0 || w["memBytes"] != 300.0 || w["limitBytes"] != 512.0 || w["cpuPct"] != 7.0 {
		t.Fatalf("web = %v", w)
	}
	if doms, _ := w["domains"].([]any); len(doms) != 1 || doms[0] != "shop.example.com" {
		t.Fatalf("web domains = %v", w["domains"])
	}
	if r, _ := w["reaches"].([]any); len(r) != 1 || r[0] != db {
		t.Fatalf("web reaches = %v, want [%s]", w["reaches"], db)
	}
	if d["kind"] != "database" || d["public"] != false {
		t.Fatalf("pg = %v", d)
	}
}

func TestAppMapDefaultEnvironment(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, _ := mapSetup(t, e, c, ws)
	ctx := context.Background()
	var server string
	_ = e.deps.Pool.QueryRow(ctx, `select server_id::text from environments where id = $1`, envID).Scan(&server)
	_, _ = e.deps.Pool.Exec(ctx, `insert into environments (id, workspace_id, project_id, name, server_id, created_at) values ($1, $2, $3, 'staging', $4, now() - interval '1 day')`, uuid.NewString(), ws, project, server)
	_, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if env, _ := out["environment"].(map[string]any); env["name"] != "production" {
		t.Fatalf("environment = %v, want production", out["environment"])
	}
	if envs, _ := out["environments"].([]any); len(envs) != 2 {
		t.Fatalf("environments = %v", out["environments"])
	}
}

func TestAppMapNoSamples(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, _, _ := mapSetup(t, e, c, ws)
	_, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	w := mapParts(t, out)["web"]
	if w["status"] != "new" || w["memBytes"] != 0.0 || w["cpuPct"] != nil || w["public"] != false {
		t.Fatalf("web = %v", w)
	}
}

func TestAppMapHiddenProject(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, _, _ := mapSetup(t, e, c, ws)
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	_, _ = e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}})
	if code, out := e.do(dev, "GET", base+"/projects/"+project+"/map", nil); code != 404 {
		t.Fatalf("developer on another project = %d %v, want 404", code, out)
	}
}

func TestAppMapLinkAcrossEnvironments(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	ctx := context.Background()
	var server string
	_ = e.deps.Pool.QueryRow(ctx, `select server_id::text from environments where id = $1`, envID).Scan(&server)
	staging := uuid.NewString()
	_, _ = e.deps.Pool.Exec(ctx, `insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'staging', $4)`, staging, ws, project, server)
	db := uuid.NewString()
	_, _ = e.deps.Pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'database', 'pg', 'postgres')`, db, ws, staging)
	_, _ = e.deps.Pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, db, web)
	_, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if r, _ := mapParts(t, out)["web"]["reaches"].([]any); len(r) != 0 {
		t.Fatalf("a link into another environment is drawn: %v", r)
	}
}
