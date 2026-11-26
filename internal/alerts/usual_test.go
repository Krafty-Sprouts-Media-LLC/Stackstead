// Tests for the usual levels: the median of 4 weeks, hour by hour of the
// week in the workspace's time zone, with hours of trouble left out.
package alerts_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

// uworld is a workspace with one web part and its hour roll-ups.
type uworld struct {
	*rworld
}

func newUWorld(t *testing.T, zone string) *uworld {
	t.Helper()
	w := &uworld{newRWorld(t)}
	if _, err := w.pool.Exec(context.Background(), `update workspaces set time_zone = $2 where id = $1`, w.ws, zone); err != nil {
		t.Fatal(err)
	}
	return w
}

// hour stores the part's hour roll-up starting at: requests, 5xx and the
// median response time.
func (w *uworld) hour(t *testing.T, at time.Time, req, bad, p50 float64) {
	t.Helper()
	for _, r := range []struct {
		name string
		avg  float64
		sum  any
	}{{"requests", req / 60, req}, {"r5xx", bad / 60, bad}, {"p50_ms", p50, nil}} {
		if _, err := w.pool.Exec(context.Background(), `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
			values (3600, 'site', $1, $2, $3, $4, $4, $5)`, w.svc.String(), r.name, at.UTC(), r.avg, r.sum); err != nil {
			t.Fatal(err)
		}
	}
}

func (w *uworld) compute(t *testing.T) {
	t.Helper()
	if err := alerts.ComputeUsual(context.Background(), w.pool, w.now); err != nil {
		t.Fatal(err)
	}
}

func (w *uworld) usual(t *testing.T, at time.Time, tz *time.Location) (alerts.Usual, bool) {
	t.Helper()
	u, ok, err := alerts.UsualAt(context.Background(), w.pool, w.svc, at, tz)
	if err != nil {
		t.Fatal(err)
	}
	return u, ok
}

func near(got *float64, want float64) bool {
	return got != nil && *got > want-0.01 && *got < want+0.01
}

// Tuesdays at 14:00 UTC over the 4 weeks before 2026-11-18 10:00 (a Wednesday).
var tuesdays = []time.Time{
	time.Date(2026, 10, 27, 14, 0, 0, 0, time.UTC),
	time.Date(2026, 11, 3, 14, 0, 0, 0, time.UTC),
	time.Date(2026, 11, 10, 14, 0, 0, 0, time.UTC),
	time.Date(2026, 11, 17, 14, 0, 0, 0, time.UTC),
}

func TestUsualIsTheMedianOf4Weeks(t *testing.T) {
	w := newUWorld(t, "UTC")
	// One slow week (2.5 s, never past the fixed 3 s) does not become the
	// usual: it is 1 of 4 values (Review Focus 4).
	for i, ms := range []float64{300, 320, 2500, 280} {
		w.hour(t, tuesdays[i], 600, 2.4, ms)
	}
	w.compute(t)
	u, ok := w.usual(t, time.Date(2026, 11, 24, 14, 30, 0, 0, time.UTC), time.UTC)
	if !ok || u.Weeks != 4 || !near(u.P50Ms, 310) || !near(u.FailPct, 0.4) || !near(u.Requests15m, 150) {
		t.Fatalf("usual = %+v %v", u, ok)
	}
	// Another hour of the week has none.
	if _, ok := w.usual(t, time.Date(2026, 11, 24, 15, 0, 0, 0, time.UTC), time.UTC); ok {
		t.Fatal("15:00 has a usual it never saw")
	}
	// Older than 4 weeks is not counted.
	w.hour(t, time.Date(2026, 10, 20, 14, 0, 0, 0, time.UTC), 600, 0, 9000)
	w.compute(t)
	if u, _ := w.usual(t, tuesdays[0], time.UTC); u.Weeks != 4 || !near(u.P50Ms, 310) {
		t.Fatalf("with a fifth week = %+v", u)
	}
}

