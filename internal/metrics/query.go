// Range queries for charts: a fixed number of points per range, each point the
// average of its time bucket, read from the roll-ups. Buckets with no samples
// come back as nil so the chart shows a gap instead of a misleading zero.
package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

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

// Query returns a server's average series for r: r.Points buckets ending with
// the bucket that contains now, read from the roll-ups (see Points).
func Query(ctx context.Context, q db.Querier, serverID uuid.UUID, r Range, now time.Time) (Series, error) {
	c, err := Points(ctx, q, KindServer, serverID.String(), Names[KindServer], r, now)
	if err != nil {
		return Series{}, err
	}
	return Series{Times: c.Times, CPUPct: c.Avg["cpu"], MemUsedBytes: c.Avg["mem"], DiskUsedBytes: c.Avg["disk"],
		Load1: c.Avg["load1"], NetRxBps: c.Avg["net_rx"], NetTxBps: c.Avg["net_tx"]}, nil
}

// Latest returns the newest sample for each server that has one.
func Latest(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]proto.Metrics, error) {
	out := map[uuid.UUID]proto.Metrics{}
	rows, err := q.Query(ctx, `
		select distinct on (server_id) server_id, at, coalesce(cpu_pct, 0), coalesce(mem_used_bytes, 0),
		       coalesce(disk_used_bytes, 0), coalesce(load1, 0), coalesce(load5, 0), coalesce(load15, 0),
		       coalesce(net_rx_bps, 0), coalesce(net_tx_bps, 0), own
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
		var own []byte
		if err := rows.Scan(&id, &m.At, &cpu, &mem, &disk, &l1, &l5, &l15, &rx, &tx, &own); err != nil {
			return nil, err
		}
		if own != nil {
			_ = json.Unmarshal(own, &m.Own) // a damaged value reads as not said
		}
		m.CPUPct, m.Load1, m.Load5, m.Load15 = float64(cpu), float64(l1), float64(l5), float64(l15)
		m.MemUsedBytes, m.DiskUsedBytes, m.NetRxBps, m.NetTxBps = uint64(mem), uint64(disk), uint64(rx), uint64(tx)
		out[id] = m
	}
	return out, rows.Err()
}

// Engine is a database's latest numbers from its engine, with how much it
// grew over the last week and how many keys were pushed out in the last day.
// Nil fields were not measured; nothing is reported as zero by default.
type Engine struct {
	Latest          map[string]float64 `json:"latest"`
	At              time.Time          `json:"at"`
	GrowthWeekBytes *float64           `json:"growthWeekBytes"`
	EvictedDay      *float64           `json:"evictedDay"`
}

// engineFresh is how old a database's latest reading may be and still be
// shown: a few missed reads, not a database that stopped.
const engineFresh = 5 * time.Minute

// DatabaseEngine returns a database's latest engine numbers, or nil when none
// were read lately (it is starting, stopped, or its helper is too old).
func DatabaseEngine(ctx context.Context, q db.Querier, service string, now time.Time) (*Engine, error) {
	rows, err := q.Query(ctx, `select distinct on (name) name, value, at from database_samples
		where service_id::text = $1 and at > $2 order by name, at desc`, service, now.Add(-engineFresh))
	if err != nil {
		return nil, err
	}
	e := &Engine{Latest: map[string]float64{}}
	for rows.Next() {
		var n string
		var v float64
		var at time.Time
		if err := rows.Scan(&n, &v, &at); err != nil {
			rows.Close()
			return nil, err
		}
		e.Latest[n] = v
		if at.After(e.At) {
			e.At = at
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(e.Latest) == 0 {
		return nil, nil
	}
	if size, ok := e.Latest["size_bytes"]; ok {
		var first *float64
		if err := q.QueryRow(ctx, `select avg from metric_rollups where kind = $1 and subject = $2 and name = 'size_bytes'
			and at >= $3 order by at, step desc limit 1`, KindDatabase, service, now.Add(-7*24*time.Hour)).Scan(&first); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if first != nil {
			g := size - *first
			e.GrowthWeekBytes = &g
		}
	}
	if _, ok := e.Latest["evicted"]; ok {
		r, _ := ParseRange("24h")
		c, err := Points(ctx, q, KindDatabase, service, []string{"evicted"}, r, now)
		if err != nil {
			return nil, err
		}
		var sum float64
		for _, v := range c.Sum["evicted"] {
			if v != nil {
				sum += *v
			}
		}
		e.EvictedDay = &sum
	}
	return e, nil
}
