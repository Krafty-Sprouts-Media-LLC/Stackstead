package metrics_test

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// rollup reads one roll-up row; ok is false when there is none.
func rollup(t *testing.T, pool *pgxpool.Pool, step int, kind, subject, name string, at time.Time) (avg, peak, sum float64, ok bool) {
	t.Helper()
	var a, p, s *float64
	err := pool.QueryRow(context.Background(),
		`select avg, peak, sum from metric_rollups where step = $1 and kind = $2 and subject = $3 and name = $4 and at = $5`,
		step, kind, subject, name, at).Scan(&a, &p, &s)
	for _, x := range []struct {
		from *float64
		to   *float64
	}{{a, &avg}, {p, &peak}, {s, &sum}} {
		if x.from != nil {
			*x.to = *x.from
		}
	}
	return avg, peak, sum, err == nil
}

func TestRollupKeepsPeak(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	minute := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	for i, cpu := range []float64{10, 90, 20, 30} {
		_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: minute.Add(time.Duration(i*15) * time.Second), CPUPct: cpu})
	}
	if err := metrics.Rollup(ctx, pool, minute.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	avg, peak, _, ok := rollup(t, pool, 60, "server", id.String(), "cpu", minute)
	if !ok || avg != 37.5 || peak != 90 {
		t.Fatalf("minute row = %v/%v (found %v), want avg 37.5 peak 90", avg, peak, ok)
	}
}

func TestRollupSumsCounts(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := uuid.New()
	minute := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	for i, n := range []int{5, 7} {
		if _, err := pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, p50_ms, p95_ms) values ('a.example', $1, $2, $3, $4, 100, 200)`,
			svc, server, minute.Add(time.Duration(i*15)*time.Second), n); err != nil {
			t.Fatal(err)
		}
	}
	if err := metrics.Rollup(ctx, pool, minute.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	_, _, sum, ok := rollup(t, pool, 60, "site", svc.String(), "requests", minute)
	if !ok || sum != 12 {
		t.Fatalf("requests sum = %v (found %v), want 12", sum, ok)
	}
	avg, _, _, ok := rollup(t, pool, 60, "site", svc.String(), "p50_ms", minute)
	if !ok || avg != 100 {
		t.Fatalf("p50 = %v (found %v), want 100", avg, ok)
	}
}

func TestRollupIsIdempotent(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	minute := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: minute, CPUPct: 40})
	now := minute.Add(90 * time.Minute)
	for range 2 {
		if err := metrics.RollupAll(ctx, pool, now); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from metric_rollups where name = 'cpu'`).Scan(&n)
	if n != 2 { // one minute row, one hour row
		t.Fatalf("rows = %d, want 2", n)
	}
	if avg, _, _, ok := rollup(t, pool, 3600, "server", id.String(), "cpu", minute); !ok || avg != 40 {
		t.Fatalf("hour row = %v (found %v), want 40", avg, ok)
	}
}

func TestPointsAtMost120(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	now := time.Now()
	for _, name := range []string{"1h", "6h", "24h", "7d", "30d"} {
		r, _ := metrics.ParseRange(name)
		c, err := metrics.Points(ctx, pool, "server", id.String(), []string{"cpu"}, r, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Times) != r.Points || len(c.Times) > 120 || len(c.Avg["cpu"]) != r.Points {
			t.Fatalf("%s: %d points", name, len(c.Times))
		}
	}
}

func TestPointsLongRangeUsesHours(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	now := time.Date(2026, 11, 18, 10, 30, 0, 0, time.UTC)
	hour := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	_, _ = pool.Exec(ctx, `insert into metric_rollups values (3600, 'server', $1, 'cpu', $2, 70, 95, 70)`, id.String(), hour)
	_, _ = pool.Exec(ctx, `insert into metric_rollups values (60, 'server', $1, 'cpu', $2, 10, 10, 10)`, id.String(), hour)
	r, _ := metrics.ParseRange("7d")
	c, err := metrics.Points(ctx, pool, "server", id.String(), []string{"cpu"}, r, now)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for i, at := range c.Times {
		if !hour.Before(at) && hour.Before(at.Add(r.Step)) {
			found = true
			if c.Avg["cpu"][i] == nil || *c.Avg["cpu"][i] != 70 || *c.Peak["cpu"][i] != 95 {
				t.Fatalf("bucket = %v/%v, want avg 70 peak 95 from the hour row", c.Avg["cpu"][i], c.Peak["cpu"][i])
			}
		}
	}
	if !found {
		t.Fatal("no bucket holds the hour")
	}
}

func TestGapStaysGap(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	now := time.Date(2026, 11, 18, 10, 30, 20, 0, time.UTC)
	start := now.Truncate(time.Minute).Add(-20 * time.Minute)
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: start, CPUPct: 5})
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: start.Add(2 * time.Minute), CPUPct: 5})
	_ = metrics.RollupAll(ctx, pool, now)
	r, _ := metrics.ParseRange("1h")
	c, _ := metrics.Points(ctx, pool, "server", id.String(), []string{"cpu"}, r, now)
	byTime := map[time.Time]*float64{}
	for i, at := range c.Times {
		byTime[at.UTC()] = c.Avg["cpu"][i]
	}
	if byTime[start] == nil || byTime[start.Add(2*time.Minute)] == nil {
		t.Fatal("minutes with samples are empty")
	}
	if v := byTime[start.Add(time.Minute)]; v != nil {
		t.Fatalf("missing minute = %v, want a gap", *v)
	}
}

func TestBackfillFromServerMetrics(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 23); err != nil {
		t.Fatal(err)
	}
	ws := uuid.New()
	if _, err := pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'W')`, ws); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 's')`, id, ws)
	minute := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	_, _ = pool.Exec(ctx, `insert into server_metrics (server_id, at, cpu_pct) values ($1, $2, 20), ($1, $3, 60)`, id, minute, minute.Add(30*time.Second))
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if avg, peak, _, ok := rollup(t, pool, 60, "server", id.String(), "cpu", minute); !ok || avg != 40 || peak != 60 {
		t.Fatalf("minute row = %v/%v (found %v)", avg, peak, ok)
	}
	if avg, _, _, ok := rollup(t, pool, 3600, "server", id.String(), "cpu", minute); !ok || avg != 40 {
		t.Fatalf("hour row = %v (found %v)", avg, ok)
	}
}

// Each minute's roll-up looks back only a little; the hourly full pass picks
// up samples a helper sent late, after a reconnect.
func TestRollupEachMinuteIsShortHourlyIsFull(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	now := time.Date(2026, 11, 18, 10, 30, 0, 0, time.UTC)
	late := now.Add(-40 * time.Minute).Truncate(time.Minute)
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: late, CPUPct: 33})
	if err := metrics.Rollup(ctx, pool, now); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := rollup(t, pool, 60, "server", id.String(), "cpu", late); ok {
		t.Fatal("the minute pass rolled up a sample 40 minutes old")
	}
	if err := metrics.RollupAll(ctx, pool, now); err != nil {
		t.Fatal(err)
	}
	if avg, _, _, ok := rollup(t, pool, 60, "server", id.String(), "cpu", late); !ok || avg != 33 {
		t.Fatalf("after the full pass = %v (found %v), want 33", avg, ok)
	}
}
