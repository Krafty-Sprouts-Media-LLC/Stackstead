package alerts_test

// Memory keeps growing (#308, design 0017): real-shaped curves of one
// copy's memory, minute rows and the hour rows folded from them, checked
// every 10 minutes as the rule runs.

import (
	"context"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

const mb = 1 << 20

// day0 is a Monday, 00:00.
var day0 = time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)

func hours(h float64) time.Duration { return time.Duration(h * float64(time.Hour)) }

// copyRun is one copy's line: rows every minute in [from, to), and the
// hour rows folded from them, with up to 3 MB of noise either way.
type copyRun struct {
	server    uuid.UUID // the world's server when zero
	container string
	started   time.Time
	from, to  time.Time // from is started when zero
	mb        func(at time.Time) float64
}

func (w *rworld) copyRows(t *testing.T, c copyRun) {
	t.Helper()
	if c.server == uuid.Nil {
		c.server = w.server
	}
	if c.from.IsZero() {
		c.from = c.started
	}
	rng := rand.New(rand.NewPCG(uint64(c.started.Unix()), uint64(len(c.container))))
	var rows [][]any
	var sum, peak float64
	var n int32
	var hour time.Time
	flush := func() {
		if n > 0 {
			rows = append(rows, []any{w.svc, c.server, c.container, c.started, int32(3600), hour, int64(sum / float64(n)), int64(peak), int64(0), n})
		}
		sum, peak, n = 0, 0, 0
	}
	for at := c.from; at.Before(c.to); at = at.Add(time.Minute) {
		if h := at.Truncate(time.Hour); !h.Equal(hour) {
			flush()
			hour = h
		}
		v := (c.mb(at) + rng.Float64()*6 - 3) * mb
		rows = append(rows, []any{w.svc, c.server, c.container, c.started, int32(60), at, int64(v), int64(v), int64(0), int32(4)})
		sum += v
		peak = max(peak, v)
		n++
	}
	flush()
	if _, err := w.pool.CopyFrom(context.Background(), pgx.Identifier{"copy_memory"},
		[]string{"service_id", "server_id", "container", "started_at", "step", "at", "avg_bytes", "peak_bytes", "limit_bytes", "samples"},
		pgx.CopyFromRows(rows)); err != nil {
		t.Fatal(err)
	}
}

// checks runs the growth check every 10 minutes from from to until, with
// each run before every check, and returns when the alert first opened.
func (w *rworld) checks(t *testing.T, from, until time.Time, each func()) time.Time {
	t.Helper()
	var opened time.Time
	for w.now = from; !w.now.After(until); w.now = w.now.Add(10 * time.Minute) {
		if each != nil {
			each()
		}
		if err := w.r.GrowthCheck(context.Background()); err != nil {
			t.Fatal(err)
		}
		if opened.IsZero() && w.open(t, alerts.KindMemoryGrowing) == 1 {
			opened = w.now
		}
	}
	w.now = until
	return opened
}

// daily is 'night' MB at night and a climb of 'climb' MB from 06:00 to
// 12:00, back down by 20:00.
func daily(at time.Time, night, climb float64) float64 {
	h := float64(at.Hour()) + float64(at.Minute())/60
	switch {
	case h >= 6 && h < 12:
		return night + climb*(h-6)/6
	case h >= 12 && h < 20:
		return night + climb*(20-h)/8
	}
	return night
}

func since(at, start time.Time) float64 { return at.Sub(start).Hours() }

func flat(v float64) func(time.Time) float64 { return func(time.Time) float64 { return v } }

const (
	copy1 = "ss-shopweb-1a2b3c4d-1"
	copy2 = "ss-shopweb-1a2b3c4d-2"
	copy3 = "ss-shopweb-1a2b3c4d-3"
	older = "ss-shopweb-0f0f0f0f-1"
)

func TestGrowthDailyRampNeverFires(t *testing.T) {
	w := newRWorld(t)
	w.limit(t, 1<<30)
	w.copyRows(t, copyRun{container: copy1, started: day0, to: day0.Add(72 * time.Hour),
		mb: func(at time.Time) float64 { return daily(at, 400, 400) }})
	if at := w.checks(t, day0, day0.Add(72*time.Hour), nil); !at.IsZero() {
		t.Fatalf("a daily ramp fired at %s", at)
	}
}

