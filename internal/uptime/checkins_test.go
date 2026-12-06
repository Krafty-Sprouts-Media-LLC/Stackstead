// Tests for check-ins: a good call resolves, no call within the rhythm and
// grace is missed, /fail fails, a daily time is read in its time zone, and
// runs missed while the control server was down count as one.
package uptime_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/uptime"
)

type cworld struct {
	*uworld
	reg *actions.Registry
	e   *alerts.Engine
}

func newCWorld(t *testing.T) *cworld {
	t.Helper()
	w := &cworld{uworld: newUWorld(t), reg: nil}
	clock := func() time.Time { return w.now }
	w.e = &alerts.Engine{Pool: w.pool, Notify: &notify.Deps{Pool: w.pool, Now: clock, PublicURL: "https://control.example.com"}, Now: clock}
	w.reg = actions.NewRegistry(w.pool)
	uptime.RegisterActions(w.reg, clock, func() string { return "https://control.example.com" })
	return w
}

var cadmin = actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}

// save makes a check-in and returns its id and token.
func (w *cworld) save(t *testing.T, in map[string]any) (uuid.UUID, string) {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), "checkin.save", actions.Call{Actor: cadmin, WorkspaceID: w.ws, Input: raw})
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	url := m["url"].(string)
	if !strings.HasPrefix(url, "https://control.example.com/c/") {
		t.Fatalf("url = %q", url)
	}
	return m["id"].(uuid.UUID), strings.TrimPrefix(url, "https://control.example.com/c/")
}

func (w *cworld) call(t *testing.T, token string, ok bool) bool {
	t.Helper()
	found, err := uptime.Call(context.Background(), w.pool, w.e, token, ok, w.now)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func (w *cworld) tickCheckins(t *testing.T, d time.Duration) {
	t.Helper()
	w.now = w.now.Add(d)
	if err := uptime.CheckinTick(context.Background(), w.pool, w.e, nil, w.now); err != nil {
		t.Fatal(err)
	}
}

func (w *cworld) missed(t *testing.T) (open, ever int) {
	t.Helper()
	_ = w.pool.QueryRow(context.Background(), `select count(*) filter (where state = 'open'), count(*) from alerts where kind = 'checkin-missed'`).Scan(&open, &ever)
	return open, ever
}

func TestCheckinGoodCallResolves(t *testing.T) {
	w := newCWorld(t)
	_, token := w.save(t, map[string]any{"name": "nightly import", "everyMinutes": 60})
	w.tickCheckins(t, 2*time.Hour)
	if open, _ := w.missed(t); open != 1 {
		t.Fatal("not missed after two hours")
	}
	if !w.call(t, token, true) {
		t.Fatal("the token was not found")
	}
	w.tickCheckins(t, time.Minute)
	if open, _ := w.missed(t); open != 0 {
		t.Fatal("still missed after a good call")
	}
}

func TestCheckinMissedAfterGrace(t *testing.T) {
	w := newCWorld(t)
	_, token := w.save(t, map[string]any{"name": "sync", "everyMinutes": 60, "graceMinutes": 15})
	w.call(t, token, true)
	w.tickCheckins(t, 74*time.Minute)
	if open, _ := w.missed(t); open != 0 {
		t.Fatal("missed inside the grace")
	}
	w.tickCheckins(t, 2*time.Minute)
	if open, _ := w.missed(t); open != 1 {
		t.Fatal("not missed after the rhythm and its grace")
	}
}

func TestCheckinGraceDefault(t *testing.T) {
	for _, c := range []struct {
		every int
		want  time.Duration
	}{{10, 5 * time.Minute}, {120, 12 * time.Minute}} {
		got := uptime.Checkin{EveryMinutes: c.every}.Grace()
		if got != c.want {
			t.Fatalf("grace for every %d minutes = %v, want %v", c.every, got, c.want)
		}
	}
	if got := (uptime.Checkin{DailyAt: "02:00"}).Grace(); got != 144*time.Minute {
		t.Fatalf("daily grace = %v, want 10%% of a day", got)
	}
}

func TestCheckinDailyWithTimeZone(t *testing.T) {
	lagos, _ := time.LoadLocation("Africa/Lagos") // UTC+1, no daylight saving
	created := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	c := uptime.Checkin{DailyAt: "02:00", TimeZone: "Africa/Lagos", GraceMinutes: 30, CreatedAt: created}
	// 02:00 in Lagos is 01:00 UTC; with 30 minutes' grace it is missed from 01:30 UTC.
	if _, missed := c.Due(time.Date(2026, 11, 18, 1, 20, 0, 0, time.UTC)); missed {
		t.Fatal("missed at 01:20 UTC, inside the grace")
	}
	due, missed := c.Due(time.Date(2026, 11, 18, 1, 40, 0, 0, time.UTC))
	if !missed || !due.Equal(time.Date(2026, 11, 18, 2, 0, 0, 0, lagos)) {
		t.Fatalf("at 01:40 UTC = due %v missed %v", due, missed)
	}
	ok := time.Date(2026, 11, 18, 1, 10, 0, 0, time.UTC)
	c.LastOKAt = &ok
	if _, missed := c.Due(time.Date(2026, 11, 18, 1, 40, 0, 0, time.UTC)); missed {
		t.Fatal("missed although it called after the run")
	}
}

// #737: a monthly job, 06:00 on the 1st in Lagos (05:00 UTC), with an
// hour's grace. Before the 1st nothing is owed; after its grace, a run with
// no call is missed; a call after the run clears it.
func TestCheckinMonthlySchedule(t *testing.T) {
	lagos, _ := time.LoadLocation("Africa/Lagos")
	created := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	c := uptime.Checkin{Schedule: "0 6 1 * *", TimeZone: "Africa/Lagos", GraceMinutes: 60, CreatedAt: created}
	if _, missed := c.Due(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)); missed {
		t.Fatal("missed before the first run after it was made")
	}
	if _, missed := c.Due(time.Date(2026, 12, 1, 5, 30, 0, 0, time.UTC)); missed {
		t.Fatal("missed inside the grace")
	}
	due, missed := c.Due(time.Date(2026, 12, 1, 6, 30, 0, 0, time.UTC))
	if !missed || !due.Equal(time.Date(2026, 12, 1, 6, 0, 0, 0, lagos)) {
		t.Fatalf("after the grace = due %v missed %v", due, missed)
	}
	ok := time.Date(2026, 12, 1, 5, 20, 0, 0, time.UTC)
	c.LastOKAt = &ok
	if _, missed := c.Due(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)); missed {
		t.Fatal("missed although it called after the run")
	}
	if r := c.Rhythm(); r < 28*24*time.Hour || r > 31*24*time.Hour {
		t.Fatalf("a monthly rhythm = %v", r)
	}
}

