// Tests for MCP keys (Phase 7): their prefix and scope, refused while the
// workspace's MCP is off, limited to the person's own projects, and the
// workspace and installation switches.
package tokens_test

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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/mcp"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

type world struct {
	pool *pgxpool.Pool
	reg  *actions.Registry
	ws   uuid.UUID
	dev  actions.Actor
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	store := tenancy.NewStore(pool)
	ws, _ := store.CreateWorkspace(ctx, pool, "W")
	u, _ := store.CreateUser(ctx, pool, "dev@example.com", "x", false)
	_ = store.AddMember(ctx, pool, ws.ID, u.ID, tenancy.RoleDeveloper)
	reg := actions.NewRegistry(pool)
	projects.RegisterActions(reg)
	tokens.RegisterActions(reg)
	mcp.RegisterActions(reg)
	return &world{pool: pool, reg: reg, ws: ws.ID, dev: actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: "dev@example.com", Role: tenancy.RoleDeveloper}}
}

func (w *world) exec(a actions.Actor, name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: w.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

var owner = actions.Actor{Kind: actions.ActorPerson, Label: "o@example.com", Role: tenancy.RoleOwner}

func (w *world) turnOn(t *testing.T) {
	t.Helper()
	if _, err := w.exec(owner, "workspace.set_mcp", map[string]any{"enabled": true}); err != nil {
		t.Fatal(err)
	}
}

func TestMCPKeyRefusedWhenWorkspaceOff(t *testing.T) {
	w := newWorld(t)
	_, err := w.exec(w.dev, "token.create", map[string]any{"name": "laptop", "scope": "mcp", "allProjects": true})
	if err == nil || !strings.Contains(err.Error(), "MCP is off here; ask an owner") {
		t.Fatalf("a key was made while MCP is off: %v", err)
	}
}

func TestMCPKeyPrefixAndScope(t *testing.T) {
	w := newWorld(t)
	w.turnOn(t)
	out, err := w.exec(w.dev, "token.create", map[string]any{"name": "laptop", "scope": "mcp", "allProjects": true, "logs": true, "expiresInDays": 90})
	if err != nil {
		t.Fatal(err)
	}
	raw := out["token"].(string)
	if !strings.HasPrefix(raw, "ss_m_") || !tokens.Looks(raw) {
		t.Fatalf("key = %q", raw)
	}
	tok, err := tokens.Lookup(context.Background(), w.pool, raw)
	if err != nil || tok.Scope != tokens.ScopeMCP || !tok.AllProjects || !tok.Logs || tok.ExpiresAt == nil {
		t.Fatalf("stored = %+v %v", tok, err)
	}
	if _, err := w.exec(w.dev, "token.create", map[string]any{"name": "x", "scope": "mcp", "allProjects": true, "expiresInDays": 7}); err == nil {
		t.Fatal("an MCP key lasting 7 days was made: only 30, 90, 365 or 0")
	}
}

func TestMCPKeyProjectsMustBeTheirs(t *testing.T) {
	w := newWorld(t)
	w.turnOn(t)
	a, _ := w.exec(owner, "project.create", map[string]any{"name": "A"})
	b, _ := w.exec(owner, "project.create", map[string]any{"name": "B"})
	admin := owner
	admin.Role = tenancy.RoleAdmin
	if _, err := w.exec(admin, "member.set_projects", map[string]any{"userId": w.dev.UserID, "projectIds": []any{a["id"]}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.exec(w.dev, "token.create", map[string]any{"name": "k", "scope": "mcp", "projectIds": []any{b["id"]}}); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("a key for a project the person cannot see = %v", err)
	}
	out, err := w.exec(w.dev, "token.create", map[string]any{"name": "k", "scope": "mcp", "projectIds": []any{a["id"]}})
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := tokens.Lookup(context.Background(), w.pool, out["token"].(string))
	if tok.AllProjects || len(tok.ProjectIDs) != 1 || tok.ProjectIDs[0].String() != a["id"].(uuid.UUID).String() || tok.Logs {
		t.Fatalf("stored = %+v", tok)
	}
}

func TestSetMCPOwnersAndAdminsOnly(t *testing.T) {
	w := newWorld(t)
	if _, err := w.exec(w.dev, "workspace.set_mcp", map[string]any{"enabled": true}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer turned MCP on: %v", err)
	}
	admin := owner
	admin.Role = tenancy.RoleAdmin
	if _, err := w.exec(admin, "workspace.set_mcp", map[string]any{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	if on, _ := mcp.WorkspaceOn(context.Background(), w.pool, w.ws); !on {
		t.Fatal("not on")
	}
}

func TestPlatformSetMCPInstanceAdminOnly(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	if on, _ := mcp.InstallationOn(ctx, w.pool); !on {
		t.Fatal("the installation's MCP should start on")
	}
	raw, _ := json.Marshal(map[string]any{"enabled": false})
	if _, err := w.reg.Execute(ctx, "platform.set_mcp", actions.Call{Actor: owner, Input: raw}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a workspace owner turned the installation off: %v", err)
	}
	root := owner
	root.InstanceAdmin = true
	if _, err := w.reg.Execute(ctx, "platform.set_mcp", actions.Call{Actor: root, Input: raw}); err != nil {
		t.Fatal(err)
	}
	if on, _ := mcp.InstallationOn(ctx, w.pool); on {
		t.Fatal("still on")
	}
}
