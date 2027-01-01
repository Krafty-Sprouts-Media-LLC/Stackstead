package terminals_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
)

// A shell on the control server's machine ends when its person stops being
// an instance admin, as it would not open then.
func TestControlMachineTerminalEndsWithInstanceAdmin(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	w.m.ControlMachine = func(server uuid.UUID) bool { return server == w.server }
	admin := w.people[tenancy.RoleOwner]
	admin.InstanceAdmin = true
	if _, err := w.pool.Exec(ctx, `update users set is_instance_admin = true where id = $1`, admin.UserID); err != nil {
		t.Fatal(err)
	}
	s, err := w.m.Open(ctx, w.reg, actions.Call{Actor: admin, WorkspaceID: w.ws}, w.srv())
	if err != nil {
		t.Fatal(err)
	}
	w.m.CheckNow(ctx)
	if w.m.Count(admin.UserID) != 1 {
		t.Fatal("ended while still an instance admin")
	}
	if _, err := w.pool.Exec(ctx, `update users set is_instance_admin = false where id = $1`, admin.UserID); err != nil {
		t.Fatal(err)
	}
	w.m.CheckNow(ctx)
	waitDone(t, s)
	if s.Closed().Reason != terminals.EndAccess {
		t.Fatalf("closed = %+v", s.Closed())
	}
}

// Several asked for at once do not pass the limit together.
func TestThreeAtOnceWhenAskedTogether(t *testing.T) {
	w := setup(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _, _ = w.open(tenancy.RoleDeveloper, w.part()) })
	}
	wg.Wait()
	if n := w.m.Count(w.people[tenancy.RoleDeveloper].UserID); n != terminals.PerPerson {
		t.Fatalf("%d open", n)
	}
}

// A server with no part yet still hides what looks like a secret.
func TestServerWithNoPartsHidesSecrets(t *testing.T) {
	w := setup(t)
	if _, err := w.pool.Exec(context.Background(), `delete from services`); err != nil {
		t.Fatal(err)
	}
	s, err := w.open(tenancy.RoleOwner, w.srv())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Input(context.Background(), "export TOKEN=hunter2secret\r"); err != nil {
		t.Fatal(err)
	}
	equal(t, w.settled(t, s, 1), "typed: export TOKEN=[hidden]")
}