func TestCheckinFailCall(t *testing.T) {
	w := newCWorld(t)
	_, token := w.save(t, map[string]any{"name": "backup copy", "everyMinutes": 60})
	w.call(t, token, false)
	w.tickCheckins(t, time.Minute) // a tick inside the rhythm does not clear a failure
	if open, _ := w.missed(t); open != 1 {
		t.Fatal("a /fail call opened nothing, or a tick cleared it")
	}
	w.call(t, token, true)
	if open, _ := w.missed(t); open != 0 {
		t.Fatal("a good call did not resolve the failure")
	}
}

func TestMissedDuringDowntimeCountsOnce(t *testing.T) {
	w := newCWorld(t)
	_, token := w.save(t, map[string]any{"name": "every 5", "everyMinutes": 5})
	w.call(t, token, true)
	w.tickCheckins(t, 3*time.Hour) // the control server was down; many runs were due
	w.tickCheckins(t, time.Minute)
	if open, ever := w.missed(t); open != 1 || ever != 1 {
		t.Fatalf("open %d, ever %d; want one alert for the whole gap", open, ever)
	}
}

func TestCheckinWrongTokenNotFound(t *testing.T) {
	w := newCWorld(t)
	w.save(t, map[string]any{"name": "x", "everyMinutes": 60})
	if w.call(t, "not-a-token", true) {
		t.Fatal("a wrong token was found")
	}
}

func TestCheckinRenewAndInput(t *testing.T) {
	w := newCWorld(t)
	id, old := w.save(t, map[string]any{"name": "x", "dailyAt": "02:00", "timeZone": "Europe/London"})
	raw, _ := json.Marshal(map[string]any{"id": id})
	out, err := w.reg.Execute(context.Background(), "checkin.renew", actions.Call{Actor: cadmin, WorkspaceID: w.ws, Input: raw})
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(out.(map[string]any)["url"].(string), old) || w.call(t, old, true) {
		t.Fatal("the old token still works after renewing")
	}
	for _, bad := range []map[string]any{
		{"name": "x"},
		{"name": "x", "everyMinutes": 5, "dailyAt": "02:00"},
		{"name": "x", "dailyAt": "25:00"},
		{"name": "x", "dailyAt": "02:00", "timeZone": "Mars/Base"},
		{"name": "", "everyMinutes": 5},
	} {
		raw, _ := json.Marshal(bad)
		if _, err := w.reg.Execute(context.Background(), "checkin.save", actions.Call{Actor: cadmin, WorkspaceID: w.ws, Input: raw}); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	dev := actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleDeveloper}
	raw, _ = json.Marshal(map[string]any{"name": "x", "everyMinutes": 5})
	if _, err := w.reg.Execute(context.Background(), "checkin.save", actions.Call{Actor: dev, WorkspaceID: w.ws, Input: raw}); err == nil {
		t.Fatal("a developer made a check-in")
	}
}

func TestCheckinMissedHeldWhileCutOff(t *testing.T) {
	w := newCWorld(t)
	_, token := w.save(t, map[string]any{"name": "every 5", "everyMinutes": 5})
	w.call(t, token, true)
	w.mu.Lock()
	w.reach = false
	w.mu.Unlock()
	w.gate.Tick(context.Background())
	w.now = w.now.Add(12 * time.Minute)
	if err := uptime.CheckinTick(context.Background(), w.pool, w.e, w.gate, w.now); err != nil {
		t.Fatal(err)
	}
	if open, _ := w.missed(t); open != 0 {
		t.Fatal("a check-in was judged missed while calls could not reach the control server")
	}
}

// A schedule whose date never comes is no schedule: nothing is ever missed,
// and looking for its last run ends.
func TestCheckinADateThatNeverComes(t *testing.T) {
	c := uptime.Checkin{Schedule: "0 0 30 2 *", CreatedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
	done := make(chan bool, 1)
	go func() {
		_, missed := c.Due(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
		done <- missed
	}()
	select {
	case missed := <-done:
		if missed {
			t.Fatal("a schedule that never comes was missed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("looking for the last run of a schedule that never comes did not end")
	}
	if r := c.Rhythm(); r != 24*time.Hour {
		t.Fatalf("rhythm = %v", r)
	}
}
