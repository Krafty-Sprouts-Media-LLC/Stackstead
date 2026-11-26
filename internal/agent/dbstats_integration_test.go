// The engine readers against a real PostgreSQL and Redis: the numbers are
// read, the size grows after an insert, the cache share stays between 0 and
// 100, and Redis's keys and memory come back. It needs Docker on Linux
// (make test-docker PKGS=./internal/agent/).
package agent

import (
	"bytes"
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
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
