// Changing how a Redis keeps its data (#116): the running Redis is made ready
// before it restarts with its new settings. A Redis started with appendonly
// yes and no append-only file yet starts empty: it does not read its
// snapshot (tested on redis:8.12, 2026-11-27). So the switch to aof turns
// appendonly on in the running Redis first, which writes the append-only
// file from the data it holds; a switch to rdb saves a snapshot first.
package proto

// JobRedisPersist readies a running Redis for a new persistence.
const JobRedisPersist JobKind = "redisPersist"

// RedisPersistJob is a JobRedisPersist's work: Persistence is the one it
// moves to, "aof" or "rdb". Service names the Redis.
type RedisPersistJob struct {
	Persistence string `json:"persistence"`
}
