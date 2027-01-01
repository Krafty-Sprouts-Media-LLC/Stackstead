// Tests for the kept disk figures (#2521) and one app's storage (#2524): the
// last measure is shown without waiting, a slow first one says it goes on,
// and a failed one says why under the last figures.
package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestServerDiskShowsTheLastMeasure(t *testing.T) {
	jobs := &diskJobs{rep: proto.DiskReport{AppsData: 5 << 30, System: 7 << 30}}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	c, ws := e.admin()
	id := e.addServer(t, ws, "apps-01", nil)
	base := "/api/v1/workspaces/" + ws + "/servers/" + id.String() + "/disk"
	if code, out := e.do(c, "GET", base, nil); code != 200 || out["appsData"] != float64(5<<30) || out["system"] != float64(7<<30) || out["measuring"] != false {
		t.Fatalf("first = %d %v", code, out)
	}
	// Within ten minutes nothing is measured again.
	jobs.rep.AppsData = 6 << 30
	if _, out := e.do(c, "GET", base, nil); out["appsData"] != float64(5<<30) {
		t.Fatalf("second = %v", out)
	}
	if _, out := e.do(c, "GET", base+"?fresh=1", nil); out["appsData"] != float64(6<<30) {
		t.Fatalf("fresh = %v", out)
	}
	// Away: the last figures, with why they are not newer.
	if _, err := e.deps.Pool.Exec(t.Context(), `update disk_reports set error = 'not connected', tried_at = now() + interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	if code, out := e.do(c, "GET", base, nil); code != 200 || out["appsData"] != float64(6<<30) || out["failed"] == nil {
		t.Fatalf("away = %d %v", code, out)
	}
}

func TestAppStorage(t *testing.T) {
	jobs := &diskJobs{}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	c, ws := e.admin()
	server := e.addServer(t, ws, "apps-01", nil)
	proj, env, web := uuid.New(), uuid.New(), uuid.New()
	vol := deploys.VolumeName(env, "wordpress")
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Plantnimals')`, []any{proj, ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws, proj, server}},
		{`update projects set production_env_id = $2 where id = $1`, []any{proj, env}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, settings) values ($1, $2, $3, 'app', 'web', 'wordpress', '{"replicas":1,"volumes":[{"name":"wordpress","path":"/var/www/html"}]}')`, []any{web, ws, env}},
		{`insert into disk_days (server_id, day, thing, environment_id, bytes) values ($1, $2::timestamptz::date - 7, 'volume:' || $3, $4, $5), ($1, $2::timestamptz::date - 7, 'volume:other', $6, 1)`,
			[]any{server, time.Now().UTC(), vol, env, int64(5 << 30), uuid.New()}},
	} {
		if _, err := e.deps.Pool.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	jobs.rep = proto.DiskReport{Data: []proto.DiskData{
		{Volume: vol, Environment: env.String(), Bytes: 25 << 30},
		{Service: web.String(), Environment: env.String(), Bytes: 1 << 30},
		{Volume: "other", Environment: uuid.NewString(), Bytes: 9 << 30},
	}}
	path := "/api/v1/workspaces/" + ws + "/environments/" + env.String() + "/storage"
	code, out := e.do(c, "GET", path, nil)
	items, _ := out["items"].([]any)
	days, _ := out["days"].([]any)
	if code != 200 || out["bytes"] != float64(26<<30) || len(items) != 2 || len(days) != 2 {
		t.Fatalf("storage = %d %v", code, out)
	}
	first, second := items[0].(map[string]any), items[1].(map[string]any)
	if first["part"] != "web" || first["what"] != "wordpress" || first["grew"].(map[string]any)["week"] != float64(20<<30) || second["outside"] != true {
		t.Fatalf("items = %v", items)
	}
	// What it wrote outside was not there a week before: all of it is growth.
	if out["grew"].(map[string]any)["week"] != float64(21<<30) {
		t.Fatalf("grew = %v", out["grew"])
	}
	// A member who may not open the app is not told.
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	if _, err := e.deps.Pool.Exec(t.Context(), `update memberships m set projects_limited = true from users u where u.id = m.user_id and u.email = 'viewer@example.com'`); err != nil {
		t.Fatal(err)
	}
	if code, out := e.do(viewer, "GET", path, nil); code != 404 {
		t.Fatalf("a limited member = %d %v", code, out)
	}
}
