// Tests for the disk forecast: full within N days at the pace of the last 7.
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

// diskDays stores the disk's hour roll-ups for the days before now, one
// value a day (oldest first, in bytes of the world's 1000-byte disk), and
// the newest as the latest sample.
func (w *rworld) diskDays(t *testing.T, used ...float64) {
	t.Helper()
	w.diskDaysCache(t, used, nil)
}

// diskDaysCache is diskDays with the server's build cache a day (#1798), kept as its own
// roll-up the way the helper's report is, and the newest as what it holds now. cache may be
// nil (nothing known) or as long as used.
func (w *rworld) diskDaysCache(t *testing.T, used, cache []float64) {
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
			if cache != nil {
				if _, err := w.pool.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
					values (3600, 'server', $1, 'cache', $2, $3, $3, $3)`, w.server.String(), at, cache[i]); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	var now float64
	if cache != nil {
		now = cache[len(cache)-1]
	}
	if _, err := w.pool.Exec(ctx, `update servers set build_cache_bytes = $2 where id = $1`, w.server, int64(now)); err != nil {
		t.Fatal(err)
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
		{"10 a day, 190 left", []float64{740, 750, 760, 770, 780, 790, 800, 810}, 19, true},
		{"not growing", []float64{800, 800, 800, 800, 800, 800, 800, 800}, 0, false},
		{"shrinking", []float64{860, 850, 840, 830, 820, 810, 800, 790}, 0, false},
		{"too little history", []float64{800, 900}, 0, false},
		// Review Focus 5: a cleanup on one day does not hide the growth.
		{"a cleanup day", []float64{700, 720, 740, 600, 620, 640, 660, 680}, 16, true},
		// #1798: a server's first days of builds are not a pace. Under 4 full days of history says nothing.
		{"first builds, 3 full days of history", []float64{100, 300, 500, 700}, 0, false},
		// Growth on 3 days of 7, at a real pace, is still a forecast: the 2 biggest steps are left
		// out of the pace, the rest stand.
		{"growth on 3 days of 7", []float64{100, 190, 190, 190, 280, 280, 370, 370}, 28, true},
		// #2077: up with deploys, down with the clean-up, flat over the week: not filling.
		{"up and down", []float64{300, 360, 305, 365, 300, 362, 303, 361}, 0, false},
		{"up two days, down one", []float64{300, 330, 360, 302, 331, 361, 303, 330}, 0, false},
		// Two big jumps (two first builds) in a week, the rest flat: not steady growth.
		{"two first builds then flat", []float64{300, 300, 480, 480, 480, 700, 700, 700}, 0, false},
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
	w.diskDays(t, 740, 750, 760, 770, 780, 790, 800, 810)
	w.step(t)
	if w.ever(t, alerts.KindDiskFilling) != 0 {
		t.Fatal("filling at 19 days")
	}
	// 21 a day: about 9 days, Tell me today.
	w.diskDays(t, 663, 684, 705, 726, 747, 768, 789, 810)
	w.step(t)
	what, sev := w.what(t, alerts.KindDiskFilling)
	if what != "edge-01's disk will be full in about 9 days at its pace (81% now)." || sev != alerts.Action {
		t.Fatalf("9 days = %q %s", what, sev)
	}
	// 70 a day: within 3 days, Wake me, said at once.
	w.deliver(t)
	sent := len(w.rec.subjects())
	w.diskDays(t, 320, 390, 460, 530, 600, 670, 740, 810)
	w.step(t)
	w.deliver(t)
	if _, sev := w.what(t, alerts.KindDiskFilling); sev != alerts.Outage {
		t.Fatalf("3 days = %s", sev)
	}
	if len(w.rec.subjects()) != sent+1 {
		t.Fatal("the urgent forecast was not said")
	}
	// 18 days stays open (it clears beyond 21); not filling and under 90% clears.
	w.diskDays(t, 740, 750, 761, 771, 781, 791, 801, 811)
	w.step(t)
	if w.open(t, alerts.KindDiskFilling) != 1 {
		t.Fatal("cleared at 18 days")
	}
	w.diskDays(t, 810, 810, 810, 810, 810, 810, 810, 810)
	w.step(t)
	if w.open(t, alerts.KindDiskFilling) != 0 {
		t.Fatal("still open when not filling")
	}
}

// The control server's own disk (#827) is forecast from its own rows, not a server's.
func TestControlDiskFullIn(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	w.diskDays(t, 740, 750, 760, 770, 780, 790, 800, 810)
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

// #1798: build cache is space Stackstead gives back itself, so it does not count as used
// when working out how long is left.
func TestDiskFullInLeavesBuildCacheOut(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	w.diskDays(t, 740, 750, 760, 770, 780, 790, 800, 810)
	if _, err := w.pool.Exec(ctx, `update servers set build_cache_bytes = 100 where id = $1`, w.server); err != nil {
		t.Fatal(err)
	}
	// 810 used, 100 of it cache: 290 left at 10 a day.
	days, growing, err := alerts.DiskFullIn(ctx, w.pool, w.server, w.now)
	if err != nil || !growing || days < 28.99 || days > 29.01 {
		t.Fatalf("with cache: %.2f days, growing %v, %v", days, growing, err)
	}
}

// #1798: the strip names the build cache and says it is safe to clear.
func TestDiskCacheLine(t *testing.T) {
	for _, c := range []struct {
		bytes int64
		want  string
	}{
		{0, ""},
		{9234179686, " 8.6 GB of it is build cache, safe to clear."},
		{300 << 20, " 300 MB of it is build cache, safe to clear."},
		{5 << 20, ""}, // too small to mention
	} {
		if got := alerts.DiskCacheLine(c.bytes); got != c.want {
			t.Errorf("%d: %q", c.bytes, got)
		}
	}
}

// #1798: build jumps, an app's first deploy and cache growth are not a pace, however long the
// server has been here.
func TestDiskForecastRaisesNothingForOneOffs(t *testing.T) {
	for _, c := range []struct {
		name        string
		used, cache []float64
	}{
		{"two build jumps and small noise", []float64{300, 300.5, 420, 420.6, 540, 540.5, 541, 541.5}, nil},
		{"an older server's new app", []float64{300, 300.4, 301, 301.2, 302, 522, 522.5, 523}, nil},
		{"cache growth alone", []float64{200, 270, 340, 410, 480, 550, 620, 690}, []float64{0, 70, 140, 210, 280, 350, 420, 490}},
		// Two builds on back to back days are not a fast filler: that needs 3 rising days.
		{"two builds back to back", []float64{300, 300, 300, 300, 300, 420, 540, 541}, nil},
		{"two big builds back to back", []float64{100, 100, 100, 100, 300, 500, 501}, nil},
		{"two builds back to back, noise", []float64{300, 300.5, 301, 301.5, 302, 522, 702, 702.5}, nil},
		{"jumps that are cache", []float64{500, 580, 580, 660, 660, 660, 662, 664}, []float64{100, 180, 180, 260, 260, 260, 260, 260}},
	} {
		w := newRWorld(t)
		w.diskDaysCache(t, c.used, c.cache)
		w.step(t)
		if w.ever(t, alerts.KindDiskFilling) != 0 {
			t.Errorf("%s: raised", c.name)
		}
	}
}

// diskRows stores the disk's hour roll-ups the way the roll-up job does: one per finished hour,
// for days days ending with the one that holds w.now, level(dayIndex, hour) bytes of the world's
// 1000-byte disk, and latest as what it holds now. A row exists only once its hour is over, so
// from midnight to 1am today has none.
func (w *rworld) diskRows(t *testing.T, days int, level func(day, hour int) float64, latest float64) {
	t.Helper()
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `delete from metric_rollups; delete from server_metrics`); err != nil {
		t.Fatal(err)
	}
	day0 := w.now.UTC().Truncate(24 * time.Hour).Add(-time.Duration(days-1) * 24 * time.Hour)
	for d := range days {
		for h := range 24 {
			at := day0.Add(time.Duration(d)*24*time.Hour + time.Duration(h)*time.Hour)
			if at.Add(time.Hour).After(w.now) {
				continue
			}
			if _, err := w.pool.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
				values (3600, 'server', $1, 'disk', $2, $3, $3, $3)`, w.server.String(), at, level(d, h)); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.disk(t, int64(latest/10))
}

