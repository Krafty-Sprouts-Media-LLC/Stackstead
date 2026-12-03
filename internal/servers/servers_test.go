// Tests for the servers store and server actions (join codes, rename, remove).
package servers_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fixture struct {
	pool    *pgxpool.Pool
	reg     *actions.Registry
	store   *servers.Store
	ca      *pki.CA
	wsA     uuid.UUID
	wsB     uuid.UUID
	removed []uuid.UUID

	// What the build hooks see and answer. The cache is cleared in the
	// background, so these are read and written under mu.
	mu        sync.Mutex
	pushed    []uuid.UUID // servers whose helpers were sent new build limits
	connected map[uuid.UUID]bool
	clear     func(ctx context.Context, id uuid.UUID) (int64, error)
	restart   func(ctx context.Context, id uuid.UUID) error
	diskClear func(ctx context.Context, id uuid.UUID, images []string) (proto.DiskCleared, error)
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ca, err := pki.LoadOrCreateCA(ctx, pool, box)
	if err != nil {
		t.Fatal(err)
	}
	ts := tenancy.NewStore(pool)
	a, _ := ts.CreateWorkspace(ctx, pool, "A")
	b, _ := ts.CreateWorkspace(ctx, pool, "B")
	f := &fixture{pool: pool, reg: actions.NewRegistry(pool), store: servers.NewStore(pool), ca: ca, wsA: a.ID, wsB: b.ID, connected: map[uuid.UUID]bool{}}
	servers.RegisterActions(f.reg, servers.ActionDeps{
		Store: f.store, CA: ca, PublicURL: "https://control.example.com", HelperPublicURL: "https://control.example.com:7443",
		OnRemove: func(id uuid.UUID) { f.removed = append(f.removed, id) },
		Connected: func(id uuid.UUID) bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.connected[id]
		},
		ClearBuildCache: func(ctx context.Context, id uuid.UUID) (int64, error) {
			f.mu.Lock()
			clear := f.clear
			f.mu.Unlock()
			return clear(ctx, id)
		},
		OnBuildLimits: func(id uuid.UUID) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.pushed = append(f.pushed, id)
		},
		ClearDisk: func(ctx context.Context, id uuid.UUID, images []string) (proto.DiskCleared, error) {
			f.mu.Lock()
			clear := f.diskClear
			f.mu.Unlock()
			return clear(ctx, id, images)
		},
		RestartProxy: func(ctx context.Context, id uuid.UUID) error {
			f.mu.Lock()
			restart := f.restart
			f.mu.Unlock()
			return restart(ctx, id)
		},
	})
	return f
}

func actor(role tenancy.Role) actions.Actor {
	return actions.Actor{Kind: actions.ActorPerson, Label: "k@example.com", Role: role}
}

func (f *fixture) exec(t *testing.T, name string, role tenancy.Role, ws uuid.UUID, in any) (map[string]any, error) {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: actor(role), WorkspaceID: ws, Input: raw})
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

// addServer inserts a server row directly, as if a helper had joined.
func (f *fixture) addServer(t *testing.T, ws uuid.UUID, name string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(context.Background(), `insert into servers (id, workspace_id, name, cert_serial) values ($1, $2, $3, 'ab')`, id, ws, name); err != nil {
		t.Fatal(err)
	}
	return id
}

var codeShape = regexp.MustCompile(`^[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{4}-[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{4}$`)

func TestJoinCode_FormatAndHashedAtRest(t *testing.T) {
	f := newFixture(t)
	out, err := f.exec(t, "server.join_code.create", tenancy.RoleAdmin, f.wsA, map[string]any{"name": "edge-01"})
	if err != nil {
		t.Fatal(err)
	}
	code := out["code"].(string)
	if !codeShape.MatchString(code) {
		t.Fatalf("code %q has the wrong shape", code)
	}
	var n int
	_ = f.pool.QueryRow(context.Background(), `select count(*) from join_codes where position($1 in encode(code_hash, 'escape')) > 0`, strings.ReplaceAll(code, "-", "")).Scan(&n)
	if n != 0 {
		t.Fatal("join code stored in plain text")
	}
	if out["expiresAt"] == nil {
		t.Fatal("no expiry returned")
	}
}

func TestJoinCode_CommandContainsFingerprintAndControl(t *testing.T) {
	f := newFixture(t)
	out, _ := f.exec(t, "server.join_code.create", tenancy.RoleAdmin, f.wsA, map[string]any{"name": "edge-01"})
	want := "curl -fsSL https://control.example.com/install.sh | sudo sh -s -- --control https://control.example.com:7443 --join " + out["code"].(string) + " --ca-sha256 " + f.ca.Fingerprint()
	if out["command"] != want {
		t.Fatalf("command =\n%s\nwant\n%s", out["command"], want)
	}
}

func TestJoinCode_ViewerAndDeveloperForbidden(t *testing.T) {
	f := newFixture(t)
	for _, r := range []tenancy.Role{tenancy.RoleViewer, tenancy.RoleDeveloper} {
		if _, err := f.exec(t, "server.join_code.create", r, f.wsA, map[string]any{"name": "x"}); !errors.Is(err, actions.ErrForbidden) {
			t.Fatalf("%s err = %v", r, err)
		}
	}
}

func TestJoinCode_NameRequired(t *testing.T) {
	f := newFixture(t)
	if _, err := f.exec(t, "server.join_code.create", tenancy.RoleAdmin, f.wsA, map[string]any{"name": "  "}); err == nil {
		t.Fatal("want error for an empty name")
	}
}

