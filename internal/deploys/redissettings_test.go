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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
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
	if !strings.Contains(summary, "keys over the new limit, about 436 MB, are deleted (allkeys-lru)") || strings.Contains(summary, "its data stays") {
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
	if err == nil || !strings.Contains(err.Error(), "cache holds 500 MB of its 512 MB limit. With allkeys-lru, when full it deletes keys (allkeys-lru) until it fits.") ||
		!strings.Contains(err.Error(), `The restart also applies the other changes waiting for cache: the variable EXTRA_FLAG, set to "1".`) {
		t.Fatalf("evicting near the limit = %v", err)
	}

	// volatile-* deletes only keys with an expiry, and says so.
	_, err = f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "policy": "volatile-lru"})
	if err == nil || !strings.Contains(err.Error(), "With volatile-lru, when full it deletes keys that have an expiry (volatile-lru) until it fits, and refuses writes if those are not enough.") {
		t.Fatalf("volatile near the limit = %v", err)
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

// #116 review 2: a reading older than 3 minutes (#1494 item 13) is no reading. A lower limit
// with noeviction is then refused (it would refuse every write if it holds
// more); with an evicting policy it asks, and noeviction is never said to
// delete keys.
func TestRedisLowerLimitWithAnOldReading(t *testing.T) {
	f, e, rd := redisWorld(t, 500<<20)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update database_samples set at = now() - interval '20 minutes' where service_id = $1`, rd); err != nil {
		t.Fatal(err)
	}
	_, err := f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "maxmemoryBytes": 64 << 20, "confirm": true})
	if err == nil || !strings.Contains(err.Error(), "Stackstead has not read how much cache holds in the last 3 minutes, so a lower limit was not applied: if it holds more than 64 MB, with noeviction it would refuse every write") ||
		strings.Contains(err.Error(), "deletes keys") {
		t.Fatalf("noeviction with an old reading = %v", err)
	}
	ask := map[string]any{"databaseId": rd, "maxmemoryBytes": 64 << 20, "policy": "allkeys-lru"}
	_, err = f.call(owner, "database.redis.settings", ask)
	if err == nil || !strings.Contains(err.Error(), "If it holds more than 64 MB, after the restart it deletes keys (allkeys-lru) until it fits.") {
		t.Fatalf("evicting with an old reading = %v", err)
	}
	ask["confirm"] = true
	out, err := f.call(owner, "database.redis.settings", ask)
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
	if !strings.Contains(summary, "any keys over the new limit are deleted (allkeys-lru)") {
		t.Fatalf("activity = %q", summary)
	}
}

// #116 review 2: whatever the change, the other staged changes its restart
// applies are named first, with before and after: its own settings and the
// variables it resolves, shared ones too. A staged tag is not applied (the
// deploy keeps the live tag), so it is not named; neither is a shared
// variable limited to another part, nor a secret's value. Activity says
// what went along.
func TestRedisChangeNamesWhatGoesAlong(t *testing.T) {
	f, e, rd := redisWorld(t, 10<<20)
	ctx := context.Background()
	other := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `update services set tag = '19', settings = jsonb_set(settings, '{replicas}', '2') where id = $1`, rd); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, nil, "LOG_LEVEL", "debug", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, nil, "ONLY_WEB", "x", variables.Meta{Version: 1, LimitedTo: []uuid.UUID{other}}); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &rd, "TOKEN", "hidden-value", variables.Meta{Secret: true, Version: 1}); err != nil {
		t.Fatal(err)
	}
	// A safe change (a higher limit) asks too, because of what goes along.
	in := map[string]any{"databaseId": rd, "maxmemoryBytes": 768 << 20}
	_, err := f.call(owner, "database.redis.settings", in)
	if err == nil {
		t.Fatal("a change with other staged changes went ahead without asking")
	}
	msg := err.Error()
	for _, want := range []string{"The restart also applies the other changes waiting for cache:", `its setting replicas, from "1" to "2"`,
		`the shared variable LOG_LEVEL, set to "debug"`, "the variable TOKEN, added (secret)", deploys.RedisConfirmWords} {
		if !strings.Contains(msg, want) {
			t.Fatalf("words lack %q: %s", want, msg)
		}
	}
	for _, not := range []string{"tag", "19", "ONLY_WEB", "hidden-value", "REDIS_CONFIG"} {
		if strings.Contains(msg, not) {
			t.Fatalf("words name %q: %s", not, msg)
		}
	}
	in["confirm"] = true
	out, err := f.call(owner, "database.redis.settings", in)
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
	if !strings.Contains(summary, "its data stays. The restart also applied: ") || !strings.Contains(summary, "LOG_LEVEL") {
		t.Fatalf("activity = %q", summary)
	}
	s, _ := services.Get(ctx, f.pool, owner, f.ws, rd)
	if strings.HasPrefix(s.LiveTag, "19") {
		t.Fatalf("the staged tag went live: %s", s.LiveTag)
	}
	// Not applied, and not thrown away either: it still waits for a deploy.
	if s.Tag != "19" {
		t.Fatalf("the staged tag is %q after the change, want 19 still staged", s.Tag)
	}
}

// #116 review round 2: with a staged image change too, the tag staged with
// it is not thrown away by a Redis settings change.
func TestRedisChangeKeepsATagStagedWithAnImage(t *testing.T) {
	f, e, rd := redisWorld(t, 10<<20)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set image = 'valkey/valkey', tag = '9' where id = $1`, rd); err != nil {
		t.Fatal(err)
	}
	out, err := f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "maxmemoryBytes": 768 << 20, "confirm": true})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	s, _ := services.Get(ctx, f.pool, owner, f.ws, rd)
	if s.Tag != "9" || s.Image != "valkey/valkey" {
		t.Fatalf("staged %s:%s after the change, want valkey/valkey:9 still staged", s.Image, s.Tag)
	}
}

