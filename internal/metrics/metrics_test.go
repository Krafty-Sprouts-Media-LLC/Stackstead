// Tests for metric range queries, gaps and retention.
package metrics_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	svc := partOn(t, pool, id)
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
	svc := partOn(t, pool, server)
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
	svc := partOn(t, pool, server)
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
	svc := partOn(t, pool, server)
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

// A stopped copy's last lines are kept, cut to the limits again, ignored when
// sent twice, and a part keeps only its newest copies (#960).
func TestInsertStoppedCopiesKeepsLimits(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := partOn(t, pool, server)
	at := time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC)
	var big []proto.LogLine
	for i := 0; i < 1000; i++ {
		big = append(big, proto.LogLine{At: at, Text: strings.Repeat("x", 500)})
	}
	one := proto.StoppedCopy{ServiceID: svc.String(), Container: "ss-1-aaaaaaaa-1", At: at, Lines: big}
	if err := metrics.InsertStoppedCopies(ctx, pool, server, []proto.StoppedCopy{one, one}, nil); err != nil {
		t.Fatal(err)
	}
	var rows, bytes int
	_ = pool.QueryRow(ctx, `select count(*), coalesce(max(bytes), 0) from stopped_copies where service_id = $1`, svc).Scan(&rows, &bytes)
	if rows != 1 || bytes > proto.StoppedCopyMaxBytes {
		t.Fatalf("%d rows, %d bytes: want one copy within %d bytes", rows, bytes, proto.StoppedCopyMaxBytes)
	}
	// A crash loop: 50 copies in a row; the part keeps its newest 20.
	var loop []proto.StoppedCopy
	for i := 0; i < 50; i++ {
		loop = append(loop, proto.StoppedCopy{ServiceID: svc.String(), Container: fmt.Sprintf("ss-1-aaaaaaaa-%d", i+2),
			At: at.Add(time.Duration(i+1) * time.Minute), Lines: []proto.LogLine{{At: at, Text: "boom"}}})
	}
	if err := metrics.InsertStoppedCopies(ctx, pool, server, loop, nil); err != nil {
		t.Fatal(err)
	}
	var kept int
	var oldest time.Time
	_ = pool.QueryRow(ctx, `select count(*), min(stopped_at) from stopped_copies where service_id = $1`, svc).Scan(&kept, &oldest)
	if kept != proto.StoppedCopiesPerPart || !oldest.Equal(at.Add(31*time.Minute)) {
		t.Fatalf("kept %d copies from %v, want the newest %d (from %v)", kept, oldest, proto.StoppedCopiesPerPart, at.Add(31*time.Minute))
	}
	// A copy with no lines keeps nothing.
	if err := metrics.InsertStoppedCopies(ctx, pool, server, []proto.StoppedCopy{{ServiceID: svc.String(), Container: "ss-1-aaaaaaaa-99", At: at.Add(time.Hour)}}, nil); err != nil {
		t.Fatal(err)
	}
	_ = pool.QueryRow(ctx, `select count(*) from stopped_copies where service_id = $1`, svc).Scan(&kept)
	if kept != proto.StoppedCopiesPerPart {
		t.Fatalf("an empty copy was stored (%d rows)", kept)
	}
	// A replaced copy that wrote nothing is kept, with no lines: Logs says where it stopped (#1786).
	if err := metrics.InsertStoppedCopies(ctx, pool, server, []proto.StoppedCopy{{ServiceID: svc.String(), Container: "ss-1-aaaaaaaa-98", At: at.Add(2 * time.Hour), Replaced: true}}, nil); err != nil {
		t.Fatal(err)
	}
	var lines string
	if err := pool.QueryRow(ctx, `select lines::text from stopped_copies where service_id = $1 and container = 'ss-1-aaaaaaaa-98'`, svc).Scan(&lines); err != nil || lines != "[]" {
		t.Fatalf("replaced empty copy: lines %q, err %v, want []", lines, err)
	}
}