func TestGrowthCacheNeverFires(t *testing.T) {
	w := newRWorld(t)
	w.limit(t, 1<<30)
	t0 := day0.Add(24 * time.Hour)
	w.copyRows(t, copyRun{container: older, started: day0, to: t0, mb: flat(300)})
	w.copyRows(t, copyRun{container: copy1, started: t0, to: t0.Add(24 * time.Hour),
		mb: func(at time.Time) float64 { return 300 + 500*min(since(at, t0)/2, 1) }})
	if at := w.checks(t, t0, t0.Add(24*time.Hour), nil); !at.IsZero() {
		t.Fatalf("a cache that filled fired at %s", at)
	}
}

// leakAfterDeploy: the part ran flat at 300 MB a day, then a new copy
// leaks 60 MB an hour toward a 1 GB limit.
func leakAfterDeploy(t *testing.T, w *rworld, t0 time.Time, until time.Time) {
	t.Helper()
	w.limit(t, 1<<30)
	w.copyRows(t, copyRun{container: older, started: t0.Add(-24 * time.Hour), to: t0, mb: flat(300)})
	w.copyRows(t, copyRun{container: copy1, started: t0, to: until,
		mb: func(at time.Time) float64 { return 300 + 60*since(at, t0) }})
}

func TestGrowthLeakAfterDeployFires(t *testing.T) {
	w := newRWorld(t)
	t0 := day0.Add(24 * time.Hour)
	leakAfterDeploy(t, w, t0, t0.Add(11*time.Hour))
	if at := w.checks(t, t0, t0.Add(8*time.Hour), nil); !at.Equal(t0.Add(8 * time.Hour)) {
		t.Fatalf("opened at %s, want the second check after 7 hours, %s", at, t0.Add(8*time.Hour))
	}
	what, _ := w.words(t, alerts.KindMemoryGrowing)
	if !strings.HasPrefix(what, "Copy 1 of shop-web, on edge-01, grew from 450 MB to 750 MB over the last 6 hours") ||
		!strings.Contains(what, "since it started at 00:00") || !strings.Contains(what, "reaches its 1 GB limit in about 5 hours") ||
		!strings.Contains(what, "Yesterday at these hours it stayed flat.") {
		t.Fatalf("words: %q", what)
	}
}

func TestGrowthSlowLeakOverThreeDays(t *testing.T) {
	w := newRWorld(t)
	w.limit(t, 2<<30)
	w.copyRows(t, copyRun{container: copy1, started: day0, to: day0.Add(67 * time.Hour),
		mb: func(at time.Time) float64 { return 1.2*1024 + 12*since(at, day0) }})
	if at := w.checks(t, day0, day0.Add(66*time.Hour), nil); !at.Equal(day0.Add(32 * time.Hour)) {
		t.Fatalf("opened at hour %.2f, want 32", since(at, day0))
	}
	if w.open(t, alerts.KindMemoryGrowing) != 1 {
		t.Fatal("not open through day 3")
	}
}

func TestGrowthSlowLeakUnderDailyCurve(t *testing.T) {
	w := newRWorld(t)
	w.limit(t, 2<<30)
	w.copyRows(t, copyRun{container: copy1, started: day0, to: day0.Add(85 * time.Hour),
		mb: func(at time.Time) float64 { return daily(at, 600, 400) + 50*since(at, day0)/24 }})
	at := w.checks(t, day0, day0.Add(70*time.Hour), nil)
	day2 := day0.Add(48 * time.Hour)
	// It first passes at 08:40 on day 2 (day 1 passed only from 08:40 to
	// 09:10, and was a repeat an hour later); the check an hour on fires.
	if !at.Equal(day2.Add(9*time.Hour + 40*time.Minute)) {
		t.Fatalf("opened at %s, want day 2, 09:40", at)
	}
	if w.open(t, alerts.KindMemoryGrowing) != 1 {
		t.Fatal("closed in the evening of day 2")
	}
	w.checks(t, w.now.Add(10*time.Minute), day0.Add(84*time.Hour), nil)
	if w.open(t, alerts.KindMemoryGrowing) != 1 || w.ever(t, alerts.KindMemoryGrowing) != 1 {
		t.Fatal("not held through day 3")
	}
}