// #1494 item 14: a lower limit just above what Redis holds leaves it no
// room: within 90% of the new limit it asks first.
func TestRedisLowerLimitCloseToWhatItHolds(t *testing.T) {
	f, _, rd := redisWorld(t, 60<<20)
	_, err := f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "maxmemoryBytes": 64 << 20})
	if err == nil || !strings.Contains(err.Error(), "cache holds 60 MB now, close to the new 64 MB limit. When full it keeps every key and refuses every write.") ||
		!strings.HasSuffix(err.Error(), deploys.RedisConfirmWords) {
		t.Fatalf("a limit close to what it holds = %v", err)
	}
	if _, err := f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "maxmemoryBytes": 64 << 20, "confirm": true}); err != nil {
		t.Fatalf("confirmed = %v", err)
	}
}

// #1494 item 15: from a policy that deletes keys to noeviction, on a Redis
// near its limit, asks first: once full, every write is refused.
func TestRedisNoevictionNearTheLimitAsks(t *testing.T) {
	f, _, rd := redisWorld(t, 500<<20)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,redis,policy}', '"allkeys-lru"'),
		live_settings = jsonb_set(live_settings, '{database,redis,policy}', '"allkeys-lru"') where id = $1`, rd); err != nil {
		t.Fatal(err)
	}
	_, err := f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "policy": "noeviction"})
	if err == nil || !strings.Contains(err.Error(), "cache holds 500 MB of its 512 MB limit. With noeviction, when full it keeps every key and refuses every write.") {
		t.Fatalf("noeviction near the limit = %v", err)
	}
}

// #1494 item 14, the edge: a lower limit asks from 90% of the new limit and
// not before (89% of 100 MB goes through; 90% asks).
func TestRedisNearBoundaryIsNinetyPercent(t *testing.T) {
	f, _, rd := redisWorld(t, 89<<20)
	if _, err := f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "maxmemoryBytes": 100 << 20}); err != nil {
		t.Fatalf("89%% of the new limit = %v", err)
	}
	f2, _, rd2 := redisWorld(t, 90<<20)
	_, err := f2.call(owner, "database.redis.settings", map[string]any{"databaseId": rd2, "maxmemoryBytes": 100 << 20})
	if err == nil || !strings.HasSuffix(err.Error(), deploys.RedisConfirmWords) {
		t.Fatalf("90%% of the new limit = %v", err)
	}
}

// #1494 item 15, the quiet cases: staying on noeviction with a higher limit,
// or changing only how it keeps data, asks nothing about a full Redis.
func TestRedisChangesThatDoNotFillItAskNothing(t *testing.T) {
	f, _, rd := redisWorld(t, 500<<20)
	if _, err := f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "policy": "noeviction", "maxmemoryBytes": 768 << 20}); err != nil {
		t.Fatalf("noeviction to noeviction near the limit = %v", err)
	}
	f2, _, rd2 := redisWorld(t, 500<<20)
	if _, err := f2.call(owner, "database.redis.settings", map[string]any{"databaseId": rd2, "persistence": "aof"}); err != nil {
		t.Fatalf("a persistence-only change = %v", err)
	}
}

// #1494 item 13: a reading 3 to 15 minutes old is no reading any more (it
// was one before the window went from 15 to 3 minutes).
func TestRedisFiveMinuteOldReadingCountsAsUnknown(t *testing.T) {
	f, _, rd := redisWorld(t, 500<<20)
	if _, err := f.pool.Exec(context.Background(), `update database_samples set at = now() - interval '5 minutes' where service_id = $1`, rd); err != nil {
		t.Fatal(err)
	}
	_, err := f.call(owner, "database.redis.settings", map[string]any{"databaseId": rd, "maxmemoryBytes": 64 << 20})
	if err == nil || !strings.Contains(err.Error(), "has not read how much cache holds in the last 3 minutes") {
		t.Fatalf("a 5 minute old reading = %v", err)
	}
}
