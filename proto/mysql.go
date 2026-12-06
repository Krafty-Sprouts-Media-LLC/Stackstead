// MariaDB and MySQL as databases Stackstead runs (#96, decision 0020): one
// code path, "MySQL-like", for both, as Redis and Valkey share RedisLike.
// They differ in the image, the client and dump program, the version lines
// and the collation.
package proto

import (
	"slices"
	"strconv"
	"strings"
)

// Engine names of MariaDB and MySQL.
const (
	EngineMariaDB = "mariadb"
	EngineMySQL   = "mysql"
)

// MySQLLike says whether a database engine is MariaDB or MySQL.
func MySQLLike(engine string) bool {
	return engine == EngineMariaDB || engine == EngineMySQL
}

// MariaDBVersions are the MariaDB LTS lines Stackstead runs, newest first.
// A new part picks one of MariaDBNewVersions; the older two are kept for
// imports and parts that already run them, so an import never forces a
// line move (owner, 2026-12-06).
var MariaDBVersions = []string{"12.3", "11.8", "11.4", "10.11"}

// MariaDBNewVersions are the lines a new MariaDB part may pick.
var MariaDBNewVersions = []string{"12.3", "11.8"}

// MySQLVersions are the MySQL lines Stackstead runs: 8.4 LTS only (owner,
// 2026-12-06).
var MySQLVersions = []string{"8.4"}

// MySQLVersionsOf are the lines Stackstead runs for engine.
func MySQLVersionsOf(engine string) []string {
	if engine == EngineMySQL {
		return MySQLVersions
	}
	return MariaDBVersions
}

// MySQLClient is the engine's own client program: mariadb in MariaDB's
// image, mysql in MySQL's.
func MySQLClient(engine string) string {
	if engine == EngineMySQL {
		return "mysql"
	}
	return "mariadb"
}

// MySQLDump is the engine's own dump program.
func MySQLDump(engine string) string {
	if engine == EngineMySQL {
		return "mysqldump"
	}
	return "mariadb-dump"
}

// Paths inside a MySQL-like part. Both files are Stackstead's, mounted from
// secret variables: the root password the image reads at its first start,
// and the [client] file every program Stackstead runs inside the part signs
// in with, so the password is never in an argument or an environment.
const (
	MySQLRootPasswordFile = "/run/secrets/mysql_root_password"
	MySQLClientFile       = "/run/secrets/stackstead-client.cnf"
)

// MySQLPort is the port a MySQL-like part answers on, on its environment's
// private network only.
const MySQLPort = 3306

// MySQLSystemDatabases are the databases a dump, a count and a restore
// leave out: the server's own.
var MySQLSystemDatabases = []string{"mysql", "sys", "information_schema", "performance_schema"}

// MySQLSystemDatabase reports one of them.
func MySQLSystemDatabase(name string) bool {
	return slices.Contains(MySQLSystemDatabases, strings.ToLower(name))
}

// MySQLCollation is the collation a part's server and its new databases use:
// MariaDB's is pinned on every line, since 10.11 defaults to latin1 and 11.6
// changed utf8mb4's default to utf8mb4_uca1400_ai_ci, so data moved up a
// line keeps one collation (decision 0020, section 6). MySQL keeps its own.
func MySQLCollation(engine string) string {
	if engine == EngineMySQL {
		return "utf8mb4_0900_ai_ci"
	}
	return "utf8mb4_unicode_ci"
}

// MySQLServerFlags are the server options a part runs with, from its engine,
// line and memory limit (0: none). They go after the image's entrypoint,
// which passes options to the server.
//   - utf8mb4 and the collation; on MariaDB 11.2 and later also
//     character_set_collations, which otherwise overrides collation-server
//     for tables that name no collation (#1442, 3). Older lines do not know
//     the option and would not start.
//   - No binary log: point in time is not offered (section 2), and it saves
//     disk.
//   - InnoDB's buffer pool half the limit, connections scaled from 100 at
//     512 MB; on MySQL under 1 GB, performance_schema off, as it alone takes
//     a few hundred MB.
func MySQLServerFlags(engine, version string, memoryBytes int64) []string {
	coll := MySQLCollation(engine)
	out := []string{"--character-set-server=utf8mb4", "--collation-server=" + coll}
	if engine == EngineMariaDB && !versionBefore(version, "11.2") {
		out = append(out, "--character-set-collations=utf8mb4="+coll)
	}
	// The largest packet the server takes, so no value it holds is larger:
	// 16 MB, MariaDB's own default, on both engines. The dump writes a row
	// as one INSERT and --hex-blob doubles a BLOB, so a value at the limit
	// is a 32 MB statement that a restore must load in its 512 MB copy:
	// tested on every line. A 60 MB one got such a copy killed for memory.
	// A larger value is refused by the database, with its own error, when
	// the app writes it (#96 review).
	out = append(out, "--skip-log-bin", MySQLServerMaxPacket)
	if memoryBytes > 0 {
		const mb = 1 << 20
		pool := memoryBytes / 2 / mb * mb
		pool = max(pool, 32*mb)
		conns := max(int64(20), min(int64(1000), 100*memoryBytes/(512*mb)))
		out = append(out, "--innodb-buffer-pool-size="+strconv.FormatInt(pool, 10), "--max-connections="+strconv.FormatInt(conns, 10))
		if engine == EngineMySQL && memoryBytes < 1<<30 {
			out = append(out, "--performance-schema=OFF")
		}
	}
	return out
}

// MySQLMaxPacket is the packet limit of Stackstead's own clients and the
// dump: 1 GB, the most there is. MySQLServerMaxPacket is the server's,
// at most half of it, so every row a dump writes loads again.
// MySQLServerMaxPacket is the server's (16 MB): at most half of the
// loader's, as a row near it is twice that in the dump. A restore raises
// its copy's to the loader's while the dump loads.
const (
	MySQLMaxPacketBytes       = 1 << 30
	MySQLMaxPacket            = "--max-allowed-packet=1073741824"
	MySQLServerMaxPacketBytes = 16 << 20
	MySQLServerMaxPacket      = "--max-allowed-packet=16777216"
)

// versionBefore reports whether line a ("10.11") is before b ("11.2"),
// number by number.
func versionBefore(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(as), len(bs)) {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// MySQLClientConfig is the [client] file for user and password: the
// password quoted, as option files read it.
func MySQLClientConfig(user, password string) string {
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace
	return "[client]\nuser=\"" + esc(user) + "\"\npassword=\"" + esc(password) + "\"\n"
}

// MySQLClientPassword reads the password back from a [client] file.
func MySQLClientPassword(conf string) string {
	for _, line := range strings.Split(conf, "\n") {
		v, ok := strings.CutPrefix(strings.TrimSpace(line), "password=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
			v = strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(v)
		}
		return v
	}
	return ""
}
