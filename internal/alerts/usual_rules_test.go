// Tests for the rules that compare a web part with its usual level for this
// hour of the week: slower, more failing, visitors stopped coming.
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

// setUsual stores the part's usual for the hour of the week now falls in
// (the workspace is on UTC); a negative measure is none.
func (w *rworld) setUsual(t *testing.T, p50, fail, req15 float64) {
	t.Helper()
	val := func(v float64) any {
		if v < 0 {
			return nil
		}
		return v
	}
	if _, err := w.pool.Exec(context.Background(), `insert into usual_levels (service_id, how, p50_ms, fail_pct, requests_15m, weeks, computed_at)
		values ($1, $2, $3, $4, $5, 4, $6) on conflict (service_id, how) do update
		set p50_ms = excluded.p50_ms, fail_pct = excluded.fail_pct, requests_15m = excluded.requests_15m`,
		w.svc, alerts.HourOfWeek(w.now, time.UTC), val(p50), val(fail), val(req15), w.now); err != nil {
		t.Fatal(err)
	}
}

// later moves the clock on without running the rules.
func (w *rworld) later(t *testing.T, d time.Duration) {
	t.Helper()
	w.now = w.now.Add(d)
	w.seen(t)
}

// what is the open alert's words, and its severity.
func (w *rworld) what(t *testing.T, kind string) (string, string) {
	t.Helper()
	var what, sev string
	_ = w.pool.QueryRow(context.Background(), `select what, severity from alerts where kind = $1 and state = 'open'`, kind).Scan(&what, &sev)
	return what, sev
}

