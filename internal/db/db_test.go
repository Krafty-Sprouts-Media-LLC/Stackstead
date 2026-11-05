// Tests for the database pool, migrations and the per-test database helper.
package db_test

import (
	"context"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
)

func TestMigrate_FromEmpty(t *testing.T) {
	pool := dbtest.New(t)
	var n int
	if err := pool.QueryRow(context.Background(), "select count(*) from instance").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("instance rows = %d, want 1", n)
	}
}

func TestMigrate_Idempotent(t *testing.T) {
	pool := dbtest.New(t)
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
}

func TestDBTest_IsolatedDatabases(t *testing.T) {
	a := dbtest.New(t)
	b := dbtest.New(t)
	ctx := context.Background()
	if _, err := a.Exec(ctx, "insert into workspaces(id, name) values (gen_random_uuid(), 'only in a')"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := b.QueryRow(ctx, "select count(*) from workspaces").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("database b sees %d workspaces from a", n)
	}
}

func TestQuerier_PoolAndTxSatisfy(t *testing.T) {
	pool := dbtest.New(t)
	var _ db.Querier = pool
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var _ db.Querier = tx
}
