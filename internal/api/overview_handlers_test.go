// Tests for the workspace overview: traffic summed across the sites a person
// sees, and memory per part grouped by server and app (Home, v6).
package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

// overviewSetup makes a project with one service on main-01 and returns the
// workspace path, the service id and the server id.
func overviewSetup(t *testing.T, e *env, c *http.Client, ws string) (base, svc, server string) {
	t.Helper()
	_, _, svc, _ = e.project(t, c, ws)
	_ = e.deps.Pool.QueryRow(context.Background(), `select e.server_id::text from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server)
	return "/api/v1/workspaces/" + ws, svc, server
}

func lastOf(t *testing.T, out map[string]any, field string) any {
	t.Helper()
	tr, _ := out["traffic"].(map[string]any)
	vals, _ := tr[field].([]any)
	if len(vals) == 0 {
		t.Fatalf("traffic.%s = %v", field, tr[field])
	}
	return vals[len(vals)-1]
}

func TestOverviewSumsTraffic(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, server := overviewSetup(t, e, c, ws)
	ctx := context.Background()
	var envID string
	_ = e.deps.Pool.QueryRow(ctx, `select environment_id::text from services where id = $1`, svc).Scan(&envID)
	_, two := e.do(c, "POST", base+"/environments/"+envID+"/services", map[string]any{"name": "api", "image": "nginx"})
	svc2 := two["id"].(string)
	_, _ = e.deps.Pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '80') where id = any($1::uuid[])`, []string{svc, svc2})
	now := time.Now()
	_, _ = e.deps.Pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, r5xx, p50_ms) values
		('a.example', $1, $3, $4, 20, 3, 40), ('b.example', $2, $3, $4, 30, 0, 60)`, svc, svc2, server, now)
	code, out := e.do(c, "GET", base+"/overview?range=1h", nil)
	if code != 200 || len(out["times"].([]any)) != 60 {
		t.Fatalf("overview = %d %v", code, out)
	}
	if lastOf(t, out, "requests") != 50.0 || lastOf(t, out, "r5xx") != 3.0 || lastOf(t, out, "p50Ms") != 52.0 {
		t.Fatalf("traffic = %v", out["traffic"])
	}
}

func TestOverviewLastMinute(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, server := overviewSetup(t, e, c, ws)
	ctx := context.Background()
	_, _ = e.deps.Pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '80') where id = $1`, svc)
	prev := time.Now().UTC().Truncate(time.Minute).Add(-30 * time.Second)
	_, _ = e.deps.Pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, r5xx, p50_ms) values ('a.example', $1, $2, $3, 50, 3, 40)`, svc, server, prev)
	_, out := e.do(c, "GET", base+"/overview?range=24h", nil)
	lm, _ := out["lastMinute"].(map[string]any)
	if lm["requests"] != 50.0 || lm["failedPct"] != 6.0 || lm["p50Ms"] != 40.0 {
		t.Fatalf("lastMinute = %v", out["lastMinute"])
	}
}

func TestOverviewNoTraffic(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, _, _ := overviewSetup(t, e, c, ws)
	_, out := e.do(c, "GET", base+"/overview?range=1h", nil)
	if lastOf(t, out, "requests") != nil {
		t.Fatalf("no samples, requests = %v", out["traffic"])
	}
	lm, _ := out["lastMinute"].(map[string]any)
	if lm["requests"] != 0.0 || lm["p50Ms"] != nil {
		t.Fatalf("lastMinute = %v", lm)
	}
}

func part(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	servers, _ := out["servers"].([]any)
	for _, s := range servers {
		for _, a := range s.(map[string]any)["apps"].([]any) {
			ps := a.(map[string]any)["parts"].([]any)
			if a.(map[string]any)["name"] == "Booking" && len(ps) > 0 {
				return ps[0].(map[string]any)
			}
		}
	}
	t.Fatalf("no Booking part in %v", out["servers"])
	return nil
}

// Each app's requests in the newest complete minute come by project id, for the Apps list.
func TestOverviewAppRequests(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, server := overviewSetup(t, e, c, ws)
	ctx := context.Background()
	var project string
	_ = e.deps.Pool.QueryRow(ctx, `select e.project_id::text from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&project)
	_, _ = e.deps.Pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '80') where id = $1`, svc)
	prev := time.Now().UTC().Truncate(time.Minute).Add(-30 * time.Second)
	_, _ = e.deps.Pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, r5xx, p50_ms) values ('a.example', $1, $2, $3, 50, 3, 40)`, svc, server, prev)
	_, out := e.do(c, "GET", base+"/overview?range=1h", nil)
	got, _ := out["appRequests"].(map[string]any)
	if got[project] != 50.0 {
		t.Fatalf("appRequests = %v, want %s: 50", out["appRequests"], project)
	}
	// Its line: each complete minute of the hour, the running one left out (#2109).
	lines, _ := out["appLines"].(map[string]any)
	if l, _ := lines[project].([]any); len(l) != 59 || l[58] != 50.0 || l[0] != nil {
		t.Fatalf("appLines = %v, want 59 minutes ending in 50", out["appLines"])
	}
	if code, _ := e.do(c, "GET", base+"/overview?range=30d", nil); code != 200 {
		t.Fatalf("30 days = %d", code)
	}
}

