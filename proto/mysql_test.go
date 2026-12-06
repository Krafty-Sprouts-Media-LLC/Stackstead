package proto

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestMySQLServerFlags(t *testing.T) {
	has := func(f []string, s string) bool { return slices.Contains(f, s) }
	m := MySQLServerFlags(EngineMariaDB, "12.3", 512<<20)
	if !has(m, "--collation-server=utf8mb4_unicode_ci") || !has(m, "--character-set-collations=utf8mb4=utf8mb4_unicode_ci") ||
		!has(m, "--skip-log-bin") || !has(m, "--innodb-buffer-pool-size=268435456") || !has(m, "--max-connections=100") {
		t.Fatalf("MariaDB 12.3 at 512 MB = %v", m)
	}
	// 10.11 and 11.1 do not know character_set_collations: they would not start.
	for _, v := range []string{"10.11", "11.1"} {
		if f := MySQLServerFlags(EngineMariaDB, v, 0); slices.ContainsFunc(f, func(s string) bool { return strings.HasPrefix(s, "--character-set-collations") }) {
			t.Errorf("MariaDB %s = %v", v, f)
		}
	}
	if f := MySQLServerFlags(EngineMariaDB, "11.4", 0); !has(f, "--character-set-collations=utf8mb4=utf8mb4_unicode_ci") || slices.ContainsFunc(f, func(s string) bool { return strings.HasPrefix(s, "--innodb") }) {
		t.Errorf("MariaDB 11.4 with no limit = %v", f)
	}
	my := MySQLServerFlags(EngineMySQL, "8.4", 768<<20)
	if !has(my, "--collation-server=utf8mb4_0900_ai_ci") || !has(my, "--performance-schema=OFF") || has(my, "--character-set-collations=utf8mb4=utf8mb4_0900_ai_ci") {
		t.Fatalf("MySQL at 768 MB = %v", my)
	}
	if f := MySQLServerFlags(EngineMySQL, "8.4", 2<<30); has(f, "--performance-schema=OFF") || !has(f, "--max-connections=400") || !has(f, "--innodb-buffer-pool-size=1073741824") {
		t.Fatalf("MySQL at 2 GB = %v", f)
	}
	// The pool never goes under 32 MB; connections stay between 20 and 1000.
	if f := MySQLServerFlags(EngineMariaDB, "11.8", 32<<20); !has(f, "--innodb-buffer-pool-size=33554432") || !has(f, "--max-connections=20") {
		t.Fatalf("a tiny limit = %v", f)
	}
	if f := MySQLServerFlags(EngineMariaDB, "11.8", 64<<30); !has(f, "--max-connections=1000") {
		t.Fatalf("a huge limit = %v", f)
	}
}

func TestMySQLClientConfig(t *testing.T) {
	for _, pw := range []string{"plain123", `with "quote" and \back\`, "x=y#z;"} {
		conf := MySQLClientConfig("root", pw)
		if !strings.HasPrefix(conf, "[client]\nuser=\"root\"\n") || MySQLClientPassword(conf) != pw {
			t.Errorf("%q: %q reads back as %q", pw, conf, MySQLClientPassword(conf))
		}
	}
}

func TestMySQLNames(t *testing.T) {
	if MySQLClient(EngineMySQL) != "mysql" || MySQLClient(EngineMariaDB) != "mariadb" || MySQLDump(EngineMySQL) != "mysqldump" || MySQLDump(EngineMariaDB) != "mariadb-dump" {
		t.Fatal("client or dump names")
	}
	for _, d := range []string{"mysql", "SYS", "information_schema", "performance_schema"} {
		if !MySQLSystemDatabase(d) {
			t.Errorf("%s is the server's own", d)
		}
	}
	if MySQLSystemDatabase("shop") || !MySQLLike("mariadb") || !MySQLLike("mysql") || MySQLLike("postgres") {
		t.Fatal("system or engine names")
	}
	if !versionBefore("10.11", "11.2") || versionBefore("12.3", "11.2") || versionBefore("11.2", "11.2") {
		t.Fatal("versionBefore")
	}
}

// A dump doubles a BLOB (--hex-blob) in one INSERT: the server may hold no
// value larger than half of what a restore's load takes (#96 review).
func TestMySQLServerPacketIsHalfTheLoaders(t *testing.T) {
	if MySQLServerMaxPacketBytes*2 > MySQLMaxPacketBytes ||
		MySQLServerMaxPacket != "--max-allowed-packet="+strconv.Itoa(MySQLServerMaxPacketBytes) ||
		MySQLMaxPacket != "--max-allowed-packet="+strconv.Itoa(MySQLMaxPacketBytes) {
		t.Fatalf("server %s, loader %s", MySQLServerMaxPacket, MySQLMaxPacket)
	}
	for _, e := range []string{EngineMariaDB, EngineMySQL} {
		for _, mem := range []int64{0, 512 << 20, 8 << 30} {
			if f := MySQLServerFlags(e, "12.3", mem); !slices.Contains(f, MySQLServerMaxPacket) || slices.Contains(f, MySQLMaxPacket) {
				t.Errorf("%s at %d: server flags %v", e, mem, f)
			}
		}
	}
}
