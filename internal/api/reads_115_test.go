// Tests for the reads the dashboard used to work around (#115): an
// environment's deploy groups, a database's linked parts and the variable
// each gets, and a token's owner. Each read shows only what the caller may
// see: a member limited to some projects, their personal token, an MCP key
// and another workspace are refused.
package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

// bearerJSON is bearer with the answer's body.
func (e *env) bearerJSON(t *testing.T, token, path string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func rows115(out map[string]any, key string) []map[string]any {
	var l []map[string]any
	for _, x := range out[key].([]any) {
		l = append(l, x.(map[string]any))
	}
	return l
}

func TestReads115_Groups(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, env, web, group := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	if code, out := e.do(c, "PUT", base+"/services/"+web+"/group", map[string]any{"groupId": group}); code != 200 {
		t.Fatalf("join = %d %v", code, out)
	}
	// A group with no parts yet still shows, by its own name.
	if code, out := e.do(c, "POST", base+"/environments/"+env+"/groups", map[string]any{"name": "workers"}); code != 201 {
		t.Fatalf("second group = %d %v", code, out)
	}
	code, out := e.do(c, "GET", base+"/environments/"+env+"/groups", nil)
	if code != 200 {
		t.Fatalf("groups = %d %v", code, out)
	}
	gs := rows115(out, "groups")
	if len(gs) != 2 || gs[0]["name"] != "booking" || gs[0]["id"] != group || gs[1]["name"] != "workers" {
		t.Fatalf("groups = %v", gs)
	}
	if parts := gs[0]["parts"].([]any); len(parts) != 1 || parts[0].(map[string]any)["name"] != "web" {
		t.Fatalf("booking's parts = %v", gs[0]["parts"])
	}
	if parts := gs[1]["parts"].([]any); len(parts) != 0 {
		t.Fatalf("workers' parts = %v", gs[1]["parts"])
	}
	// The projects list names them too.
	_, ps := e.do(c, "GET", base+"/projects", nil)
	envs := rows115(rows115(ps, "projects")[0], "environments")
	if g := rows115(envs[0], "groups"); len(g) != 2 || g[0]["name"] != "booking" {
		t.Fatalf("projects list groups = %v", envs[0]["groups"])
	}
}

func TestReads115_DatabaseLinks(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, env, web, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, api := e.do(c, "POST", base+"/environments/"+env+"/services", map[string]any{"name": "api", "image": "nginx"})
	mk := func(name string) string {
		code, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": name, "engine": "postgres", "version": "18"})
		if code != 201 {
			t.Fatalf("make %s = %d %v", name, code, d)
		}
		return d["id"].(string)
	}
	link := func(db string, ids ...string) {
		if code, out := e.do(c, "POST", base+"/databases/"+db+"/link", map[string]any{"serviceIds": ids}); code != 200 {
			t.Fatalf("link = %d %v", code, out)
		}
	}
	main, analytics := mk("app-db"), mk("analytics-db")
	// web links app-db first; api links analytics-db first. Each part's
	// first PostgreSQL holds the plain DATABASE_URL.
	link(main, web)
	link(analytics, web, api["id"].(string))
	link(main, api["id"].(string))
	links := func(db string) map[string]map[string]any {
		code, out := e.do(c, "GET", base+"/databases/"+db+"/links", nil)
		if code != 200 {
			t.Fatalf("links = %d %v", code, out)
		}
		by := map[string]map[string]any{}
		for _, l := range rows115(out, "links") {
			by[l["name"].(string)] = l
		}
		return by
	}
	m, a := links(main), links(analytics)
	if m["web"]["variable"] != "DATABASE_URL" || m["web"]["plain"] != true || m["api"]["variable"] != "DATABASE_URL_APP_DB" || m["api"]["plain"] != false {
		t.Fatalf("app-db links = %v", m)
	}
	if a["web"]["variable"] != "DATABASE_URL_ANALYTICS_DB" || a["api"]["variable"] != "DATABASE_URL" {
		t.Fatalf("analytics-db links = %v", a)
	}
	if m["web"]["live"] != false || m["web"]["deployed"] != false {
		t.Fatalf("not deployed yet, but live: %v", m["web"])
	}
	// web's last deploy filled DATABASE_URL: app-db is live there, and
	// analytics-db (DATABASE_URL_ANALYTICS_DB) waits for the next one.
	snap := `{"` + web + `": {"image": "nginx", "tag": "1", "settings": {}, "automatic": ["DATABASE_URL"]}}`
	mustExec(t, e, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, tag, snapshot, created_at, finished_at)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'succeeded', '1', $5, $6, $6)`, uuid.Must(uuid.NewV7()), ws, env, web, snap, time.Now())
	if m, a := links(main), links(analytics); m["web"]["live"] != true || m["web"]["deployed"] != true || a["web"]["live"] != false || a["web"]["deployed"] != true || m["api"]["deployed"] != false {
		t.Fatalf("after web's deploy: app-db %v, analytics-db %v", m["web"], a["web"])
	}
	// A part that is not a database has no links read.
	if code, _ := e.do(c, "GET", base+"/databases/"+web+"/links", nil); code != 404 {
		t.Fatalf("an app's links = %d, want 404", code)
	}
}

func TestReads115_TokenOwner(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base := "/api/v1/workspaces/" + ws
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	e.personalToken(t, dev, ws)
	e.personalToken(t, c, ws)
	_, out := e.do(c, "GET", base+"/tokens", nil)
	var owners []string
	for _, tk := range rows115(out, "tokens") {
		owners = append(owners, tk["ownerEmail"].(string))
	}
	slices.Sort(owners)
	if !slices.Equal(owners, []string{"dev@example.com", "k@example.com"}) {
		t.Fatalf("owners = %v", owners)
	}
	// A developer still sees only their own.
	_, out = e.do(dev, "GET", base+"/tokens", nil)
	if l := rows115(out, "tokens"); len(l) != 1 || l[0]["ownerEmail"] != "dev@example.com" {
		t.Fatalf("developer's list = %v", l)
	}
}

func TestReads115_WhoMaySee(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	_, env, _, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	reads := []string{base + "/environments/" + env + "/groups", base + "/databases/" + db + "/links"}

	// A developer limited to another project, and their personal token.
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}}); code != 200 {
		t.Fatalf("limit = %d %v", code, out)
	}
	devTok := e.personalToken(t, dev, ws)
	ownerTok := e.personalToken(t, c, ws)
	for _, path := range reads {
		if code, out := e.do(dev, "GET", path, nil); code != 404 {
			t.Fatalf("limited developer %s = %d %v, want 404", path, code, out)
		}
		if code := e.bearer(devTok, "GET", path, ""); code != 404 {
			t.Fatalf("limited developer's token %s = %d, want 404", path, code)
		}
		if code := e.bearer(ownerTok, "GET", path, ""); code != 200 {
			t.Fatalf("owner's token %s = %d, want 200", path, code)
		}
	}
	// The projects list leaves the hidden project, and its groups, out.
	if code, out := e.bearerJSON(t, devTok, base+"/projects"); code != 200 || len(rows115(out, "projects")) != 1 || rows115(out, "projects")[0]["name"] != "Other" {
		t.Fatalf("limited developer's projects = %d %v", code, out)
	}

	// An MCP key limited to the project is not let in to the API at all.
	if _, err := e.deps.Pool.Exec(context.Background(), `update workspaces set mcp_enabled = true where id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	var project string
	if err := e.deps.Pool.QueryRow(context.Background(), `select project_id::text from environments where id = $1`, env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	code, key := e.do(c, "POST", base+"/tokens", map[string]any{"name": "claude", "scope": "mcp", "allProjects": false, "projectIds": []string{project}})
	if code != 200 {
		t.Fatalf("make a key = %d %v", code, key)
	}
	for _, path := range append(reads, base+"/tokens") {
		if code := e.bearer(key["token"].(string), "GET", path, ""); code == 200 {
			t.Fatalf("an MCP key read %s", path)
		}
	}

	// Another workspace: its owner, through their own workspace's path or
	// this one's, finds nothing.
	_, inv := e.do(c, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	stranger := e.client()
	_, acc := e.do(stranger, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(inv), "password": "chidi long password"})
	otherBase := "/api/v1/workspaces/" + acc["workspace"].(map[string]any)["id"].(string)
	for _, path := range []string{otherBase + "/environments/" + env + "/groups", otherBase + "/databases/" + db + "/links"} {
		if code, out := e.do(stranger, "GET", path, nil); code != 404 {
			t.Fatalf("another workspace %s = %d %v, want 404", path, code, out)
		}
	}
	for _, path := range append(reads, base+"/tokens") {
		if code, out := e.do(stranger, "GET", path, nil); code != 404 {
			t.Fatalf("a stranger on %s = %d %v, want 404", path, code, out)
		}
	}
	// Nor does the other workspace's token list name this one's owners.
	_, out := e.do(stranger, "GET", otherBase+"/tokens", nil)
	for _, tk := range rows115(out, "tokens") {
		if tk["ownerEmail"] != "chidi@okafor.example" {
			t.Fatalf("another workspace's tokens = %v", out)
		}
	}
}
