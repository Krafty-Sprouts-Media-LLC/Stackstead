// #1448: only an instance admin allows apps on the control server's own
// machine; a workspace's owner cannot.
package servers_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestControlAppsSet_InstanceAdminsOnly(t *testing.T) {
	f, _ := offFixture(t)
	ctx := context.Background()
	id := f.addServer(t, f.wsA, "main-01")
	if s, _ := f.store.Get(ctx, f.wsA, id); s.ControlApps {
		t.Fatal("a new server starts with apps allowed on the control machine")
	}
	in := map[string]any{"serverId": id, "on": true}
	for _, role := range []tenancy.Role{tenancy.RoleDeveloper, tenancy.RoleAdmin, tenancy.RoleOwner} {
		if _, err := f.exec(t, "server.control_apps.set", role, f.wsA, in); !errors.Is(err, actions.ErrForbidden) {
			t.Fatalf("%s who is no instance admin: err = %v, want forbidden", role, err)
		}
	}
	if s, _ := f.store.Get(ctx, f.wsA, id); s.ControlApps {
		t.Fatal("someone who is no instance admin allowed apps")
	}
	admin := actor(tenancy.RoleAdmin)
	admin.InstanceAdmin = true
	raw, _ := json.Marshal(in)
	// Another workspace's server is not theirs to switch from here.
	if _, err := f.reg.Execute(ctx, "server.control_apps.set", actions.Call{Actor: admin, WorkspaceID: f.wsB, Input: raw}); err == nil {
		t.Fatal("a server was switched from another workspace")
	}
	if _, err := f.reg.Execute(ctx, "server.control_apps.set", actions.Call{Actor: admin, WorkspaceID: f.wsA, Input: raw}); err != nil {
		t.Fatal(err)
	}
	if s, _ := f.store.Get(ctx, f.wsA, id); !s.ControlApps {
		t.Fatal("an instance admin's word was not kept")
	}
	// An instance admin who is only a viewer in the workspace is not enough.
	viewer := actor(tenancy.RoleViewer)
	viewer.InstanceAdmin = true
	if _, err := f.reg.Execute(ctx, "server.control_apps.set", actions.Call{Actor: viewer, WorkspaceID: f.wsA, Input: raw}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("an instance admin who is a viewer here: %v", err)
	}
	// One who is a Developer here may (#1462 item 2).
	dev := actor(tenancy.RoleDeveloper)
	dev.InstanceAdmin = true
	off, _ := json.Marshal(map[string]any{"serverId": id, "on": false})
	if _, err := f.reg.Execute(ctx, "server.control_apps.set", actions.Call{Actor: dev, WorkspaceID: f.wsA, Input: off}); err != nil {
		t.Fatalf("an instance admin who is a Developer here was refused: %v", err)
	}
}