func TestGrowthDailyRampOnALeakFires(t *testing.T) {
	w := newRWorld(t)
	w.limit(t, 2<<30)
	w.copyRows(t, copyRun{container: copy1, started: day0, to: day0.Add(49 * time.Hour),
		mb: func(at time.Time) float64 { return daily(at, 400, 400) + 10*since(at, day0) }})
	at := w.checks(t, day0, day0.Add(48*time.Hour), nil)
	if at.Before(day0.Add(24*time.Hour)) || at.After(day0.Add(38*time.Hour)) {
		t.Fatalf("opened at %s, want the morning of day 1", at)
	}
}

// weekly ramps 600 MB from 06:00 to 18:00 on the days ramps names, and
// falls back to 400 MB by midnight.
func weekly(ramps ...time.Time) func(time.Time) float64 {
	return func(at time.Time) float64 {
		for _, m := range ramps {
			switch h := since(at, m); {
			case h >= 6 && h < 18:
				return 400 + 50*(h-6)
			case h >= 18 && h < 24:
				return 1000 - 100*(h-18)
			}
		}
		return 400
	}
}

func TestGrowthWeeklyShape(t *testing.T) {
	last := day0.Add(-7 * 24 * time.Hour)
	for _, c := range []struct {
		name  string
		ramps []time.Time
		fires bool
	}{
		{"repeats the Monday before", []time.Time{last, day0}, false},
		{"flat the Monday before", []time.Time{day0}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newRWorld(t)
			w.limit(t, 2<<30)
			w.copyRows(t, copyRun{container: copy1, started: last.Add(-24 * time.Hour), to: day0.Add(24 * time.Hour), mb: weekly(c.ramps...)})
			if at := w.checks(t, day0, day0.Add(24*time.Hour), nil); at.IsZero() == c.fires {
				t.Fatalf("opened at %s, want fires %v", at, c.fires)
			}
		})
	}
}

func TestGrowthMonthEndBatch(t *testing.T) {
	oct31 := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	nov30 := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name  string
		ramps []time.Time
		fires bool
	}{
		{"repeats the month before", []time.Time{oct31, nov30}, false},
		{"flat the month before", []time.Time{nov30}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newRWorld(t)
			w.limit(t, 2<<30)
			w.copyRows(t, copyRun{container: copy1, started: oct31.Add(-7 * 24 * time.Hour), to: nov30.Add(24 * time.Hour), mb: weekly(c.ramps...)})
			if at := w.checks(t, nov30, nov30.Add(24*time.Hour), nil); at.IsZero() == c.fires {
				t.Fatalf("opened at %s, want fires %v", at, c.fires)
			}
		})
	}
}

// server adds a server with memTotal bytes, and returns a check hook that
// reports used bytes in use on it.
func (w *rworld) memServer(t *testing.T, id uuid.UUID, name string, total, used int64) func() {
	t.Helper()
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `insert into servers (id, workspace_id, name, disk_total_bytes, last_seen_at, mem_total_bytes) values ($1, $2, $3, 1000, $4, $5)
		on conflict (id) do update set mem_total_bytes = excluded.mem_total_bytes`, id, w.ws, name, w.now, total); err != nil {
		t.Fatal(err)
	}
	return func() {
		if _, err := w.pool.Exec(ctx, `insert into server_metrics (server_id, at, mem_used_bytes) values ($1, $2, $3) on conflict do nothing`, id, w.now, used); err != nil {
			t.Fatal(err)
		}
	}
}

// leaksFrom is flat at 500 MB, then 50 MB an hour from t0.
func leaksFrom(t0 time.Time) func(time.Time) float64 {
	return func(at time.Time) float64 { return 500 + 50*max(since(at, t0), 0) }
}

func TestGrowthUncappedCopiesShareTheServer(t *testing.T) {
	t0 := day0.Add(24 * time.Hour)
	for _, c := range []struct {
		copies []string
		fires  bool
	}{
		{[]string{copy1, copy2, copy3}, true}, // 6 GB at 150 MB an hour: about 40 hours
		{[]string{copy1}, false},              // 6 GB at 50 MB an hour: 5 days
	} {
		w := newRWorld(t)
		report := w.memServer(t, w.server, "edge-01", 16<<30, 10<<30)
		for _, name := range c.copies {
			w.copyRows(t, copyRun{container: name, started: day0, to: t0.Add(13 * time.Hour), mb: leaksFrom(t0)})
		}
		at := w.checks(t, day0, t0.Add(12*time.Hour), report)
		if at.IsZero() == c.fires {
			t.Fatalf("%d copies: opened at %s, want fires %v", len(c.copies), at, c.fires)
		}
		if c.fires {
			what, _ := w.words(t, alerts.KindMemoryGrowing)
			if !strings.Contains(what, "It has no memory limit: at this pace, with the server's other growing copies, edge-01 runs out of memory in about 4") {
				t.Fatalf("words: %q", what)
			}
		}
	}
}

