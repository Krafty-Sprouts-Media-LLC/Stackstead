// Tests for Valkey (#864): a database Stackstead runs beside Redis, with the
// same settings, config file and link, its own image and commands, and a
// version pin.
package databases_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestValkey_CreateRunsValkeyWithRedisSettings(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.db(t, "cache", "valkey", "9", map[string]any{"redis": map[string]any{"maxmemoryBytes": 268435456, "policy": "allkeys-lfu", "persistence": "aof"}})
	s, err := services.Get(ctx, f.pool, admin, f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Image != "valkey/valkey" || s.Tag != "9" {
		t.Fatalf("image = %q:%q", s.Image, s.Tag)
	}
	if strings.Join(s.Settings.Command, " ") != "valkey-server "+databases.RedisConfigFile {
		t.Fatalf("command = %v", s.Settings.Command)
	}
	if h := strings.Join(s.Settings.Health.Command, " "); !strings.Contains(h, "valkey-cli") || !strings.Contains(h, " ping") {
		t.Fatalf("health = %q", h)
	}
	if s.Settings.Port != 6379 || len(s.Settings.Volumes) != 1 || s.Settings.Volumes[0].Path != "/data" {
		t.Fatalf("settings = %+v", s.Settings)
	}
	res, _ := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
	if len(res.Files) != 1 || res.Files[0].Path != databases.RedisConfigFile {
		t.Fatalf("files = %+v", res.Files)
	}
	conf := string(res.Files[0].Content)
	for _, want := range []string{"requirepass ", "maxmemory 268435456", "maxmemory-policy allkeys-lfu", "appendonly yes"} {
		if !strings.Contains(conf, want) {
			t.Errorf("config is missing %q:\n%s", want, conf)
		}
	}
	// Versions offered: 9 for new ones, 8 for ones brought from elsewhere.
	f.db(t, "cache-8", "valkey", "8", nil)
	if _, err := f.exec(admin, "database.create", map[string]any{"environmentId": f.env, "name": "c7", "engine": "valkey", "version": "7"}); err == nil {
		t.Fatal("Valkey 7 was accepted")
	}
}

// A linked Valkey fills in REDIS_URL, as Redis does: apps speak to it the
// same way. A second one beside a Redis gets its own suffixed name.
func TestValkey_LinkFillsRedisURL(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	vk := f.db(t, "cache", "valkey", "9", nil)
	rd := f.db(t, "sessions", "redis", "8", nil)
	f.must(t, admin, "database.link", map[string]any{"databaseId": vk, "serviceIds": []uuid.UUID{f.web}})
	f.must(t, admin, "database.link", map[string]any{"databaseId": rd, "serviceIds": []uuid.UUID{f.web}})
	web, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	auto, err := databases.Automatic(f.box)(ctx, f.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	if u := auto["REDIS_URL"]; !strings.HasPrefix(u.Value, "redis://:") || !strings.HasSuffix(u.Value, "@cache:6379/0") || !u.Secret {
		t.Fatalf("REDIS_URL = %+v", u)
	}
	if u := auto["REDIS_URL_SESSIONS"]; !strings.HasSuffix(u.Value, "@sessions:6379/0") {
		t.Fatalf("automatic = %v", auto)
	}
}

func TestValkey_ChosenPasswordKeepsRedisRules(t *testing.T) {
	f := setup(t)
	id := f.createWith(t, "cache", databases.Settings{Engine: "valkey", Version: "8"}, "kept-from-dokploy")
	res, _ := variables.Resolve(context.Background(), f.pool, f.box, f.ws, id, nil, variables.Next)
	if len(res.Files) != 1 || !strings.Contains(string(res.Files[0].Content), "requirepass kept-from-dokploy\n") {
		t.Fatalf("valkey config = %+v", res.Files)
	}
}

func TestRedisLike(t *testing.T) {
	for engine, want := range map[string]bool{"redis": true, "valkey": true, "postgres": false, "": false} {
		if databases.RedisLike(engine) != want {
			t.Errorf("RedisLike(%q) = %v", engine, !want)
		}
	}
}

// A database row written before engines were named has an empty engine: it
// is a PostgreSQL (#1288), so its words never say "the newest  18".
func TestEngineNameOfAnOlderRowIsPostgreSQL(t *testing.T) {
	for engine, want := range map[string]string{"": "PostgreSQL", "postgres": "PostgreSQL", "redis": "Redis", "valkey": "Valkey"} {
		if got := databases.EngineName(engine); got != want {
			t.Errorf("EngineName(%q) = %q, want %q", engine, got, want)
		}
	}
}
