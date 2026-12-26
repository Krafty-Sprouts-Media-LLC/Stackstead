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

// mustExec runs a setup statement and fails the test when it does not apply.
func mustExec(t *testing.T, e *env, sql string, args ...any) {
	t.Helper()
	if _, err := e.deps.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("setup %q: %v", sql, err)
	}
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

// setVar saves a variable the way the dashboard does.
func setVar(t *testing.T, e *env, c *http.Client, ws, envID string, body map[string]any) {
	t.Helper()
	if code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/environments/"+envID+"/variables", body); code >= 300 {
		t.Fatalf("set %v = %d %v", body["name"], code, out)
	}
}

// #2450: storage settings an app lists but leaves empty are no storage. One
// filled in, on one part or through a reference, is.
func TestAppMapEmptyStorageSettingsAreNoStorage(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	mustExec(t, e, `update services set image = 'ghcr.io/temecms/teme' where id = $1`, web)
	files := func() map[string]any {
		t.Helper()
		code, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
		if code != 200 {
			t.Fatalf("map = %d %v", code, out)
		}
		return mapParts(t, out)["Files"]
	}
	setVar(t, e, c, ws, envID, map[string]any{"name": "MEDIA_STORAGE", "value": "server"})
	setVar(t, e, c, ws, envID, map[string]any{"name": "MEDIA_BUCKET", "value": ""})
	setVar(t, e, c, ws, envID, map[string]any{"name": "MEDIA_BUCKET_ENDPOINT", "value": "${MEDIA_HOST:-}", "expand": true})
	setVar(t, e, c, ws, envID, map[string]any{"name": "MEDIA_BUCKET_REGION", "value": "auto"})
	if f := files(); f != nil {
		t.Fatalf("empty storage settings drew %v", f)
	}
	setVar(t, e, c, ws, envID, map[string]any{"name": "MEDIA_BUCKET", "value": "photos", "serviceId": web})
	if f := files(); f == nil || f["where"] != "S3-compatible storage, off the server" {
		t.Fatalf("a bucket filled in drew %v", f)
	}
}

func TestAppMapParts(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	ctx := context.Background()
	db := uuid.NewString()
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, status) values ($1, $2, $3, 'database', 'pg', 'postgres', 'running')`, db, ws, envID)
	mustExec(t, e, `insert into database_links (database_id, service_id) values ($1, $2)`, db, web)
	mustExec(t, e, `update services set settings = jsonb_set(settings, '{port}', '3000') where id = $1`, web)
	mustExec(t, e, `insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, 'shop.example.com')`, uuid.NewString(), ws, web)
	var server string
	if err := e.deps.Pool.QueryRow(ctx, `select server_id::text from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	mustExec(t, e, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 7, 300, 512)`, web, server, time.Now())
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
	// Its last ten minutes for the small graph, and none for a part without readings (#2155).
	if l, _ := w["cpuLine"].([]any); len(l) != 40 || l[39] != 7.0 || l[0] != nil {
		t.Fatalf("cpuLine = %v, want 40 points ending in 7", w["cpuLine"])
	}
	if l, _ := w["memLine"].([]any); len(l) != 40 || l[39] != 300.0 {
		t.Fatalf("memLine = %v, want 40 points ending in 300", w["memLine"])
	}
	if d["cpuLine"] != nil {
		t.Fatalf("pg cpuLine = %v, want none", d["cpuLine"])
	}
	// No health check set: only running is known (#905).
	if w["healthKind"] != "stays-up" {
		t.Fatalf("healthKind = %v, want stays-up", w["healthKind"])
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
	if err := e.deps.Pool.QueryRow(ctx, `select server_id::text from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	mustExec(t, e, `insert into environments (id, workspace_id, project_id, name, server_id, created_at) values ($1, $2, $3, 'staging', $4, now() - interval '1 day')`, uuid.NewString(), ws, project, server)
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
	if err := e.deps.Pool.QueryRow(ctx, `select server_id::text from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	staging := uuid.NewString()
	mustExec(t, e, `insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'staging', $4)`, staging, ws, project, server)
	db := uuid.NewString()
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'database', 'pg', 'postgres')`, db, ws, staging)
	mustExec(t, e, `insert into database_links (database_id, service_id) values ($1, $2)`, db, web)
	_, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if r, _ := mapParts(t, out)["web"]["reaches"].([]any); len(r) != 0 {
		t.Fatalf("a link into another environment is drawn: %v", r)
	}
}

