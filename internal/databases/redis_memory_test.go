// A Redis Stackstead runs is never left to grow past its part's memory limit
// (#1987): with no memory limit of its own, it gets one under the part's at
// each deploy; and a Compose file's own Redis settings are kept on import.
package databases_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func redisPart(t *testing.T, r databases.RedisSettings, mem int64) services.Settings {
	t.Helper()
	b, err := json.Marshal(databases.Settings{Engine: databases.Redis, Version: "8", Redis: r})
	if err != nil {
		t.Fatal(err)
	}
	return services.Settings{Command: []string{"redis-server", databases.RedisConfigFile}, MemoryBytes: mem, Database: b}
}

func TestRedisGetsAMemoryLimitUnderItsParts(t *testing.T) {
	cmd, ok := databases.RedisCommandFor(redisPart(t, databases.RedisSettings{Policy: "noeviction"}, 256<<20))
	if !ok || !slices.Equal(cmd, []string{"redis-server", databases.RedisConfigFile, "--maxmemory", "201326592"}) {
		t.Fatalf("command %v, %v; want --maxmemory 192 MB under a 256 MB part", cmd, ok)
	}
	// Its own limit, or no part limit, is left as it is.
	if cmd, ok := databases.RedisCommandFor(redisPart(t, databases.RedisSettings{MaxmemoryBytes: 100 << 20}, 256<<20)); ok {
		t.Fatalf("a Redis with its own limit got %v", cmd)
	}
	if cmd, ok := databases.RedisCommandFor(redisPart(t, databases.RedisSettings{}, 0)); ok {
		t.Fatalf("a Redis with no part limit got %v", cmd)
	}
	// Too small a part to leave room is left alone; the settings say so.
	if cmd, ok := databases.RedisCommandFor(redisPart(t, databases.RedisSettings{}, 64<<20)); ok {
		t.Fatalf("a 64 MB Redis got %v", cmd)
	}
}

func TestRedisSettingsFromACommand(t *testing.T) {
	for _, c := range []struct {
		cmd  []string
		want databases.RedisSettings
	}{
		{[]string{"redis-server", "--maxmemory", "96mb", "--maxmemory-policy", "allkeys-lru", "--save", "", "--appendonly", "no"},
			databases.RedisSettings{MaxmemoryBytes: 96 << 20, Policy: "allkeys-lru", Persistence: "none"}},
		{[]string{"redis-server", "--appendonly", "yes", "--maxmemory", "1gb"}, databases.RedisSettings{MaxmemoryBytes: 1 << 30, Persistence: "aof"}},
		{[]string{"redis-server", "--maxmemory", "512m"}, databases.RedisSettings{MaxmemoryBytes: 512e6}},
		{[]string{"redis-server"}, databases.RedisSettings{}},
		{[]string{"valkey-server", "--maxmemory-policy", "nonsense"}, databases.RedisSettings{}},
	} {
		if got := databases.RedisFromCommand(c.cmd); got != c.want {
			t.Errorf("RedisFromCommand(%q) = %+v; want %+v", c.cmd, got, c.want)
		}
	}
}
