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
// Redis's. Put RedisAuth before it for the password.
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

// RedisAuth is a shell prefix that hands the database's password, read from
// its config file inside the container, to the client that follows it:
// redis-cli reads REDISCLI_AUTH and valkey-cli VALKEYCLI_AUTH, so both are
// set. The password never reaches the command line. confFile is Stackstead's
// own fixed path, never user input.
func RedisAuth(confFile string) string {
	read := `"$(sed -n 's/^requirepass //p' ` + confFile + ` 2>/dev/null)"`
	return `REDISCLI_AUTH=` + read + ` VALKEYCLI_AUTH=` + read + ` `
}

// ValkeyVersions are the Valkey majors Stackstead runs, newest first.
var ValkeyVersions = []string{"9", "8"}

// ValkeyVersion is the Valkey Stackstead runs for an image tag: the one that
// can read that image's data. latest and tags without a number are the newest
// (9); 8 and older are 8, since Valkey 8 loads Valkey 7.2's data.
func ValkeyVersion(tag string) string {
	n := 0
	digits := 0
	for _, r := range tag {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
		if digits++; digits > 3 {
			break
		}
	}
	if digits == 0 || n >= 9 {
		return "9"
	}
	return "8"
}