// The lines of a stopped copy go after 7 days, and not before.
func TestStoppedCopiesGoAfterSevenDays(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := partOn(t, pool, server)
	now := time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC)
	mk := func(name string, age time.Duration) proto.StoppedCopy {
		return proto.StoppedCopy{ServiceID: svc.String(), Container: name, At: now.Add(-age), Lines: []proto.LogLine{{At: now, Text: "x"}}}
	}
	if err := metrics.InsertStoppedCopies(ctx, pool, server, []proto.StoppedCopy{
		mk("ss-1-aaaaaaaa-1", 7*24*time.Hour+time.Minute), mk("ss-1-aaaaaaaa-2", 7*24*time.Hour-time.Minute), mk("ss-1-aaaaaaaa-3", time.Hour),
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := metrics.Prune(ctx, pool, now); err != nil {
		t.Fatal(err)
	}
	var names []string
	rows, _ := pool.Query(ctx, `select container from stopped_copies where service_id = $1 order by container`, svc)
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		names = append(names, n)
	}
	rows.Close()
	if len(names) != 2 || names[0] != "ss-1-aaaaaaaa-2" || names[1] != "ss-1-aaaaaaaa-3" {
		t.Fatalf("kept %v, want the two newer than 7 days", names)
	}
}

// partOn makes a part that runs on server: what its helper reports is kept
// only for parts like this.
func partOn(t *testing.T, pool *pgxpool.Pool, server uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var ws uuid.UUID
	if err := pool.QueryRow(ctx, `select workspace_id from servers where id = $1`, server).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	proj, env, svc := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{proj, ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws, proj, server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, settings) values ($1, $2, $3, 'app', 'web', 'nginx', '{}')`, []any{svc, ws, env}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	return svc
}

// A helper's report about a part its server does not run is ignored: a
// helper, or one taken over, can't write into another server's or another
// workspace's parts (#1008 review).
func TestReportsOnlyForPartsTheServerRuns(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	mine := partOn(t, pool, server)
	ws2, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "Other")
	otherServer := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'o')`, otherServer, ws2.ID); err != nil {
		t.Fatal(err)
	}
	theirs := partOn(t, pool, otherServer)
	at := time.Now().UTC()
	line := []proto.LogLine{{At: at, Text: "made up"}}
	if err := metrics.InsertStoppedCopies(ctx, pool, server, []proto.StoppedCopy{
		{ServiceID: mine.String(), Container: "c-1", At: at, Lines: line},
		{ServiceID: theirs.String(), Container: "c-2", At: at, Lines: line},
		{ServiceID: uuid.NewString(), Container: "c-3", At: at, Lines: line},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := metrics.InsertDeaths(ctx, pool, server, []proto.Death{
		{ServiceID: theirs.String(), Container: "c-2", At: at, ExitCode: 1},
	}); err != nil {
		t.Fatal(err)
	}
	var kept, deaths int
	_ = pool.QueryRow(ctx, `select count(*) from stopped_copies`).Scan(&kept)
	_ = pool.QueryRow(ctx, `select count(*) from service_deaths`).Scan(&deaths)
	if kept != 1 || deaths != 0 {
		t.Fatalf("kept %d stopped copies and %d deaths; want only the one for the server's own part", kept, deaths)
	}
}

// A stopped copy dropped because its part's secrets cannot be loaded leaves a
// warning, so a missing crash log can be explained (#1026).
func TestInsertStoppedCopiesLogsADroppedCopy(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := partOn(t, pool, server)
	at := time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC)
	cp := proto.StoppedCopy{ServiceID: svc.String(), Container: "ss-1-aaaaaaaa-1", At: at, Lines: []proto.LogLine{{At: at, Text: "boom"}}}
	broken := func(context.Context, uuid.UUID) (func(string) string, error) {
		return nil, errors.New("sealed box unavailable")
	}
	var logged []string
	logf := func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }
	if err := metrics.InsertStoppedCopiesLogged(ctx, pool, server, []proto.StoppedCopy{cp}, broken, logf); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from stopped_copies where service_id = $1`, svc).Scan(&n)
	if n != 0 || len(logged) != 1 || !strings.Contains(logged[0], "ss-1-aaaaaaaa-1") || !strings.Contains(logged[0], "sealed box unavailable") {
		t.Fatalf("stored %d, logged %q: want nothing stored and one warning naming the copy and the cause", n, logged)
	}
}

// What Stackstead itself uses on a server (#781) is kept with each sample and
// read back with the newest one; an older helper that sends none reads as none.
func TestLatestKeepsWhatStacksteadUses(t *testing.T) {
	ctx := context.Background()
	pool, id := newServer(t)
	now := time.Now()
	own := []proto.OwnPart{{Name: "helper", MemBytes: 40 << 20}, {Name: "proxy", MemBytes: 30 << 20}}
	if err := metrics.Insert(ctx, pool, id, proto.Metrics{At: now.Add(-time.Minute), CPUPct: 10}); err != nil {
		t.Fatal(err)
	}
	got, err := metrics.Latest(ctx, pool, []uuid.UUID{id})
	if err != nil || got[id].Own != nil {
		t.Fatalf("no own use = %+v, %v", got[id].Own, err)
	}
	if err := metrics.Insert(ctx, pool, id, proto.Metrics{At: now, CPUPct: 33, Own: own}); err != nil {
		t.Fatal(err)
	}
	got, err = metrics.Latest(ctx, pool, []uuid.UUID{id})
	g := got[id].Own
	if err != nil || len(g) != 2 || g[0].Name != "helper" || g[0].MemBytes != 40<<20 ||
		g[1].Name != "proxy" || g[1].MemBytes != 30<<20 {
		t.Fatalf("own use = %+v, %v", got[id].Own, err)
	}
}

// Out-of-memory kills (#306): a part's, a job's and outside both are kept;
// another server's part is dropped; a resent sample is stored once; they go
// after 30 days.
func TestInsertOOMKills(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	mine := partOn(t, pool, server)
	ws2, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "Other")
	otherServer := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'o')`, otherServer, ws2.ID); err != nil {
		t.Fatal(err)
	}
	theirs := partOn(t, pool, otherServer)
	at := time.Now().UTC().Truncate(time.Second)
	ks := []proto.OOMKill{
		{ServiceID: mine.String(), Process: "php-fpm", Kills: 23, AtLimit: true},
		{ServiceID: theirs.String(), Process: "node", Kills: 2},
		{Job: "backup", Kills: 1, AtLimit: true},
		{Process: "redis-server", Kills: 1},
		{Job: "rm -rf", Kills: 1}, // not a job: outside
		{ServiceID: mine.String(), Kills: 0},
	}
	for range 2 {
		if err := metrics.InsertOOMKills(ctx, pool, server, at, at, ks); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := pool.Query(ctx, `select coalesce(service_id::text, ''), coalesce(job, ''), process, kills, at_limit from oom_kills order by kills desc, process, coalesce(job, '')`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var svc, job, proc string
		var n int
		var lim bool
		_ = rows.Scan(&svc, &job, &proc, &n, &lim)
		got = append(got, fmt.Sprintf("%s|%s|%s|%d|%v", svc, job, proc, n, lim))
	}
	rows.Close()
	want := []string{mine.String() + "||php-fpm|23|true", "|||1|false", "|backup||1|true", "||redis-server|1|false"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows:\n got %q\nwant %q", got, want)
	}
	if _, err := metrics.Prune(ctx, pool, at.Add(31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var left int
	_ = pool.QueryRow(ctx, `select count(*) from oom_kills`).Scan(&left)
	if left != 0 {
		t.Fatalf("%d kills kept past 30 days", left)
	}
}

// A helper's samples are kept only for parts of its server's workspace: one
// naming another workspace's part is dropped, never mixed into its figures.
// A part of the same workspace on another server (a move's or restore's
// copy) still counts.
func TestSamplesOnlyForTheServersWorkspace(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	mine := partOn(t, pool, server)
	var ws uuid.UUID
	_ = pool.QueryRow(ctx, `select workspace_id from servers where id = $1`, server).Scan(&ws)
	second := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'b')`, second, ws); err != nil {
		t.Fatal(err)
	}
	ws2, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "Other")
	otherServer := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'o')`, otherServer, ws2.ID); err != nil {
		t.Fatal(err)
	}
	theirs := partOn(t, pool, otherServer)
	at := time.Now().UTC().Truncate(time.Second)
	copyMem := []proto.CopyMem{{Name: "c-1", StartedAt: at.Add(-time.Hour), MemBytes: 1 << 20}}
	// The same workspace's second server reports mine (a move's copy); the
	// first server reports theirs, which it must not.
	for _, x := range []struct {
		server, svc uuid.UUID
	}{{second, mine}, {server, theirs}} {
		if err := metrics.InsertContainers(ctx, pool, x.server, at, []proto.ContainerSample{{ServiceID: x.svc.String(), MemBytes: 1 << 20, Copies: copyMem}}); err != nil {
			t.Fatal(err)
		}
		if err := metrics.InsertSites(ctx, pool, x.server, at, []proto.SiteSample{{ServiceID: x.svc.String(), Host: "a.example.com", Requests: 5}}); err != nil {
			t.Fatal(err)
		}
		if err := metrics.InsertLogCounts(ctx, pool, x.server, []proto.LogCount{{ServiceID: x.svc.String(), Minute: at, Errors: 3}}); err != nil {
			t.Fatal(err)
		}
		if err := metrics.InsertDatabases(ctx, pool, x.server, at, []proto.DatabaseSample{{ServiceID: x.svc.String(), Values: map[string]float64{"connections": 3}}}); err != nil {
			t.Fatal(err)
		}
	}
	// A quiet address is 0 requests with no answer time, never 0 ms (#2157).
	if err := metrics.InsertSites(ctx, pool, second, at.Add(time.Second), []proto.SiteSample{{ServiceID: mine.String(), Host: "a.example.com"}}); err != nil {
		t.Fatal(err)
	}
	var quiet bool
	if err := pool.QueryRow(ctx, `delete from site_samples where at = $1 returning requests = 0 and p50_ms is null and p95_ms is null`, at.Add(time.Second)).Scan(&quiet); err != nil || !quiet {
		t.Fatalf("quiet = %v, %v; want 0 requests and no times", quiet, err)
	}
	for _, table := range []string{"container_samples", "copy_memory", "site_samples", "log_counts", "database_samples"} {
		var n, foreign int
		if err := pool.QueryRow(ctx, `select count(*), count(*) filter (where service_id = $1) from `+table, theirs).Scan(&n, &foreign); err != nil {
			t.Fatal(err)
		}
		if n != 1 || foreign != 0 {
			t.Errorf("%s: %d rows, %d for another workspace's part; want only mine", table, n, foreign)
		}
	}
}