// A copy that fills and levels off is no part of what runs its server out:
// beside two of them, a slow leak five days away stays quiet (#1387).
func TestGrowthLeavesOutCopiesThatLevelOff(t *testing.T) {
	t0 := day0.Add(24 * time.Hour)
	w := newRWorld(t)
	report := w.memServer(t, w.server, "edge-01", 16<<30, 10<<30)
	fills := func(at time.Time) float64 { return 500 + 1500*(1-math.Exp(-max(since(at, t0), 0)/4)) }
	for name, mb := range map[string]func(time.Time) float64{copy1: leaksFrom(t0), copy2: fills, copy3: fills} {
		w.copyRows(t, copyRun{container: name, started: day0, to: t0.Add(13 * time.Hour), mb: mb})
	}
	if at := w.checks(t, day0, t0.Add(12*time.Hour), report); !at.IsZero() {
		what, _ := w.words(t, alerts.KindMemoryGrowing)
		t.Fatalf("opened at %s: %q", at, what)
	}
}

func TestGrowthEachCopyOnItsOwnServer(t *testing.T) {
	w := newRWorld(t)
	t0 := day0.Add(24 * time.Hour)
	other := uuid.New()
	onA := w.memServer(t, w.server, "edge-01", 16<<30, 10<<30) // 6 GB free
	onB := w.memServer(t, other, "edge-02", 4<<30, 3<<30)      // 1 GB free
	w.copyRows(t, copyRun{container: copy1, started: day0, to: t0.Add(13 * time.Hour), mb: leaksFrom(t0)})
	w.copyRows(t, copyRun{server: other, container: copy2, started: day0, to: t0.Add(13 * time.Hour), mb: leaksFrom(t0)})
	if at := w.checks(t, day0, t0.Add(12*time.Hour), func() { onA(); onB() }); at.IsZero() {
		t.Fatal("the copy on the server with 1 GB free did not fire")
	}
	if what, _ := w.words(t, alerts.KindMemoryGrowing); !strings.HasPrefix(what, "Copy 2 of shop-web, on edge-02,") {
		t.Fatalf("words: %q", what)
	}
}

func TestGrowthNamesTheLeakingCopy(t *testing.T) {
	w := newRWorld(t)
	t0 := day0.Add(24 * time.Hour)
	leakAfterDeploy(t, w, t0, t0.Add(11*time.Hour))
	w.copyRows(t, copyRun{container: copy2, started: t0, to: t0.Add(11 * time.Hour), mb: flat(300)})
	if at := w.checks(t, t0, t0.Add(10*time.Hour), nil); at.IsZero() {
		t.Fatal("did not fire")
	}
	if what, _ := w.words(t, alerts.KindMemoryGrowing); !strings.HasPrefix(what, "Copy 1 of shop-web,") {
		t.Fatalf("words: %q", what)
	}
}

func TestGrowthEndsWhenTheCopyRestarts(t *testing.T) {
	w := newRWorld(t)
	t0 := day0.Add(24 * time.Hour)
	restart := t0.Add(hours(8.25))
	leakAfterDeploy(t, w, t0, restart)
	w.copyRows(t, copyRun{container: copy1, started: restart, to: restart.Add(time.Hour), mb: flat(300)})
	if at := w.checks(t, t0, t0.Add(8*time.Hour), nil); at.IsZero() {
		t.Fatal("did not fire")
	}
	w.checks(t, t0.Add(hours(8+1.0/6)), restart.Add(10*time.Minute), nil)
	if w.open(t, alerts.KindMemoryGrowing) != 0 {
		t.Fatal("still open after the copy restarted")
	}
}

