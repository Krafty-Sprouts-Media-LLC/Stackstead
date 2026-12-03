// Database engines that speak the Redis protocol (#864): Redis, and Valkey,
// its open fork. Backups, restores, the numbers, imports and the terminal
// treat them alike; only the image and its commands differ.
package proto

// Engine names of the Redis family.
const (
	EngineRedis  = "redis"
	EngineValkey = "valkey"
)

// RedisLike says whether a database engine speaks the Redis protocol and
// keeps its data the Redis way (one dump.rdb or appendonly files in /data).
func RedisLike(engine string) bool {
	return engine == EngineRedis || engine == EngineValkey
}

// RedisCLIShell runs a Redis-family database's own client inside its
// container, in a shell command: valkey-cli in Valkey's image, redis-cli in
// Redis's. Both read the password from REDISCLI_AUTH.
const RedisCLIShell = `"$(command -v valkey-cli || echo redis-cli)"`

// RedisServers are the server commands of the Redis family.
var RedisServers = []string{"redis-server", "valkey-server"}

// RedisServer is the server command of a Redis-family engine.
func RedisServer(engine string) string {
	if engine == EngineValkey {
		return "valkey-server"
	}
	return "redis-server"
}
