package api_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// #2271: the dashboard names the workspace by its short name.
func TestConvertLookByTheWorkspacesShortName(t *testing.T) {
	e := newBackupEnv(t)
	c, ws := e.admin()
	ctx := context.Background()
	var id, slug string
	if err := e.deps.Pool.QueryRow(ctx, `select id::text, slug from workspaces where id::text = $1 or slug = $1`, ws).Scan(&id, &slug); err != nil {
		t.Fatal(err)
	}
	server, project, env, part := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	mustExec(t, e, `insert into servers (id, workspace_id, name, cert_serial) values ($1, $2, 'apps-01', 'look')`, server, id)
	mustExec(t, e, `insert into projects (id, workspace_id, name) values ($1, $2, 'shop')`, project, id)
	mustExec(t, e, `insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env, id, project, server)
	mustExec(t, e, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, live_settings, live_image, live_tag)
		values ($1, $2, $3, 'app', 'shopdb', 'mariadb', '11.4', '{}', '{}', 'mariadb', '11.4')`, part, id, env)
	for _, name := range []string{id, slug} {
		if code, out := e.do(c, "POST", "/api/v1/workspaces/"+name+"/services/"+part.String()+"/convert/look", nil); code != 200 {
			t.Errorf("by %q: %d %v", name, code, out)
		}
	}
}
