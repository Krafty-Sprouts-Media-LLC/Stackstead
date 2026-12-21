// Roll-ups: raw 15-second samples are folded into one row a minute, and minute
// rows into one row an hour, each keeping the average, the peak and the sum
// (decision 0010). Charts read these rows, so a 30-day chart reads at most 720
// hour rows per series instead of 172,800 raw samples.
package metrics

import (
	"context"
	"fmt"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"

	"github.com/google/uuid"
)

// How long each kind of row is kept.
const (
	RawRetention    = 2 * time.Hour
	MinuteRetention = 7 * 24 * time.Hour
	HourRetention   = 30 * 24 * time.Hour
	// LogCountRetention matches how long helpers keep the output itself.
	LogCountRetention = 14 * 24 * time.Hour
	// Each copy's own memory (#308): minute rows for the last two days,
	// hour rows for a month-end compared with the month before.
	CopyMinuteRetention = 48 * time.Hour
	CopyHourRetention   = 35 * 24 * time.Hour
)

// Kinds of subject a roll-up row describes.
const (
	KindServer    = "server"    // subject: a server id
	KindContainer = "container" // subject: a service id, its copies on every server summed
	KindSite      = "site"      // subject: a service id, its addresses summed
	KindDatabase  = "database"  // subject: a database service id, numbers from its engine
	// KindControl (control.go): the control server's own machine, written as minute rows.
)

// Names lists the series each kind keeps.
var Names = map[string][]string{
	KindServer:    {"cpu", "mem", "disk", "load1", "net_rx", "net_tx"},
	KindContainer: {"cpu", "mem", "net_rx", "net_tx", "disk_read", "disk_write"},
	KindSite:      {"requests", "r4xx", "r5xx", "p50_ms", "p95_ms"},
	KindDatabase: {"connections", "max_connections", "queries_per_s", "size_bytes", "cache_hit_pct",
		"keys", "mem_used", "mem_max", "hit_pct", "evicted"},
}