func TestServersList_ScopedToWorkspace(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a1 := f.addServer(t, f.wsA, "main-01")
	f.addServer(t, f.wsB, "okafor-01")
	list, err := f.store.List(ctx, f.wsA)
	if err != nil || len(list) != 1 || list[0].ID != a1 {
		t.Fatalf("List(A) = %+v, %v", list, err)
	}
	if _, err := f.store.Get(ctx, f.wsB, a1); !errors.Is(err, servers.ErrNotFound) {
		t.Fatalf("Get(B, a-server) err = %v, want ErrNotFound", err)
	}
}

func TestServerRename(t *testing.T) {
	f := newFixture(t)
	id := f.addServer(t, f.wsA, "main-01")
	if _, err := f.exec(t, "server.rename", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "name": "main-fsn1"}); err != nil {
		t.Fatal(err)
	}
	s, _ := f.store.Get(context.Background(), f.wsA, id)
	if s.Name != "main-fsn1" {
		t.Fatalf("name = %q", s.Name)
	}
	if _, err := f.exec(t, "server.rename", tenancy.RoleAdmin, f.wsB, map[string]any{"serverId": id, "name": "stolen"}); !errors.Is(err, servers.ErrNotFound) {
		t.Fatalf("rename from another workspace err = %v", err)
	}
}

func TestServerRemove_OwnerOnlyAndDisconnectsAfterCommit(t *testing.T) {
	f := newFixture(t)
	id := f.addServer(t, f.wsA, "edge-01")
	if _, err := f.exec(t, "server.remove", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("admin remove err = %v, want ErrForbidden", err)
	}
	if len(f.removed) != 0 {
		t.Fatal("helper disconnected although removal was refused")
	}
	if _, err := f.exec(t, "server.remove", tenancy.RoleOwner, f.wsA, map[string]any{"serverId": id}); err != nil {
		t.Fatal(err)
	}
	if len(f.removed) != 1 || f.removed[0] != id {
		t.Fatalf("OnRemove calls = %v", f.removed)
	}
	if list, _ := f.store.List(context.Background(), f.wsA); len(list) != 0 {
		t.Fatal("removed server still listed")
	}
	var summary string
	_ = f.pool.QueryRow(context.Background(), `select summary from activity where action = 'server.remove'`).Scan(&summary)
	if summary != "Removed server edge-01. Its helper can no longer connect. The machine itself was not deleted at the provider." {
		t.Fatalf("activity summary = %q", summary)
	}
}

// A server that environments still live on is not removed; the refusal names
// them, changes nothing, and works again once they are gone (#194).
func TestServerRemove_RefusedWhileEnvironmentsRunOnIt(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := f.addServer(t, f.wsA, "edge-01")
	other := f.addServer(t, f.wsA, "edge-02")
	proj, env := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'shop')`, []any{proj, f.wsA}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, f.wsA, proj, id}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'web', 'nginx')`, []any{uuid.New(), f.wsA, env}},
	} {
		if _, err := f.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}

	_, err := f.exec(t, "server.remove", tenancy.RoleOwner, f.wsA, map[string]any{"serverId": id})
	msg, ok := invalidMessage(err)
	if !ok || !strings.Contains(msg, "shop, production (1 service)") || !strings.Contains(msg, "Nothing was changed") {
		t.Fatalf("err = %v, want a refusal that names shop, production", err)
	}
	if strings.Contains(msg, "—") {
		t.Fatalf("message has an em dash: %s", msg)
	}
	if len(f.removed) != 0 {
		t.Fatal("helper disconnected although removal was refused")
	}
	if list, _ := f.store.List(ctx, f.wsA); len(list) != 2 {
		t.Fatalf("%d servers listed after a refused removal, want 2", len(list))
	}
	// A server with nothing on it still goes.
	if _, err := f.exec(t, "server.remove", tenancy.RoleOwner, f.wsA, map[string]any{"serverId": other}); err != nil {
		t.Fatal(err)
	}
	// Once the environment is gone, so does the first.
	if _, err := f.pool.Exec(ctx, `delete from environments where id = $1`, env); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(t, "server.remove", tenancy.RoleOwner, f.wsA, map[string]any{"serverId": id}); err != nil {
		t.Fatalf("remove after the environment is gone: %v", err)
	}
}

func TestNormalizeCode(t *testing.T) {
	for in, want := range map[string]string{"abcd-efgh": "ABCDEFGH", " AB CD-EF GH ": "ABCDEFGH", "ABCDEFGH": "ABCDEFGH"} {
		if got := servers.NormalizeCode(in); got != want {
			t.Errorf("NormalizeCode(%q) = %q, want %q", in, got, want)
		}
	}
}

// Add server's command uses the control server's current helper address,
// while the install script still comes from the dashboard address (issue 882).
func TestJoinCode_CommandUsesTheCurrentHelperAddress(t *testing.T) {
	f := newFixture(t)
	helper := "https://49-12-188-31.sslip.io:7443"
	reg := actions.NewRegistry(f.pool)
	servers.RegisterActions(reg, servers.ActionDeps{
		Store: f.store, CA: f.ca, PublicURL: "https://panel.example.com", HelperPublicURL: "https://49-12-188-31.sslip.io:7443",
		HelperURLFunc: func() string { return helper },
	})
	helper = "https://panel.example.com:7443" // the control server moved after it started
	raw, _ := json.Marshal(map[string]any{"name": "edge-01"})
	out, err := reg.Execute(context.Background(), "server.join_code.create", actions.Call{Actor: actor(tenancy.RoleOwner), WorkspaceID: f.wsA, Input: raw})
	if err != nil {
		t.Fatal(err)
	}
	cmd, _ := out.(map[string]any)["command"].(string)
	if !strings.Contains(cmd, "https://panel.example.com/install.sh") || !strings.Contains(cmd, "--control https://panel.example.com:7443 ") || strings.Contains(cmd, "sslip.io") {
		t.Fatalf("command = %s", cmd)
	}
}