func TestOverviewGroupsPartsByServer(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, server := overviewSetup(t, e, c, ws)
	_, _ = e.deps.Pool.Exec(context.Background(), `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 5, 300, 1000)`, svc, server, time.Now())
	_, out := e.do(c, "GET", base+"/overview?range=1h", nil)
	if s := out["servers"].([]any)[0].(map[string]any); s["id"] != server {
		t.Fatalf("server = %v, want %s", s["id"], server)
	}
	p := part(t, out)
	if p["serviceId"] != svc || p["name"] != "web" || p["memBytes"] != 300.0 || p["limitBytes"] != 1000.0 || p["kind"] != "app" {
		t.Fatalf("part = %v", p)
	}
}

func TestOverviewNoLimitPart(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, server := overviewSetup(t, e, c, ws)
	_, _ = e.deps.Pool.Exec(context.Background(), `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 5, 300, 0)`, svc, server, time.Now())
	_, out := e.do(c, "GET", base+"/overview?range=1h", nil)
	if p := part(t, out); p["memBytes"] != 300.0 || p["limitBytes"] != 0.0 {
		t.Fatalf("part = %v", p)
	}
}

func TestOverviewOnlyVisibleProjects(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, server := overviewSetup(t, e, c, ws)
	ctx := context.Background()
	_, _ = e.deps.Pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '80') where id = $1`, svc)
	_, _ = e.deps.Pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests) values ('a.example', $1, $2, $3, 20)`, svc, server, time.Now())
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}}); code != 200 {
		t.Fatalf("set projects = %d %v", code, out)
	}
	_, out := e.do(dev, "GET", base+"/overview?range=1h", nil)
	if lastOf(t, out, "requests") != nil {
		t.Fatalf("developer sees Booking's traffic: %v", out["traffic"])
	}
	for _, s := range out["servers"].([]any) {
		for _, a := range s.(map[string]any)["apps"].([]any) {
			if a.(map[string]any)["name"] == "Booking" {
				t.Fatalf("developer sees Booking's parts: %v", out["servers"])
			}
		}
	}
}

func TestOverviewBadRange(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, _, _ := overviewSetup(t, e, c, ws)
	code, out := e.do(c, "GET", base+"/overview?range=2h", nil)
	if errMsg, _ := out["error"].(map[string]any); code != 422 || errMsg["message"] != "Choose a time range: 1h, 24h, 7d or 30d." {
		t.Fatalf("bad range = %d %v", code, out)
	}
}