func TestGrowthHeldWhileTheHelperIsAway(t *testing.T) {
	w := newRWorld(t)
	t0 := day0.Add(24 * time.Hour)
	away := t0.Add(hours(8.25))
	leakAfterDeploy(t, w, t0, away)
	w.copyRows(t, copyRun{container: copy1, started: t0, from: t0.Add(9 * time.Hour), to: t0.Add(11 * time.Hour),
		mb: func(at time.Time) float64 { return 300 + 60*since(at, t0) }})
	if at := w.checks(t, t0, t0.Add(8*time.Hour), nil); at.IsZero() {
		t.Fatal("did not fire")
	}
	w.checks(t, t0.Add(hours(8+1.0/6)), t0.Add(10*time.Hour), nil)
	if w.open(t, alerts.KindMemoryGrowing) != 1 || w.ever(t, alerts.KindMemoryGrowing) != 1 {
		t.Fatal("a helper away for 45 minutes ended the alert")
	}
}

// It ends a day after it last grew once the copy levels off (0017 "When it
// ends").
func TestGrowthEndsWhenItLevelsOff(t *testing.T) {
	w := newRWorld(t)
	t0 := day0.Add(24 * time.Hour)
	leakAfterDeploy(t, w, t0, t0.Add(9*time.Hour))
	w.copyRows(t, copyRun{container: copy1, started: t0, from: t0.Add(9 * time.Hour), to: t0.Add(44 * time.Hour), mb: flat(840)})
	if at := w.checks(t, t0, t0.Add(8*time.Hour), nil); at.IsZero() {
		t.Fatal("did not fire")
	}
	w.checks(t, t0.Add(hours(8+1.0/6)), t0.Add(30*time.Hour), nil)
	if w.open(t, alerts.KindMemoryGrowing) != 1 {
		t.Fatal("ended within a day of its last pass")
	}
	w.checks(t, t0.Add(hours(30+1.0/6)), t0.Add(36*time.Hour), nil)
	if w.open(t, alerts.KindMemoryGrowing) != 0 {
		t.Fatal("still open a day after it levelled off")
	}
}

// A copy that slows so much its ceiling is more than 48 hours away ends it
// too, though every hour is still a little higher than the last.
func TestGrowthEndsWhenItSlowsPastTwoDays(t *testing.T) {
	w := newRWorld(t)
	t0 := day0.Add(24 * time.Hour)
	leakAfterDeploy(t, w, t0, t0.Add(9*time.Hour))
	w.copyRows(t, copyRun{container: copy1, started: t0, from: t0.Add(9 * time.Hour), to: t0.Add(44 * time.Hour),
		mb: func(at time.Time) float64 { return 840 + 2*since(at, t0.Add(9*time.Hour)) }})
	if at := w.checks(t, t0, t0.Add(8*time.Hour), nil); at.IsZero() {
		t.Fatal("did not fire")
	}
	w.checks(t, t0.Add(hours(8+1.0/6)), t0.Add(36*time.Hour), nil)
	if w.open(t, alerts.KindMemoryGrowing) != 0 {
		t.Fatal("a copy about 90 hours from its ceiling kept the alert open")
	}
}

// #1775: a leaking copy reported by a server of another workspace is not
// the part's: it raises nothing.
func TestGrowthIgnoresAnotherWorkspacesServer(t *testing.T) {
	w := newRWorld(t)
	t0 := day0.Add(24 * time.Hour)
	other, theirs := uuid.New(), uuid.New()
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'Other')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into servers (id, workspace_id, name, disk_total_bytes, last_seen_at, mem_total_bytes) values ($1, $2, 'theirs-01', 1000, $3, $4)`,
		theirs, other, w.now, int64(4)<<30); err != nil {
		t.Fatal(err)
	}
	report := func() {
		if _, err := w.pool.Exec(ctx, `insert into server_metrics (server_id, at, mem_used_bytes) values ($1, $2, $3) on conflict do nothing`, theirs, w.now, int64(3)<<30); err != nil {
			t.Fatal(err)
		}
	}
	w.copyRows(t, copyRun{server: theirs, container: copy1, started: day0, to: t0.Add(13 * time.Hour), mb: leaksFrom(t0)})
	if at := w.checks(t, day0, t0.Add(12*time.Hour), report); !at.IsZero() {
		t.Fatalf("another workspace's server raised growth at %s", at)
	}
}
