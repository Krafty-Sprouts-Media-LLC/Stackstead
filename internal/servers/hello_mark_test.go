package servers_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1462 item 11: a hello from a helper on the control server's own machine
// marks the server so, and a later hello without it does not clear it.
func TestHelloMarksTheControlMachineForGood(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	ws, server := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'Acme')`, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'control-01')`, server, ws); err != nil {
		t.Fatal(err)
	}
	st := servers.NewStore(pool)
	marked := func() bool {
		var m bool
		if err := pool.QueryRow(ctx, `select control_machine from servers where id = $1`, server).Scan(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if err := st.ApplyHello(ctx, server, proto.Hello{Hostname: "c1"}, time.Now()); err != nil || marked() {
		t.Fatalf("a plain hello: marked %v, %v", marked(), err)
	}
	if err := st.ApplyHello(ctx, server, proto.Hello{Hostname: "c1", ControlMachine: true}, time.Now()); err != nil || !marked() {
		t.Fatalf("a control machine's hello: marked %v, %v", marked(), err)
	}
	if err := st.ApplyHello(ctx, server, proto.Hello{Hostname: "c1"}, time.Now()); err != nil || !marked() {
		t.Fatalf("a later hello cleared the mark: %v", err)
	}
}