// #1795: a copy's peak between samples (its highest working set, read by the
// helper every 2 s) is kept as the minute's peak when it is above the sampled
// memory; without one, the sample is the peak, as an older helper sends.
func TestInsertContainers_KeepsTheCopyPeakBetweenSamples(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := partOn(t, pool, server)
	at := time.Now().UTC().Truncate(time.Minute).Add(5 * time.Second)
	start := at.Add(-time.Hour)
	send := func(at time.Time, mem, peak int64) {
		t.Helper()
		cs := []proto.CopyMem{{Name: "c-1", StartedAt: start, MemBytes: mem, MemLimitBytes: 768 << 20, PeakBytes: peak}}
		if err := metrics.InsertContainers(ctx, pool, server, at, []proto.ContainerSample{{ServiceID: svc.String(), MemBytes: mem, Copies: cs}}); err != nil {
			t.Fatal(err)
		}
	}
	send(at, 146<<20, 690<<20)                    // a spike the sample missed
	send(at.Add(15*time.Second), 150<<20, 0)      // no peak sent: the sample counts
	send(at.Add(30*time.Second), 100<<20, 50<<20) // a peak below the sample is no peak
	var peak, avg int64
	if err := pool.QueryRow(ctx, `select peak_bytes, avg_bytes from copy_memory where service_id = $1 and step = 60`, svc).Scan(&peak, &avg); err != nil {
		t.Fatal(err)
	}
	if peak != 690<<20 {
		t.Fatalf("peak = %d MB, want 690", peak>>20)
	}
	if avg > 200<<20 {
		t.Fatalf("average = %d MB: the spike must not count into the average", avg>>20)
	}
}

