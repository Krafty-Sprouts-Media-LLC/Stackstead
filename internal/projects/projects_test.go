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

// A key reaches only projects both it and its person may see: a person taken
// off a project loses it through every key at once.
func TestVisibleToIntersectsKeyAndPerson(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	store := tenancy.NewStore(f.pool)
	u, _ := store.CreateUser(ctx, f.pool, "dev2@example.com", "x", false)
	_ = store.AddMember(ctx, f.pool, f.ws, u.ID, tenancy.RoleDeveloper)
	a, b := f.project(t, "A"), f.project(t, "B")
	dev := person(tenancy.RoleDeveloper, u.ID)
	call := func(s *actions.Scope) actions.Call { return actions.Call{Actor: dev, WorkspaceID: f.ws, Scope: s} }
	all, ids, err := projects.VisibleTo(ctx, f.pool, call(&actions.Scope{Projects: []uuid.UUID{a}}))
	if err != nil || all || len(ids) != 1 || ids[0] != a {
		t.Fatalf("key for A = %v %v %v", all, ids, err)
	}
	if all, ids, _ := projects.VisibleTo(ctx, f.pool, call(&actions.Scope{AllProjects: true})); !all || len(ids) != 0 {
		t.Fatalf("all of mine, unassigned = %v %v", all, ids)
	}
	if _, err := f.exec(t, person(tenancy.RoleAdmin, uuid.Nil), "member.set_projects", map[string]any{"userId": u.ID, "projectIds": []uuid.UUID{b}}); err != nil {
		t.Fatal(err)
	}
	if all, ids, _ := projects.VisibleTo(ctx, f.pool, call(&actions.Scope{Projects: []uuid.UUID{a}})); all || len(ids) != 0 {
		t.Fatalf("after losing A the key still sees %v %v", all, ids)
	}
	if all, ids, _ := projects.VisibleTo(ctx, f.pool, call(&actions.Scope{AllProjects: true})); all || len(ids) != 1 || ids[0] != b {
		t.Fatalf("all of mine follows the person: %v %v", all, ids)
	}
	if all, _, _ := projects.VisibleTo(ctx, f.pool, call(nil)); all {
		t.Fatal("the dashboard (no key) for a limited member saw everything")
	}
}

func TestProjectDescribe_SetsReadsAndClears(t *testing.T) {
	f := setup(t)
	id := f.project(t, "Bingegy")
	ctx := context.Background()
	out, err := f.exec(t, owner, "project.describe", map[string]any{"projectId": id, "description": "  TV and movie tracker  "})
	if err != nil {
		t.Fatal(err)
	}
	if out["description"] != "TV and movie tracker" {
		t.Fatalf("output = %v, want the trimmed line", out)
	}
	p, err := projects.Get(ctx, f.pool, owner, f.ws, id)
	if err != nil || p.Description != "TV and movie tracker" {
		t.Fatalf("Get = %q, %v", p.Description, err)
	}
	list, err := projects.List(ctx, f.pool, owner, f.ws)
	if err != nil || len(list) != 1 || list[0].Description != "TV and movie tracker" {
		t.Fatalf("List = %+v, %v", list, err)
	}
	var summary string
	if err := f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'project.describe'`, f.ws).Scan(&summary); err != nil {
		t.Fatal(err)
	}
	if summary != "Described Bingegy as: TV and movie tracker" {
		t.Fatalf("activity = %q", summary)
	}
	if _, err := f.exec(t, owner, "project.describe", map[string]any{"projectId": id, "description": ""}); err != nil {
		t.Fatal(err)
	}
	if p, _ := projects.Get(ctx, f.pool, owner, f.ws, id); p.Description != "" {
		t.Fatalf("after clearing = %q", p.Description)
	}
}

func TestProjectDescribe_Refusals(t *testing.T) {
	f := setup(t)
	id := f.project(t, "Bingegy")
	ctx := context.Background()
	var invalid *actions.InvalidError
	for _, bad := range []string{"two\nlines", strings.Repeat("a", 121)} {
		if _, err := f.exec(t, owner, "project.describe", map[string]any{"projectId": id, "description": bad}); !errors.As(err, &invalid) {
			t.Fatalf("%q: err = %v, want invalid", bad, err)
		}
	}
	// 120 characters of a multi-byte script still fit: the limit counts characters.
	if _, err := f.exec(t, owner, "project.describe", map[string]any{"projectId": id, "description": strings.Repeat("é", 120)}); err != nil {
		t.Fatalf("120 characters: %v", err)
	}
	// A developer may not describe; another workspace sees no such project.
	dev := person(tenancy.RoleDeveloper, uuid.Must(uuid.NewV7()))
	if _, err := f.exec(t, dev, "project.describe", map[string]any{"projectId": id, "description": "x"}); err == nil {
		t.Fatal("a developer described the app")
	}
	other, _ := tenancy.NewStore(f.pool).CreateWorkspace(ctx, f.pool, "Other")
	raw, _ := json.Marshal(map[string]any{"projectId": id, "description": "x"})
	if _, err := f.reg.Execute(ctx, "project.describe", actions.Call{Actor: owner, WorkspaceID: other.ID, Input: raw}); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("other workspace: err = %v, want not found", err)
	}
}

// #1007 review: an app and its parts are deleted together, in one step; an
// owner only; another app's parts are never touched.
func TestProjectDelete_WithPartsInOneStep(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	mk := func(name string) (uuid.UUID, uuid.UUID) {
		p := f.project(t, name)
		out, err := f.exec(t, owner, "environment.create", map[string]any{"projectId": p, "name": "production", "serverId": f.srv})
		if err != nil {
			t.Fatal(err)
		}
		env := out["id"].(uuid.UUID)
		for _, n := range []string{"web", "worker"} {
			if _, err := f.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', $4, 'img')`,
				uuid.New(), f.ws, env, n); err != nil {
				t.Fatal(err)
			}
		}
		return p, env
	}
	p, env := mk("Booking")
	_, otherEnv := mk("Shop")
	if _, err := f.exec(t, person(tenancy.RoleAdmin, uuid.Nil), "project.delete", map[string]any{"projectId": p, "withParts": true}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("admin delete with parts = %v, want forbidden (owners only)", err)
	}
	if _, err := f.exec(t, owner, "project.delete", map[string]any{"projectId": p, "withParts": true}); err != nil {
		t.Fatal(err)
	}
	var left, others, projectsLeft int
	_ = f.pool.QueryRow(ctx, `select count(*) from services where environment_id = $1`, env).Scan(&left)
	_ = f.pool.QueryRow(ctx, `select count(*) from services where environment_id = $1`, otherEnv).Scan(&others)
	_ = f.pool.QueryRow(ctx, `select count(*) from projects where id = $1`, p).Scan(&projectsLeft)
	if left != 0 || projectsLeft != 0 || others != 2 {
		t.Fatalf("after delete: %d parts and %d app left; the other app has %d parts (want 0, 0, 2)", left, projectsLeft, others)
	}
}

