// Package dbtest gives each test its own freshly migrated PostgreSQL 18 database.
// One container is started per test binary; every call to New creates a new
// database inside it and drops it when the test ends. The migrations run once
// per test binary, into a template database that New copies: running all of
// them for every test was most of the time the Go tests took.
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

	// ownServer is true when start started the container, so whatever is left
	// in it goes when the container does.
	ownServer bool

	templateOnce sync.Once
	templateName string
	templateErr  error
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
	ownServer = true
	adminURL, startErr = c.ConnectionString(ctx, "sslmode=disable")
}

// template returns the name of a migrated database for New to copy, made on
// the first call. PostgreSQL copies a database only while nobody is connected
// to it, so its pool is closed before the first copy.
func template(t testing.TB) string {
	t.Helper()
	templateOnce.Do(func() {
		name := randomName("template_")
		ctx := context.Background()
		if templateErr = execAdmin(ctx, "create database "+name); templateErr != nil {
			return
		}
		u, err := databaseURL(name)
		if err != nil {
			templateErr = err
			return
		}
		pool, err := db.Open(ctx, u)
		if err != nil {
			templateErr = err
			return
		}
		defer pool.Close()
		if templateErr = db.Migrate(ctx, pool); templateErr != nil {
			return
		}
		templateName = name
	})
	if templateErr != nil {
		t.Fatalf("migrate the template test database: %v", templateErr)
	}
	return templateName
}

// New returns a pool connected to a new, migrated database that is dropped
// when the test finishes.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	startServer(t)
	// A server named by STACKSTEAD_TEST_DATABASE_URL outlives the test binary
	// and nothing would drop a template left on it, so each database there is
	// migrated on its own.
	from := ""
	if ownServer {
		from = template(t)
	}
	pool, err := db.Open(context.Background(), create(t, from))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // runs before the drop, which was registered first
	if from == "" {
		if err := db.Migrate(context.Background(), pool); err != nil {
			t.Fatalf("migrate test database: %v", err)
		}
	}
	return pool
}

// URL creates a new, empty (not migrated) database and returns its connection
// URL. The database is dropped when the test finishes. Use it to test code that
// opens and migrates the database itself.
func URL(t testing.TB) string {
	t.Helper()
	startServer(t)
	return create(t, "")
}

// startServer starts or finds the PostgreSQL server once, and fails the test
// when there is none.
func startServer(t testing.TB) {
	t.Helper()
	once.Do(start)
	if startErr != nil {
		t.Fatal(startErr)
	}
}

// create makes a database, a copy of the template `from` when it is not empty,
// drops it when the test finishes, and returns its connection URL.
func create(t testing.TB, from string) string {
	t.Helper()
	name := randomName("t_")
	stmt := "create database " + name
	if from != "" {
		stmt += " template " + from
	}
	if err := execAdmin(context.Background(), stmt); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(func() {
		_ = execAdmin(context.Background(), "drop database if exists "+name+" with (force)")
	})
	u, err := databaseURL(name)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// execAdmin runs one statement on the test server's own database.
func execAdmin(ctx context.Context, sql string) error {
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return fmt.Errorf("connect to test server: %w", err)
	}
	defer func() { _ = admin.Close(ctx) }()
	_, err = admin.Exec(ctx, sql)
	return err
}

// databaseURL is the test server's address with another database in it. pgx's
// ConnConfig.ConnString() returns the original string, so the name has to be
// replaced in the URL itself.
func databaseURL(name string) (string, error) {
	u, err := url.Parse(adminURL)
	if err != nil {
		return "", err
	}
	u.Path = "/" + name
	return u.String(), nil
}

// randomName returns a database name nobody else on the server uses.
func randomName(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
