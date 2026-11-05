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
	"runtime"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

var (
	once     sync.Once
	adminURL string
	startErr error
)

// windowsDockerPipe is Docker Desktop's standard named pipe on Windows.
const windowsDockerPipe = "npipe:////./pipe/docker_engine"

// start finds the PostgreSQL server for tests. STACKSTEAD_TEST_DATABASE_URL reuses
// an existing server (a superuser URL); otherwise one container is started per
// test binary.
//
// On Windows, testcontainers detects the Docker host once per process and caches
// the result; when several test binaries start at the same moment that detection
// can fail ("rootless Docker is not supported on Windows") and a retry cannot
// recover. Naming Docker Desktop's pipe in DOCKER_HOST skips the detection.
func start() {
	if u := os.Getenv("STACKSTEAD_TEST_DATABASE_URL"); u != "" {
		adminURL = u
		return
	}
	if runtime.GOOS == "windows" && os.Getenv("DOCKER_HOST") == "" {
		_ = os.Setenv("DOCKER_HOST", windowsDockerPipe)
	}
	ctx := context.Background()
	c, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("stackstead"),
		tcpostgres.WithPassword("stackstead"),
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
	pool, err := db.Open(context.Background(), URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // runs before URL's drop, which was registered first
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	return pool
}

// URL creates a new, empty (not migrated) database and returns its connection
// URL. The database is dropped when the test finishes. Use it to test code that
// opens and migrates the database itself.
func URL(t testing.TB) string {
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
	t.Cleanup(func() {
		admin, err := pgx.Connect(context.Background(), adminURL)
		if err != nil {
			return
		}
		_, _ = admin.Exec(context.Background(), "drop database if exists "+name+" with (force)")
		_ = admin.Close(context.Background())
	})

	// pgx's ConnConfig.ConnString() returns the original string, so the database
	// name has to be replaced in the URL itself.
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}
