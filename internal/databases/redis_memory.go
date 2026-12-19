// A Redis Stackstead runs and its memory (#1987).

package databases

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// RedisRoom is the room a Redis needs above its own memory limit (maxmemory)
// for its connections and its copy-on-write while it saves.
const RedisRoom = 64 << 20

// RedisCommandFor is the command a Redis or Valkey part runs with when it has
// no memory limit of its own but its part has one: its config file, and a
// maxmemory RedisRoom under the part's. Without it Redis grows until the
// part's limit kills it, and with its saved data it is killed again at each
// start (#1987). ok is false for every other part.
func RedisCommandFor(st services.Settings) (cmd []string, ok bool) {
	if len(st.Database) == 0 || st.MemoryBytes <= 2*RedisRoom {
		return nil, false
	}
	var d Settings
	if err := json.Unmarshal(st.Database, &d); err != nil || !RedisLike(d.Engine) || d.Redis.MaxmemoryBytes > 0 {
		return nil, false
	}
	return append(slices.Clone(st.Command), "--maxmemory", strconv.FormatInt(st.MemoryBytes-RedisRoom, 10)), true
}

// RedisFromCommand is what a Compose file's Redis command says of its memory
// (--maxmemory, --maxmemory-policy) and of saving (--save "", --appendonly),
// so a Redis Stackstead runs in its place keeps them (#1987). What it does
// not say, or says in a way Stackstead does not take, is left to the defaults.
func RedisFromCommand(cmd []string) RedisSettings {
	var r RedisSettings
	saveOff, aof := false, false
	for i := 0; i+1 < len(cmd); i++ {
		v := cmd[i+1]
		switch cmd[i] {
		case "--maxmemory":
			if b, ok := memoryBytes(v); ok {
				r.MaxmemoryBytes = b
			}
		case "--maxmemory-policy":
			if slices.Contains(redisPolicies, v) {
				r.Policy = v
			}
		case "--save":
			saveOff = v == ""
		case "--appendonly":
			aof = v == "yes"
		}
	}
	switch {
	case aof:
		r.Persistence = "aof"
	case saveOff:
		r.Persistence = "none"
	}
	return r
}

// memoryBytes reads a Redis memory size as Redis does: 1kb, 1mb and 1gb are
// powers of 1024; 1k, 1m and 1g are powers of 1000; a plain number is bytes.
func memoryBytes(v string) (int64, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	mult := int64(1)
	for _, u := range []struct {
		s string
		m int64
	}{{"gb", 1 << 30}, {"mb", 1 << 20}, {"kb", 1 << 10}, {"g", 1e9}, {"m", 1e6}, {"k", 1e3}, {"b", 1}} {
		if strings.HasSuffix(v, u.s) {
			v, mult = strings.TrimSuffix(v, u.s), u.m
			break
		}
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n * mult, true
}
