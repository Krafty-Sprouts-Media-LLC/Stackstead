package terminals_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// #1445: a shell on the machine that runs the control server reaches the
// installation's own settings, and with them every workspace. Its server
// terminal needs an instance admin; the workspace's owner alone is not
// enough. Other servers, and terminals in apps, are as before.
func TestServerTerminalOnTheControlMachineNeedsAnInstanceAdmin(t *testing.T) {
	w := setup(t)
	control := false
	w.m.ControlMachine = func(server uuid.UUID) bool { return control && server == w.server }

	// An ordinary server: its workspace's owner opens it.
	s, err := w.open(tenancy.RoleOwner, w.srv())
	if err != nil {
		t.Fatalf("an owner on an ordinary server: %v", err)
	}
	s.End("test")

	// The control server's machine: the owner is refused, and told why.
	control = true
	_, err = w.open(tenancy.RoleOwner, w.srv())
	r := refusal(t, err)
	if !strings.Contains(r.Words, "instance admin") || !strings.Contains(r.Words, "control server") {
		t.Fatalf("refusal = %q", r.Words)
	}
	// A terminal in an app on it still opens.
	p, err := w.open(tenancy.RoleOwner, w.part())
	if err != nil {
		t.Fatalf("an app terminal on the control machine: %v", err)
	}
	p.End("test")

	// An owner who is also an instance admin opens it.
	admin := w.people[tenancy.RoleOwner]
	admin.InstanceAdmin = true
	s, err = w.m.Open(context.Background(), w.reg, actions.Call{Actor: admin, WorkspaceID: w.ws}, w.srv())
	if err != nil {
		t.Fatalf("an instance admin on the control machine: %v", err)
	}
	s.End("test")
}
