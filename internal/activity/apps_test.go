// Tests for which app an entry is about (#2514): two apps may each have a
// part called scheduler, so the part's name alone does not say.
package activity_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestApps_NameTheAppOfAPart(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "A")
	other, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "B")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	server := uuid.New()
	exec(`insert into servers (id, workspace_id, name) values ($1, $2, 'edge-01')`, server, ws.ID)
	// part makes a scheduler in a copy of an app, and returns both ids.
	part := func(project uuid.UUID, copy string) (env, svc uuid.UUID) {
		env, svc = uuid.New(), uuid.New()
		exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, $4, $5)`, env, ws.ID, project, copy, server)
		exec(`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'scheduler', 'nginx')`, svc, ws.ID, env)
		return env, svc
	}
	blog, shop := uuid.New(), uuid.New()
	exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'Blog'), ($3, $2, 'Shop')`, blog, ws.ID, shop)
	_, blogPart := part(blog, "production")
	_, shopPart := part(shop, "production")
	stagingEnv, stagingPart := part(shop, "staging")

	add := func(kind, id string, detail map[string]any) {
		t.Helper()
		if err := activity.Insert(ctx, pool, activity.Entry{WorkspaceID: &ws.ID, ActorKind: "system", ActorLabel: "Alerts", Action: "x", Summary: "s",
			TargetKind: kind, TargetID: id, Detail: detail}); err != nil {
			t.Fatal(err)
		}
	}
	add("service", blogPart.String(), nil)
	add("service", shopPart.String(), nil)
	add("service", stagingPart.String(), nil)
	add("environment", stagingEnv.String(), nil)
	add("project", blog.String(), nil)
	add("domain", uuid.NewString(), map[string]any{"serviceId": shopPart}) // an address that is gone
	add("server", server.String(), nil)
	add("service", uuid.NewString(), nil) // a part that is gone

	rows, err := activity.List(ctx, pool, ws.ID, activity.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	apps, err := activity.Apps(ctx, pool, ws.ID, rows)
	if err != nil {
		t.Fatal(err)
	}
	want := []activity.App{{Name: "Blog", Part: "scheduler"}, {Name: "Shop", Part: "scheduler"}, {Name: "Shop", Part: "scheduler", Copy: "staging"},
		{Name: "Shop", Copy: "staging"}, {Name: "Blog"}, {Name: "Shop", Part: "scheduler"}, {}, {}}
	for i, w := range want {
		if got := apps[rows[len(rows)-1-i].ID]; got != w {
			t.Errorf("entry %d: app = %+v, want %+v", i, got, w)
		}
	}
	// Another workspace never learns the name.
	if apps, _ := activity.Apps(ctx, pool, other.ID, rows); len(apps) != 0 {
		t.Errorf("another workspace read %v", apps)
	}
}
