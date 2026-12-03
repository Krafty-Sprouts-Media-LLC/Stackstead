// Tests for Activity storage and listing.
package activity_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestActivityList_ScopedAndFiltered(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := tenancy.NewStore(pool)
	a, _ := s.CreateWorkspace(ctx, pool, "A")
	b, _ := s.CreateWorkspace(ctx, pool, "B")
	for i := 0; i < 3; i++ {
		_ = activity.Insert(ctx, pool, activity.Entry{WorkspaceID: &a.ID, ActorKind: "person", ActorLabel: "K", Action: "x", Summary: "in A"})
	}
	_ = activity.Insert(ctx, pool, activity.Entry{WorkspaceID: &a.ID, ActorKind: "system", ActorLabel: "Scheduler", Action: "y", Summary: "system in A"})
	_ = activity.Insert(ctx, pool, activity.Entry{WorkspaceID: &b.ID, ActorKind: "person", ActorLabel: "K", Action: "x", Summary: "in B"})

	all, err := activity.List(ctx, pool, a.ID, activity.Filter{})
	if err != nil || len(all) != 4 {
		t.Fatalf("A list = %d rows, %v", len(all), err)
	}
	for _, r := range all {
		if r.Summary == "in B" {
			t.Fatal("workspace B row leaked into A")
		}
	}
	if all[0].ID < all[len(all)-1].ID {
		t.Fatal("want newest first")
	}
	sys, _ := activity.List(ctx, pool, a.ID, activity.Filter{ActorKind: "system"})
	if len(sys) != 1 || sys[0].ActorLabel != "Scheduler" {
		t.Fatalf("system filter = %+v", sys)
	}
	page, _ := activity.List(ctx, pool, a.ID, activity.Filter{Limit: 2})
	next, _ := activity.List(ctx, pool, a.ID, activity.Filter{Limit: 2, Before: page[1].ID})
	if len(page) != 2 || len(next) != 2 || next[0].ID >= page[1].ID {
		t.Fatalf("paging page=%d next=%d", len(page), len(next))
	}
}

func TestActivityList_LimitCapped(t *testing.T) {
	if got := activity.ClampLimit(10000); got != 500 {
		t.Fatalf("ClampLimit(10000) = %d", got)
	}
	if got := activity.ClampLimit(0); got != 100 {
		t.Fatalf("ClampLimit(0) = %d", got)
	}
}

func TestInsert_DetailStoredAsJSON(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "A")
	if err := activity.Insert(ctx, pool, activity.Entry{WorkspaceID: &ws.ID, ActorKind: "person", ActorLabel: "K", Action: "x", Summary: "s", Detail: map[string]any{"from": "a", "to": "b"}}); err != nil {
		t.Fatal(err)
	}
	rows, _ := activity.List(ctx, pool, ws.ID, activity.Filter{})
	if rows[0].Detail["to"] != "b" {
		t.Fatalf("detail = %v", rows[0].Detail)
	}
}

func TestListInstance_OnlyNullWorkspace(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "A")
	_ = activity.Insert(ctx, pool, activity.Entry{ActorKind: "person", ActorLabel: "K", Action: "instance.setup", Summary: "Instance set up"})
	_ = activity.Insert(ctx, pool, activity.Entry{WorkspaceID: &ws.ID, ActorKind: "person", ActorLabel: "K", Action: "x", Summary: "in A"})
	rows, err := activity.ListInstance(ctx, pool, activity.Filter{})
	if err != nil || len(rows) != 1 || rows[0].Summary != "Instance set up" {
		t.Fatalf("instance rows = %+v, %v", rows, err)
	}
}

func TestThings_NamesTheTargetInThisWorkspaceOnly(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := tenancy.NewStore(pool)
	a, _ := s.CreateWorkspace(ctx, pool, "A")
	b, _ := s.CreateWorkspace(ctx, pool, "B")
	mine, theirs, gone := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, x := range []struct {
		id uuid.UUID
		ws uuid.UUID
		n  string
	}{{mine, a.ID, "main-01"}, {theirs, b.ID, "other-01"}} {
		if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, $3)`, x.id, x.ws, x.n); err != nil {
			t.Fatal(err)
		}
	}
	rows := []activity.Row{
		{ID: 1, Entry: activity.Entry{TargetKind: "server", TargetID: mine.String()}},
		{ID: 2, Entry: activity.Entry{TargetKind: "server", TargetID: theirs.String()}},
		{ID: 3, Entry: activity.Entry{TargetKind: "server", TargetID: gone.String()}},
		{ID: 4, Entry: activity.Entry{TargetKind: "variable", TargetID: mine.String()}},
		{ID: 5, Entry: activity.Entry{TargetKind: "server", TargetID: "not-an-id"}},
		{ID: 6},
	}
	got, err := activity.Things(ctx, pool, a.ID, rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[1] != "main-01" {
		t.Fatalf("things = %v: only this workspace's existing target of a named kind has a name", got)
	}
}

// Each kind of target with a name of its own is named: a service, project,
// environment, domain, and a deployment (by its first service).
func TestThings_NamesEachKind(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "A")
	server, project, env, svc, dom, dep := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'edge-01')`, []any{server, ws.ID}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Teme')`, []any{project, ws.ID}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws.ID, project, server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'teme-web', 'nginx')`, []any{svc, ws.ID, env}},
		{`insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, 'teme.example.com')`, []any{dom, ws.ID, svc}},
		{`insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger) values ($1, $2, $3, $4, $5, 'dashboard')`, []any{dep, ws.ID, env, svc, []uuid.UUID{svc}}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	rows := []activity.Row{
		{ID: 1, Entry: activity.Entry{TargetKind: "service", TargetID: svc.String()}},
		{ID: 2, Entry: activity.Entry{TargetKind: "project", TargetID: project.String()}},
		{ID: 3, Entry: activity.Entry{TargetKind: "environment", TargetID: env.String()}},
		{ID: 4, Entry: activity.Entry{TargetKind: "domain", TargetID: dom.String()}},
		{ID: 5, Entry: activity.Entry{TargetKind: "deployment", TargetID: dep.String()}},
	}
	got, err := activity.Things(ctx, pool, ws.ID, rows)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]string{1: "teme-web", 2: "Teme", 3: "production", 4: "teme.example.com", 5: "teme-web"}
	for id, n := range want {
		if got[id] != n {
			t.Errorf("row %d named %q, want %q", id, got[id], n)
		}
	}
}