// rawMinutes is SQL giving (subject, name, at, avg, peak, sum) per minute from
// the raw samples of kind, between the parameters from and to, and for one
// subject when subject is not empty.
func rawMinutes(kind, from, to, subject string) string {
	switch kind {
	case KindServer:
		f := ""
		if subject != "" {
			f = " and m.server_id::text = " + subject
		}
		return fmt.Sprintf(`select m.server_id::text as subject, x.n as name, date_trunc('minute', m.at) as at,
			avg(x.v) as avg, max(x.v) as peak, sum(x.v) as sum
		from server_metrics m,
		     lateral (values ('cpu', m.cpu_pct::float8), ('mem', m.mem_used_bytes::float8),
		                     -- What it uses less what builds use (#2050): builds are what the margin keeps room for.
		                     ('mem_apps', (m.mem_used_bytes - coalesce((select sum((o ->> 'memBytes')::bigint) from jsonb_array_elements(
		                         case when jsonb_typeof(m.own) = 'array' then m.own else '[]'::jsonb end) o where o ->> 'name' = 'builder'), 0))::float8),
		                     ('disk', m.disk_used_bytes::float8), ('load1', m.load1::float8),
		                     ('net_rx', m.net_rx_bps::float8), ('net_tx', m.net_tx_bps::float8)) x(n, v)
		where m.at >= %s and m.at < %s and x.v is not null%s
		group by 1, 2, 3`, from, to, f)
	case KindContainer:
		// Each server's copies are averaged over the minute first, then the
		// servers are added up: two servers at 30% each is a service at 60%.
		f := ""
		if subject != "" {
			f = " and c.service_id::text = " + subject
		}
		return fmt.Sprintf(`select * from (with per as (
			select c.service_id, c.server_id, date_trunc('minute', c.at) as at, x.n,
			       avg(x.v) as a, max(x.v) as p, sum(x.v) as s
			from container_samples c,
			     lateral (values ('cpu', c.cpu_pct::float8), ('mem', c.mem_bytes::float8),
			                     ('net_rx', c.net_rx_bps::float8), ('net_tx', c.net_tx_bps::float8),
			                     ('disk_read', c.disk_read_bps::float8), ('disk_write', c.disk_write_bps::float8)) x(n, v)
			where c.at >= %s and c.at < %s and x.v is not null%s
			group by 1, 2, 3, 4)
		select service_id::text as subject, n as name, at, sum(a) as avg, sum(p) as peak, sum(s) as sum
		from per group by 1, 2, 3) cr`, from, to, f)
	case KindSite:
		// Counts are added up; response times are averaged weighted by requests.
		f := ""
		if subject != "" {
			f = " and service_id::text = " + subject
		}
		return fmt.Sprintf(`select * from (with per as (
			select service_id, date_trunc('minute', at) as at,
			       sum(requests)::float8 as req, sum(r4xx)::float8 as r4, sum(r5xx)::float8 as r5,
			       sum(p50_ms::float8 * requests) filter (where p50_ms is not null)
			         / nullif(sum(requests) filter (where p50_ms is not null), 0) as p50,
			       max(p50_ms)::float8 as p50max,
			       sum(p95_ms::float8 * requests) filter (where p95_ms is not null)
			         / nullif(sum(requests) filter (where p95_ms is not null), 0) as p95,
			       max(p95_ms)::float8 as p95max
			from site_samples
			where at >= %s and at < %s%s
			group by 1, 2)
		select service_id::text as subject, x.n as name, at, x.a as avg, x.p as peak, x.s as sum
		from per, lateral (values ('requests', req, req, req), ('r4xx', r4, r4, r4), ('r5xx', r5, r5, r5),
		                          ('p50_ms', p50, p50max, null::float8), ('p95_ms', p95, p95max, null::float8)) x(n, a, p, s)
		where x.a is not null) sr`, from, to, f)
	case KindDatabase:
		f := ""
		if subject != "" {
			f = " and service_id::text = " + subject
		}
		return fmt.Sprintf(`select service_id::text as subject, name, date_trunc('minute', at) as at,
			avg(value) as avg, max(value) as peak, sum(value) as sum
		from database_samples
		where at >= %s and at < %s%s
		group by 1, 2, 3`, from, to, f)
	case KindControl:
		// It keeps no raw samples: its minute rows are written as the samples come
		// (control.go). The bounds stay in the query so their types are known.
		return fmt.Sprintf(`select null::text as subject, null::text as name, null::timestamptz as at,
			null::float8 as avg, null::float8 as peak, null::float8 as sum
		where false and %s::timestamptz < %s::timestamptz`, from, to)
	}
	panic("metrics: unknown kind " + kind)
}

// Rollup windows: each minute's pass looks back minuteLookback; the hourly
// full pass looks back as far as raw samples are kept, for samples a helper
// sends late after a reconnect.
const minuteLookback = 10 * time.Minute

// Rollup folds the last few finished minutes of raw samples into minute rows
// and the last finished hours of minute rows into hour rows. Run it every
// minute. Rows are recomputed and replaced only when they changed, so
// running it again is safe.
func Rollup(ctx context.Context, q db.Querier, now time.Time) error {
	return rollup(ctx, q, now, minuteLookback)
}

// RollupAll is Rollup over every raw sample still kept. Run it hourly.
func RollupAll(ctx context.Context, q db.Querier, now time.Time) error {
	return rollup(ctx, q, now, RawRetention)
}

