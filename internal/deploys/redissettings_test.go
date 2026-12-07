// #116: a Redis's settings change after it was made. A move to aof readies
// the running Redis first and changes nothing when that fails; then the
// config file (password kept) and settings change and it restarts once.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestRedisSettingsChange(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	rd := oldDatabase(t, f, "cache", "redis")
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &rd, "REDIS_CONFIG", "requirepass s3cret\nmaxmemory-policy noeviction\n",
		variables.Meta{Secret: true, AsFile: "/usr/local/etc/redis/stackstead.conf", Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := variables.ApplyNext(ctx, f.pool, f.ws, f.env, rd); err != nil {
		t.Fatal(err)
	}
	admin := dev
	admin.Role = tenancy.RoleAdmin
	if _, err := f.call(dev, "database.redis.settings", map[string]any{"databaseId": rd, "persistence": "aof"}); err == nil {
		t.Fatal("a developer changed Redis settings")
	}
	// Readying fails: nothing changes, no deploy.
	h.fail[proto.JobRedisPersist] = "Redis did not turn on its append-only file."
	if _, err := f.call(admin, "database.redis.settings", map[string]any{"databaseId": rd, "persistence": "aof"}); err == nil || !strings.Contains(err.Error(), "Nothing was changed") {
		t.Fatalf("a failed readying = %v", err)
	}
	if conf, _ := variables.ValueOf(ctx, f.pool, f.box, f.ws, rd, "REDIS_CONFIG"); strings.Contains(conf, "appendonly yes") {
		t.Fatal("the config changed although Redis was not readied")
	}
	delete(h.fail, proto.JobRedisPersist)
	// A limit set on a Redis not read lately: asked first (#116 review).
	if _, err := f.call(admin, "database.redis.settings", map[string]any{"databaseId": rd, "persistence": "aof", "maxmemoryBytes": 256 << 20, "policy": "allkeys-lru"}); err == nil || !strings.HasSuffix(err.Error(), deploys.RedisConfirmWords) {
		t.Fatalf("an unread Redis given a limit = %v", err)
	}
	out, err := f.call(admin, "database.redis.settings", map[string]any{"databaseId": rd, "persistence": "aof", "maxmemoryBytes": 256 << 20, "policy": "allkeys-lru", "confirm": true})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	steps := h.kinds()
	if ready, start := slices.Index(steps, string(proto.JobRedisPersist)), slices.Index(steps, "start"); ready < 0 || start < ready {
		t.Fatalf("steps = %v, want Redis readied before it restarts", steps)
	}
	conf, err := variables.ValueOf(ctx, f.pool, f.box, f.ws, rd, "REDIS_CONFIG")
	if err != nil || !strings.Contains(conf, "requirepass s3cret") || !strings.Contains(conf, "appendonly yes") ||
		!strings.Contains(conf, "maxmemory 268435456") || !strings.Contains(conf, "maxmemory-policy allkeys-lru") {
		t.Fatalf("config = %q %v", conf, err)
	}
	if _, err := f.call(admin, "database.redis.settings", map[string]any{"databaseId": rd, "persistence": "aof", "maxmemoryBytes": 256 << 20, "policy": "allkeys-lru"}); err == nil {
		t.Fatal("the same settings were saved again")
	}
}

// redisWorld is a running Redis with a 512 MB limit and noeviction, whose
// last read says it holds held bytes.
func redisWorld(t *testing.T, held int64) (*fixture, *deploys.Engine, uuid.UUID) {
	t.Helper()
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	rd := oldDatabase(t, f, "cache", "redis")
	if _, err := f.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,redis}', '{"maxmemoryBytes": 536870912, "policy": "noeviction", "persistence": "rdb"}'),
		live_settings = jsonb_set(live_settings, '{database,redis}', '{"maxmemoryBytes": 536870912, "policy": "noeviction", "persistence": "rdb"}') where id = $1`, rd); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &rd, "REDIS_CONFIG", "requirepass s3cret\nmaxmemory 536870912\nmaxmemory-policy noeviction\n",
		variables.Meta{Secret: true, AsFile: "/usr/local/etc/redis/stackstead.conf", Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := variables.ApplyNext(ctx, f.pool, f.ws, f.env, rd); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into database_samples (service_id, server_id, at, name, value)
		select $1, server_id, now() - interval '1 minute', 'mem_used', $2 from environments where id = $3`, rd, held, f.env); err != nil {
		t.Fatal(err)
	}
	return f, e, rd
}

