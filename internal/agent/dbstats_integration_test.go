// The engine readers against a real PostgreSQL and Redis: the numbers are
// read, the size grows after an insert, the cache share stays between 0 and
// 100, and Redis's keys and memory come back. It needs Docker on Linux
// (make test-docker PKGS=./internal/agent/).
package agent

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// realDatabase starts image with env and cmd, and returns the Docker driver
// and the container's name, for ExecIn.
func realDatabase(t *testing.T, image string, env map[string]string, cmd []string, ready wait.Strategy) (*docker.Driver, string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("real databases run on Linux (make test-docker PKGS=./internal/agent/)")
	}
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{Image: image, Env: env, Cmd: cmd, WaitingFor: ready},
		Started:          true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Terminate(context.Background()) })
	name, err := c.Name(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return d, name[1:] // Docker names start with /
}

func TestPostgresStats(t *testing.T) {
	d, name := realDatabase(t, "postgres:18", map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders", "POSTGRES_PASSWORD": "pw"}, nil,
		wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute))
	ctx := context.Background()
	t0 := time.Now()
	first, mark, err := readPostgres(ctx, d, name, "shop", "orders", t0, dbMark{})
	if err != nil {
		t.Fatal(err)
	}
	if first["max_connections"] < 1 || first["connections"] < 0 || first["size_bytes"] <= 0 {
		t.Fatalf("first read = %v", first)
	}
	var out bytes.Buffer
	if _, err := d.ExecIn(ctx, name, []string{"psql", "-U", "shop", "-d", "orders", "-c",
		"create table t as select g, repeat('x', 200) as pad from generate_series(1, 20000) g; select count(*) from t; select count(*) from t;"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	second, _, err := readPostgres(ctx, d, name, "shop", "orders", t0.Add(time.Minute), mark)
	if err != nil {
		t.Fatal(err)
	}
	if second["size_bytes"] <= first["size_bytes"] {
		t.Fatalf("size %v after an insert, was %v", second["size_bytes"], first["size_bytes"])
	}
	if c, ok := second["cache_hit_pct"]; !ok || c < 0 || c > 100 {
		t.Fatalf("cache share = %v (%v)", c, ok)
	}
	if q, ok := second["queries_per_s"]; !ok || q <= 0 {
		t.Fatalf("queries a second = %v (%v)", q, ok)
	}
}

func TestRedisStats(t *testing.T) {
	d, name := realDatabase(t, "redis:8", nil,
		[]string{"sh", "-c", "mkdir -p /usr/local/etc/redis && printf 'requirepass pw\\nmaxmemory 134217728\\n' > " + redisConfigFile + " && exec redis-server " + redisConfigFile},
		wait.ForLog("Ready to accept connections").WithStartupTimeout(time.Minute))
	ctx := context.Background()
	var out bytes.Buffer
	if _, err := d.ExecIn(ctx, name, []string{"sh", "-c", redisAuth + "redis-cli SET a 1 && " + redisAuth + "redis-cli SET b 2 && " + redisAuth + "redis-cli GET a"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	first, mark, err := readRedis(ctx, d, name, t0, dbMark{})
	if err != nil {
		t.Fatal(err)
	}
	if first["keys"] != 2 || first["mem_used"] <= 0 || first["mem_max"] != 134217728 {
		t.Fatalf("first read = %v", first)
	}
	second, _, err := readRedis(ctx, d, name, t0.Add(time.Minute), mark)
	if err != nil {
		t.Fatal(err)
	}
	if second["evicted"] != 0 {
		t.Fatalf("keys pushed out = %v, want 0", second["evicted"])
	}
}

// A real Valkey 9 (#1288): valkey-cli signs in with the password from the
// config file, its keys and memory come back, and the version is Valkey's
// own, never the 7.2.4 it reports as redis_version.
func TestValkeyStats(t *testing.T) {
	d, name := realDatabase(t, "valkey/valkey:9", nil,
		[]string{"sh", "-c", "mkdir -p /usr/local/etc/redis && printf 'requirepass pw\\nmaxmemory 134217728\\n' > " + redisConfigFile + " && exec valkey-server " + redisConfigFile},
		wait.ForLog("Ready to accept connections").WithStartupTimeout(time.Minute))
	ctx := context.Background()
	var out bytes.Buffer
	if _, err := d.ExecIn(ctx, name, []string{"sh", "-c", redisAuth + proto.RedisCLIShell + " SET a 1 && " + redisAuth + proto.RedisCLIShell + " SET b 2"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	first, mark, err := readRedis(ctx, d, name, time.Now(), dbMark{})
	if err != nil {
		t.Fatalf("%v (%s)", err, out.String())
	}
	if first["keys"] != 2 || first["mem_used"] <= 0 || first["mem_max"] != 134217728 {
		t.Fatalf("first read = %v", first)
	}
	if !strings.HasPrefix(mark.version, "9.") {
		t.Fatalf("version = %q, want Valkey's own 9.x", mark.version)
	}
}

func TestWholeTableMarked(t *testing.T) {
	d, name := realDatabase(t, "postgres:18", map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders", "POSTGRES_PASSWORD": "pw"},
		[]string{"postgres", "-c", "shared_preload_libraries=pg_stat_statements"},
		wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute))
	ctx := context.Background()
	var out bytes.Buffer
	run := func(sql string) string {
		t.Helper()
		out.Reset()
		if stderr, err := d.ExecIn(ctx, name, []string{"psql", "-U", "shop", "-d", "orders", "-qtA", "-v", "ON_ERROR_STOP=1", "-c", sql}, nil, &out); err != nil {
			t.Fatalf("%s: %v %s", sql, err, stderr)
		}
		return strings.TrimSpace(out.String())
	}
	where := "select n.nspname from pg_extension e join pg_namespace n on n.oid = e.extnamespace where e.extname = 'pg_stat_statements'"
	inPublic := "select count(*) from pg_class where relnamespace = 'public'::regnamespace"
	// The first read makes the extension, so it counts from here, and in a
	// schema of Stackstead's own: the app's stays empty (#2027).
	if set, err := readStatements(ctx, d, name, "shop", "orders", true); err != nil || !set.On {
		t.Fatalf("first read = %+v, %v", set, err)
	}
	if at, n := run(where), run(inPublic); at != "stackstead" || n != "0" {
		t.Fatalf("the extension is in %q with %s things in public; want stackstead and none", at, n)
	}
	// One an earlier helper left in public: read where it is in an app's own
	// container, and moved out in a part Stackstead manages.
	run("alter extension pg_stat_statements set schema public")
	if set, err := readStatements(ctx, d, name, "shop", "orders", false); err != nil || !set.On || run(where) != "public" {
		t.Fatalf("in an app's own container = %+v, %v, in %s; want read and left alone", set, err, run(where))
	}
	if set, err := readStatements(ctx, d, name, "shop", "orders", true); err != nil || !set.On {
		t.Fatalf("moving = %+v, %v", set, err)
	}
	if at, n := run(where), run(inPublic); at != "stackstead" || n != "0" {
		t.Fatalf("after moving it is in %q with %s things in public", at, n)
	}
	out.Reset()
	if _, err := d.ExecIn(ctx, name, []string{"psql", "-U", "shop", "-d", "orders", "-c",
		`create table big as select g as id, g % 7 as k from generate_series(1, 20000) g;
		 create unique index on big (id); analyze big;
		 select count(*) from big; select count(*) from big; select k from big where id = 42;
		 delete from big where id = 1;`}, nil, &out); err != nil {
		t.Fatal(err)
	}
	set, err := readStatements(ctx, d, name, "shop", "orders", true)
	if err != nil {
		t.Fatal(err)
	}
	var count, lookup *bool
	for _, r := range set.Rows {
		w := r.WholeTable
		switch {
		case strings.HasPrefix(r.Query, "/* stackstead */"):
			t.Fatalf("Stackstead's own read is listed: %q", r.Query)
		case r.Query == "select count(*) from big":
			count = &w
			if r.Calls != 2 {
				t.Fatalf("calls = %d", r.Calls)
			}
		case strings.HasPrefix(r.Query, "select k from big where id ="):
			lookup = &w
		}
	}
	if count == nil || !*count {
		t.Fatalf("a count over 20,000 rows is not marked: %+v", set.Rows)
	}
	if lookup == nil || *lookup {
		t.Fatalf("an index lookup is marked or missing: %+v", set.Rows)
	}
	// Nothing was changed by reading: the row deleted is the only change.
	out.Reset()
	if _, err := d.ExecIn(ctx, name, []string{"psql", "-U", "shop", "-d", "orders", "-tAc", "select count(*) from big"}, nil, &out); err != nil || strings.TrimSpace(out.String()) != "19999" {
		t.Fatalf("rows = %q, %v", out.String(), err)
	}
}

func TestStatementsOffSaysOff(t *testing.T) {
	d, name := realDatabase(t, "postgres:18", map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders", "POSTGRES_PASSWORD": "pw"}, nil,
		wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute))
	set, err := readStatements(context.Background(), d, name, "shop", "orders", true)
	if err != nil || set.On || len(set.Rows) != 0 {
		t.Fatalf("without the library = %+v, %v; want off, no error", set, err)
	}
}
