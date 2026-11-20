// Tests for the assistant's settings and switches: off until set up, a key
// and a cap to turn it on, the key sealed and never returned, only owners
// and admins change it, and the installation switch.
package assistant_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type setWorld struct {
	pool *pgxpool.Pool
	box  *secrets.Box
	reg  *actions.Registry
	ws   uuid.UUID
}

var (
	adminActor = actions.Actor{Kind: actions.ActorPerson, UserID: uuid.New(), Label: "ada@example.com", Role: tenancy.RoleAdmin}
	devActor   = actions.Actor{Kind: actions.ActorPerson, UserID: uuid.New(), Label: "dev@example.com", Role: tenancy.RoleDeveloper}
	instAdmin  = actions.Actor{Kind: actions.ActorPerson, UserID: uuid.New(), Label: "root@example.com", Role: tenancy.RoleOwner, InstanceAdmin: true}
)

func newSetWorld(t *testing.T) *setWorld {
	t.Helper()
	pool := dbtest.New(t)
	box, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	if err != nil {
		t.Fatal(err)
	}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(context.Background(), pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	w := &setWorld{pool: pool, box: box, reg: actions.NewRegistry(pool), ws: ws.ID}
	assistant.RegisterActions(w.reg, box)
	return w
}

func (w *setWorld) set(a actions.Actor, in map[string]any) error {
	raw, _ := json.Marshal(in)
	_, err := w.reg.Execute(context.Background(), "workspace.set_assistant", actions.Call{Actor: a, WorkspaceID: w.ws, Input: raw})
	return err
}

func (w *setWorld) settings(t *testing.T) assistant.Settings {
	t.Helper()
	s, err := assistant.LoadSettings(context.Background(), w.pool, w.ws)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAssistantOffByDefault(t *testing.T) {
	w := newSetWorld(t)
	s := w.settings(t)
	if s.On || s.KeySet || !s.InstallationOn || s.CapCents != 2000 {
		t.Fatalf("defaults = %+v", s)
	}
}

func TestTurnOnNeedsKeyAndCap(t *testing.T) {
	w := newSetWorld(t)
	if err := w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-sonnet-5-5", "capCents": 2000}); err == nil {
		t.Fatal("turned on without a key")
	}
	if err := w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-sonnet-5-5", "key": "sk-ant-test-123", "capCents": 0}); err == nil {
		t.Fatal("turned on without a cap")
	}
	if err := w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-sonnet-5-5", "key": "sk-ant-test-123", "capCents": 2000}); err != nil {
		t.Fatal(err)
	}
	if s := w.settings(t); !s.On || !s.KeySet || s.Provider != "anthropic" {
		t.Fatalf("after = %+v", s)
	}
}

func TestKeySealedNeverReturned(t *testing.T) {
	w := newSetWorld(t)
	if err := w.set(adminActor, map[string]any{"on": true, "provider": "openrouter", "model": "anthropic/claude-sonnet-5.5", "key": "sk-or-secret-value", "capCents": 1500}); err != nil {
		t.Fatal(err)
	}
	var sealed []byte
	_ = w.pool.QueryRow(context.Background(), `select assistant_key_sealed from workspaces where id = $1`, w.ws).Scan(&sealed)
	if len(sealed) == 0 || strings.Contains(string(sealed), "sk-or-secret-value") {
		t.Fatal("the key is not sealed")
	}
	raw, _ := json.Marshal(w.settings(t))
	if strings.Contains(string(raw), "sk-or-secret-value") {
		t.Fatalf("settings carry the key: %s", raw)
	}
	key, err := assistant.OpenKey(context.Background(), w.pool, w.box, w.ws)
	if err != nil || key != "sk-or-secret-value" {
		t.Fatalf("open = %q, %v", key, err)
	}
}

func TestSaveWithoutKeyKeepsIt(t *testing.T) {
	w := newSetWorld(t)
	_ = w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-sonnet-5-5", "key": "sk-ant-keep", "capCents": 2000})
	if err := w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-opus-5-5", "capCents": 3000}); err != nil {
		t.Fatal(err)
	}
	if key, _ := assistant.OpenKey(context.Background(), w.pool, w.box, w.ws); key != "sk-ant-keep" {
		t.Fatalf("key = %q", key)
	}
	// Changing provider without a new key is refused: a key is never sent to
	// another provider than the one it was given for.
	if err := w.set(adminActor, map[string]any{"on": true, "provider": "openrouter", "model": "anthropic/claude-sonnet-5.5", "capCents": 3000}); err == nil {
		t.Fatal("the provider changed without a new key")
	}
}

func TestUnknownProviderOrModelRefused(t *testing.T) {
	w := newSetWorld(t)
	var inv *actions.InvalidError
	if err := w.set(adminActor, map[string]any{"on": true, "provider": "skynet", "model": "x", "key": "k", "capCents": 2000}); !errors.As(err, &inv) {
		t.Fatalf("provider = %v", err)
	}
	if err := w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-1", "key": "k", "capCents": 2000}); !errors.As(err, &inv) {
		t.Fatalf("model = %v", err)
	}
}

func TestOnlyAdminsChangeIt(t *testing.T) {
	w := newSetWorld(t)
	if err := w.set(devActor, map[string]any{"on": false, "provider": "anthropic", "model": "claude-sonnet-5-5", "capCents": 2000}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer = %v", err)
	}
}

func TestInstallationSwitch(t *testing.T) {
	w := newSetWorld(t)
	raw, _ := json.Marshal(map[string]any{"enabled": false})
	if _, err := w.reg.Execute(context.Background(), "platform.set_assistant", actions.Call{Actor: adminActor, Input: raw}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a workspace admin = %v", err)
	}
	if _, err := w.reg.Execute(context.Background(), "platform.set_assistant", actions.Call{Actor: instAdmin, Input: raw}); err != nil {
		t.Fatal(err)
	}
	if s := w.settings(t); s.InstallationOn {
		t.Fatal("still on for the installation")
	}
}
