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
	"os"
	"sync"
	"testing"
	"time"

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

// start finds the PostgreSQL server for tests. BIOKPO_TEST_DATABASE_URL reuses
// an existing server (a superuser URL); otherwise one container is started per
// test binary. Container start is retried because testcontainers' Docker
// detection can fail when several test binaries start at the same moment on
// Windows ("rootless Docker is not supported").
func start() {
	if u := os.Getenv("BIOKPO_TEST_DATABASE_URL"); u != "" {
		adminURL = u
		return
	}
	ctx := context.Background()
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
		}
		var c *tcpostgres.PostgresContainer
		c, err = tcpostgres.Run(ctx, "postgres:18-alpine",
			tcpostgres.WithDatabase("postgres"),
			tcpostgres.WithUsername("biokpo"),
			tcpostgres.WithPassword("biokpo"),
			tcpostgres.BasicWaitStrategies(),
		)
		if err == nil {
			adminURL, startErr = c.ConnectionString(ctx, "sslmode=disable")
			return
		}
	}
	startErr = fmt.Errorf("start PostgreSQL test container (is Docker running?): %w", err)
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
