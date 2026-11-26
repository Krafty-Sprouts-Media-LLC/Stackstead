// Tests for metric range queries, gaps and retention.
package metrics_test

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestParseRange_AllFiveAndInvalid(t *testing.T) {
	want := map[string][2]any{"1h": {60, time.Minute}, "6h": {72, 5 * time.Minute}, "24h": {96, 15 * time.Minute}, "7d": {84, 2 * time.Hour}, "30d": {90, 8 * time.Hour}}
	for name, w := range want {
		r, err := metrics.ParseRange(name)
		if err != nil || r.Points != w[0].(int) || r.Step != w[1].(time.Duration) {
			t.Errorf("%s = %+v, %v", name, r, err)
		}
	}
	if _, err := metrics.ParseRange("2y"); err == nil {
		t.Error("want error for unknown range")
	}
	if r, err := metrics.ParseRange(""); err != nil || r.Points != 96 {
		t.Errorf("empty range should default to 24h, got %+v %v", r, err)
	}
}

func newServer(t *testing.T) (*pgxpool.Pool, uuid.UUID) {
	t.Helper()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(context.Background(), pool, "W")
	id := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(context.Background(), `insert into servers (id, workspace_id, name) values ($1, $2, 's')`, id, ws.ID); err != nil {
		t.Fatal(err)
	}
	return pool, id
}

func TestQuery_ExactPointCountAndGapsAreNil(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	now := time.Date(2026, 11, 5, 10, 30, 20, 0, time.UTC)
	r, _ := metrics.ParseRange("1h")
	// Samples only in the most recent 30 minutes.
	for i := 0; i < 30; i++ {
		_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: now.Add(-time.Duration(i) * time.Minute), CPUPct: 50})
	}
	_ = metrics.Rollup(ctx, pool, now)
	s, err := metrics.Query(ctx, pool, id, r, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Times) != 60 || len(s.CPUPct) != 60 {
		t.Fatalf("points = %d/%d, want 60", len(s.Times), len(s.CPUPct))
	}
	if s.CPUPct[0] != nil {
		t.Fatalf("oldest bucket = %v, want nil (gap, not zero)", *s.CPUPct[0])
	}
	if s.CPUPct[59] == nil || *s.CPUPct[59] != 50 {
		t.Fatalf("newest bucket = %v, want 50", s.CPUPct[59])
	}
	if !s.Times[0].Before(s.Times[59]) || s.Times[59].After(now) {
		t.Fatalf("times not oldest-first ending at now: %v .. %v", s.Times[0], s.Times[59])
	}
}

func TestQuery_AveragesWithinBucket(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	now := time.Date(2026, 11, 5, 10, 0, 50, 0, time.UTC)
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: now.Add(-40 * time.Second), CPUPct: 20, MemUsedBytes: 100})
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: now.Add(-10 * time.Second), CPUPct: 40, MemUsedBytes: 300})
	r, _ := metrics.ParseRange("1h")
	s, _ := metrics.Query(ctx, pool, id, r, now)
	if s.CPUPct[59] == nil || *s.CPUPct[59] != 30 || *s.MemUsedBytes[59] != 200 {
		t.Fatalf("last bucket cpu=%v mem=%v, want 30 and 200", s.CPUPct[59], s.MemUsedBytes[59])
	}
}

