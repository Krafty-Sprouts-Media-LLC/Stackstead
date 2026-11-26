// Look inside against a real PostgreSQL: tables largest first, a SELECT
// answered, every way of trying to write refused by the database itself
// with nothing changed (Review Focus 1), the 30-second stop, the row and size
// caps, and psql's own commands refused. It needs Docker on Linux.
package agent

import (
	"bytes"
	"context"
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
	if s := out.String(); !strings.Contains(s, `"name":"tasks"`) || strings.Index(s, `"tasks"`) > strings.Index(s, `"users"`) || !strings.Contains(s, `"rows":3000`) {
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
