// Tests for projects, environments and project access.
package projects_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type fixture struct {
	pool *pgxpool.Pool
	reg  *actions.Registry
	ws   uuid.UUID
	srv  uuid.UUID
}

func setup(t *testing.T) *fixture {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{pool: pool, reg: actions.NewRegistry(pool), ws: ws.ID, srv: addServer(t, pool, ws.ID, "main-01")}
	projects.RegisterActions(f.reg)
	return f
}

func addServer(t *testing.T, pool *pgxpool.Pool, ws uuid.UUID, name string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(context.Background(), `insert into servers (id, workspace_id, name) values ($1, $2, $3)`, id, ws, name); err != nil {
		t.Fatal(err)
	}
	return id
}

func person(role tenancy.Role, id uuid.UUID) actions.Actor {
	return actions.Actor{Kind: actions.ActorPerson, UserID: id, Label: "p@example.com", Role: role}
}

var owner = person(tenancy.RoleOwner, uuid.Nil)

func (f *fixture) exec(t *testing.T, a actions.Actor, name string, in any) (map[string]any, error) {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func (f *fixture) project(t *testing.T, name string) uuid.UUID {
	t.Helper()
	out, err := f.exec(t, owner, "project.create", map[string]any{"name": name})
	if err != nil {
		t.Fatal(err)
	}
	return out["id"].(uuid.UUID)
}

func TestProjects_ScopedToWorkspace(t *testing.T) {
	f := setup(t)
	f.project(t, "Booking")
	ctx := context.Background()
	other, _ := tenancy.NewStore(f.pool).CreateWorkspace(ctx, f.pool, "Other")
	list, err := projects.List(ctx, f.pool, owner, other.ID)
	if err != nil || len(list) != 0 {
		t.Fatalf("other workspace sees %v, %v", list, err)
	}
	list, _ = projects.List(ctx, f.pool, owner, f.ws)
	if len(list) != 1 || list[0].Name != "Booking" {
		t.Fatalf("own workspace sees %+v", list)
	}
	if _, err := f.exec(t, owner, "project.create", map[string]any{"name": "booking"}); err == nil || !strings.Contains(err.Error(), "already has a project called") {
		t.Fatalf("duplicate name = %v", err)
	}
}

func TestProjects_LimitedMemberSeesOnlyAssigned(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	store := tenancy.NewStore(f.pool)
	u, err := store.CreateUser(ctx, f.pool, "dev@example.com", "x", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AddMember(ctx, f.pool, f.ws, u.ID, tenancy.RoleDeveloper); err != nil {
		t.Fatal(err)
	}
	a, b := f.project(t, "A"), f.project(t, "B")
	dev := person(tenancy.RoleDeveloper, u.ID)
	// With no assignment, a member sees every project.
	if list, _ := projects.List(ctx, f.pool, dev, f.ws); len(list) != 2 {
		t.Fatalf("unassigned member sees %d projects, want 2", len(list))
	}
	if _, err := f.exec(t, person(tenancy.RoleAdmin, uuid.Nil), "member.set_projects", map[string]any{"userId": u.ID, "projectIds": []uuid.UUID{a}}); err != nil {
		t.Fatal(err)
	}
	list, _ := projects.List(ctx, f.pool, dev, f.ws)
	if len(list) != 1 || list[0].ID != a {
		t.Fatalf("limited member sees %+v, want only A", list)
	}
	if err := projects.Can(ctx, f.pool, dev, f.ws, b); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("limited member on B = %v, want not found", err)
	}
	if err := projects.Can(ctx, f.pool, person(tenancy.RoleAdmin, uuid.New()), f.ws, b); err != nil {
		t.Fatalf("admin on B = %v", err)
	}
	// Creating an environment in a project they cannot see is "not found", not "forbidden".
	_, err = f.exec(t, person(tenancy.RoleAdmin, u.ID), "environment.create", map[string]any{"projectId": b, "name": "production", "serverId": f.srv})
	if err != nil {
		t.Fatalf("admin creating an environment = %v", err)
	}
	if _, err := f.exec(t, owner, "member.set_projects", map[string]any{"userId": u.ID, "projectIds": []uuid.UUID{}}); err != nil {
		t.Fatal(err)
	}
	if list, _ := projects.List(ctx, f.pool, dev, f.ws); len(list) != 2 {
		t.Fatalf("after clearing, member sees %d projects", len(list))
	}
}

func TestProjectDelete_RefusedWithServices(t *testing.T) {
	f := setup(t)
	p := f.project(t, "Booking")
	out, err := f.exec(t, owner, "environment.create", map[string]any{"projectId": p, "name": "production", "serverId": f.srv})
	if err != nil {
		t.Fatal(err)
	}
	env := out["id"].(uuid.UUID)
	for _, n := range []string{"web", "worker", "scheduler"} {
		if _, err := f.pool.Exec(context.Background(), `insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', $4, 'img')`,
			uuid.New(), f.ws, env, n); err != nil {
			t.Fatal(err)
		}
	}
	_, err = f.exec(t, owner, "project.delete", map[string]any{"projectId": p})
	if err == nil || err.Error() != "This project still has 3 services. Delete them first." {
		t.Fatalf("delete = %v", err)
	}
	if _, err := f.exec(t, person(tenancy.RoleAdmin, uuid.Nil), "project.delete", map[string]any{"projectId": p}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("admin delete = %v, want forbidden (owners only)", err)
	}
}

func TestEnvironment_OneServerRule(t *testing.T) {
	f := setup(t)
	p := f.project(t, "Booking")
	if _, err := f.exec(t, owner, "environment.create", map[string]any{"projectId": p, "name": "production"}); err == nil ||
		!strings.Contains(err.Error(), "Choose the server") {
		t.Fatalf("no server = %v", err)
	}
	other, _ := tenancy.NewStore(f.pool).CreateWorkspace(context.Background(), f.pool, "Other")
	foreign := addServer(t, f.pool, other.ID, "theirs")
	if _, err := f.exec(t, owner, "environment.create", map[string]any{"projectId": p, "name": "production", "serverId": foreign}); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("another workspace's server = %v, want not found", err)
	}
	out, err := f.exec(t, owner, "environment.create", map[string]any{"projectId": p, "name": "production", "serverId": f.srv})
	if err != nil {
		t.Fatal(err)
	}
	e, err := projects.GetEnvironment(context.Background(), f.pool, owner, f.ws, out["id"].(uuid.UUID))
	if err != nil || e.ServerID != f.srv || e.ProjectID != p {
		t.Fatalf("environment = %+v, %v", e, err)
	}
	if _, err := f.exec(t, owner, "environment.create", map[string]any{"projectId": p, "name": "Production", "serverId": f.srv}); err == nil {
		t.Fatal("a second environment with the same name was allowed")
	}
}