func TestAppMapEnvironmentOfAnotherProject(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, _, _ := mapSetup(t, e, c, ws)
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	var server string
	if err := e.deps.Pool.QueryRow(context.Background(), `select id::text from servers where workspace_id = $1`, ws).Scan(&server); err != nil {
		t.Fatal(err)
	}
	_, env := e.do(c, "POST", base+"/projects/"+other["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": server})
	if code, out := e.do(c, "GET", base+"/projects/"+project+"/map?env="+env["id"].(string), nil); code != 404 {
		t.Fatalf("another project's environment = %d %v, want 404", code, out)
	}
}

func TestAppMapAnotherWorkspace(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, project, _, _ := mapSetup(t, e, c, ws)
	_, inv := e.do(c, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	other := e.client()
	_, acc := e.do(other, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(inv), "password": "chidi long password"})
	otherWS := acc["workspace"].(map[string]any)["id"].(string)
	if code, out := e.do(other, "GET", "/api/v1/workspaces/"+otherWS+"/projects/"+project+"/map", nil); code != 404 {
		t.Fatalf("another workspace's app = %d %v, want 404", code, out)
	}
}

func TestAppMapRolesExceptionsAndOutside(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	nginx, cache := uuid.NewString(), uuid.NewString()
	mustExec(t, e, `update services set image = 'ghcr.io/org/web' where id = $1`, web) // the fixture's web runs nginx
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, status) values ($1, $2, $3, 'app', 'nginx', 'nginx', 'running')`, nginx, ws, envID)
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, status, settings) values ($1, $2, $3, 'database', 'redis', 'redis', 'running', '{"database": {"engine": "redis"}}')`, cache, ws, envID)
	mustExec(t, e, `insert into project_notes (id, project_id, kind, text, part) values ($1, $2, 'exception', 'Runs its own nginx in front of the app, not the Stackstead way.', 'nginx')`, uuid.NewString(), project)
	setVar(t, e, c, ws, envID, map[string]any{"name": "R2_BUCKET", "value": "shop-files"})

	code, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if code != 200 {
		t.Fatalf("map = %d %v", code, out)
	}
	parts := mapParts(t, out)
	if p := parts["nginx"]; p["role"] != "proxy" || p["exception"] == nil || p["exception"] == "" {
		t.Fatalf("nginx = %v, want a proxy with its exception", p)
	}
	if p := parts["redis"]; p["role"] != "cache" || p["engine"] != "redis" {
		t.Fatalf("redis = %v, want a cache with its engine", p)
	}
	files := parts["Files"]
	if files == nil || files["outside"] != true || files["kind"] != "outside" || files["where"] != "Cloudflare R2, off the server" {
		t.Fatalf("files = %v, want Cloudflare R2 outside the server", files)
	}
	reaches, _ := parts["web"]["reaches"].([]any)
	found := false
	for _, r := range reaches {
		found = found || r == files["id"]
	}
	if !found || parts["web"]["exception"] != nil {
		t.Fatalf("web = %v, want it to reach the files and carry no exception", parts["web"])
	}
}

// #1712: a database upgrade or conversion pauses the apps that use it in what
// runs (live_settings) only, so the map says paused, not running.
func TestAppMapPausedInWhatRuns(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	worker, db := uuid.NewString(), uuid.NewString()
	mustExec(t, e, `update services set status = 'running', live_settings = '{"paused": true}' where id = $1`, web)
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, status, live_settings) values ($1, $2, $3, 'app', 'worker', 'worker', 'running', '{"paused": false}')`, worker, ws, envID)
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, status, settings) values ($1, $2, $3, 'database', 'pg', 'postgres', 'running', '{"paused": true}')`, db, ws, envID)

	code, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if code != 200 {
		t.Fatalf("map = %d %v", code, out)
	}
	parts := mapParts(t, out)
	if s := parts["web"]["status"]; s != "paused" {
		t.Fatalf("web status = %v, want paused", s)
	}
	if s := parts["worker"]["status"]; s != "running" {
		t.Fatalf("worker status = %v, want running", s)
	}
	if s := parts["pg"]["status"]; s != "stopped" {
		t.Fatalf("pg status = %v, want stopped: a database held stopped on its Settings", s)
	}
}