func rollup(ctx context.Context, q db.Querier, now time.Time, lookback time.Duration) error {
	cut := now.UTC().Truncate(time.Minute)
	for _, kind := range []string{KindServer, KindContainer, KindSite, KindDatabase} {
		if _, err := q.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
			select 60, $3, subject, name, at, avg, peak, sum from (`+rawMinutes(kind, "$1", "$2", "")+`) r
			on conflict (step, kind, subject, name, at) do update
			set avg = excluded.avg, peak = excluded.peak, sum = excluded.sum
			where (metric_rollups.avg, metric_rollups.peak, metric_rollups.sum) is distinct from (excluded.avg, excluded.peak, excluded.sum)`,
			cut.Add(-lookback), cut, kind); err != nil {
			return fmt.Errorf("roll up %s minutes: %w", kind, err)
		}
	}
	hcut := now.UTC().Truncate(time.Hour)
	if _, err := q.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
		select 3600, kind, subject, name, date_trunc('hour', at), avg(avg), max(peak), sum(sum)
		from metric_rollups where step = 60 and at >= $1 and at < $2
		group by 1, 2, 3, 4, 5
		on conflict (step, kind, subject, name, at) do update
		set avg = excluded.avg, peak = excluded.peak, sum = excluded.sum
		where (metric_rollups.avg, metric_rollups.peak, metric_rollups.sum) is distinct from (excluded.avg, excluded.peak, excluded.sum)`,
		hcut.Add(-hourLookback(lookback)), hcut); err != nil {
		return fmt.Errorf("roll up hours: %w", err)
	}
	// Each copy's memory, by the hour (#308), from its minute rows.
	if _, err := q.Exec(ctx, `insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, limit_bytes, samples)
		select service_id, server_id, container, started_at, 3600, date_trunc('hour', at), avg(avg_bytes)::bigint, max(peak_bytes), max(limit_bytes), count(*)
		from copy_memory where step = 60 and at >= $1 and at < $2
		group by 1, 2, 3, 4, 6
		on conflict (service_id, container, started_at, step, at) do update
		set avg_bytes = excluded.avg_bytes, peak_bytes = excluded.peak_bytes, limit_bytes = excluded.limit_bytes, samples = excluded.samples
		where (copy_memory.avg_bytes, copy_memory.peak_bytes, copy_memory.samples) is distinct from (excluded.avg_bytes, excluded.peak_bytes, excluded.samples)`,
		hcut.Add(-hourLookback(lookback)), hcut); err != nil {
		return fmt.Errorf("roll up copies' hours: %w", err)
	}
	return nil
}

// hourLookback is how many finished hours a pass folds: the last one each
// minute, and every hour the raw samples reach back to on the full pass.
func hourLookback(lookback time.Duration) time.Duration {
	if lookback > time.Hour {
		return lookback + time.Hour
	}
	return time.Hour
}

// Chart is one subject's series for a range, oldest first. Nil means no data:
// the chart shows a gap, never a zero.
type Chart struct {
	Times []time.Time
	Avg   map[string][]*float64
	Peak  map[string][]*float64
	Sum   map[string][]*float64
}

// Points returns r.Points buckets ending with the bucket that contains now.
// Ranges of a day or less read minute rows; longer ranges read hour rows.
// The last few minutes, not rolled up yet, are read from the raw samples.
func Points(ctx context.Context, q db.Querier, kind, subject string, names []string, r Range, now time.Time) (Chart, error) {
	last := now.UTC().Truncate(r.Step)
	first := last.Add(-time.Duration(r.Points-1) * r.Step)
	cut := now.UTC().Truncate(time.Minute).Add(-5 * time.Minute)
	hcut := first
	if r.Step >= time.Hour {
		hcut = cut.Truncate(time.Hour)
	}
	if kind == KindControl {
		// Its minute rows are written as the samples come (control.go), up to now.
		cut = last.Add(r.Step)
	}
	rows, err := q.Query(ctx, `
		with src as (
			select name, at, avg, peak, sum from metric_rollups
			where step = 3600 and kind = $1 and subject = $2 and name = any($3) and at >= $4 and at < $6
			union all
			select name, at, avg, peak, sum from metric_rollups
			where step = 60 and kind = $1 and subject = $2 and name = any($3) and at >= greatest($4, $6) and at < $7
			union all
			select name, at, avg, peak, sum from (`+rawMinutes(kind, "$7", "$8", "$2")+`) raw
			where name = any($3)
		),
		b as (select generate_series($4::timestamptz, $5::timestamptz, $9::bigint * interval '1 second') as t)
		select b.t, n.name, avg(src.avg), max(src.peak), sum(src.sum)
		from b cross join unnest($3::text[]) n(name)
		left join src on src.name = n.name and src.at >= b.t and src.at < b.t + $9::bigint * interval '1 second'
		group by b.t, n.name order by b.t, n.name`,
		kind, subject, names, first, last, hcut, cut, last.Add(r.Step), int64(r.Step/time.Second))
	if err != nil {
		return Chart{}, err
	}
	defer rows.Close()
	c := Chart{Avg: map[string][]*float64{}, Peak: map[string][]*float64{}, Sum: map[string][]*float64{}}
	for rows.Next() {
		var t time.Time
		var name string
		var avg, peak, sum *float64
		if err := rows.Scan(&t, &name, &avg, &peak, &sum); err != nil {
			return Chart{}, err
		}
		if len(c.Times) == 0 || !c.Times[len(c.Times)-1].Equal(t) {
			c.Times = append(c.Times, t)
		}
		c.Avg[name] = append(c.Avg[name], avg)
		c.Peak[name] = append(c.Peak[name], peak)
		c.Sum[name] = append(c.Sum[name], sum)
	}
	return c, rows.Err()
}

