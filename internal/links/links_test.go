package links_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/links"
)

func TestNamed(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	ws, project, env, svc, srv := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into workspaces (id, name) values ($1, 'Harbour & Pine')`, []any{ws}},
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'edge-01')`, []any{srv, ws}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Test Sprouts')`, []any{project, ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws, project, srv}},
		{`insert into services (id, workspace_id, environment_id, name, kind, image, tag) values ($1, $2, $3, 'web', 'app', 'x', '1')`, []any{svc, ws, env}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	base := "/w/" + ws.String()
	for in, want := range map[string]string{
		base:                                   "/harbour-pine",
		base + "/alerts?alert=x":               "/harbour-pine/alerts?alert=x",
		base + "/servers/" + srv.String():      "/harbour-pine/servers/edge-01",
		base + "/projects/" + project.String(): "/harbour-pine/apps/test-sprouts",
		base + "/projects/" + project.String() + "/logs?env=production&part=" + svc.String(): "/harbour-pine/apps/test-sprouts/logs?env=production&part=web",
		"/w/" + uuid.NewString() + "/servers":                                                "/w/", // an unknown workspace is left as it is (checked by prefix below)
		"https://example.com/elsewhere":                                                      "https://example.com/elsewhere",
	} {
		got := links.Named(ctx, pool, in)
		if want == "/w/" {
			if got != in {
				t.Errorf("%s = %s, want it unchanged", in, got)
			}
			continue
		}
		if got != want {
			t.Errorf("%s = %s, want %s", in, got, want)
		}
	}
}
