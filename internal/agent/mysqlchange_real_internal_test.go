package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// change tries (try) or runs one statement in p, as the control server asks.
func (p *mysqlPart) change(t *testing.T, sql string, try bool) *proto.DBQueryResult {
	t.Helper()
	mode := proto.DBQueryRun
	if try {
		mode = proto.DBQueryTry
	}
	res := p.r.dbQuery(context.Background(), proto.Job{ID: "ch", Kind: proto.JobDBQuery,
		DBQuery: &proto.DBQueryJob{Database: proto.DBRef{ServiceID: p.part.ID, Engine: p.engine}, Mode: mode, SQL: sql, TimeoutMs: 60_000}})
	if !res.OK || res.DBQuery == nil {
		t.Fatalf("%s: %s", sql, res.Message)
	}
	return res.DBQuery
}

// Database changes on a real MariaDB and MySQL (decision 0020 section 3): a
// try changes nothing and says how many rows; a run keeps them; schema
// statements, several statements and comments are refused before anything
// runs; a table that is not InnoDB refuses changes, naming it; the changer
// reaches only the app's databases and only their rows.
func TestMySQLChangeDataReal(t *testing.T) {
	for _, image := range mysqlImages(t) {
		t.Run(image, func(t *testing.T) {
			p := startMySQLPart(t, image)
			p.root(t, `CREATE DATABASE shop;
CREATE TABLE shop.orders (id INT PRIMARY KEY, item VARCHAR(50), paid TINYINT) ENGINE=InnoDB;
INSERT INTO shop.orders VALUES (1, 'tea', 0), (2, 'cups', 0), (3, 'pot', 1);`)
			count := func() string {
				return strings.TrimSpace(p.root(t, "SELECT COUNT(*) FROM shop.orders WHERE paid = 1"))
			}

			// A try: two rows, rolled back.
			if r := p.change(t, "UPDATE shop.orders SET paid = 1 WHERE paid = 0", true); r.Error != "" || r.Affected != 2 {
				t.Fatalf("try = %+v", r)
			}
			if got := count(); got != "1" {
				t.Fatalf("after a try %s rows are paid, want 1", got)
			}
			// A run keeps them.
			if r := p.change(t, "UPDATE shop.orders SET paid = 1 WHERE paid = 0;", false); r.Error != "" || r.Affected != 2 {
				t.Fatalf("run = %+v", r)
			}
			if got := count(); got != "3" {
				t.Fatalf("after a run %s rows are paid, want 3", got)
			}
			// Refused before anything runs.
			for sql, words := range map[string]string{
				"DROP TABLE shop.orders":                          "Use the terminal for DROP",
				"DELETE FROM shop.orders; DROP TABLE shop.orders": "one statement at a time",
				"DELETE FROM shop.orders /*!50000 WHERE 1 */":     "Take the comment out",
			} {
				if r := p.change(t, sql, false); !strings.Contains(r.Error, words) {
					t.Fatalf("%s = %+v", sql, r)
				}
			}
			if got := strings.TrimSpace(p.root(t, "SELECT COUNT(*) FROM shop.orders")); got != "3" {
				t.Fatalf("after the refusals %s rows, want 3", got)
			}
			// The changer reaches rows of the app's databases only.
			if r := p.change(t, "DELETE FROM mysql.user", true); r.Error == "" {
				t.Fatalf("the changer reached the server's own users: %+v", r)
			}
			// A failed statement in a run changes nothing.
			if r := p.change(t, "UPDATE shop.orders SET nope = 1", false); !strings.Contains(r.Error, "no rows were changed") {
				t.Fatalf("a bad column = %+v", r)
			}
			// A server that reads "..." as a name (ANSI_QUOTES) does not let a
			// statement the gate saw as one run as several (#96 review): the
			// session reads quotes as the gate does, so this stays one string.
			p.root(t, "SET GLOBAL sql_mode = CONCAT(@@GLOBAL.sql_mode, ',ANSI_QUOTES')")
			r0 := p.change(t, `INSERT INTO shop.orders (id) SELECT 9 AS "\"; COMMIT; DELETE FROM shop.orders; SELECT "`, true)
			if got := strings.TrimSpace(p.root(t, "SELECT COUNT(*) FROM shop.orders")); got != "3" {
				t.Fatalf("under ANSI_QUOTES a try left %s rows, want 3 (%+v)", got, r0)
			}
			p.root(t, "SET GLOBAL sql_mode = REPLACE(@@GLOBAL.sql_mode, 'ANSI_QUOTES', '')")
			// A table that is not InnoDB refuses changes, naming it.
			p.root(t, "CREATE TABLE shop.legacy (k INT PRIMARY KEY) ENGINE=MyISAM; INSERT INTO shop.legacy VALUES (1)")
			r := p.change(t, "DELETE FROM shop.legacy", true)
			if !strings.Contains(r.Error, "shop.legacy (MyISAM)") || !strings.Contains(r.Error, "Nothing was run") {
				t.Fatalf("MyISAM = %+v", r)
			}
			if got := strings.TrimSpace(p.root(t, "SELECT COUNT(*) FROM shop.legacy")); got != "1" {
				t.Fatalf("the MyISAM table has %s rows, want 1", got)
			}
		})
	}
}