// #116 review: a limit below what Redis holds is refused with noeviction
// (every write would fail), and with an evicting policy says how much goes
// and needs a yes; nothing changes until then.
func TestRedisLimitBelowWhatItHolds(t *testing.T) {
	f, e, rd := redisWorld(t, 500<<20)
	ctx := context.Background()
	admin := dev
	admin.Role = tenancy.RoleAdmin
	_, err := f.call(admin, "database.redis.settings", map[string]any{"databaseId": rd, "maxmemoryBytes": 64 << 20})
	if err == nil || !strings.Contains(err.Error(), "cache holds 500 MB now, more than 64 MB. With noeviction it would refuse every write") {
		t.Fatalf("noeviction under what it holds = %v", err)
	}
	ask := map[string]any{"databaseId": rd, "maxmemoryBytes": 64 << 20, "policy": "allkeys-lru"}
	_, err = f.call(admin, "database.redis.settings", ask)
	if err == nil || !strings.Contains(err.Error(), "cache holds 500 MB now. Under a 64 MB limit it deletes keys (allkeys-lru) until it fits: about 436 MB goes") ||
		!strings.HasSuffix(err.Error(), deploys.RedisConfirmWords) {
		t.Fatalf("evicting under what it holds = %v", err)
	}
	if conf, _ := variables.ValueOf(ctx, f.pool, f.box, f.ws, rd, "REDIS_CONFIG"); !strings.Contains(conf, "maxmemory 536870912") {
		t.Fatalf("changed before a yes: %q", conf)
	}
	ask["confirm"] = true
	out, err := f.call(admin, "database.redis.settings", ask)
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	var summary string
	_ = f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'database.redis.settings' order by at desc limit 1`, f.ws).Scan(&summary)
	if !strings.Contains(summary, "keys over the new limit are deleted (allkeys-lru)") || strings.Contains(summary, "its data stays") {
		t.Fatalf("activity = %q", summary)
	}
}

// #116 review: a move to an evicting policy on a Redis near its limit asks
// first, and names the other changes its restart takes along; one with room
// goes ahead without asking.
func TestRedisEvictingPolicyNearTheLimit(t *testing.T) {
	f, _, rd := redisWorld(t, 500<<20)
	ctx := context.Background()
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &rd, "EXTRA_FLAG", "1", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	_, err := f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "policy": "allkeys-lru"})
	if err == nil || !strings.Contains(err.Error(), "cache holds 500 MB of its 512 MB limit. With allkeys-lru it deletes keys to make room when full") ||
		!strings.Contains(err.Error(), "The restart also applies the other changes waiting for cache: EXTRA_FLAG.") {
		t.Fatalf("evicting near the limit = %v", err)
	}

	f2, e2, rd2 := redisWorld(t, 10<<20)
	out, err := f2.call(owner, "database.redis.settings", map[string]any{"databaseId": rd2, "policy": "allkeys-lru"})
	if err != nil {
		t.Fatalf("evicting with room = %v", err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := e2.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil {
		t.Fatal(err)
	}
	// A higher limit loses nothing: no question.
	if _, err := f2.call(owner, "database.redis.settings", map[string]any{"databaseId": rd2, "maxmemoryBytes": 768 << 20}); err != nil {
		t.Fatalf("a higher limit = %v", err)
	}
}
