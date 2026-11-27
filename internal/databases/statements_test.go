// Tests for where a database's time goes: new PostgreSQL databases load
// pg_stat_statements, the last 24 hours come from the difference of two
// hourly samples, and a database without it says it is off.
package databases_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func TestNewDatabaseHasStatements(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	pg := f.db(t, "orders-db", "postgres", "17", nil)
	s, _ := services.Get(ctx, f.pool, admin, f.ws, pg)
	d, _ := databases.Of(s)
	// It also keeps every change (pitr_test.go), in the same command.
	if !d.Statements || !slices.Equal(s.Settings.Command, databases.ArchiveCommand(d.Timeline)) || !databases.StatementsOn(s) {
		t.Fatalf("new PostgreSQL: statements %v, command %v", d.Statements, s.Settings.Command)
	}
	rd := f.db(t, "cache", "redis", "8", nil)
	r, _ := services.Get(ctx, f.pool, admin, f.ws, rd)
	if databases.StatementsOn(r) {
		t.Fatal("Redis says it tracks statements")
	}
}

func TestOffSaysOff(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	pg := f.db(t, "orders-db", "postgres", "17", nil)
	// A database made before this: no command, no flag.
	_, _ = f.pool.Exec(ctx, `update services set settings = (settings - 'command') #- '{database,statements}' where id = $1`, pg)
	s, _ := services.Get(ctx, f.pool, admin, f.ws, pg)
	if databases.StatementsOn(s) {
		t.Fatal("an older database says it tracks statements")
	}
}

func TestTopByTotalTimeLast24h(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	pg := f.db(t, "orders-db", "postgres", "17", nil)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	ins := func(at time.Time, qid int64, query string, calls int64, ms float64, whole bool) {
		if _, err := f.pool.Exec(ctx, `insert into statement_samples (service_id, at, queryid, query, calls, total_ms, rows, whole_table)
			values ($1, $2, $3, $4, $5, $6, 0, $7)`, pg, at, qid, query, calls, ms, whole); err != nil {
			t.Fatal(err)
		}
	}
	dayAgo := now.Add(-25 * time.Hour)
	// A day ago: "a" had far the most time in total, "b" little.
	ins(dayAgo, 1, "select a", 1000, 900000, false)
	ins(dayAgo, 2, "select b", 10, 1000, true)
	// Now: in the last day "a" ran 100 more times (1 s), "b" 990 more (9 s),
	// and "c" is new with 1 s over 10 calls.
	ins(now.Add(-time.Hour), 1, "select a", 1100, 901000, false)
	ins(now.Add(-time.Hour), 2, "select b", 1000, 10000, true)
	ins(now.Add(-time.Hour), 3, "select c", 10, 1000, false)
	got, err := databases.TopStatements(ctx, f.pool, pg, now.Add(-24*time.Hour), now, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Query != "select b" || !got[0].WholeTable || got[0].Calls != 990 {
		t.Fatalf("top = %+v", got)
	}
	if got[0].SharePct < 81 || got[0].SharePct > 82 || got[0].MsPerCall < 9.09 || got[0].MsPerCall > 9.1 {
		t.Fatalf("b = %+v, want 9 s of 11 s (81.8%%) at 9.1 ms a call", got[0])
	}
	if got[1].Query == "select a" && got[1].MsPerCall != 10 || got[2].Query == "select a" && got[2].MsPerCall != 10 {
		t.Fatalf("a = %+v, want 1 s over 100 calls", got)
	}
	// Only one sample so far: everything since the counters began.
	got, _ = databases.TopStatements(ctx, f.pool, pg, now.Add(-48*time.Hour), now.Add(-24*time.Hour), 3)
	if len(got) != 2 || got[0].Query != "select a" {
		t.Fatalf("first day = %+v", got)
	}
}
