// Tests for what fills a server's disk (#845): every member sees the groups,
// only admins and owners see what Clear would remove and clear it, an older
// helper says it needs updating, and a server away says so.
package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// diskJobs answers disk reports with rep, or with a helper's refusal.
type diskJobs struct {
	rep     proto.DiskReport
	refusal string
	away    bool
}

func (f *diskJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	switch {
	case f.away:
		return proto.JobResult{}, errors.New("not connected")
	case j.Kind != proto.JobDiskReport:
		return proto.JobResult{ID: j.ID, Message: "wrong step"}, nil
	case f.refusal != "":
		return proto.JobResult{ID: j.ID, Message: f.refusal}, nil
	}
	rep := f.rep
	return proto.JobResult{ID: j.ID, OK: true, Disk: &rep}, nil
}

const imgID = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestServerDisk(t *testing.T) {
	jobs := &diskJobs{rep: proto.DiskReport{AppsData: 5 << 30, Unused: 3 << 30, Other: 2 << 30, OtherName: "Dokploy", Nameless: 1 << 30,
		Clearable: []proto.DiskItem{{ID: imgID, Name: "ghcr.io/acme/web:v0", Bytes: 3 << 30}}}}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	c, ws := e.admin()
	id := e.addServer(t, ws, "apps-01", nil)
	base := "/api/v1/workspaces/" + ws + "/servers/" + id.String() + "/disk"

	code, out := e.do(c, "GET", base, nil)
	items, _ := out["clearable"].([]any)
	if code != 200 || out["appsData"] != float64(5<<30) || out["otherName"] != "Dokploy" || len(items) != 1 || out["canClear"] != true || out["nameless"] != float64(1<<30) {
		t.Fatalf("admin report = %d %v", code, out)
	}
	// A viewer sees the groups but not the list, and cannot clear.
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	code, out = e.do(viewer, "GET", base, nil)
	if code != 200 || out["unused"] != float64(3<<30) || out["clearable"] != nil || out["canClear"] != false {
		t.Fatalf("viewer report = %d %v", code, out)
	}
	if code, out := e.do(viewer, "POST", base+"/clear", map[string]any{"images": []string{imgID}}); code != 403 {
		t.Fatalf("viewer clear = %d %v, want 403", code, out)
	}
	if code, out := e.do(c, "POST", base+"/clear", map[string]any{"images": []string{"ss-acme-db"}}); code != 422 {
		t.Fatalf("a volume's name = %d %v, want 422", code, out)
	}
	if code, out := e.do(c, "POST", base+"/clear", map[string]any{"images": []string{imgID}}); code != 202 || out["clearing"] != true {
		t.Fatalf("clear = %d %v, want 202", code, out)
	}
	// Another workspace's server is not found.
	_, inv := e.do(c, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	other := e.client()
	_, acc := e.do(other, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(inv), "password": "chidi long password"})
	ws2 := acc["workspace"].(map[string]any)["id"].(string)
	if code, _ := e.do(other, "GET", "/api/v1/workspaces/"+ws2+"/servers/"+id.String()+"/disk", nil); code != 404 {
		t.Fatalf("another workspace = %d, want 404", code)
	}

	jobs.refusal = `This helper does not know the step "diskReport". Update the helper.`
	if code, out := e.do(c, "GET", base+"?fresh=1", nil); code != 422 || errMessage(out) != "This server's helper is older than Stackstead 1.6.1, so it cannot say what fills the disk. Update the helper on the server's Settings, Updates." {
		t.Fatalf("old helper = %d %v", code, out)
	}
	jobs.refusal, jobs.away = "", true
	if code, out := e.do(c, "GET", base+"?fresh=1", nil); code != 503 {
		t.Fatalf("server away = %d %v, want 503", code, out)
	}
}

// #2193: the apps' data by app and part, largest first; a volume no app has
// any more is said to be a deleted app's, and a member limited to some apps
// sees no other's name.
func TestServerDiskByApp(t *testing.T) {
	jobs := &diskJobs{}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	c, ws := e.admin()
	server := e.addServer(t, ws, "apps-01", nil)
	ctx := t.Context()
	proj, env, web := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Plantnimals')`, []any{proj, ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws, proj, server}},
		{`update projects set production_env_id = $2 where id = $1`, []any{proj, env}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, settings) values ($1, $2, $3, 'app', 'web', 'wordpress', '{"replicas":1,"volumes":[{"name":"wordpress","path":"/var/www/html"}]}')`, []any{web, ws, env}},
	} {
		if _, err := e.deps.Pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	blog := uuid.New()
	if _, err := e.deps.Pool.Exec(ctx, `insert into gone_apps (environment_id, workspace_id, app, deleted_at) values ($1, $2, 'Blog', '2026-12-24')`, blog, ws); err != nil {
		t.Fatal(err)
	}
	jobs.rep = proto.DiskReport{AppsData: 27 << 30, Data: []proto.DiskData{
		{Volume: deploys.VolumeName(env, "wordpress"), Environment: env.String(), Bytes: 25 << 30},
		{Volume: "ss-vol-000000000000-db-postgres", Environment: uuid.NewString(), Bytes: 1 << 30},
		{Service: web.String(), Environment: env.String(), Bytes: 1 << 20},
		{Volume: "ss-vol-111111111111-files", Environment: blog.String(), Bytes: 2 << 30},
		{Volume: "stackstead-proxy-data", Bytes: 1 << 10},
	}}
	base := "/api/v1/workspaces/" + ws + "/servers/" + server.String() + "/disk"
	code, out := e.do(c, "GET", base, nil)
	apps, _ := out["apps"].([]any)
	if code != 200 || len(apps) != 4 {
		t.Fatalf("report = %d %v", code, out)
	}
	first, named, gone, own := apps[0].(map[string]any), apps[1].(map[string]any), apps[2].(map[string]any), apps[3].(map[string]any)
	items := first["items"].([]any)
	top := items[0].(map[string]any)
	if first["name"] != "Plantnimals" || first["slug"] != "plantnimals" || len(items) != 2 || top["part"] != "web" || top["what"] != "wordpress" || top["bytes"] != float64(25<<30) {
		t.Fatalf("the largest = %v", first)
	}
	if named["name"] != "Blog, deleted 24 Dec" || named["gone"] != true || named["slug"] != nil {
		t.Fatalf("what an app whose name was kept left = %v", named)
	}
	if own["name"] != "Stackstead itself" || own["gone"] != nil {
		t.Fatalf("Stackstead's own = %v", own)
	}
	if gone["name"] != "Deleted or moved apps" || gone["gone"] != true || gone["slug"] != nil {
		t.Fatalf("what a deleted app left = %v", gone)
	}
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	if _, err := e.deps.Pool.Exec(ctx, `update memberships m set projects_limited = true from users u where u.id = m.user_id and u.email = 'viewer@example.com'`); err != nil {
		t.Fatal(err)
	}
	_, out = e.do(viewer, "GET", base, nil)
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "lantnimals") || strings.Contains(string(raw), "Blog") || !strings.Contains(string(raw), "Apps you cannot open") {
		t.Fatalf("a limited member sees %s", raw)
	}
}