func TestUsualNeedsTwoWeeks(t *testing.T) {
	w := newUWorld(t, "UTC")
	w.hour(t, tuesdays[3], 600, 0, 300)
	w.compute(t)
	if u, ok := w.usual(t, tuesdays[3], time.UTC); ok {
		t.Fatalf("one week made a usual: %+v", u)
	}
	w.hour(t, tuesdays[2], 600, 0, 500)
	w.compute(t)
	if u, ok := w.usual(t, tuesdays[3], time.UTC); !ok || !near(u.P50Ms, 400) {
		t.Fatalf("two weeks = %+v %v", u, ok)
	}
	// A week with no requests has a response time and a count, but no share failing.
	w.hour(t, tuesdays[1], 0, 0, 0)
	w.compute(t)
	if u, _ := w.usual(t, tuesdays[3], time.UTC); u.Weeks != 3 || !near(u.FailPct, 0) || !near(u.Requests15m, 150) {
		t.Fatalf("with a quiet week = %+v", u)
	}
	// The usual of an hour that loses its weeks goes.
	if _, err := w.pool.Exec(context.Background(), `delete from metric_rollups`); err != nil {
		t.Fatal(err)
	}
	w.compute(t)
	if _, ok := w.usual(t, tuesdays[3], time.UTC); ok {
		t.Fatal("a usual outlived its weeks")
	}
}

func TestUsualLeavesOutHoursOfTrouble(t *testing.T) {
	w := newUWorld(t, "UTC")
	for _, at := range tuesdays {
		w.hour(t, at, 600, 0, 300)
	}
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Week 1: an alert on the part was open across the hour.
	exec(`insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, state, opened_at, resolved_at, title, what, matters, todo)
		values ($1, $2, 'slow', 'service', $3, 'shop-web', 'action', 'resolved', $4, $5, 't', 'w', 'm', 'd')`,
		uuid.New(), w.ws, w.svc, tuesdays[0].Add(-time.Hour), tuesdays[0].Add(10*time.Minute))
	// Week 2: it was being deployed.
	exec(`insert into deployments (id, workspace_id, environment_id, service_id, trigger, status, created_at, started_at, finished_at)
		select $1, workspace_id, environment_id, id, 'dashboard', 'succeeded', $2, $2, $3 from services where id = $4`,
		uuid.New(), tuesdays[1].Add(50*time.Minute), tuesdays[1].Add(70*time.Minute), w.svc)
	// Week 3: its server stopped reporting, still not back.
	exec(`insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, state, opened_at, title, what, matters, todo)
		values ($1, $2, 'server-silent', 'server', $3, 'edge-01', 'outage', 'open', $4, 't', 'w', 'm', 'd')`,
		uuid.New(), w.ws, w.server, tuesdays[2].Add(30*time.Minute))
	w.compute(t)
	if u, ok := w.usual(t, tuesdays[3], time.UTC); ok {
		t.Fatalf("only one good week, yet a usual: %+v", u)
	}
	// Week 4 alone is good, until its Down check (an alert on the check,
	// not the part) was open in it too.
	check := uuid.New()
	exec(`insert into uptime_checks (id, workspace_id, service_id, address) values ($1, $2, $3, 'shop.example')`, check, w.ws, w.svc)
	exec(`delete from alerts where kind = 'server-silent'`)
	w.compute(t)
	if u, ok := w.usual(t, tuesdays[3], time.UTC); !ok || u.Weeks != 2 {
		t.Fatalf("weeks 3 and 4 = %+v %v", u, ok)
	}
	exec(`insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, state, opened_at, resolved_at, title, what, matters, todo)
		values ($1, $2, 'site-down', 'check', $3, 'shop.example', 'outage', 'resolved', $4, $5, 't', 'w', 'm', 'd')`,
		uuid.New(), w.ws, check, tuesdays[3].Add(20*time.Minute), tuesdays[3].Add(40*time.Minute))
	w.compute(t)
	if u, ok := w.usual(t, tuesdays[3], time.UTC); ok {
		t.Fatalf("a Down hour was learned: %+v", u)
	}
	exec(`delete from alerts where kind = 'site-down'`)
	// An alert on another part, and one that ended before the hour, do not count.
	exec(`insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, state, opened_at, resolved_at, title, what, matters, todo)
		values ($1, $2, 'slow', 'service', $3, 'other', 'action', 'resolved', $4, $5, 't', 'w', 'm', 'd'),
		       ($6, $2, 'slow', 'service', $7, 'shop-web', 'action', 'resolved', $8, $9, 't', 'w', 'm', 'd')`,
		uuid.New(), w.ws, uuid.New(), tuesdays[2], tuesdays[2].Add(time.Hour),
		uuid.New(), w.svc, tuesdays[2].Add(-2*time.Hour), tuesdays[2].Add(-time.Hour))
	w.compute(t)
	if u, ok := w.usual(t, tuesdays[3], time.UTC); !ok || u.Weeks != 2 {
		t.Fatalf("weeks 3 and 4 are good: %+v %v", u, ok)
	}
}

