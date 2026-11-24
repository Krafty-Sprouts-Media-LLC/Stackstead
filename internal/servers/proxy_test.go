// Tests for Restart it: restarting a server's web proxy (issue 455).
package servers_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
)

func TestRestartProxy_DeveloperScopedAndConnected(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "ss1", 2, 4*gib, 80*gib)
	f.restart = func(context.Context, uuid.UUID) error { t.Error("restarted"); return nil }
	if _, err := f.exec(t, "server.proxy.restart", tenancy.RoleViewer, f.wsA, map[string]any{"serverId": id}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a viewer restarted the proxy: %v", err)
	}
	if _, err := f.exec(t, "server.proxy.restart", tenancy.RoleOwner, f.wsB, map[string]any{"serverId": id}); !errors.Is(err, servers.ErrNotFound) {
		t.Fatalf("another workspace's owner: %v, want not found", err)
	}
	_, err := f.exec(t, "server.proxy.restart", tenancy.RoleDeveloper, f.wsA, map[string]any{"serverId": id})
	if msg, ok := servers.IsInvalid(err); !ok || msg != "ss1 is not connected, so its web proxy cannot be restarted now. Try again once its helper is back." {
		t.Fatalf("a server whose helper is away: %v", err)
	}
}

func TestRestartProxy_RecordsHowItWent(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "ss1", 2, 4*gib, 80*gib)
	f.connected[id] = true
	f.restart = func(context.Context, uuid.UUID) error { return nil }
	out, err := f.exec(t, "server.proxy.restart", tenancy.RoleDeveloper, f.wsA, map[string]any{"serverId": id})
	if err != nil || out["restarting"] != true {
		t.Fatalf("restart: %v, %v", out, err)
	}
	if summary, _, _ := f.activityAbout(t, "Restarted the web proxy"); summary != "Restarted the web proxy on ss1." {
		t.Fatalf("activity %q", summary)
	}

	f.restart = func(context.Context, uuid.UUID) error { return errors.New("port 80 is used by another program") }
	if _, err := f.exec(t, "server.proxy.restart", tenancy.RoleDeveloper, f.wsA, map[string]any{"serverId": id}); err != nil {
		t.Fatal(err)
	}
	if summary, _, _ := f.activityAbout(t, "Could not restart"); summary != "Could not restart the web proxy on ss1: port 80 is used by another program." {
		t.Fatalf("activity %q", summary)
	}
}