func TestOverviewMedianIgnoresSitesWithoutTimes(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, server := overviewSetup(t, e, c, ws)
	ctx := context.Background()
	var envID string
	_ = e.deps.Pool.QueryRow(ctx, `select environment_id::text from services where id = $1`, svc).Scan(&envID)
	_, two := e.do(c, "POST", base+"/environments/"+envID+"/services", map[string]any{"name": "api", "image": "nginx"})
	svc2 := two["id"].(string)
	_, _ = e.deps.Pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '80') where id = any($1::uuid[])`, []string{svc, svc2})
	now := time.Now()
	_, _ = e.deps.Pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, p50_ms) values
		('a.example', $1, $3, $4, 20, 40), ('b.example', $2, $3, $4, 30, null)`, svc, svc2, server, now)
	_, out := e.do(c, "GET", base+"/overview?range=1h", nil)
	if lastOf(t, out, "requests") != 50.0 || lastOf(t, out, "p50Ms") != 40.0 {
		t.Fatalf("a site with no times must not pull the median down: %v", out["traffic"])
	}
}

// With compare=day the overview also carries the same traffic a day earlier,
// on the same points, for Home's "against yesterday" lines.
func TestOverviewCompareDay(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, server := overviewSetup(t, e, c, ws)
	ctx := context.Background()
	_, _ = e.deps.Pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '80') where id = $1`, svc)
	then := time.Now().UTC().Add(-24 * time.Hour)
	_, _ = e.deps.Pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, r5xx, p50_ms) values ('a.example', $1, $2, $3, 10, 1, 70)`, svc, server, then)
	_, out := e.do(c, "GET", base+"/overview?range=24h&compare=day", nil)
	before, _ := out["before"].(map[string]any)
	if before == nil {
		t.Fatalf("no before in %v", out)
	}
	sum := 0.0
	for _, v := range before["requests"].([]any) {
		if f, ok := v.(float64); ok {
			sum += f
		}
	}
	if sum != 10 {
		t.Fatalf("before requests sum = %v", sum)
	}
	_, plain := e.do(c, "GET", base+"/overview?range=24h", nil)
	if _, has := plain["before"]; has {
		t.Fatalf("before without compare: %v", plain["before"])
	}
	if code, _ := e.do(c, "GET", base+"/overview?range=24h&compare=year", nil); code != 422 {
		t.Fatalf("bad compare = %d", code)
	}
}

// Home's Certificates (#862): how many certificates the proxies report for the
// person's addresses, how many are not valid, and when the next renews.
func TestOverviewCertificates(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, _ := overviewSetup(t, e, c, ws)
	ctx := context.Background()
	_, out := e.do(c, "GET", base+"/overview?range=1h", nil)
	if got, _ := out["certificates"].(map[string]any); got["count"] != 0.0 || got["nextRenewAt"] != nil {
		t.Fatalf("no addresses, certificates = %v", out["certificates"])
	}
	in := func(host string, ends time.Time, lastErr string) {
		t.Helper()
		cert := fmt.Sprintf(`{"host":%q,"notAfter":%q,"lastError":%q}`, host, ends.Format(time.RFC3339), lastErr)
		if _, err := e.deps.Pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host, cert) values ($1, $2, $3, $4, $5::jsonb)`,
			uuid.NewString(), ws, svc, host, cert); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	in("a.example.com", now.Add(71*24*time.Hour), "")
	in("b.example.com", now.Add(100*24*time.Hour), "")
	in("c.example.com", now.Add(90*24*time.Hour), "the challenge failed")
	_, out = e.do(c, "GET", base+"/overview?range=1h", nil)
	got, _ := out["certificates"].(map[string]any)
	if got["count"] != 3.0 || got["notValid"] != 1.0 {
		t.Fatalf("certificates = %v, want 3 with 1 not valid", got)
	}
	at, err := time.Parse(time.RFC3339, got["nextRenewAt"].(string))
	if err != nil || at.Before(now.Add(40*24*time.Hour)) || at.After(now.Add(42*24*time.Hour)) {
		t.Fatalf("nextRenewAt = %v (%v), want about 41 days from now", got["nextRenewAt"], err)
	}
}
