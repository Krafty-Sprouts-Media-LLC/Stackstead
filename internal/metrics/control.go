// The control server's own figures (#827): it samples its own machine (package
// machine) and keeps them as minute rows of kind "control" in the same
// roll-up table as servers' figures, written as the samples come. It keeps
// no raw samples, so there is no table of its own: the hourly pass, the
// charts and the pruning treat its rows like every other kind's.
package metrics

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// KindControl is the control server's own machine; its one subject is ControlSubject.
const KindControl = "control"

// ControlSubject is the subject of the control server's rows: there is one control server.
const ControlSubject = "control"

// ControlFresh is how old the control server's last sample may be and still
// be shown as the machine now: a few missed samples, not a sampler that stopped.
const ControlFresh = 2 * time.Minute

func init() { Names[KindControl] = Names[KindServer] }

// Control keeps the control server's samples: the minute being filled, and
// the latest sample for the page's figures. Its zero value is ready. Record
// has one caller at a time (the control server's sampling loop); Latest may
// be called alongside it.
type Control struct {
	mu     sync.Mutex
	latest *proto.Metrics
	minute time.Time
	n      int
	sum    map[string]float64
	peak   map[string]float64
}

// Record adds one sample of the control server's machine: it becomes the
// latest, and its minute's row is written again with the minute's average,
// peak and sum so far. A minute this Control has not counted yet (the first
// after a restart, or a clock set back) starts from the row already kept for
// it, so a restart mid-minute adds to that minute instead of replacing it.
func (c *Control) Record(ctx context.Context, q db.Querier, m proto.Metrics) error {
	at := m.At.UTC().Truncate(time.Minute)
	c.mu.Lock()
	cp := m
	c.latest = &cp // the machine now, even while its minute cannot be kept
	fresh := !at.Equal(c.minute)
	c.mu.Unlock()
	var kept map[string][3]float64 // name: avg, peak, sum
	if fresh {
		var err error
		if kept, err = keptMinute(ctx, q, at); err != nil {
			return err
		}
	}
	vals := map[string]float64{"cpu": m.CPUPct, "mem": float64(m.MemUsedBytes), "disk": float64(m.DiskUsedBytes),
		"load1": m.Load1, "net_rx": float64(m.NetRxBps), "net_tx": float64(m.NetTxBps)}
	c.mu.Lock()
	if fresh {
		c.minute, c.n, c.sum, c.peak = at, 0, map[string]float64{}, map[string]float64{}
		// Every series of a minute is written together, so any one with an
		// average says how many samples the kept row holds.
		for _, r := range kept {
			if r[0] > 0 {
				c.n = int(r[2]/r[0] + 0.5)
				break
			}
		}
		if c.n > 0 {
			for k, r := range kept {
				c.peak[k], c.sum[k] = r[1], r[2]
			}
		}
	}
	had := c.n
	c.n++
	args := []any{KindControl, ControlSubject, at}
	sql := `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum) values `
	for i, name := range Names[KindControl] {
		v := vals[name]
		c.sum[name] += v
		if p, ok := c.peak[name]; had == 0 || !ok || v > p {
			c.peak[name] = v
		}
		if i > 0 {
			sql += ", "
		}
		n := len(args)
		sql += fmt.Sprintf("(60, $1, $2, $%d, $3, $%d, $%d, $%d)", n+1, n+2, n+3, n+4)
		args = append(args, name, c.sum[name]/float64(c.n), c.peak[name], c.sum[name])
	}
	c.mu.Unlock()
	// One statement, so a chart never reads a minute with some series written and not others.
	if _, err := q.Exec(ctx, sql+` on conflict (step, kind, subject, name, at) do update
		set avg = excluded.avg, peak = excluded.peak, sum = excluded.sum`, args...); err != nil {
		return fmt.Errorf("keep the control server's figures: %w", err)
	}
	return nil
}

// keptMinute reads the control server's row for minute at, by series name.
func keptMinute(ctx context.Context, q db.Querier, at time.Time) (map[string][3]float64, error) {
	rows, err := q.Query(ctx, `select name, coalesce(avg, 0), coalesce(peak, 0), coalesce(sum, 0) from metric_rollups
		where step = 60 and kind = $1 and subject = $2 and at = $3`, KindControl, ControlSubject, at)
	if err != nil {
		return nil, fmt.Errorf("read the control server's figures: %w", err)
	}
	defer rows.Close()
	out := map[string][3]float64{}
	for rows.Next() {
		var name string
		var r [3]float64
		if err := rows.Scan(&name, &r[0], &r[1], &r[2]); err != nil {
			return nil, err
		}
		out[name] = r
	}
	return out, rows.Err()
}

// Latest is the control server's last sample, or nil when there is none
// newer than ControlFresh at now.
func (c *Control) Latest(now time.Time) *proto.Metrics {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.latest == nil || now.Sub(c.latest.At) > ControlFresh {
		return nil
	}
	cp := *c.latest
	return &cp
}