// #1716: a database Stackstead holds for an import or a switch (marked held)
// reads paused like the apps it holds, not stopped as if a person stopped it;
// and the Apps list says the same as the map.
func TestHeldPartsInTheMapAndTheAppsList(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	pg, cache := uuid.NewString(), uuid.NewString()
	mustExec(t, e, `update services set status = 'running', live_settings = '{"paused": true}' where id = $1`, web)
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, status, settings, live_settings) values ($1, $2, $3, 'database', 'pg', 'postgres', 'running', '{"paused": true, "held": true}', '{"paused": true, "held": true}')`, pg, ws, envID)
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, status, settings, live_settings) values ($1, $2, $3, 'database', 'cache', 'redis', 'running', '{"paused": true}', '{"paused": true}')`, cache, ws, envID)
	want := map[string]string{"web": "paused", "pg": "paused", "cache": "stopped"}

	code, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if code != 200 {
		t.Fatalf("map = %d %v", code, out)
	}
	parts := mapParts(t, out)
	for n, s := range want {
		if parts[n]["status"] != s {
			t.Errorf("map: %s status = %v, want %s", n, parts[n]["status"], s)
		}
	}

	code, list := e.do(c, "GET", base+"/projects", nil)
	if code != 200 {
		t.Fatalf("list = %d %v", code, list)
	}
	seen := 0
	for _, p := range list["projects"].([]any) {
		for _, en := range p.(map[string]any)["environments"].([]any) {
			for _, sv := range en.(map[string]any)["services"].([]any) {
				m := sv.(map[string]any)
				if s, ok := want[m["name"].(string)]; ok {
					seen++
					if m["status"] != s {
						t.Errorf("Apps list: %s status = %v, want %s", m["name"], m["status"], s)
					}
				}
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("Apps list showed %d of the %d parts", seen, len(want))
	}
}

// #1712: the copies a part runs come from what runs, and its sample says how
// many copies its memory adds up, so the map can say so.
func TestAppMapCopies(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	ctx := context.Background()
	mustExec(t, e, `update services set settings = jsonb_set(settings, '{replicas}', '3'), live_settings = '{"replicas": 2}' where id = $1`, web)
	var server string
	if err := e.deps.Pool.QueryRow(ctx, `select server_id::text from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	mustExec(t, e, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 7, 600, 1024)`, web, server, now)
	for _, name := range []string{"web-a", "web-b"} {
		mustExec(t, e, `insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, limit_bytes)
			values ($1, $2, $3, $4, 60, date_trunc('minute', $5::timestamptz), 300, 300, 512)`, web, server, name, now.Add(-time.Hour), now)
	}
	// A copy that restarted in the same minute is still one copy (review).
	mustExec(t, e, `insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, limit_bytes)
		values ($1, $2, 'web-a', $3, 60, date_trunc('minute', $4::timestamptz), 300, 300, 512)`, web, server, now.Add(-time.Second), now)
	// A copy of an earlier minute is not in this sample.
	mustExec(t, e, `insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, limit_bytes)
		values ($1, $2, 'web-old', $3, 60, date_trunc('minute', $4::timestamptz), 300, 300, 512)`, web, server, now.Add(-time.Hour), now.Add(-3*time.Minute))

	code, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if code != 200 {
		t.Fatalf("map = %d %v", code, out)
	}
	p := mapParts(t, out)["web"]
	if p["replicas"] != float64(2) {
		t.Fatalf("replicas = %v, want 2: what runs, not what is staged", p["replicas"])
	}
	if p["copies"] != float64(2) {
		t.Fatalf("copies = %v, want 2 in the newest sample", p["copies"])
	}
}

// #1795: a part's peak over the last five minutes: the highest one copy
// reached (what runs out of memory is a copy, against its own limit), and when.
func TestAppMapPeak(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	var server string
	if err := e.deps.Pool.QueryRow(context.Background(), `select server_id::text from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	mustExec(t, e, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 7, 146, 768)`, web, server, now)
	row := func(container string, ago time.Duration, peak int) {
		mustExec(t, e, `insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, limit_bytes)
			values ($1, $2, $3, $4, 60, date_trunc('minute', $5::timestamptz), 100, $6, 768)`, web, server, container, now.Add(-time.Hour), now.Add(-ago), peak)
	}
	row("web-a", 3*time.Minute, 400)
	row("web-b", 3*time.Minute, 290) // another copy: not added to web-a's
	row("web-a", time.Minute, 500)
	row("web-a", 8*time.Minute, 9999) // older than five minutes: not "recent"
	mustExec(t, e, `insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, limit_bytes)
		values ($1, $2, 'web-a', $3, 3600, date_trunc('hour', $4::timestamptz), 100, 9999, 768)`, web, server, now.Add(-time.Hour), now.Add(-time.Minute))

	code, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if code != 200 {
		t.Fatalf("map = %d %v", code, out)
	}
	p := mapParts(t, out)["web"]
	if p["peakBytes"] != float64(500) {
		t.Fatalf("peakBytes = %v, want 500 (the highest one copy reached)", p["peakBytes"])
	}
	at, err := time.Parse(time.RFC3339, p["peakAt"].(string))
	if err != nil || !at.Equal(now.Add(-time.Minute).Truncate(time.Minute)) {
		t.Fatalf("peakAt = %v (%v), want the minute 1 minute ago", p["peakAt"], err)
	}
	// When the newest sample was taken, so the dashboard can say how old the figures are.
	sampled, err := time.Parse(time.RFC3339Nano, p["sampledAt"].(string))
	if err != nil || sampled.Sub(now).Abs() > time.Second {
		t.Fatalf("sampledAt = %v (%v), want the newest sample's time", p["sampledAt"], err)
	}
}

// sampledAt is the sample's own time, not when the map was read.
func TestAppMapSaysWhenItsSampleWasTaken(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	var server string
	if err := e.deps.Pool.QueryRow(context.Background(), `select server_id::text from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	old := time.Now().UTC().Add(-2 * time.Minute)
	mustExec(t, e, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 7, 146, 768)`, web, server, old)
	_, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	// The server's own clock, so the page can count the age without trusting its own.
	if now, err := time.Parse(time.RFC3339Nano, out["now"].(string)); err != nil || time.Since(now).Abs() > time.Minute {
		t.Fatalf("now = %v (%v), want the server's time", out["now"], err)
	}
	at, err := time.Parse(time.RFC3339Nano, mapParts(t, out)["web"]["sampledAt"].(string))
	if err != nil || at.Sub(old).Abs() > time.Second {
		t.Fatalf("sampledAt = %v (%v), want the sample from 2 minutes ago", at, err)
	}
}

// No copy figures in the last five minutes: no peak is sent, not a zero one.
func TestAppMapNoPeakWithoutSamples(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, _, _ := mapSetup(t, e, c, ws)
	_, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	p := mapParts(t, out)["web"]
	if _, ok := p["peakBytes"]; ok {
		t.Fatalf("peakBytes = %v, want none", p["peakBytes"])
	}
}

// #1712: a scheduled job says its last run (when, how it ended) and its next,
// so the map can say it waits between runs.
func TestAppMapJobRuns(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, _ := mapSetup(t, e, c, ws)
	job, idle := uuid.NewString(), uuid.NewString()
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, status, settings) values ($1, $2, $3, 'app', 'nightly', 'nightly', 'running', '{"schedule": "0 3 * * *"}')`, job, ws, envID)
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, status, settings) values ($1, $2, $3, 'app', 'weekly', 'weekly', 'running', '{"schedule": "0 4 * * 1"}')`, idle, ws, envID)
	at := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	mustExec(t, e, `insert into job_runs (id, workspace_id, service_id, started_at, finished_at, exit_code, outcome) values ($1, $2, $3, $4, $4, 1, 'failed')`, uuid.NewString(), ws, job, at.Add(-24*time.Hour))
	mustExec(t, e, `insert into job_runs (id, workspace_id, service_id, started_at, finished_at, exit_code, outcome) values ($1, $2, $3, $4, $5, 0, 'succeeded')`, uuid.NewString(), ws, job, at, at.Add(time.Minute))
	// A skipped run (the one before still going) is no run: it never reads as the last (review).
	mustExec(t, e, `insert into job_runs (id, workspace_id, service_id, started_at, finished_at, exit_code, outcome) values ($1, $2, $3, $4, $4, null, 'skipped')`, uuid.NewString(), ws, job, at.Add(30*time.Minute))

	code, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if code != 200 {
		t.Fatalf("map = %d %v", code, out)
	}
	parts := mapParts(t, out)
	last, _ := parts["nightly"]["lastRun"].(map[string]any)
	if last == nil || last["exitCode"] != float64(0) || last["outcome"] != "succeeded" || last["at"] != at.Format(time.RFC3339) {
		t.Fatalf("nightly lastRun = %v, want the newest run, exit 0, started %s", parts["nightly"]["lastRun"], at.Format(time.RFC3339))
	}
	// The skipped run after it says a run is still going, or the app moves (#1716).
	if parts["nightly"]["lastSkip"] != at.Add(30*time.Minute).Format(time.RFC3339) {
		t.Fatalf("nightly lastSkip = %v, want %s", parts["nightly"]["lastSkip"], at.Add(30*time.Minute).Format(time.RFC3339))
	}
	if parts["weekly"]["lastSkip"] != nil {
		t.Fatalf("weekly lastSkip = %v, want none", parts["weekly"]["lastSkip"])
	}
	next, _ := parts["nightly"]["nextRun"].(string)
	if n, err := time.Parse(time.RFC3339, next); err != nil || !n.After(time.Now()) || n.Hour() != 3 || n.Minute() != 0 {
		t.Fatalf("nightly nextRun = %q, want the next 03:00", next)
	}
	if parts["weekly"]["lastRun"] != nil || parts["weekly"]["nextRun"] == nil {
		t.Fatalf("weekly = %v, want no last run and a next one", parts["weekly"])
	}
	if parts["web"]["lastRun"] != nil || parts["web"]["nextRun"] != nil {
		t.Fatalf("web = %v, want no runs: it is not scheduled", parts["web"])
	}
	// A schedule saved and not deployed does not make what runs a job (#1763).
	mustExec(t, e, `update services set live_settings = settings, settings = settings || '{"schedule": "0 5 * * *"}' where environment_id = $1 and name = 'web'`, envID)
	if _, out = e.do(c, "GET", base+"/projects/"+project+"/map", nil); mapParts(t, out)["web"]["nextRun"] != nil {
		t.Fatalf("web = %v, want no next run before the schedule is deployed", mapParts(t, out)["web"])
	}
}

// #814: a part with a port and no domain of its own is reached by its
// temporary address, so the map says so and the Overview shows it.
func TestAppMapTemporaryAddress(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, envID, web := mapSetup(t, e, c, ws)
	mustExec(t, e, `update services set settings = jsonb_set(settings, '{port}', '3000') where id = $1`, web)
	mustExec(t, e, `update servers set public_ip = '203.0.113.7' where id = (select server_id from environments where id = $1)`, envID)
	code, out := e.do(c, "GET", base+"/projects/"+project+"/map", nil)
	if code != 200 {
		t.Fatalf("map = %d %v", code, out)
	}
	w := mapParts(t, out)["web"]
	doms, _ := w["domains"].([]any)
	if w["public"] != true || len(doms) != 1 || doms[0] != "web.203-0-113-7.sslip.io" {
		t.Fatalf("web = %v, want public with its temporary address", w)
	}
}