// #1795: the last peak of a run that ended comes in its own list and only raises
// the peak of that run's newest minute, whether or not the part has a live copy:
// no row, no sample, no average moves.
func TestInsertPeakFinals_RaiseOnlyTheirRunsLatestMinute(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := partOn(t, pool, server)
	at := time.Now().UTC().Truncate(time.Minute).Add(5 * time.Second)
	first, second := at.Add(-time.Hour), at.Add(-time.Minute)
	send := func(at time.Time, started time.Time, mem int64) {
		t.Helper()
		cs := []proto.CopyMem{{Name: "c-1", StartedAt: started, MemBytes: mem, MemLimitBytes: 768 << 20}}
		if err := metrics.InsertContainers(ctx, pool, server, at, []proto.ContainerSample{{ServiceID: svc.String(), MemBytes: mem, Copies: cs}}); err != nil {
			t.Fatal(err)
		}
	}
	send(at.Add(-time.Minute), first, 100<<20)
	send(at, first, 120<<20)
	send(at.Add(time.Minute), second, 30<<20) // the run after it, same container name, live in this sample
	final := func(started time.Time, peak int64, serviceID string) {
		t.Helper()
		if err := metrics.InsertPeakFinals(ctx, pool, server, []proto.PeakFinal{{ServiceID: serviceID, Name: "c-1", StartedAt: started, PeakBytes: peak}}); err != nil {
			t.Fatal(err)
		}
	}
	final(first, 740<<20, svc.String())
	final(first, 10<<20, svc.String())                 // never lowers
	final(at.Add(-2*time.Hour), 999<<20, svc.String()) // a run with no row: nothing is made
	final(first, 999<<20, uuid.NewString())            // a part this server does not run
	rows, err := pool.Query(ctx, `select started_at, peak_bytes, avg_bytes, samples from copy_memory where service_id = $1 order by started_at, at`, svc)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type row struct {
		started   time.Time
		peak, avg int64
		samples   int32
	}
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.started, &r.peak, &r.avg, &r.samples); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if len(got) != 3 {
		t.Fatalf("%d rows, want 3: a final peak makes none", len(got))
	}
	if got[0].peak != 100<<20 || got[1].peak != 740<<20 || got[1].avg != 120<<20 || got[1].samples != 1 {
		t.Fatalf("first run's rows = %+v, want only its newest minute raised to 740 MB", got[:2])
	}
	if got[2].peak != 30<<20 {
		t.Fatalf("the live run's peak = %d MB, want 30: it is not the first run's", got[2].peak>>20)
	}
	var samples int
	if err := pool.QueryRow(ctx, `select count(*) from container_samples where service_id = $1`, svc).Scan(&samples); err != nil {
		t.Fatal(err)
	}
	if samples != 3 {
		t.Fatalf("%d container samples, want 3: a final peak is no sample", samples)
	}
}