// reporting stores the server's 15-second samples over the last d.
func (w *rworld) reporting(t *testing.T, d time.Duration) {
	t.Helper()
	for at := w.now.Add(-d); !at.After(w.now); at = at.Add(15 * time.Second) {
		if _, err := w.pool.Exec(context.Background(), `insert into server_metrics (server_id, at, cpu_pct) values ($1, $2, 1) on conflict do nothing`,
			w.server, at); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSlowerThanUsual(t *testing.T) {
	w := newRWorld(t)
	w.setUsual(t, 300, -1, -1)
	w.requests(t, 30, 0, 1200)
	w.step(t)
	what, sev := w.what(t, alerts.KindSlow)
	if what != "Shop answers 4 times slower than usual. Half its requests take over 1.2 s, for 10 minutes; on a Wednesday morning it is usually 300 ms." || sev != alerts.Action {
		t.Fatalf("slow = %q %s", what, sev)
	}
	// 600 ms is still over 1.5 times; 400 ms is under.
	w.later(t, 11*time.Minute)
	w.requests(t, 30, 0, 600)
	w.step(t)
	if w.open(t, alerts.KindSlow) != 1 {
		t.Fatal("cleared at twice the usual")
	}
	w.later(t, 11*time.Minute)
	w.requests(t, 30, 0, 400)
	w.step(t)
	if w.open(t, alerts.KindSlow) != 0 {
		t.Fatal("still open under 1.5 times the usual")
	}
}

func TestSlowerThanUsualNeedsItsFloors(t *testing.T) {
	w := newRWorld(t)
	// 4 times a usual of 100 ms is 400 ms: under 500 ms, so not slow.
	w.setUsual(t, 100, -1, -1)
	w.requests(t, 30, 0, 400)
	w.step(t)
	// 19 requests are too few.
	w.later(t, 11*time.Minute)
	w.requests(t, 19, 0, 900)
	w.step(t)
	// A report page that usually takes 2 s is not slow at 3.5 s.
	w.later(t, 11*time.Minute)
	w.setUsual(t, 2000, -1, -1)
	w.requests(t, 30, 0, 3500)
	w.step(t)
	if w.ever(t, alerts.KindSlow) != 0 {
		t.Fatal("slow fired under its floors")
	}
	// Without a usual for this hour, the fixed 3 s.
	if _, err := w.pool.Exec(context.Background(), `delete from usual_levels`); err != nil {
		t.Fatal(err)
	}
	w.step(t)
	if what, _ := w.what(t, alerts.KindSlow); !strings.HasPrefix(what, "Half the requests to shop-web took over 3.5 s") {
		t.Fatalf("fixed slow = %q", what)
	}
}

func TestMoreFailingThanUsual(t *testing.T) {
	w := newRWorld(t)
	// Without a usual, 3% failing is below the fixed 5%: nothing.
	w.requests(t, 100, 3, 50)
	w.step(t)
	if w.ever(t, alerts.KindErrors) != 0 {
		t.Fatal("3% fired without a usual")
	}
	w.setUsual(t, -1, 0.4, -1)
	w.step(t)
	what, sev := w.what(t, alerts.KindErrors)
	if what != "Many more of Shop's requests fail than usual: 3% for 5 minutes; usually 0.4% at this hour." || sev != alerts.Action {
		t.Fatalf("errors = %q %s", what, sev)
	}
	w.deliver(t)
	sent := len(w.rec.subjects())
	// At 5% or more it is an outage, as always, and says so at once.
	w.later(t, time.Minute)
	w.requests(t, 100, 10, 50)
	w.step(t)
	w.deliver(t)
	if _, sev := w.what(t, alerts.KindErrors); sev != alerts.Outage {
		t.Fatalf("at 6.5%% the severity is %s", sev)
	}
	if got := w.rec.subjects(); len(got) != sent+1 {
		t.Fatalf("the outage was not said: %v", got)
	}
	// 0.5% is under 1.5 times the usual: it ends.
	w.later(t, 6*time.Minute)
	w.requests(t, 1000, 5, 50)
	w.step(t)
	if w.open(t, alerts.KindErrors) != 0 {
		t.Fatal("still open at 0.5%")
	}
}

func TestMoreFailingThanUsualNeedsItsFloors(t *testing.T) {
	w := newRWorld(t)
	// A part that usually fails 1%: 2.5% is under 3 times, and 1.5% of one
	// that usually fails 0.1% is under 2%.
	w.setUsual(t, -1, 1, -1)
	w.requests(t, 200, 5, 50)
	w.step(t)
	w.later(t, 6*time.Minute)
	w.setUsual(t, -1, 0.1, -1)
	w.requests(t, 200, 3, 50)
	w.step(t)
	if w.ever(t, alerts.KindErrors) != 0 {
		t.Fatal("errors fired under its floors")
	}
}

func TestVisitorsStopped(t *testing.T) {
	w := newRWorld(t)
	w.setUsual(t, -1, -1, 900)
	w.reporting(t, 15*time.Minute)
	w.requests(t, 40, 0, 50)
	w.step(t)
	what, sev := w.what(t, alerts.KindVisitorsStopped)
	if what != "Visitors stopped coming to Shop: 40 requests in 15 minutes; usually 900 at this hour." || sev != alerts.Outage {
		t.Fatalf("visitors = %q %s", what, sev)
	}
	// 400 is still under half; 450 is half.
	w.later(t, 16*time.Minute)
	w.reporting(t, 15*time.Minute)
	w.requests(t, 400, 0, 50)
	w.step(t)
	if w.open(t, alerts.KindVisitorsStopped) != 1 {
		t.Fatal("cleared under half the usual")
	}
	w.later(t, time.Second)
	w.reporting(t, 15*time.Minute)
	w.requests(t, 50, 0, 50)
	w.step(t)
	if w.open(t, alerts.KindVisitorsStopped) != 0 {
		t.Fatal("still open at half the usual")
	}
}

// Review Focus 2: one cause never wakes twice, and nothing fires on numbers
// that cannot be trusted.
func TestVisitorsStoppedHoldsOff(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, w *rworld)
	}{
		{"quiet hours", func(t *testing.T, w *rworld) { w.setUsual(t, -1, -1, 50) }},
		{"no usual", func(t *testing.T, w *rworld) {
			if _, err := w.pool.Exec(context.Background(), `delete from usual_levels`); err != nil {
				t.Fatal(err)
			}
		}},
		{"deploying", func(t *testing.T, w *rworld) { w.deploying = true }},
		{"a deploy ended 5 minutes ago", func(t *testing.T, w *rworld) {
			if _, err := w.pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, trigger, status, created_at, started_at, finished_at)
				select $1, workspace_id, environment_id, id, 'dashboard', 'succeeded', $2, $2, $3 from services where id = $4`,
				uuid.New(), w.now.Add(-8*time.Minute), w.now.Add(-5*time.Minute), w.svc); err != nil {
				t.Fatal(err)
			}
		}},
		{"stopped", func(t *testing.T, w *rworld) { w.running(false) }},
		{"the gate shut", func(t *testing.T, w *rworld) {
			w.mu.Lock()
			w.reach = false
			w.mu.Unlock()
		}},
		{"a Down alert", func(t *testing.T, w *rworld) {
			check := uuid.New()
			if _, err := w.pool.Exec(context.Background(), `insert into uptime_checks (id, workspace_id, service_id, address) values ($1, $2, $3, 'shop.example')`,
				check, w.ws, w.svc); err != nil {
				t.Fatal(err)
			}
			if err := w.e.Raise(context.Background(), alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindSiteDown, SubjectKind: "check", SubjectID: check,
				Name: "shop.example", Severity: alerts.Outage, Title: "Down", What: "w", Matters: "m", Todo: "t"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"its server unreachable", func(t *testing.T, w *rworld) {
			if err := w.e.Raise(context.Background(), alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindUnreachable, SubjectKind: "server", SubjectID: w.server,
				Name: "edge-01", Severity: alerts.Outage, Title: "Unreachable", What: "w", Matters: "m", Todo: "t"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"a gap in its server's samples", func(t *testing.T, w *rworld) {
			if _, err := w.pool.Exec(context.Background(), `delete from server_metrics where at > $1 and at < $2`,
				w.now.Add(-12*time.Minute), w.now.Add(-6*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}},
		{"its server silent", func(t *testing.T, w *rworld) {
			if _, err := w.pool.Exec(context.Background(), `delete from server_metrics where at > $1`, w.now.Add(-4*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newRWorld(t)
			w.setUsual(t, -1, -1, 900)
			w.reporting(t, 15*time.Minute)
			w.requests(t, 10, 0, 50)
			c.setup(t, w)
			w.step(t)
			if w.ever(t, alerts.KindVisitorsStopped) != 0 {
				t.Fatal("visitors stopped fired")
			}
		})
	}
}

// Review Focus 1: a weekly rhythm (busy weekdays 09:00 to 18:00, quiet nights
// and weekends) over 4 weeks; a normal Monday 09:00 and a normal Saturday
// night raise nothing, and a real slowdown on a Monday does.
func TestUsualRhythmRaisesNothing(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	start := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC) // a Monday
	busy := func(at time.Time) bool {
		return at.Weekday() != time.Saturday && at.Weekday() != time.Sunday && at.Hour() >= 9 && at.Hour() < 18
	}
	for at := start; at.Before(start.Add(28 * 24 * time.Hour)); at = at.Add(time.Hour) {
		req, ms := 40.0, 120.0
		if busy(at) {
			req, ms = 3600, 300 // busier is a little slower
		}
		for _, r := range []struct {
			name string
			avg  float64
			sum  any
		}{{"requests", req / 60, req}, {"r5xx", 0, 0.0}, {"p50_ms", ms, nil}} {
			if _, err := w.pool.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
				values (3600, 'site', $1, $2, $3, $4, $4, $5)`, w.svc.String(), r.name, at, r.avg, r.sum); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := alerts.ComputeUsual(ctx, w.pool, start.Add(28*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	// Monday 09:00, as busy as ever.
	w.now = time.Date(2026, 11, 23, 9, 20, 0, 0, time.UTC)
	w.seen(t)
	w.reporting(t, 15*time.Minute)
	for i := range 15 {
		w.now = time.Date(2026, 11, 23, 9, 6+i, 0, 0, time.UTC)
		w.requests(t, 60, 0, 310)
	}
	w.step(t)
	// Saturday 02:00, as quiet as ever.
	w.now = time.Date(2026, 11, 28, 2, 20, 0, 0, time.UTC)
	w.seen(t)
	w.reporting(t, 15*time.Minute)
	w.requests(t, 9, 0, 110)
	w.step(t)
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d alerts on a normal week", n)
	}
	// Monday 10:00 at 1 s is over 3 times its usual 300 ms.
	w.now = time.Date(2026, 11, 23, 10, 20, 0, 0, time.UTC)
	w.seen(t)
	w.reporting(t, 15*time.Minute)
	for i := range 10 {
		w.now = time.Date(2026, 11, 23, 10, 11+i, 0, 0, time.UTC)
		w.requests(t, 60, 0, 1000)
	}
	w.step(t)
	if what, _ := w.what(t, alerts.KindSlow); !strings.HasPrefix(what, "Shop answers 3 times slower than usual") {
		t.Fatalf("slowdown = %q", what)
	}
}
