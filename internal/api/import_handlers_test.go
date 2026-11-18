// Tests for the importer API: owners only, a move shows its SSH lines and
// its items with their grades, the downloaded report carries no secret,
// and another workspace's move is not found.
package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

const (
	importKey    = "dk_live_IMPORT_api_KEY_77"
	importDBPass = "s3cret-db-pass-for-shop"
)

// importDokploy is a Dokploy with one project: an app and its database.
func importDokploy(t *testing.T) *httptest.Server {
	t.Helper()
	answers := map[string]string{
		"settings.getDokployVersion": `"v0.25.6"`,
		"project.all": `[{"projectId":"p1","name":"Shop","env":"","environments":[{"environmentId":"e1","name":"production",
			"applications":[{"applicationId":"a1","name":"web","appName":"web-x1","serverId":null}],
			"postgres":[{"postgresId":"pg1","name":"db","appName":"db-z9","serverId":null}]}]}]`,
		"server.all":      `[]`,
		"server.publicIp": `"203.0.113.5"`,
		"application.one": `{"applicationId":"a1","name":"web","appName":"web-x1","environmentId":"e1","sourceType":"docker","dockerImage":"nginx:1.27",
			"replicas":1,"env":"","domains":[{"host":"shop.example","port":80,"https":true}],"mounts":[]}`,
		"postgres.one": `{"postgresId":"pg1","name":"db","appName":"db-z9","databaseName":"shop","databaseUser":"shop",
			"databasePassword":"` + importDBPass + `","dockerImage":"postgres:16","environmentId":"e1","mounts":[]}`,
		"schedule.list": `[]`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != importKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		a, ok := answers[strings.TrimPrefix(r.URL.Path, "/api/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(a))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newImportEnv(t *testing.T) (*env, *httptest.Server) {
	t.Helper()
	dk := importDokploy(t)
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.Imports = &importer.Runner{Pool: d.Pool, Box: d.Box, HTTP: dk.Client()}
	})
	return e, dk
}

// planned connects, chooses and plans a move as the owner.
func (e *env) planned(t *testing.T, c *http.Client, ws, dokploy string) string {
	t.Helper()
	srv := e.addServer(t, ws, "new-01", nil)
	_, _ = e.deps.Pool.Exec(context.Background(), `update servers set public_ip = '198.51.100.20' where id = $1`, srv)
	base := "/api/v1/workspaces/" + ws + "/imports"
	code, out := e.do(c, "POST", base, map[string]any{"url": dokploy, "apiKey": importKey})
	if code != 200 {
		t.Fatalf("connect = %d %v", code, out)
	}
	id := out["id"].(string)
	if code, out := e.do(c, "POST", base+"/"+id+"/choose", map[string]any{"dokployProjectId": "p1", "targetServerId": srv}); code != 200 {
		t.Fatalf("choose = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", base+"/"+id+"/plan", nil); code != 200 {
		t.Fatalf("plan = %d %v", code, out)
	}
	return id
}

func TestImportsOwnersOnly(t *testing.T) {
	e, dk := newImportEnv(t)
	c, ws := e.admin()
	admin, _ := e.join(c, ws, "admin@example.com", "admin")
	base := "/api/v1/workspaces/" + ws + "/imports"
	if code, _ := e.do(admin, "GET", base, nil); code != 403 {
		t.Fatalf("an admin lists moves: %d", code)
	}
	if code, _ := e.do(admin, "POST", base, map[string]any{"url": dk.URL, "apiKey": importKey}); code != 403 {
		t.Fatalf("an admin connects: %d", code)
	}
}

func TestImportShowsLinesAndGrades(t *testing.T) {
	e, dk := newImportEnv(t)
	c, ws := e.admin()
	id := e.planned(t, c, ws, dk.URL)
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/imports/"+id, nil)
	if code != 200 {
		t.Fatalf("get = %d %v", code, out)
	}
	hosts := out["hosts"].([]any)
	h := hosts[0].(map[string]any)
	if len(hosts) != 1 || !strings.Contains(h["addLine"].(string), `from="198.51.100.20"`) || !strings.Contains(h["removeLine"].(string), "stackstead-move-"+id) {
		t.Fatalf("hosts = %v", hosts)
	}
	grades := map[string]string{}
	for _, it := range out["items"].([]any) {
		m := it.(map[string]any)
		grades[m["key"].(string)] = m["grade"].(string)
	}
	if grades["application:a1"] != "comes" || grades["postgres:pg1"] != "comes" {
		t.Fatalf("grades = %v", grades)
	}
}

func TestReportDownloadHasNoSecrets(t *testing.T) {
	e, dk := newImportEnv(t)
	c, ws := e.admin()
	id := e.planned(t, c, ws, dk.URL)
	res, err := c.Get(e.srv.URL + "/api/v1/workspaces/" + ws + "/imports/" + id + "/report")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	text := string(body)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") || !strings.Contains(text, "web") {
		t.Fatalf("report = %d %s", res.StatusCode, text)
	}
	for _, secret := range []string{importKey, importDBPass, "PRIVATE KEY"} {
		if strings.Contains(text, secret) {
			t.Fatalf("the report carries %q", secret)
		}
	}
	_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/imports/"+id, nil)
	for _, secret := range []string{importKey, importDBPass} {
		if strings.Contains(strings.Join(flatten(out), " "), secret) {
			t.Fatalf("the move's page carries %q", secret)
		}
	}
}

// flatten lists every string in a decoded JSON value.
func flatten(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, y := range x {
			out = append(out, flatten(y)...)
		}
		return out
	case map[string]any:
		var out []string
		for _, y := range x {
			out = append(out, flatten(y)...)
		}
		return out
	}
	return nil
}

func TestOtherWorkspaceNotFound(t *testing.T) {
	e, _ := newImportEnv(t)
	c, ws := e.admin()
	ctx := context.Background()
	other, err := tenancy.NewStore(e.deps.Pool).CreateWorkspace(ctx, e.deps.Pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	move := uuid.Must(uuid.NewV7())
	if _, err := e.deps.Pool.Exec(ctx, `insert into import_moves (id, workspace_id, dokploy_url, ssh_public) values ($1, $2, 'https://d.example', 'ssh-ed25519 AAAA')`, move, other.ID); err != nil {
		t.Fatal(err)
	}
	if code, _ := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/imports/"+move.String(), nil); code != 404 {
		t.Fatalf("another workspace's move = %d", code)
	}
	if code, _ := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/imports/"+move.String()+"/cancel", nil); code != 404 {
		t.Fatalf("cancelling another workspace's move = %d", code)
	}
}
