package agent

import (
	"testing"
	"time"
)

// Valkey says redis_version:7.2.4 for its clients' sake and its own version
// in valkey_version (#1288): the version sent is Valkey's own, so the Update
// card does not come back after every update.
func TestParseRedisReadsValkeysOwnVersion(t *testing.T) {
	info := "# Server\nredis_version:7.2.4\nvalkey_version:9.0.2\nserver_name:valkey\n\n# Memory\nused_memory:1024\n\n# Keyspace\ndb0:keys=3,expires=0,avg_ttl=0\n"
	_, m, err := parseRedis(info, time.Now(), dbMark{})
	if err != nil {
		t.Fatal(err)
	}
	if m.version != "9.0.2" {
		t.Fatalf("version = %q, want 9.0.2", m.version)
	}
	_, m, err = parseRedis("# Server\nredis_version:8.0.0\n\n# Memory\nused_memory:1024\n\n# Keyspace\n", time.Now(), dbMark{})
	if err != nil || m.version != "8.0.0" {
		t.Fatalf("redis version = %q, %v", m.version, err)
	}
}