func TestQuery_OtherServersIgnored(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	other := uuid.Must(uuid.NewV7())
	var ws uuid.UUID
	_ = pool.QueryRow(ctx, `select workspace_id from servers where id = $1`, id).Scan(&ws)
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'o')`, other, ws)
	now := time.Now()
	_ = metrics.Insert(ctx, pool, other, proto.Metrics{At: now, CPUPct: 99})
	r, _ := metrics.ParseRange("1h")
	s, _ := metrics.Query(ctx, pool, id, r, now)
	for i, v := range s.CPUPct {
		if v != nil {
			t.Fatalf("bucket %d has another server's data: %v", i, *v)
		}
	}
}

func TestPrune_DeletesOnlyOlder(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	now := time.Now()
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: now.Add(-3 * time.Hour)})
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: now.Add(-time.Hour)})
	n, err := metrics.Prune(ctx, pool, now)
	if err != nil || n != 1 {
		t.Fatalf("Prune = %d, %v", n, err)
	}
}

func TestLatest_PerServer(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	now := time.Now()
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: now.Add(-time.Minute), CPUPct: 10})
	_ = metrics.Insert(ctx, pool, id, proto.Metrics{At: now, CPUPct: 33})
	got, err := metrics.Latest(ctx, pool, []uuid.UUID{id, uuid.New()})
	if err != nil || len(got) != 1 || got[id].CPUPct != 33 {
		t.Fatalf("Latest = %+v, %v", got, err)
	}
}

func TestInsertDeathsStoresOOM(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	svc := uuid.Must(uuid.NewV7())
	at := time.Now()
	if err := metrics.InsertDeaths(ctx, pool, id, []proto.Death{
		{ServiceID: svc.String(), Container: "c1", At: at, ExitCode: 137, OOMKilled: true},
		{ServiceID: svc.String(), Container: "c2", At: at, ExitCode: 1},
	}); err != nil {
		t.Fatal(err)
	}
	var flagged int
	_ = pool.QueryRow(ctx, `select count(*) from service_deaths where service_id = $1 and oom_killed`, svc).Scan(&flagged)
	if flagged != 1 {
		t.Fatalf("%d deaths flagged, want 1", flagged)
	}
}

func TestDatabaseEngineLatestAndGrowthThisWeek(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := uuid.Must(uuid.NewV7())
	now := time.Date(2026, 11, 26, 10, 30, 0, 0, time.UTC)
	// A week ago it held 100 MB; it was rolled up into hour rows then.
	weekAgo := now.Add(-7*24*time.Hour + 2*time.Hour)
	_ = metrics.InsertDatabases(ctx, pool, server, weekAgo, []proto.DatabaseSample{{ServiceID: svc.String(), Values: map[string]float64{"size_bytes": 100e6}}})
	if err := metrics.RollupAll(ctx, pool, weekAgo.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// Names it does not keep are dropped.
	_ = metrics.InsertDatabases(ctx, pool, server, now.Add(-time.Minute), []proto.DatabaseSample{{ServiceID: svc.String(),
		Values: map[string]float64{"connections": 12, "max_connections": 100, "size_bytes": 160e6, "cache_hit_pct": 99, "rm -rf": 1}}})
	e, err := metrics.DatabaseEngine(ctx, pool, svc.String(), now)
	if err != nil {
		t.Fatal(err)
	}
	if e == nil || e.Latest["connections"] != 12 || e.Latest["max_connections"] != 100 || e.Latest["cache_hit_pct"] != 99 {
		t.Fatalf("engine = %+v", e)
	}
	if _, ok := e.Latest["rm -rf"]; ok {
		t.Fatal("kept a name it does not know")
	}
	if e.GrowthWeekBytes == nil || *e.GrowthWeekBytes != 60e6 {
		t.Fatalf("growth this week = %v, want 60 MB", e.GrowthWeekBytes)
	}
	if e.EvictedDay != nil {
		t.Fatalf("PostgreSQL has keys pushed out: %v", *e.EvictedDay)
	}
}

func TestDatabaseEngineNoneWhileStarting(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := uuid.Must(uuid.NewV7())
	now := time.Date(2026, 11, 26, 10, 30, 0, 0, time.UTC)
	// The last reading is 20 minutes old: it stopped, or is starting again.
	_ = metrics.InsertDatabases(ctx, pool, server, now.Add(-20*time.Minute), []proto.DatabaseSample{{ServiceID: svc.String(), Values: map[string]float64{"connections": 3}}})
	e, err := metrics.DatabaseEngine(ctx, pool, svc.String(), now)
	if err != nil || e != nil {
		t.Fatalf("engine = %+v, %v; want none rather than old numbers", e, err)
	}
}

func TestDatabaseEngineRedisPushedOutToday(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := uuid.Must(uuid.NewV7())
	now := time.Date(2026, 11, 26, 10, 30, 0, 0, time.UTC)
	for i, ev := range []float64{4, 0, 6} {
		_ = metrics.InsertDatabases(ctx, pool, server, now.Add(-time.Duration(3-i)*time.Minute), []proto.DatabaseSample{{ServiceID: svc.String(),
			Values: map[string]float64{"keys": 40, "mem_used": 48 << 20, "mem_max": 128 << 20, "evicted": ev}}})
	}
	_ = metrics.Rollup(ctx, pool, now)
	e, err := metrics.DatabaseEngine(ctx, pool, svc.String(), now)
	if err != nil || e == nil {
		t.Fatal(e, err)
	}
	if e.EvictedDay == nil || *e.EvictedDay != 10 || e.Latest["mem_max"] != 128<<20 {
		t.Fatalf("engine = %+v evicted %v", e, e.EvictedDay)
	}
}
