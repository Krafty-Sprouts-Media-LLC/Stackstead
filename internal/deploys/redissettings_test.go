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
	out, err := f.call(admin, "database.redis.settings", map[string]any{"databaseId": rd, "persistence": "aof", "maxmemoryBytes": 256 << 20, "policy": "allkeys-lru"})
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
