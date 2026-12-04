// The control server's own figures (#827): it measures its own machine and
// keeps the same minute and hour rows a server's helper's samples become.
package metrics_test

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestControlKeepsMinuteRowsAndCharts(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	c := &metrics.Control{}
	minute := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	for i, cpu := range []float64{10, 90, 20} {
		at := minute.Add(time.Duration(i*15) * time.Second)
		if err := c.Record(ctx, pool, proto.Metrics{At: at, CPUPct: cpu, MemUsedBytes: 1 << 30, DiskUsedBytes: 5 << 30}); err != nil {
			t.Fatal(err)
		}
	}
	// The minute row is written as the samples come, so the chart has the minute at once.
	avg, peak, _, ok := rollup(t, pool, 60, metrics.KindControl, metrics.ControlSubject, "cpu", minute)
	if !ok || avg != 40 || peak != 90 {
		t.Fatalf("minute row = %v/%v (found %v), want avg 40 peak 90", avg, peak, ok)
	}
	// A new minute starts its own row; the last one stays as it was.
	if err := c.Record(ctx, pool, proto.Metrics{At: minute.Add(time.Minute), CPUPct: 50}); err != nil {
		t.Fatal(err)
	}
	if avg, _, _, _ := rollup(t, pool, 60, metrics.KindControl, metrics.ControlSubject, "cpu", minute); avg != 40 {
		t.Fatalf("the finished minute changed: %v", avg)
	}
	if avg, _, _, ok := rollup(t, pool, 60, metrics.KindControl, metrics.ControlSubject, "cpu", minute.Add(time.Minute)); !ok || avg != 50 {
		t.Fatalf("next minute = %v (found %v)", avg, ok)
	}

	// The chart reads them like a server's.
	r, _ := metrics.ParseRange("1h")
	ch, err := metrics.Points(ctx, pool, metrics.KindControl, metrics.ControlSubject, metrics.Names[metrics.KindControl], r, minute.Add(90*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	n := len(ch.Avg["cpu"])
	if n != r.Points || ch.Avg["cpu"][n-2] == nil || *ch.Avg["cpu"][n-2] != 40 || ch.Avg["cpu"][n-1] == nil || *ch.Avg["cpu"][n-1] != 50 {
		t.Fatalf("chart = %d points, last two %v %v", n, ch.Avg["cpu"][n-2], ch.Avg["cpu"][n-1])
	}
	if ch.Avg["cpu"][0] != nil {
		t.Fatal("a minute with no sample must be a gap, not a zero")
	}

	// A long range reads the hour not yet folded from the minute rows.
	week, _ := metrics.ParseRange("7d")
	ch, err = metrics.Points(ctx, pool, metrics.KindControl, metrics.ControlSubject, []string{"cpu"}, week, minute.Add(90*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if v := ch.Avg["cpu"][len(ch.Avg["cpu"])-1]; v == nil || *v != 45 {
		t.Fatalf("7d last bucket = %v, want 45", v)
	}

	// The hourly pass folds them into hour rows like every kind's.
	if err := metrics.RollupAll(ctx, pool, minute.Add(time.Hour+time.Minute)); err != nil {
		t.Fatal(err)
	}
	if avg, peak, _, ok := rollup(t, pool, 3600, metrics.KindControl, metrics.ControlSubject, "cpu", minute); !ok || avg != 45 || peak != 90 {
		t.Fatalf("hour row = %v/%v (found %v)", avg, peak, ok)
	}
}

func TestControlLatestOnlyWhileFresh(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	c := &metrics.Control{}
	if c.Latest(now) != nil {
		t.Fatal("no sample yet must read as none")
	}
	if err := c.Record(ctx, pool, proto.Metrics{At: now, CPUPct: 12}); err != nil {
		t.Fatal(err)
	}
	if l := c.Latest(now.Add(30 * time.Second)); l == nil || l.CPUPct != 12 {
		t.Fatalf("latest = %+v", l)
	}
	// A sampler that stopped is not shown as the machine now.
	if c.Latest(now.Add(10*time.Minute)) != nil {
		t.Fatal("an old sample must not read as now")
	}
}

// A restart mid-minute (an update) adds to the minute's row; it never replaces it.
func TestControlRestartKeepsTheMinute(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	minute := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	before := &metrics.Control{}
	for i, cpu := range []float64{100, 20} {
		if err := before.Record(ctx, pool, proto.Metrics{At: minute.Add(time.Duration(i*15) * time.Second), CPUPct: cpu, MemUsedBytes: 1}); err != nil {
			t.Fatal(err)
		}
	}
	after := &metrics.Control{} // the new process
	if err := after.Record(ctx, pool, proto.Metrics{At: minute.Add(45 * time.Second), CPUPct: 30, MemUsedBytes: 1}); err != nil {
		t.Fatal(err)
	}
	avg, peak, sum, ok := rollup(t, pool, 60, metrics.KindControl, metrics.ControlSubject, "cpu", minute)
	if !ok || avg != 50 || peak != 100 || sum != 150 {
		t.Fatalf("after a restart the minute = avg %v peak %v sum %v, want 50/100/150", avg, peak, sum)
	}
}
