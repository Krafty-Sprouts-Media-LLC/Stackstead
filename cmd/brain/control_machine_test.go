package main

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
)

// #1462 item 11: once its helper said so, a server stays the control
// server's machine, so the guard on apps there holds while it is offline.
func TestControlMachineMarkStays(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	ws, server, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'Acme')`, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $3, 'control-01'), ($2, $3, 'apps-01')`, server, other, ws); err != nil {
		t.Fatal(err)
	}
	logf := func(string, ...any) {}
	if markedControlMachine(ctx, pool, server, logf) {
		t.Fatal("marked before any helper said so")
	}
	markControlMachine(ctx, pool, server, logf)
	if !markedControlMachine(ctx, pool, server, logf) {
		t.Fatal("not marked after its helper said so")
	}
	if markedControlMachine(ctx, pool, other, logf) {
		t.Fatal("another server was marked")
	}
	if markedControlMachine(ctx, pool, uuid.Must(uuid.NewV7()), logf) {
		t.Fatal("an unknown server reads as marked")
	}
}
