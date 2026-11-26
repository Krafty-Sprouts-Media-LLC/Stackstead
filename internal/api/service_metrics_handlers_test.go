// Tests for a service's charts: CPU and memory with their peaks, requests
// and errors for a service with a site, and the copies that died.
package api_test

import (
	"context"
	"testing"
	"time"
)

func TestServiceMetricsShape(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server string
	_ = e.deps.Pool.QueryRow(ctx, `select e.server_id::text from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server)
	_, _ = e.deps.Pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '80') where id = $1`, svc)
	now := time.Now()
	_, _ = e.deps.Pool.Exec(ctx, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 12, 300, 1000)`, svc, server, now)
	_, _ = e.deps.Pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, r5xx, p50_ms, p95_ms) values ('a.example', $1, $2, $3, 20, 3, 40, 90)`, svc, server, now)
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc+"/metrics?range=1h", nil)
	if code != 200 || len(out["times"].([]any)) != 60 || out["memLimitBytes"].(float64) != 1000 {
		t.Fatalf("metrics = %d %v", code, out)
	}
	last := func(series, field string) any {
		s, _ := out[series].(map[string]any)
		vals, _ := s[field].([]any)
		if len(vals) != 60 {
			t.Fatalf("%s.%s = %v", series, field, s[field])
		}
		return vals[59]
	}
	if last("cpu", "avg") != 12.0 || last("cpu", "peak") != 12.0 || last("mem", "avg") != 300.0 {
		t.Fatalf("cpu/mem = %v", out)
	}
	if last("requests", "sum") != 20.0 || last("r5xx", "sum") != 3.0 || last("p50Ms", "avg") != 40.0 || last("p95Ms", "peak") != 90.0 {
		t.Fatalf("site = %v", out)
	}
	if out["deaths"] == nil {
		t.Fatalf("deaths missing: %v", out)
	}
}

func TestServiceMetricsNoSiteHasNoRequests(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	_, _ = e.deps.Pool.Exec(context.Background(), `update services set settings = settings - 'port' where id = $1`, svc)
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc+"/metrics?range=1h", nil)
	if code != 200 || out["cpu"] == nil {
		t.Fatalf("metrics = %d %v", code, out)
	}
	if _, ok := out["requests"]; ok {
		t.Fatalf("a service with no site has request charts: %v", out)
	}
}

func TestServiceMetricsHiddenProject(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	_, inv := e.do(c, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	other := e.client()
	_, acc := e.do(other, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(inv), "password": "chidi long password"})
	otherWS := acc["workspace"].(map[string]any)["id"].(string)
	if code, out := e.do(other, "GET", "/api/v1/workspaces/"+otherWS+"/services/"+svc+"/metrics?range=1h", nil); code != 404 {
		t.Fatalf("another workspace's service = %d %v, want 404", code, out)
	}
}

func TestServiceMetricsDeaths(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server string
	_ = e.deps.Pool.QueryRow(ctx, `select e.server_id::text from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server)
	_, _ = e.deps.Pool.Exec(ctx, `insert into service_deaths (service_id, server_id, at, exit_code, container) values ($1, $2, $3, 137, 'c1'), ($1, $2, $4, 1, 'c2')`,
		svc, server, time.Now().Add(-10*time.Minute), time.Now().Add(-3*time.Hour))
	_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc+"/metrics?range=1h", nil)
	deaths, _ := out["deaths"].([]any)
	if len(deaths) != 1 || deaths[0].(map[string]any)["exitCode"] != 137.0 {
		t.Fatalf("deaths = %v, want the one inside the hour", out["deaths"])
	}
}

// compare=day adds "before": the same measure read with now a day earlier,
// on the same points (Phase 8 rest, task 7).
func TestServiceMetricsCompareDay(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server string
	_ = e.deps.Pool.QueryRow(ctx, `select e.server_id::text from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server)
	_, _ = e.deps.Pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '80') where id = $1`, svc)
	now := time.Now()
	yesterday := now.Add(-24 * time.Hour)
	_, _ = e.deps.Pool.Exec(ctx, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 12, 300, 1000), ($1, $2, $4, 7, 200, 1000)`, svc, server, now, yesterday)
	_, _ = e.deps.Pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, r5xx, p50_ms, p95_ms) values ('a.example', $1, $2, $3, 20, 3, 40, 90), ('a.example', $1, $2, $4, 8, 1, 30, 60)`, svc, server, now, yesterday)
	base := "/api/v1/workspaces/" + ws + "/services/" + svc + "/metrics?range=1h"

	code, plain := e.do(c, "GET", base, nil)
	if code != 200 {
		t.Fatalf("plain = %d %v", code, plain)
	}
	if _, ok := plain["requests"].(map[string]any)["before"]; ok {
		t.Fatalf("a chart without compare has before: %v", plain["requests"])
	}
	code, out := e.do(c, "GET", base+"&compare=day", nil)
	if code != 200 {
		t.Fatalf("compare=day = %d %v", code, out)
	}
	before := func(name string) []any {
		t.Helper()
		b, _ := out[name].(map[string]any)["before"].([]any)
		if len(b) != 60 {
			t.Fatalf("%s.before = %v", name, b)
		}
		return b
	}
	if before("requests")[59] != 8.0 || before("cpu")[59] != 7.0 || before("mem")[59] != 200.0 || before("p50Ms")[59] != 30.0 || before("r5xx")[59] != 1.0 {
		t.Fatalf("before = %v", out)
	}
	if out["requests"].(map[string]any)["sum"].([]any)[59] != 20.0 {
		t.Fatalf("today changed: %v", out["requests"])
	}
	// "before" is a query at now minus 24 hours: the same points, shifted.
	if code, wk := e.do(c, "GET", base+"&compare=week", nil); code != 200 || wk["requests"].(map[string]any)["before"].([]any)[59] != nil {
		t.Fatalf("compare=week = %d %v", code, wk["requests"])
	}
	if code, _ := e.do(c, "GET", base+"&compare=month", nil); code != 422 {
		t.Fatalf("compare=month = %d, want 422", code)
	}
}

func TestServiceMetricsDatabaseEngine(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server, env string
	_ = e.deps.Pool.QueryRow(ctx, `select e.server_id::text, e.id::text from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server, &env)
	var db string
	_ = e.deps.Pool.QueryRow(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, status, settings)
		values (gen_random_uuid(), $1, $2, 'database', 'pg', 'postgres', 'running', '{"database": {"engine": "postgres"}}') returning id::text`, ws, env).Scan(&db)
	path := "/api/v1/workspaces/" + ws + "/services/" + db + "/metrics?range=1h"

	// Starting: no numbers yet, and no zeros.
	code, out := e.do(c, "GET", path, nil)
	if code != 200 || out["engine"] != nil {
		t.Fatalf("starting = %d %v", code, out["engine"])
	}
	_, _ = e.deps.Pool.Exec(ctx, `insert into database_samples (service_id, server_id, at, name, value) values ($1, $2, $3, 'connections', 12), ($1, $2, $3, 'max_connections', 100)`, db, server, time.Now())
	code, out = e.do(c, "GET", path, nil)
	eng, _ := out["engine"].(map[string]any)
	latest, _ := eng["latest"].(map[string]any)
	if code != 200 || latest["connections"] != 12.0 || latest["max_connections"] != 100.0 {
		t.Fatalf("engine = %d %v", code, out["engine"])
	}
	// An app has no engine numbers.
	_, out = e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc+"/metrics?range=1h", nil)
	if _, ok := out["engine"]; ok {
		t.Fatalf("an app has engine numbers: %v", out["engine"])
	}
}
