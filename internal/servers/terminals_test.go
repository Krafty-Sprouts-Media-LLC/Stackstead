// Tests for switching terminals on and off for a server (Phase 9, task 6).
package servers_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
)

// offFixture is a fixture whose OnTerminalsOff hook records the servers.
func offFixture(t *testing.T) (*fixture, *[]uuid.UUID) {
	t.Helper()
	f := newFixture(t)
	var off []uuid.UUID
	f.reg = actions.NewRegistry(f.pool)
	servers.RegisterActions(f.reg, servers.ActionDeps{
		Store: f.store, CA: f.ca,
		OnTerminalsOff: func(id uuid.UUID) {
			f.mu.Lock()
			defer f.mu.Unlock()
			off = append(off, id)
		},
	})
	return f, &off
}

func TestTerminalsSet_OwnersOnly(t *testing.T) {
	f, off := offFixture(t)
	id := f.addServer(t, f.wsA, "apps-01")
	for _, role := range []tenancy.Role{tenancy.RoleViewer, tenancy.RoleDeveloper, tenancy.RoleAdmin} {
		if _, err := f.exec(t, "server.terminals.set", role, f.wsA, map[string]any{"serverId": id, "on": false}); !errors.Is(err, actions.ErrForbidden) {
			t.Fatalf("%s: err = %v, want forbidden", role, err)
		}
	}
	s, _ := f.store.Get(context.Background(), f.wsA, id)
	if !s.TerminalsOn || len(*off) != 0 {
		t.Fatalf("terminals changed by a non-owner: on=%v off=%v", s.TerminalsOn, *off)
	}
}

func TestTerminalsSet_OffEndsSessionsAndRecords(t *testing.T) {
	f, off := offFixture(t)
	ctx := context.Background()
	id := f.addServer(t, f.wsA, "apps-01")
	u, err := tenancy.NewStore(f.pool).CreateUser(ctx, f.pool, "owner@example.com", "x", false)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"serverId": id, "on": false})
	a := actor(tenancy.RoleOwner)
	a.UserID = u.ID
	if _, err := f.reg.Execute(ctx, "server.terminals.set", actions.Call{Actor: a, WorkspaceID: f.wsA, Input: raw}); err != nil {
		t.Fatal(err)
	}
	if len(*off) != 1 || (*off)[0] != id {
		t.Fatalf("sessions ended on %v, want %v", *off, id)
	}
	s, _ := f.store.Get(ctx, f.wsA, id)
	if s.TerminalsOn || s.TerminalsChangedBy != "owner@example.com" || s.TerminalsChangedAt == nil {
		t.Fatalf("server = on %v by %q at %v", s.TerminalsOn, s.TerminalsChangedBy, s.TerminalsChangedAt)
	}
	var summary string
	_ = f.pool.QueryRow(ctx, `select summary from activity where action = 'server.terminals.set' order by id desc limit 1`).Scan(&summary)
	if summary != "Switched terminals off for apps-01. Its terminal and every app's terminal on it closed." {
		t.Fatalf("activity = %q", summary)
	}

	// On again: nothing ends, and Activity says so.
	if _, err := f.exec(t, "server.terminals.set", tenancy.RoleOwner, f.wsA, map[string]any{"serverId": id, "on": true}); err != nil {
		t.Fatal(err)
	}
	if len(*off) != 1 {
		t.Fatalf("switching on ended sessions: %v", *off)
	}
	s, _ = f.store.Get(ctx, f.wsA, id)
	if !s.TerminalsOn || s.TerminalsChangedBy != "" {
		t.Fatalf("server = on %v by %q", s.TerminalsOn, s.TerminalsChangedBy)
	}
	_ = f.pool.QueryRow(ctx, `select summary from activity where action = 'server.terminals.set' order by id desc limit 1`).Scan(&summary)
	if summary != "Switched terminals on for apps-01." {
		t.Fatalf("activity = %q", summary)
	}
}

func TestTerminalsSet_OtherWorkspaceAndMissingAnswer(t *testing.T) {
	f, _ := offFixture(t)
	id := f.addServer(t, f.wsA, "apps-01")
	if _, err := f.exec(t, "server.terminals.set", tenancy.RoleOwner, f.wsB, map[string]any{"serverId": id, "on": false}); !errors.Is(err, servers.ErrNotFound) {
		t.Fatalf("other workspace: err = %v", err)
	}
	_, err := f.exec(t, "server.terminals.set", tenancy.RoleOwner, f.wsA, map[string]any{"serverId": id})
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(inv.Message, "on or off") {
		t.Fatalf("no answer: err = %v", err)
	}
}
