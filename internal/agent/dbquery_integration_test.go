// Look inside against a real PostgreSQL: tables largest first, a SELECT
// answered, every way of trying to write refused by the database itself
// with nothing changed (Review Focus 1), the 30-second stop, the row and size
// caps, and psql's own commands refused. It needs Docker on Linux.
package agent

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func insideDB(t *testing.T) (*docker.Driver, string, *Reconciler) {
	t.Helper()
	d, name := realDatabase(t, "postgres:18", map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders", "POSTGRES_PASSWORD": "pw"}, nil,
		wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute))
	ctx := context.Background()
	if _, err := d.ExecIn(ctx, name, []string{"psql", "-U", "shop", "-d", "orders", "-c",
		`create table tasks (id int primary key, status text, note text);
		 insert into tasks select g, case when g % 3 = 0 then 'done' else 'open' end, null from generate_series(1, 3000) g;
		 create table users (id int primary key, email text); insert into users values (1, 'a@example.com');`}, nil, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := prepareReader(ctx, d, name, "shop", "orders"); err != nil {
		t.Fatal(err)
	}
	return d, name, &Reconciler{}
}

func ask(t *testing.T, d *docker.Driver, name string, r *Reconciler, sql string) *proto.DBQueryResult {
	t.Helper()
	return r.readQuery(context.Background(), d, name, "shop", "orders", "t1", &proto.DBQueryJob{SQL: sql})
}

func TestInsideReadsAndRefusesWrites(t *testing.T) {
	d, name, r := insideDB(t)
	ctx := context.Background()

	var out bytes.Buffer
	if _, err := r.asReader(ctx, d, name, "orders", "ssq-t", listTables, false, &out); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); !strings.Contains(s, `"name":"tasks"`) || strings.Index(s, `"tasks"`) > strings.Index(s, `"users"`) || !strings.Contains(s, `"rows":3000`) ||
		!strings.Contains(s, `"from":"public.tasks"`) || !strings.Contains(s, `{"name" : "id", "type" : "integer", "key" : true}, {"name" : "status", "type" : "text", "key" : false}`) {
		t.Fatalf("tables = %s", s)
	}

	got := ask(t, d, name, r, "SELECT status, count(*) FROM tasks GROUP BY status ORDER BY status")
	if got.Error != "" || len(got.Columns) != 2 || got.Columns[0] != "status" || got.RowCount != 2 || *got.Rows[0][1] != "1000" {
		t.Fatalf("select = %+v", got)
	}
	nul := ask(t, d, name, r, "SELECT note, '' AS empty FROM tasks WHERE id = 1")
	if nul.Rows[0][0] != nil || nul.Rows[0][1] == nil || *nul.Rows[0][1] != "" {
		t.Fatalf("NULL and empty = %+v", nul.Rows)
	}

	for _, w := range []string{
		"DELETE FROM tasks",
		"CREATE TABLE x (a int)",
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = 'shop'",
		"SET ROLE shop",
		"COPY tasks TO PROGRAM 'touch /tmp/pwned'",
		"COMMIT; SET transaction_read_only = off; DELETE FROM tasks",
		"UPDATE users SET email = 'x'",
	} {
		res := ask(t, d, name, r, w)
		if res.Error == "" {
			t.Errorf("%q was not refused: %+v", w, res)
		}
	}
	if res := ask(t, d, name, r, `\! touch /tmp/pwned`); !strings.Contains(res.Error, "backslash") {
		t.Errorf("a psql command was not refused: %+v", res)
	}
	out.Reset()
	_, _ = d.ExecIn(ctx, name, []string{"sh", "-c", "psql -U shop -d orders -tAc 'select count(*) from tasks' && ls /tmp/pwned 2>/dev/null || true"}, nil, &out)
	if strings.TrimSpace(out.String()) != "3000" {
		t.Fatalf("after the refused writes: %q, want 3000 rows and no file", out.String())
	}
}