// #1798: hour roll-ups exist only for finished hours, so from midnight to 1am today has no row.
// That is not "not enough history": an open alert stays open, and does not reopen an hour later.
// A young server, exactly 4 finished days, is raised at 23:30 and holds at 00:30 and 01:30.
func TestDiskForecastHoldsThroughMidnight(t *testing.T) {
	w := newRWorld(t)
	// 100 a day: 300 four days back, 600 yesterday, 700 by the end of today.
	level := func(day, hour int) float64 { return float64(300 + 100*day) }
	w.now = w.now.UTC().Truncate(24 * time.Hour).Add(23*time.Hour + 30*time.Minute)
	w.diskRows(t, 5, level, 700)
	w.step(t)
	if w.open(t, alerts.KindDiskFilling) != 1 {
		t.Fatal("not raised at 23:30")
	}
	for _, c := range []struct {
		name string
		at   time.Duration
	}{{"00:30", time.Hour}, {"01:30", time.Hour}} {
		w.now = w.now.Add(c.at)
		w.diskRows(t, 6, level, 700)
		w.step(t)
		if w.open(t, alerts.KindDiskFilling) != 1 {
			t.Fatalf("cleared at %s", c.name)
		}
	}
	if w.ever(t, alerts.KindDiskFilling) != 1 {
		t.Fatal("it reopened")
	}
}