// Copies that wrote nothing (replaced by a deploy) keep their own share: a part deployed often
// must not push out the crash copies that have lines (#1786 review).
func TestEmptyReplacedCopiesDoNotEvictCrashCopies(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := partOn(t, pool, server)
	at := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	var cs []proto.StoppedCopy
	for i := 0; i < 5; i++ {
		cs = append(cs, proto.StoppedCopy{ServiceID: svc.String(), Container: fmt.Sprintf("ss-1-aaaaaaaa-%d", i+1),
			At: at.Add(time.Duration(i) * time.Minute), Lines: []proto.LogLine{{At: at, Text: "boom"}}})
	}
	for i := 0; i < 50; i++ {
		cs = append(cs, proto.StoppedCopy{ServiceID: svc.String(), Container: fmt.Sprintf("ss-1-aaaaaaaa-%d", i+100),
			At: at.Add(time.Hour + time.Duration(i)*time.Minute), Replaced: true})
	}
	if err := metrics.InsertStoppedCopies(ctx, pool, server, cs, nil); err != nil {
		t.Fatal(err)
	}
	var withLines, empty int
	_ = pool.QueryRow(ctx, `select count(*) filter (where lines <> '[]'::jsonb), count(*) filter (where lines = '[]'::jsonb) from stopped_copies where service_id = $1`, svc).Scan(&withLines, &empty)
	if withLines != 5 || empty == 0 || empty > proto.StoppedCopiesPerPart {
		t.Fatalf("%d copies with lines and %d empty, want all 5 kept and a small number of empty ones", withLines, empty)
	}
}