func TestInsideLimits(t *testing.T) {
	d, name, r := insideDB(t)
	rows := ask(t, d, name, r, "SELECT g FROM generate_series(1, 5000) g")
	if rows.RowCount != 1000 || !rows.Truncated {
		t.Fatalf("rows = %d truncated %v", rows.RowCount, rows.Truncated)
	}
	big := r.readQuery(context.Background(), d, name, "shop", "orders", "t2", &proto.DBQueryJob{SQL: "SELECT repeat('x', 1000) FROM generate_series(1, 500)", MaxBytes: 64 << 10})
	if !big.Truncated || big.RowCount == 0 || big.RowCount >= 500 {
		t.Fatalf("bytes cap: rows %d truncated %v err %q", big.RowCount, big.Truncated, big.Error)
	}
	start := time.Now()
	slow := ask(t, d, name, r, "SET statement_timeout = 0; SELECT pg_sleep(120)")
	if took := time.Since(start); took > 40*time.Second || slow.Error == "" {
		t.Fatalf("slow question took %s: %+v", took, slow)
	}
	var out bytes.Buffer
	time.Sleep(time.Second)
	_, _ = d.ExecIn(context.Background(), name, []string{"psql", "-U", "shop", "-d", "orders", "-tAc", "select count(*) from pg_stat_activity where usename = '" + ReaderRole + "'"}, nil, &out)
	if strings.TrimSpace(out.String()) != "0" {
		t.Fatalf("the stopped question still runs: %q", out.String())
	}
}

// count asks the database how many tasks match where, as its owner.
func count(t *testing.T, d *docker.Driver, name, where string) string {
	t.Helper()
	var out bytes.Buffer
	if _, err := d.ExecIn(context.Background(), name, []string{"psql", "-X", "-tA", "-U", "shop", "-d", "orders", "-c", "select count(*) from tasks where " + where}, nil, &out); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out.String())
}

func TestChangeTriedThenRun(t *testing.T) {
	d, name, _ := insideDB(t)
	ctx := context.Background()
	change := func(sql string, try bool) *proto.DBQueryResult {
		return changeQuery(ctx, d, name, "shop", "orders", "c1", sql, try, ChangeTimeout)
	}

	// A try says how many rows and changes none.
	got := change("UPDATE tasks SET status = 'done' WHERE status = 'open' AND id <= 12;", true)
	if got.Error != "" || got.Affected != 8 {
		t.Fatalf("try = %+v", got)
	}
	if n := count(t, d, name, "status = 'done' and id <= 12"); n != "4" {
		t.Fatalf("the try changed rows: %s done", n)
	}
	// Changes are to rows: removing a table is the owner's, not the changer's.
	if got := change("DROP TABLE users", true); !strings.Contains(got.Error, "must be owner") {
		t.Fatalf("try drop = %+v", got)
	}
	if got := change("SELECT count(*) FROM users", true); got.Error != "" || got.Affected != 1 {
		t.Fatalf("users after a tried drop = %+v", got)
	}
	// A try cannot commit what it did.
	if got := change("COMMIT", true); got.Error == "" {
		t.Fatalf("commit in a try = %+v", got)
	}

	// The run changes them.
	got = change("UPDATE tasks SET status = 'done' WHERE status = 'open' AND id <= 12", false)
	if got.Error != "" || got.Affected != 8 {
		t.Fatalf("run = %+v", got)
	}
	if n := count(t, d, name, "status = 'done' and id <= 12"); n != "12" {
		t.Fatalf("after the run: %s done", n)
	}

	// The database's own error, without the wrapping, and nothing changed.
	got = change("UPDATE tasks SET id = 1 WHERE id = 2", false)
	if !strings.Contains(got.Error, "duplicate key value violates unique constraint") || strings.Contains(got.Error, "ss-rows") ||
		strings.Contains(got.Error, "do $") || !strings.HasSuffix(got.Error, "It was rolled back, so no rows were changed.") {
		t.Fatalf("error = %q", got.Error)
	}
	if got := change(`\! touch /tmp/pwned`, false); !strings.Contains(got.Error, "backslash") {
		t.Fatalf("psql command = %+v", got)
	}
	// Text that looks like the wrapping's end stays inside the statement.
	got = change("UPDATE tasks SET note = '$ss_x$ end $$' WHERE id = 1", false)
	if got.Error != "" || got.Affected != 1 {
		t.Fatalf("quoting = %+v", got)
	}
}