// A day the helper was offline has no rows: the pace stands, the alert stays.
func TestDiskForecastHoldsThroughAMissingDay(t *testing.T) {
	w := newRWorld(t)
	w.diskDays(t, 663, 684, 705, 726, 747, 768, 789, 810)
	w.step(t)
	if w.open(t, alerts.KindDiskFilling) != 1 {
		t.Fatal("not raised")
	}
	if _, err := w.pool.Exec(context.Background(), `delete from metric_rollups where at >= date_trunc('day', $1::timestamptz) - interval '3 days' and at < date_trunc('day', $1::timestamptz) - interval '2 days'`, w.now); err != nil {
		t.Fatal(err)
	}
	w.step(t)
	if w.open(t, alerts.KindDiskFilling) != 1 {
		t.Fatal("cleared with a day missing")
	}
	// Too little history says nothing: it neither raises nor clears.
	w.diskDays(t, 100, 300, 500, 700)
	w.step(t)
	if w.open(t, alerts.KindDiskFilling) != 1 {
		t.Fatal("cleared for want of history")
	}
}

// #1798: a disk flat, then 3 days of steady fast growth, is caught with a right-sized time left:
// the new steps are the biggest, so a pace that trims them would say steady, then far too long.
func TestDiskForecastCatchesAFastFiller(t *testing.T) {
	w := newRWorld(t)
	// Flat, then 700, 800, 900 at the end of three finished days, 910 now: 100 a day, 90 left.
	w.diskDays(t, 600, 600, 600, 700, 800, 900, 910)
	w.step(t)
	what, sev := w.what(t, alerts.KindDiskFilling)
	if what != "edge-01's disk will be full in less than a day at its pace (91% now)." || sev != alerts.Outage {
		t.Fatalf("fast filler = %q %s", what, sev)
	}
}

// #1798: a build at midday is one step, not two: a day's average would split it over two days and
// "leave out the 2 biggest" would remove one build. The end-of-day level keeps each build whole.
func TestDiskForecastTakesEachDaysEndLevel(t *testing.T) {
	w := newRWorld(t)
	// 8 days, 300 and noise; two builds of 180 at 12:00 on days 2 and 5.
	level := func(day, hour int) float64 {
		v := 300 + float64(day)
		if day > 2 || (day == 2 && hour >= 12) {
			v += 180
		}
		if day > 5 || (day == 5 && hour >= 12) {
			v += 180
		}
		return v
	}
	w.diskRows(t, 8, level, 667)
	w.step(t)
	if w.ever(t, alerts.KindDiskFilling) != 0 {
		t.Fatal("two builds at midday raised it")
	}
}

