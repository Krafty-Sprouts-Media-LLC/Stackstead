// Tests for queries: reads an AI client may run, checked like actions (role,
// the logs permission of the person and of the key) and run read-only.
package actions_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func queries(t *testing.T) (*actions.Registry, func(role tenancy.Role, s *actions.Scope) actions.Call) {
	t.Helper()
	pool, reg, ws := setup(t)
	_ = pool
	reg.RegisterQuery(actions.Query{Name: "admin_thing", MinRole: tenancy.RoleAdmin,
		Run: func(context.Context, pgx.Tx, actions.Call) (any, error) { return "ok", nil }})
	reg.RegisterQuery(actions.Query{Name: "read_logs", MinRole: tenancy.RoleViewer, NeedsLogs: true,
		Run: func(context.Context, pgx.Tx, actions.Call) (any, error) { return "lines", nil }})
	reg.RegisterQuery(actions.Query{Name: "writes", MinRole: tenancy.RoleViewer,
		Run: func(ctx context.Context, tx pgx.Tx, _ actions.Call) (any, error) {
			_, err := tx.Exec(ctx, `insert into activity (actor_kind, actor_label, action, summary) values ('mcp', 'x', 'x', 'x')`)
			return nil, err
		}})
	call := func(role tenancy.Role, s *actions.Scope) actions.Call {
		return actions.Call{Actor: actions.Actor{Kind: actions.ActorMCP, Label: "k", Role: role}, WorkspaceID: ws, Scope: s}
	}
	return reg, call
}

func TestAskChecksRole(t *testing.T) {
	reg, call := queries(t)
	if _, err := reg.Ask(context.Background(), "admin_thing", call(tenancy.RoleDeveloper, &actions.Scope{AllProjects: true})); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer ran an admin query: %v", err)
	}
	if out, err := reg.Ask(context.Background(), "admin_thing", call(tenancy.RoleAdmin, &actions.Scope{AllProjects: true})); err != nil || out != "ok" {
		t.Fatalf("admin = %v %v", out, err)
	}
	if _, err := reg.Ask(context.Background(), "nope", call(tenancy.RoleOwner, nil)); !errors.Is(err, actions.ErrUnknownAction) {
		t.Fatalf("unknown = %v", err)
	}
}

func TestAskViewerNeverReadsLogs(t *testing.T) {
	reg, call := queries(t)
	if _, err := reg.Ask(context.Background(), "read_logs", call(tenancy.RoleViewer, &actions.Scope{AllProjects: true, Logs: true})); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a viewer read logs: %v", err)
	}
}

func TestAskKeyWithoutLogs(t *testing.T) {
	reg, call := queries(t)
	_, err := reg.Ask(context.Background(), "read_logs", call(tenancy.RoleDeveloper, &actions.Scope{AllProjects: true}))
	if !errors.Is(err, actions.ErrForbidden) || !strings.Contains(err.Error(), "logs") {
		t.Fatalf("a key without logs read them: %v", err)
	}
	if out, err := reg.Ask(context.Background(), "read_logs", call(tenancy.RoleDeveloper, &actions.Scope{AllProjects: true, Logs: true})); err != nil || out != "lines" {
		t.Fatalf("with logs = %v %v", out, err)
	}
	if _, err := reg.Ask(context.Background(), "read_logs", call(tenancy.RoleDeveloper, nil)); err != nil {
		t.Fatalf("a person in the dashboard (no key) = %v", err)
	}
}

func TestAskIsReadOnly(t *testing.T) {
	reg, call := queries(t)
	if _, err := reg.Ask(context.Background(), "writes", call(tenancy.RoleOwner, nil)); err == nil {
		t.Fatal("a query wrote")
	}
}

func TestQueriesSorted(t *testing.T) {
	reg, _ := queries(t)
	var names []string
	for _, q := range reg.Queries() {
		names = append(names, q.Name)
	}
	if strings.Join(names, ",") != "admin_thing,read_logs,writes" {
		t.Fatalf("queries = %v", names)
	}
}

// A query's slow part (a log job on a server) runs after its transaction
// is closed: it returns a Later, which Ask runs once the connection is back
// in the pool (mid-review I3).
func TestAskLaterRunsAfterTheTransaction(t *testing.T) {
	pool, reg, ws := setup(t)
	held := int32(-1)
	reg.RegisterQuery(actions.Query{Name: "slow", MinRole: tenancy.RoleViewer,
		Run: func(context.Context, pgx.Tx, actions.Call) (any, error) {
			return actions.Later(func(context.Context) (any, error) {
				held = pool.Stat().AcquiredConns()
				return "done", nil
			}), nil
		}})
	out, err := reg.Ask(context.Background(), "slow", actions.Call{Actor: actions.Actor{Kind: actions.ActorMCP, Label: "k", Role: tenancy.RoleViewer}, WorkspaceID: ws})
	if err != nil || out != "done" {
		t.Fatalf("out = %v, %v", out, err)
	}
	if held != 0 {
		t.Fatalf("%d connections held while the slow part ran", held)
	}
}