// TestChangesAreRowsOnly: a change, tried or run, cannot reach past rows
// (review of #638, item 2): no programs, no server files, no other
// sessions, no users or passwords, no becoming the owner.
func TestChangesAreRowsOnly(t *testing.T) {
	d, name, _ := insideDB(t)
	ctx := context.Background()
	for _, try := range []bool{true, false} {
		for _, sql := range []string{
			"COPY (SELECT 1) TO PROGRAM 'touch /tmp/pwned'",
			"SELECT pg_read_file('/etc/passwd')",
			"SELECT lo_export(lo_from_bytea(0, 'x'), '/tmp/pwned')",
			"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = 'shop'",
			"ALTER ROLE shop PASSWORD 'hunter2'",
			"CREATE ROLE sneaky LOGIN SUPERUSER",
			"SET ROLE shop",
			"ALTER SYSTEM SET log_statement = 'none'",
		} {
			got := changeQuery(ctx, d, name, "shop", "orders", "c1", sql, try, ChangeTimeout)
			if got.Error == "" {
				t.Errorf("try=%v %q was allowed: %+v", try, sql, got)
			}
		}
	}
	var out bytes.Buffer
	_, _ = d.ExecIn(ctx, name, []string{"sh", "-c", "ls /tmp/pwned 2>/dev/null; psql -X -tA -U shop -d orders -c \"select rolname from pg_roles where rolname = 'sneaky'\""}, nil, &out)
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("something reached past rows: %q", out.String())
	}
	// A membership someone gave it by hand is taken away before the next change.
	_, _ = d.ExecIn(ctx, name, []string{"psql", "-X", "-U", "shop", "-d", "orders", "-c", "grant shop to " + ChangerRole}, nil, io.Discard)
	if got := changeQuery(ctx, d, name, "shop", "orders", "c1", "SET ROLE shop", false, ChangeTimeout); got.Error == "" {
		t.Fatalf("SET ROLE after a grant by hand = %+v", got)
	}
}

// TestChangeStopsInTime: a change ends with its window's time and when
// stopped from outside (review of #638, items 3 and 5).
func TestChangeStopsInTime(t *testing.T) {
	d, name, _ := insideDB(t)
	ctx := context.Background()
	start := time.Now()
	got := changeQuery(ctx, d, name, "shop", "orders", "c1", "UPDATE tasks SET note = 'slow' WHERE id = 1 AND pg_sleep(30) IS NOT NULL", false, 2*time.Second)
	if took := time.Since(start); took > 10*time.Second || !strings.Contains(got.Error, "statement timeout") || !strings.HasSuffix(got.Error, "no rows were changed.") {
		t.Fatalf("after %s: %+v", took, got)
	}
	if n := count(t, d, name, "note = 'slow'"); n != "0" {
		t.Fatalf("the stopped change was kept: %s", n)
	}

	done := make(chan *proto.DBQueryResult, 1)
	go func() {
		done <- changeQuery(ctx, d, name, "shop", "orders", "c2", "UPDATE tasks SET note = 'stopped' WHERE id = 1 AND pg_sleep(60) IS NOT NULL", false, ChangeTimeout)
	}()
	time.Sleep(3 * time.Second)
	if err := stopChangesIn(ctx, d, name, "shop", "orders"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-done:
		if got.Error == "" || strings.Contains(got.Error, "no rows were changed") {
			t.Fatalf("a stopped run = %+v: it may not say nothing changed", got)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("End now did not stop the running change")
	}
	if n := count(t, d, name, "note = 'stopped'"); n != "0" {
		t.Fatalf("the stopped change was kept: %s", n)
	}
	if got := changeQuery(ctx, d, name, "shop", "orders", "c3", "UPDATE tasks SET note = 'x' WHERE id = 1", false, 500*time.Millisecond); !strings.Contains(got.Error, "over") {
		t.Fatalf("no time left = %+v", got)
	}
}