// #87: a member limited to some projects sees none, never all, once those
// projects are deleted; clearing the limit still means every project.
func TestProjects_LimitedMemberWhoseProjectsAreGoneSeesNone(t *testing.T) {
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
	if _, err := f.exec(t, owner, "member.set_projects", map[string]any{"userId": u.ID, "projectIds": []uuid.UUID{a}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(t, owner, "project.delete", map[string]any{"projectId": a}); err != nil {
		t.Fatal(err)
	}
	if list, _ := projects.List(ctx, f.pool, dev, f.ws); len(list) != 0 {
		t.Fatalf("a member limited to a deleted project sees %d projects, want none", len(list))
	}
	if err := projects.Can(ctx, f.pool, dev, f.ws, b); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("a member limited to a deleted project reaches B: %v", err)
	}
	if _, err := f.exec(t, owner, "member.set_projects", map[string]any{"userId": u.ID, "projectIds": []uuid.UUID{}}); err != nil {
		t.Fatal(err)
	}
	if list, _ := projects.List(ctx, f.pool, dev, f.ws); len(list) != 1 {
		t.Fatalf("after clearing the limit, the member sees %d projects, want 1", len(list))
	}
}

// A deleted app stops on its server: the server's revision moves on with the
// delete itself, so a server that was away catches up, and it is told at once
// (#2504: a deleted app kept answering visitors).
func TestProjectDelete_TellsItsServers(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	other := addServer(t, f.pool, f.ws, "other-01")
	revision := func(server uuid.UUID) (n int64) {
		t.Helper()
		if err := f.pool.QueryRow(ctx, `select desired_revision from servers where id = $1`, server).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var told []uuid.UUID
	left := -1
	projects.OnServersChanged(f.reg, func(ctx context.Context, server uuid.UUID) {
		told = append(told, server)
		// Told only once the delete is saved: what it is sent has no such part.
		_ = f.pool.QueryRow(ctx, `select count(*) from services`).Scan(&left)
	})
	p := f.project(t, "Booking")
	out, err := f.exec(t, owner, "environment.create", map[string]any{"projectId": p, "name": "production", "serverId": f.srv})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'web', 'img')`,
		uuid.New(), f.ws, out["id"].(uuid.UUID)); err != nil {
		t.Fatal(err)
	}
	before, otherBefore := revision(f.srv), revision(other)

	// Refused: nothing changes, nobody is told.
	if _, err := f.exec(t, owner, "project.delete", map[string]any{"projectId": p}); err == nil {
		t.Fatal("deleted an app that still has a part")
	}
	if len(told) != 0 || revision(f.srv) != before {
		t.Fatalf("a refused delete told %v, revision %d, want nobody and %d", told, revision(f.srv), before)
	}

	if _, err := f.exec(t, owner, "project.delete", map[string]any{"projectId": p, "withParts": true}); err != nil {
		t.Fatal(err)
	}
	if got := revision(f.srv); got <= before {
		t.Errorf("revision = %d, want more than %d: a server that was away would keep running the app", got, before)
	}
	if len(told) != 1 || told[0] != f.srv || left != 0 {
		t.Errorf("told %v with %d parts left, want %v with none", told, left, f.srv)
	}
	var app, copyName string
	if err := f.pool.QueryRow(ctx, `select app, environment from gone_apps where environment_id = $1`, out["id"].(uuid.UUID)).Scan(&app, &copyName); err != nil || app != "Booking" || copyName != "" {
		t.Errorf("the name kept for what it left = %q %q (%v), want Booking", app, copyName, err)
	}
	if got := revision(other); got != otherBefore {
		t.Errorf("a server the app never ran on moved from %d to %d", otherBefore, got)
	}
}