// #1798: when part of the disk is build cache, the alert says so and its cause offers the way out
// (the server's Settings, Builds), as a field the dashboard reads rather than words it matches.
func TestDiskForecastOffersToClearTheBuildCache(t *testing.T) {
	w := newRWorld(t)
	const gib = 1 << 30
	if _, err := w.pool.Exec(context.Background(), `update servers set disk_total_bytes = $2 where id = $1`, w.server, int64(100*gib)); err != nil {
		t.Fatal(err)
	}
	used := []float64{40 * gib, 45 * gib, 50 * gib, 55 * gib, 60 * gib, 65 * gib, 70 * gib, 75 * gib}
	cache := make([]float64, len(used))
	for i := range cache {
		cache[i] = 8.6 * gib
	}
	w.diskDaysCache(t, used, cache)
	w.step(t)
	var what, label, link string
	if err := w.pool.QueryRow(context.Background(), `select what, coalesce(cause_action->>'label', ''), coalesce(cause_action->>'link', '')
		from alerts where kind = $1 and state = 'open'`, alerts.KindDiskFilling).Scan(&what, &label, &link); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(what, "8.6 GB of it is build cache, safe to clear.") {
		t.Fatalf("what = %q", what)
	}
	if label != "Clear the build cache" || !strings.HasSuffix(link, "/servers/edge-01/settings?sec=builds") {
		t.Fatalf("action = %q %q", label, link)
	}
}

// #1798: the cache is the latest figure at or before each day's disk row; days before its history
// began use the first figure it has, so its first day is no step either way.
func TestDiskForecastCacheHistoryBeginningMidWeek(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	// Steady: 700 all week, cache known only from 3 days back at 100. Disk less cache is flat.
	w.diskDays(t, 700, 700, 700, 700, 700, 700, 700, 700)
	if _, err := w.pool.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
		select 3600, 'server', subject, 'cache', at, 100, 100, 100 from metric_rollups
		where name = 'disk' and at >= date_trunc('day', $1::timestamptz) - interval '3 days'`, w.now); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `update servers set build_cache_bytes = 100`); err != nil {
		t.Fatal(err)
	}
	if _, growing, err := alerts.DiskFullIn(ctx, w.pool, w.server, w.now); err != nil || growing {
		t.Fatalf("a cache that appeared made a step: growing %v, %v", growing, err)
	}
	// And a cache that is at 100 on the last row of a day, with a later row on another hour,
	// is read at the disk's hour, not its own last one.
	w.diskDays(t, 740, 750, 760, 770, 780, 790, 800, 810)
	if _, err := w.pool.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
		select 3600, 'server', subject, 'cache', at - interval '1 hour', 100, 100, 100 from metric_rollups
		where name = 'disk' and at >= date_trunc('day', $1::timestamptz) - interval '4 days'`, w.now); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `update servers set build_cache_bytes = 100`); err != nil {
		t.Fatal(err)
	}
	days, growing, err := alerts.DiskFullIn(ctx, w.pool, w.server, w.now)
	if err != nil || !growing || days < 28.9 || days > 29.1 {
		t.Fatalf("with cache history from 4 days back: %.2f days, growing %v, %v", days, growing, err)
	}
}

// #1798: the days left are stored on the alert when it is raised or updated, so the header and the
// strip always agree.
func TestDiskForecastStoresDaysOnTheAlert(t *testing.T) {
	w := newRWorld(t)
	w.diskDays(t, 663, 684, 705, 726, 747, 768, 789, 810)
	w.step(t)
	var days float64
	if err := w.pool.QueryRow(context.Background(), `select coalesce(full_in_days, 0) from alerts where kind = $1 and state = 'open'`, alerts.KindDiskFilling).Scan(&days); err != nil {
		t.Fatal(err)
	}
	if days < 8.9 || days > 9.1 {
		t.Fatalf("stored %.2f days, want about 9", days)
	}
	w.diskDays(t, 600, 630, 660, 690, 720, 750, 780, 810)
	w.step(t)
	if err := w.pool.QueryRow(context.Background(), `select coalesce(full_in_days, 0) from alerts where kind = $1 and state = 'open'`, alerts.KindDiskFilling).Scan(&days); err != nil {
		t.Fatal(err)
	}
	if days < 6.3 || days > 6.4 {
		t.Fatalf("after an update stored %.4f days, want 6.33", days)
	}
}
