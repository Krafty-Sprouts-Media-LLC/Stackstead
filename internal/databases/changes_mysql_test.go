package databases_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
)

// #96 review: MariaDB and MySQL quote strings in "..." too, and escape with a
// backslash: a password there never reaches Activity, and a ";" inside a
// string is not a second statement.
func TestMySQLChangesReadByTheirOwnQuoting(t *testing.T) {
	got := databases.ActivitySQLFor("mariadb", `UPDATE wp_users SET user_pass = MD5("hunter2") WHERE ID = 1`)
	if strings.Contains(got, "hunter2") {
		t.Fatalf("activity = %q", got)
	}
	got = databases.ActivitySQLFor("mysql", `UPDATE wp_users SET user_pass = 'it\'s hunter2' WHERE ID = 1`)
	if strings.Contains(got, "hunter2") {
		t.Fatalf("activity = %q", got)
	}
	if _, err := databases.ReadChangeFor("mariadb", `UPDATE wp_options SET option_value = "a:1:{s:1:\"x\";i:1;}" WHERE option_id = 3`); err != nil {
		t.Fatalf("a ; inside a \"...\" string: %v", err)
	}
	ch, err := databases.ReadChangeFor("mysql", `UPDATE t SET a = 'x\' WHERE \''`)
	if err != nil || ch.Table != "t" {
		t.Fatalf("a WHERE inside a string = %+v, %v; want every row of t", ch, err)
	}
	// PostgreSQL keeps its own rules.
	if got := databases.ActivitySQLFor("postgres", `UPDATE users SET pw = 'x' WHERE id = 1`); strings.Contains(got, "'x'") {
		t.Fatalf("postgres activity = %q", got)
	}
}
