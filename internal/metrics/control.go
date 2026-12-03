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
// the latest sample for the page's figures. Its zero value is ready.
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
// peak and sum so far.
func (c *Control) Record(ctx context.Context, q db.Querier, m proto.Metrics) error {
	at := m.At.UTC().Truncate(time.Minute)
	vals := map[string]float64{"cpu": m.CPUPct, "mem": float64(m.MemUsedBytes), "disk": float64(m.DiskUsedBytes),
		"load1": m.Load1, "net_rx": float64(m.NetRxBps), "net_tx": float64(m.NetTxBps)}
	type row struct{ avg, peak, sum float64 }
	rows := map[string]row{}
	c.mu.Lock()
	cp := m
	c.latest = &cp
	if !at.Equal(c.minute) {
		c.minute, c.n, c.sum, c.peak = at, 0, map[string]float64{}, map[string]float64{}
	}
	c.n++
	for k, v := range vals {
		c.sum[k] += v
		if c.n == 1 || v > c.peak[k] {
			c.peak[k] = v
		}
		rows[k] = row{c.sum[k] / float64(c.n), c.peak[k], c.sum[k]}
	}
	c.mu.Unlock()
	for _, name := range Names[KindControl] {
		r := rows[name]
		if _, err := q.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
			values (60, $1, $2, $3, $4, $5, $6, $7)
			on conflict (step, kind, subject, name, at) do update
			set avg = excluded.avg, peak = excluded.peak, sum = excluded.sum`,
			KindControl, ControlSubject, name, at, r.avg, r.peak, r.sum); err != nil {
			return fmt.Errorf("keep the control server's %s: %w", name, err)
		}
	}
	return nil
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
