package agent

import (
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Only one INSERT, UPDATE, DELETE or REPLACE reaches the server: schema
// statements commit on their own, several statements could hide one, and a
// comment can run as code (decision 0020 section 3).
func TestMySQLChangeGate(t *testing.T) {
	for _, c := range []struct {
		sql, stmt, why string
	}{
		{"UPDATE posts SET title = 'a;b' WHERE id = 1;", "UPDATE posts SET title = 'a;b' WHERE id = 1", ""},
		{"  delete from `odd;name` where note = \"it's -- fine\"", "delete from `odd;name` where note = \"it's -- fine\"", ""},
		{"INSERT INTO t VALUES ('it''s', 'a\\'b')", "INSERT INTO t VALUES ('it''s', 'a\\'b')", ""},
		{"replace into t values (1)", "replace into t values (1)", ""},
		{"", "", "Type a statement"},
		{"ALTER TABLE posts ADD c int", "", "Only INSERT, UPDATE, DELETE or REPLACE"},
		{"DROP TABLE posts", "", "Use the terminal for DROP"},
		{"TRUNCATE posts", "", "Only INSERT"},
		{"(SELECT 1)", "", "Use the terminal for it"},
		{"UPDATE t SET a = 1; DROP TABLE t", "", "one statement at a time"},
		{"UPDATE t SET a = 1 /*!50000 ; DROP TABLE t */", "", "Take the comment out"},
		{"UPDATE t SET a = 1 -- x", "", "Take the comment out"},
		{"UPDATE t SET a = 1 # x", "", "Take the comment out"},
		{"UPDATE t SET a = 'open", "", "A quote is not closed"},
		// The client's own commands never reach it (security review).
		{"UPDATE t SET a = 1\nsystem rm -rf /", "UPDATE t SET a = 1 system rm -rf /", ""},
		{"UPDATE t SET a = 1 \\! ls", "", "backslash outside quotes"},
		{"UPDATE t SET a = 'two\nlines'", "", "cannot run over several lines"},
		{"UPDATE t\r\nSET a = 1\nWHERE id = 2", "UPDATE t  SET a = 1 WHERE id = 2", ""},
	} {
		stmt, why := mysqlChangeGate(c.sql)
		if stmt != c.stmt || (c.why == "" && why != "") || (c.why != "" && !strings.Contains(why, c.why)) {
			t.Errorf("%q = %q, %q; want %q, %q", c.sql, stmt, why, c.stmt, c.why)
		}
	}
}

// A try ends in ROLLBACK and a run in COMMIT, after the rows mark; MariaDB
// also limits the statement's time.
func TestMySQLChangeSQL(t *testing.T) {
	try := mysqlChangeSQL(proto.EngineMariaDB, "UPDATE t SET a = 1", true, 90*time.Second)
	for _, want := range []string{"'ANSI_QUOTES', ''", "'NO_BACKSLASH_ESCAPES', ''", "'ANSI', ''", "innodb_lock_wait_timeout = 10", "max_statement_time = 90", "START TRANSACTION;\nUPDATE t SET a = 1;\nSELECT CONCAT('stackstead-rows:', ROW_COUNT());\nROLLBACK;"} {
		if !strings.Contains(try, want) {
			t.Fatalf("try lacks %q:\n%s", want, try)
		}
	}
	run := mysqlChangeSQL(proto.EngineMySQL, "DELETE FROM t", false, 90*time.Second)
	if !strings.HasSuffix(run, "COMMIT;\n") || strings.Contains(run, "ROLLBACK") || strings.Contains(run, "max_statement_time") {
		t.Fatalf("run = %s", run)
	}
}

// Only a plain database name goes into root's GRANT.
func TestMySQLPlainName(t *testing.T) {
	for name, ok := range map[string]bool{"shop": true, "wp_site-2": true, "a`b": false, "x'; DROP USER root; --": false, "": false} {
		if mysqlPlainName.MatchString(name) != ok {
			t.Errorf("%q plain = %v, want %v", name, !ok, ok)
		}
	}
}
