// Tests for the disk forecast: full within N days at the pace of the last 7.
package alerts_test

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

// diskDays stores the disk's hour roll-ups for the days before now, one
// value a day (oldest first, in bytes of the world's 1000-byte disk), and
// the newest as the latest sample.
func (w *rworld) diskDays(t *testing.T, used ...float64) {
	t.Helper()
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `delete from metric_rollups; delete from server_metrics`); err != nil {
		t.Fatal(err)
	}
	day0 := w.now.UTC().Truncate(24 * time.Hour).Add(-time.Duration(len(used)-1) * 24 * time.Hour)
	for i, u := range used {
		for h := range 24 {
			at := day0.Add(time.Duration(i)*24*time.Hour + time.Duration(h)*time.Hour)
			if !at.Before(w.now) {
				break
			}
			if _, err := w.pool.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
				values (3600, 'server', $1, 'disk', $2, $3, $3, $3)`, w.server.String(), at, u); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.disk(t, int64(used[len(used)-1]/10))
}

func TestDiskFullIn(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	for _, c := range []struct {
		name    string
		used    []float64
		days    float64
		growing bool
	}{
		{"10 a day, 190 left", []float64{750, 760, 770, 780, 790, 800, 810}, 19, true},
		{"not growing", []float64{800, 800, 800, 800, 800, 800, 800}, 0, false},
		{"shrinking", []float64{850, 840, 830, 820, 810, 800, 790}, 0, false},
		{"too little history", []float64{800, 900}, 0, false},
		// Review Focus 5: a cleanup on one day does not hide the growth.
		{"a cleanup day", []float64{700, 720, 740, 600, 620, 640, 660}, 17, true},
	} {
		w.diskDays(t, c.used...)
		days, growing, err := alerts.DiskFullIn(ctx, w.pool, w.server, w.now)
		if err != nil {
			t.Fatal(err)
		}
		if growing != c.growing || days < c.days-0.01 || days > c.days+0.01 {
			t.Errorf("%s: %.2f days, growing %v", c.name, days, growing)
		}
	}
}

func TestDiskForecastRule(t *testing.T) {
	w := newRWorld(t)
	// 81% and 10 a day of 1000: 19 days, beyond 14: nothing yet.
	w.diskDays(t, 750, 760, 770, 780, 790, 800, 810)
	w.step(t)
	if w.ever(t, alerts.KindDiskFilling) != 0 {
		t.Fatal("filling at 19 days")
	}
	// 21 a day: about 9 days, Tell me today.
	w.diskDays(t, 684, 705, 726, 747, 768, 789, 810)
	w.step(t)
	what, sev := w.what(t, alerts.KindDiskFilling)
	if what != "edge-01 will be full in about 9 days at its pace (81% now)." || sev != alerts.Action {
		t.Fatalf("9 days = %q %s", what, sev)
	}
	// 70 a day: within 3 days, Wake me, said at once.
	w.deliver(t)
	sent := len(w.rec.subjects())
	w.diskDays(t, 390, 460, 530, 600, 670, 740, 810)
	w.step(t)
	w.deliver(t)
	if _, sev := w.what(t, alerts.KindDiskFilling); sev != alerts.Outage {
		t.Fatalf("3 days = %s", sev)
	}
	if len(w.rec.subjects()) != sent+1 {
		t.Fatal("the urgent forecast was not said")
	}
	// 18 days stays open (it clears beyond 21); not filling and under 90% clears.
	w.diskDays(t, 750, 761, 771, 781, 791, 801, 811)
	w.step(t)
	if w.open(t, alerts.KindDiskFilling) != 1 {
		t.Fatal("cleared at 18 days")
	}
	w.diskDays(t, 810, 810, 810, 810, 810, 810, 810)
	w.step(t)
	if w.open(t, alerts.KindDiskFilling) != 0 {
		t.Fatal("still open when not filling")
	}
}

// The control server's own disk (#827) is forecast from its own rows, not a server's.
func TestControlDiskFullIn(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	w.diskDays(t, 750, 760, 770, 780, 790, 800, 810)
	// The server's rows say nothing about the control server.
	if _, growing, err := alerts.ControlDiskFullIn(ctx, w.pool, 1000, 810, w.now); err != nil || growing {
		t.Fatalf("from a server's rows: growing %v, %v", growing, err)
	}
	if _, err := w.pool.Exec(ctx, `update metric_rollups set kind = 'control', subject = 'control'`); err != nil {
		t.Fatal(err)
	}
	days, growing, err := alerts.ControlDiskFullIn(ctx, w.pool, 1000, 810, w.now)
	if err != nil || !growing || days < 18.99 || days > 19.01 {
		t.Fatalf("control disk: %.2f days, growing %v, %v", days, growing, err)
	}
}
