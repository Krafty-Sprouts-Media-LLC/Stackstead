// Package dbtest gives each test its own freshly migrated PostgreSQL 18 database.
// One container is started per test binary; every call to New creates a new
// database inside it and drops it when the test ends.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"sync"
	"testing"

	"biokpo/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

var (
	once     sync.Once
	adminURL string
	startErr error
)

func start() {
	ctx := context.Background()
	c, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("biokpo"),
		tcpostgres.WithPassword("biokpo"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		startErr = fmt.Errorf("start PostgreSQL test container (is Docker running?): %w", err)
		return
	}
	adminURL, startErr = c.ConnectionString(ctx, "sslmode=disable")
}

// New returns a pool connected to a new, migrated database that is dropped
// when the test finishes.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	once.Do(start)
	if startErr != nil {
		t.Fatal(startErr)
	}
	ctx := context.Background()

	b := make([]byte, 6)
	_, _ = rand.Read(b)
	name := "t_" + hex.EncodeToString(b)

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect to test server: %v", err)
	}
	if _, err := admin.Exec(ctx, "create database "+name); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	_ = admin.Close(ctx)

	// pgx's ConnConfig.ConnString() returns the original string, so the database
	// name has to be replaced in the URL itself.
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := db.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		admin, err := pgx.Connect(context.Background(), adminURL)
		if err != nil {
			return
		}
		_, _ = admin.Exec(context.Background(), "drop database if exists "+name+" with (force)")
		_ = admin.Close(context.Background())
	})
	return pool
}