// Prune deletes raw samples older than RawRetention, minute rows older than
// MinuteRetention, and hour rows and deaths older than HourRetention, and
// returns how many rows were removed.
func Prune(ctx context.Context, q db.Querier, now time.Time) (int64, error) {
	var total int64
	for _, s := range []struct {
		sql string
		age time.Duration
	}{
		{`delete from server_metrics where at < $1`, RawRetention},
		{`delete from container_samples where at < $1`, RawRetention},
		{`delete from site_samples where at < $1`, RawRetention},
		{`delete from database_samples where at < $1`, RawRetention},
		{`delete from metric_rollups where step = 60 and at < $1`, MinuteRetention},
		{`delete from metric_rollups where step = 3600 and at < $1`, HourRetention},
		{`delete from service_deaths where at < $1`, HourRetention},
		{`delete from copy_memory where step = 60 and at < $1`, CopyMinuteRetention},
		{`delete from copy_memory where step = 3600 and at < $1`, CopyHourRetention},
		{`delete from oom_kills where at < $1`, HourRetention},
		{`delete from statement_samples where at < $1`, HourRetention},
		{`delete from log_counts where minute < $1`, LogCountRetention},
		{`delete from stopped_copies where stopped_at < $1`, StoppedCopyKeep},
		// Whose a volume was (#227): kept while the part exists or its
		// deleted-app backups are kept.
		{`delete from part_volumes_seen p where last_seen < $1 and not exists (select 1 from services s where s.id = p.service_id)
			and not exists (select 1 from deleted_app_points d where d.service_id = p.service_id)`, time.Hour},
	} {
		tag, err := q.Exec(ctx, s.sql, now.Add(-s.age))
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
	}
	return total, nil
}

// LogCounts is a service's error and warning lines per bucket of r, oldest
// first: r.Points buckets ending with the one that contains now.
type LogCounts struct {
	Times  []time.Time
	Errors []int
	Warns  []int
}

// CountLogs sums a service's per-minute log counts into r's buckets.
func CountLogs(ctx context.Context, q db.Querier, service uuid.UUID, r Range, now time.Time) (LogCounts, error) {
	last := now.UTC().Truncate(r.Step)
	first := last.Add(-time.Duration(r.Points-1) * r.Step)
	rows, err := q.Query(ctx, `
		with b as (select generate_series($2::timestamptz, $3::timestamptz, $4::bigint * interval '1 second') as t)
		select b.t, coalesce(sum(c.errors), 0)::int, coalesce(sum(c.warns), 0)::int
		from b left join log_counts c
		  on c.service_id = $1 and c.minute >= b.t and c.minute < b.t + $4::bigint * interval '1 second'
		group by b.t order by b.t`, service, first, last, int64(r.Step/time.Second))
	if err != nil {
		return LogCounts{}, err
	}
	defer rows.Close()
	var out LogCounts
	for rows.Next() {
		var t time.Time
		var e, w int
		if err := rows.Scan(&t, &e, &w); err != nil {
			return LogCounts{}, err
		}
		out.Times, out.Errors, out.Warns = append(out.Times, t), append(out.Errors, e), append(out.Warns, w)
	}
	return out, rows.Err()
}