// Busy 09:00 to 18:00 in London on weekdays, over 4 weeks of which 3 were
// before the clock change of 25 October 2026: the busy hours stay 09:00 local
// though they moved from 08:00 to 09:00 UTC (Review Focus 3). Counted in UTC,
// Thursday 08:00 would look busy after the change.
func TestUsualFollowsTheWorkspaceZone(t *testing.T) {
	w := newUWorld(t, "Europe/London")
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skip("no time zone data")
	}
	w.now = time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	from := w.now.Add(-alerts.UsualWeeks * 7 * 24 * time.Hour)
	for at := from; at.Before(w.now); at = at.Add(time.Hour) {
		l := at.In(london)
		req := 40.0
		if l.Weekday() != time.Saturday && l.Weekday() != time.Sunday && l.Hour() >= 9 && l.Hour() < 18 {
			req = 3600
		}
		w.hour(t, at, req, 0, 200)
	}
	w.compute(t)
	thu8 := time.Date(2026, 11, 5, 8, 0, 0, 0, london) // 08:00 UTC, after the change
	if u, ok := w.usual(t, thu8, london); !ok || !near(u.Requests15m, 10) || u.Weeks != 4 {
		t.Fatalf("Thursday 08:00 = %+v %v", u, ok)
	}
	if u, ok := w.usual(t, thu8.Add(time.Hour), london); !ok || !near(u.Requests15m, 900) {
		t.Fatalf("Thursday 09:00 = %+v %v", u, ok)
	}
	// Saturday 10:00 is quiet.
	if u, ok := w.usual(t, time.Date(2026, 11, 7, 10, 0, 0, 0, london), london); !ok || !near(u.Requests15m, 10) {
		t.Fatalf("Saturday 10:00 = %+v %v", u, ok)
	}
	// Sunday 01:00 happened twice on 25 October; that week counts once.
	if u, ok := w.usual(t, time.Date(2026, 11, 8, 1, 0, 0, 0, london), london); !ok || u.Weeks != 4 {
		t.Fatalf("Sunday 01:00 = %+v %v", u, ok)
	}
	if alerts.HourOfWeek(thu8, london) != 3*24+8 || alerts.HourOfWeek(time.Date(2026, 11, 8, 23, 0, 0, 0, london), london) != 167 {
		t.Fatal("hour of the week")
	}
}

func TestWorkspaceZone(t *testing.T) {
	w := newUWorld(t, "Nowhere/Atlantis")
	if alerts.WorkspaceZone(context.Background(), w.pool, w.ws) != time.UTC {
		t.Fatal("an unknown zone is not UTC")
	}
	w.compute(t) // an unknown zone computes in UTC rather than failing
}
