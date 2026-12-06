// Tests for the single write path: permission and risk checks, Activity in the same transaction.
package actions_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setup(t *testing.T) (*pgxpool.Pool, *actions.Registry, uuid.UUID) {
	t.Helper()
	pool := dbtest.New(t)
	ws, err := tenancy.NewStore(pool).CreateWorkspace(context.Background(), pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	reg := actions.NewRegistry(pool)
	reg.Register(actions.Definition{
		Name: "test.rename", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			return actions.Result{Output: "ok", Activity: activity.Entry{Summary: "Renamed something", TargetKind: "thing", TargetID: "1"}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "test.safe", Risk: actions.RiskSafe, MinRole: tenancy.RoleViewer,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			return actions.Result{Activity: activity.Entry{Summary: "Looked"}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "test.instance", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			return actions.Result{Activity: activity.Entry{Summary: "Changed the installation"}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "test.fails", Risk: actions.RiskLow, MinRole: tenancy.RoleViewer,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			if _, err := tx.Exec(ctx, "insert into workspaces(id, name) values ($1, 'should vanish')", uuid.New()); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{}, errors.New("boom")
		},
	})
	return pool, reg, ws.ID
}

func person(role tenancy.Role) actions.Actor {
	return actions.Actor{Kind: actions.ActorPerson, UserID: uuid.New(), Label: "Kingsley", Role: role}
}

func activityCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "select count(*) from activity").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestExecute_UnknownAction(t *testing.T) {
	_, reg, ws := setup(t)
	_, err := reg.Execute(context.Background(), "nope", actions.Call{Actor: person(tenancy.RoleOwner), WorkspaceID: ws})
	if !errors.Is(err, actions.ErrUnknownAction) {
		t.Fatalf("err = %v", err)
	}
}

func TestExecute_RoleTooLow(t *testing.T) {
	pool, reg, ws := setup(t)
	_, err := reg.Execute(context.Background(), "test.rename", actions.Call{Actor: person(tenancy.RoleViewer), WorkspaceID: ws})
	if !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if n := activityCount(t, pool); n != 0 {
		t.Fatalf("activity rows = %d, want 0", n)
	}
}

func TestExecute_AssistantNeedsApprovalAboveSafe(t *testing.T) {
	_, reg, ws := setup(t)
	ai := actions.Actor{Kind: actions.ActorAssistant, Label: "Assistant", Role: tenancy.RoleOwner}
	if _, err := reg.Execute(context.Background(), "test.rename", actions.Call{Actor: ai, WorkspaceID: ws}); !errors.Is(err, actions.ErrNeedsApproval) {
		t.Fatalf("err = %v, want ErrNeedsApproval", err)
	}
	if _, err := reg.Execute(context.Background(), "test.safe", actions.Call{Actor: ai, WorkspaceID: ws}); err != nil {
		t.Fatalf("safe action by assistant: %v", err)
	}
}

func TestExecute_InstanceLevelRequiresInstanceAdmin(t *testing.T) {
	_, reg, _ := setup(t)
	owner := person(tenancy.RoleOwner)
	if _, err := reg.Execute(context.Background(), "test.instance", actions.Call{Actor: owner}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	admin := owner
	admin.InstanceAdmin = true
	if _, err := reg.Execute(context.Background(), "test.instance", actions.Call{Actor: admin}); err != nil {
		t.Fatalf("instance admin: %v", err)
	}
}

func TestExecute_WritesActivityInSameTx(t *testing.T) {
	pool, reg, ws := setup(t)
	out, err := reg.Execute(context.Background(), "test.rename", actions.Call{Actor: person(tenancy.RoleAdmin), WorkspaceID: ws})
	if err != nil || out != "ok" {
		t.Fatalf("Execute = %v, %v", out, err)
	}
	rows, err := activity.List(context.Background(), pool, ws, activity.Filter{})
	if err != nil || len(rows) != 1 {
		t.Fatalf("activity = %+v, %v", rows, err)
	}
	r := rows[0]
	if r.ActorLabel != "Kingsley" || r.ActorKind != "person" || r.Action != "test.rename" || r.Summary != "Renamed something" || r.WorkspaceID == nil || *r.WorkspaceID != ws {
		t.Fatalf("row = %+v", r)
	}
}

func TestExecute_RunErrorRollsBack(t *testing.T) {
	pool, reg, ws := setup(t)
	_, err := reg.Execute(context.Background(), "test.fails", actions.Call{Actor: person(tenancy.RoleOwner), WorkspaceID: ws})
	if err == nil {
		t.Fatal("want error")
	}
	var n int
	_ = pool.QueryRow(context.Background(), "select count(*) from workspaces where name = 'should vanish'").Scan(&n)
	if n != 0 || activityCount(t, pool) != 0 {
		t.Fatalf("rollback failed: workspaces=%d activity=%d", n, activityCount(t, pool))
	}
}

func TestRegister_DuplicatePanics(t *testing.T) {
	_, reg, _ := setup(t)
	defer func() {
		if recover() == nil {
			t.Fatal("want panic on duplicate name")
		}
	}()
	reg.Register(actions.Definition{Name: "test.safe"})
}

func TestCall_InputDecodes(t *testing.T) {
	var got struct{ Name string }
	c := actions.Call{Input: json.RawMessage(`{"name":"edge-01"}`)}
	if err := c.Decode(&got); err != nil || got.Name != "edge-01" {
		t.Fatalf("Decode = %+v, %v", got, err)
	}
	if err := (actions.Call{Input: json.RawMessage(`{bad`)}).Decode(&got); !errors.Is(err, actions.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
}

func TestExecute_AfterCommitRunsOnlyOnSuccess(t *testing.T) {
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(context.Background(), pool, "W")
	reg := actions.NewRegistry(pool)
	ran := 0
	reg.Register(actions.Definition{
		Name: "test.hook", Risk: actions.RiskLow, MinRole: tenancy.RoleViewer,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			return actions.Result{Activity: activity.Entry{Summary: "s"}, AfterCommit: func() { ran++ }}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "test.hookfail", Risk: actions.RiskLow, MinRole: tenancy.RoleViewer,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			return actions.Result{AfterCommit: func() { ran += 100 }}, errors.New("boom")
		},
	})
	if _, err := reg.Execute(context.Background(), "test.hook", actions.Call{Actor: person(tenancy.RoleViewer), WorkspaceID: ws.ID}); err != nil {
		t.Fatal(err)
	}
	_, _ = reg.Execute(context.Background(), "test.hookfail", actions.Call{Actor: person(tenancy.RoleViewer), WorkspaceID: ws.ID})
	if ran != 1 {
		t.Fatalf("after-commit hook ran %d, want exactly once (success only)", ran)
	}
}

// A Self action (#36) is a person's own, with a session: any role, never
// the assistant or a key, and its Activity belongs to no workspace.
func TestExecute_SelfOnlyForAPersonWithASession(t *testing.T) {
	pool, reg, _ := setup(t)
	reg.Register(actions.Definition{
		Name: "test.self", Risk: actions.RiskNeverAI, Self: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			return actions.Result{Activity: activity.Entry{Summary: "Changed their own account"}}, nil
		},
	})
	ctx := context.Background()
	viaKey := person("")
	viaKey.TokenID = uuid.New()
	for _, a := range []actions.Actor{{Kind: actions.ActorAssistant, UserID: uuid.New()}, {Kind: actions.ActorSystem, UserID: uuid.New()}, viaKey, {Kind: actions.ActorPerson}} {
		if _, err := reg.Execute(ctx, "test.self", actions.Call{Actor: a}); !errors.Is(err, actions.ErrForbidden) {
			t.Fatalf("%+v: err = %v, want ErrForbidden", a, err)
		}
	}
	if _, err := reg.Execute(ctx, "test.self", actions.Call{Actor: person("")}); err != nil {
		t.Fatalf("a person with no role: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, "select count(*) from activity where action = 'test.self' and workspace_id is null").Scan(&n); err != nil || n != 1 {
		t.Fatalf("activity without a workspace = %d, %v", n, err)
	}
}
