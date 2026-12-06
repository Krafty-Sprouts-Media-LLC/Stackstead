// #546: a database terminal runs as the database's main user, which a
// move's quiet time cannot stop, so none opens while a move is open and
// one that is open ends when it starts. An app's terminal stays open.
package terminals_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestMoveClosesTheDatabaseTerminal(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	databases.RegisterActions(w.reg, w.box)
	pg := w.must(t, w.people[tenancy.RoleOwner], "database.create", map[string]any{"environmentId": w.env, "name": "orders-db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
	psql := terminals.Target{Kind: proto.TermPart, ServiceID: pg, Cols: 80, Rows: 24}
	open, err := w.open(tenancy.RoleOwner, psql)
	if err != nil {
		t.Fatal(err)
	}
	app, err := w.open(tenancy.RoleOwner, w.part())
	if err != nil {
		t.Fatal(err)
	}
	to := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-02')`, to, w.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state)
		values ($1, $2, $3, $4, $5, 'running')`, uuid.Must(uuid.NewV7()), w.ws, w.env, w.server, to); err != nil {
		t.Fatal(err)
	}
	const words = "Shop is moving to apps-02. The database terminal opens again when the move ends."
	if _, err := w.open(tenancy.RoleOwner, psql); err == nil {
		t.Fatal("a database terminal opened during a move")
	} else if r := refusal(t, err); r.Reason != terminals.EndMoving || r.Words != words {
		t.Fatalf("refusal = %+v", r)
	}
	w.m.CheckNow(ctx)
	waitDone(t, open)
	if c := open.Closed(); c.Reason != terminals.EndMoving || c.Words != words {
		t.Fatalf("closed = %+v", c)
	}
	select {
	case <-app.Done():
		t.Fatalf("the app's terminal ended: %+v", app.Closed())
	default:
	}
}
