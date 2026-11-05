// Tests for Activity storage and listing.
package activity_test

import (
	"context"
	"testing"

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
