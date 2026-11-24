// Names in addresses (migration 00038, issue 453): a workspace's short name is
// unique and never a dashboard word, an app's is unique in its workspace, a
// short name follows a rename, and a server that joins with a name in use gets
// -2.
package db_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
)

func TestNames(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	slug := func(table string, id uuid.UUID) string {
		var s string
		if err := pool.QueryRow(ctx, "select slug from "+table+" where id = $1", id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	ws := func(name string) uuid.UUID {
		id := uuid.New()
		if _, err := pool.Exec(ctx, "insert into workspaces (id, name) values ($1, $2)", id, name); err != nil {
			t.Fatal(err)
		}
		return id
	}

	a := ws("Krafty Sprouts Media, LLC")
	b := ws("krafty sprouts media llc")
	c := ws("Settings")
	d := ws("!!!")
	if got := slug("workspaces", a); got != "krafty-sprouts-media-llc" {
		t.Errorf("first workspace = %q", got)
	}
	if got := slug("workspaces", b); got != "krafty-sprouts-media-llc-2" {
		t.Errorf("second with the same short name = %q", got)
	}
	if got := slug("workspaces", c); got != "settings-team" {
		t.Errorf("a dashboard word = %q", got)
	}
	if got := slug("workspaces", d); got != "workspace" {
		t.Errorf("a name with no letters = %q", got)
	}

	// A short name follows a rename.
	if _, err := pool.Exec(ctx, "update workspaces set name = 'Harbour & Pine' where id = $1", b); err != nil {
		t.Fatal(err)
	}
	if got := slug("workspaces", b); got != "harbour-pine" {
		t.Errorf("after a rename = %q", got)
	}

	// Apps: unique in their workspace, the same short name allowed in another.
	app := func(w uuid.UUID, name string) uuid.UUID {
		id := uuid.New()
		if _, err := pool.Exec(ctx, "insert into projects (id, workspace_id, name) values ($1, $2, $3)", id, w, name); err != nil {
			t.Fatal(err)
		}
		return id
	}
	p1 := app(a, "Test Sprouts")
	p2 := app(a, "test_sprouts")
	p3 := app(b, "Test Sprouts")
	if slug("projects", p1) != "test-sprouts" || slug("projects", p2) != "test-sprouts-2" || slug("projects", p3) != "test-sprouts" {
		t.Errorf("apps = %q, %q, %q", slug("projects", p1), slug("projects", p2), slug("projects", p3))
	}

	// Servers: a name in use gets -2; a removed server's name is free again.
	srv := func(w uuid.UUID, name string) (uuid.UUID, string) {
		id := uuid.New()
		var got string
		if err := pool.QueryRow(ctx, "insert into servers (id, workspace_id, name) values ($1, $2, $3) returning name", id, w, name).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return id, got
	}
	s1, n1 := srv(a, "edge-01")
	_, n2 := srv(a, "edge-01")
	if n1 != "edge-01" || n2 != "edge-01-2" {
		t.Errorf("servers = %q, %q", n1, n2)
	}
	if _, err := pool.Exec(ctx, "update servers set removed_at = now() where id = $1", s1); err != nil {
		t.Fatal(err)
	}
	if _, n3 := srv(a, "edge-01"); n3 != "edge-01" {
		t.Errorf("after the first was removed = %q", n3)
	}
	if _, n4 := srv(b, "edge-01"); n4 != "edge-01" {
		t.Errorf("in another workspace = %q", n4)
	}
}
