// Range queries for charts: a fixed number of points per range, each point the
// average of its time bucket. Buckets with no samples come back as nil so the
// chart shows a gap instead of a misleading zero.
package metrics

import (
	"context"
	"fmt"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
)

// Retention is how long samples are kept.
const Retention = 30 * 24 * time.Hour

// Range is a chart time range.
type Range struct {
	Name   string
	Points int
	Step   time.Duration
}

var ranges = map[string]Range{
	"1h":  {"1h", 60, time.Minute},
	"6h":  {"6h", 72, 5 * time.Minute},
	"24h": {"24h", 96, 15 * time.Minute},
	"7d":  {"7d", 84, 2 * time.Hour},
	"30d": {"30d", 90, 8 * time.Hour},
}

// ParseRange accepts 1h, 6h, 24h, 7d or 30d; empty means 24h.
func ParseRange(s string) (Range, error) {
	if s == "" {
		s = "24h"
	}
	r, ok := ranges[s]
	if !ok {
		return Range{}, fmt.Errorf("unknown range %q: use 1h, 6h, 24h, 7d or 30d", s)
	}
	return r, nil
}

// Series is one server's chart data, oldest first. Nil means no data.
type Series struct {
	Times         []time.Time
	CPUPct        []*float64
	MemUsedBytes  []*float64
	DiskUsedBytes []*float64
	Load1         []*float64
	NetRxBps      []*float64
	NetTxBps      []*float64
}

// Query returns r.Points buckets ending with the bucket that contains now.
func Query(ctx context.Context, q db.Querier, serverID uuid.UUID, r Range, now time.Time) (Series, error) {
	last := now.UTC().Truncate(r.Step)
	first := last.Add(-time.Duration(r.Points-1) * r.Step)
	rows, err := q.Query(ctx, `
		with b as (select generate_series($2::timestamptz, $3::timestamptz, $4::bigint * interval '1 second') as t)
		select b.t, avg(m.cpu_pct)::float8, avg(m.mem_used_bytes)::float8, avg(m.disk_used_bytes)::float8,
		       avg(m.load1)::float8, avg(m.net_rx_bps)::float8, avg(m.net_tx_bps)::float8
		from b left join server_metrics m
		  on m.server_id = $1 and m.at >= b.t and m.at < b.t + $4::bigint * interval '1 second'
		group by b.t order by b.t`,
		serverID, first, last, int64(r.Step/time.Second))
	if err != nil {
		return Series{}, err
	}
	defer rows.Close()
	var s Series
	for rows.Next() {
		var t time.Time
		var cpu, mem, disk, load, rx, tx *float64
		if err := rows.Scan(&t, &cpu, &mem, &disk, &load, &rx, &tx); err != nil {
			return Series{}, err
		}
		s.Times = append(s.Times, t)
		s.CPUPct = append(s.CPUPct, cpu)
		s.MemUsedBytes = append(s.MemUsedBytes, mem)
		s.DiskUsedBytes = append(s.DiskUsedBytes, disk)
		s.Load1 = append(s.Load1, load)
		s.NetRxBps = append(s.NetRxBps, rx)
		s.NetTxBps = append(s.NetTxBps, tx)
	}
	return s, rows.Err()
}

// Latest returns the newest sample for each server that has one.
func Latest(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]proto.Metrics, error) {
	out := map[uuid.UUID]proto.Metrics{}
	rows, err := q.Query(ctx, `
		select distinct on (server_id) server_id, at, coalesce(cpu_pct, 0), coalesce(mem_used_bytes, 0),
		       coalesce(disk_used_bytes, 0), coalesce(load1, 0), coalesce(load5, 0), coalesce(load15, 0),
		       coalesce(net_rx_bps, 0), coalesce(net_tx_bps, 0)
		from server_metrics where server_id = any($1) order by server_id, at desc`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var m proto.Metrics
		var cpu, l1, l5, l15 float32
		var mem, disk, rx, tx int64
		if err := rows.Scan(&id, &m.At, &cpu, &mem, &disk, &l1, &l5, &l15, &rx, &tx); err != nil {
			return nil, err
		}
		m.CPUPct, m.Load1, m.Load5, m.Load15 = float64(cpu), float64(l1), float64(l5), float64(l15)
		m.MemUsedBytes, m.DiskUsedBytes, m.NetRxBps, m.NetTxBps = uint64(mem), uint64(disk), uint64(rx), uint64(tx)
		out[id] = m
	}
	return out, rows.Err()
}

// Prune deletes samples older than olderThan and returns how many were removed.
func Prune(ctx context.Context, q db.Querier, olderThan time.Time) (int64, error) {
	tag, err := q.Exec(ctx, `delete from server_metrics where at < $1`, olderThan)
	return tag.RowsAffected(), err
}
