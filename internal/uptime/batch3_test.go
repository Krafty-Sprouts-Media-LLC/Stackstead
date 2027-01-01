package uptime_test

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/uptime"
)

// #2308: a run missed before a weekend, or before the night of an
// office-hours job, stays missed until the job calls.
func TestCheckinMissedOverAGapStaysMissed(t *testing.T) {
	created := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		schedule   string
		ok         time.Time // its last good call
		owed       time.Time
		from, till time.Time
	}{
		{"0 9 * * 1-5", time.Date(2026, 11, 19, 9, 1, 0, 0, time.UTC), time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC), // a Friday
			time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC), time.Date(2026, 11, 23, 8, 0, 0, 0, time.UTC)},
		{"0 9-17 * * 1-5", time.Date(2026, 11, 20, 16, 1, 0, 0, time.UTC), time.Date(2026, 11, 20, 17, 0, 0, 0, time.UTC),
			time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC), time.Date(2026, 11, 23, 8, 0, 0, 0, time.UTC)},
	} {
		ci := uptime.Checkin{Schedule: c.schedule, TimeZone: "UTC", CreatedAt: created, LastOKAt: &c.ok}
		for now := c.from; now.Before(c.till); now = now.Add(time.Hour) {
			if due, missed := ci.Due(now); !missed || !due.Equal(c.owed) {
				t.Fatalf("%s at %s: due %v, missed %v", c.schedule, now.Format("Mon 15:04"), due, missed)
			}
		}
		called := c.till
		ci.LastOKAt = &called
		if _, missed := ci.Due(c.till.Add(time.Minute)); missed {
			t.Fatalf("%s: still missed after a call", c.schedule)
		}
	}
	// One made after its last run owes nothing yet.
	fresh := uptime.Checkin{Schedule: "0 9 * * 1-5", TimeZone: "UTC", CreatedAt: time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)}
	if _, missed := fresh.Due(time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)); missed {
		t.Fatal("a new check-in is missed before its first run")
	}
}

// #2307: a day's row, made from all of the day, is not made again from the
// few results left of it a week later.
func TestADaysRowOutlivesItsResults(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	id := w.check(t, "x.example", "/", "")
	day := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	for h := range 24 { // down from 09:00 to 15:00
		_, _ = w.pool.Exec(ctx, `insert into uptime_results (check_id, at, up, status, ms) values ($1, $2, $3, 200, 100)`, id, day.Add(time.Duration(h)*time.Hour), h < 9 || h >= 15)
	}
	share := func() (s float64) {
		if err := w.pool.QueryRow(ctx, `select up_share from uptime_days where check_id = $1 and day = '2026-11-17'`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for now := day.Add(24*time.Hour + time.Minute); now.Before(day.Add(9 * 24 * time.Hour)); now = now.Add(time.Hour) {
		if err := uptime.Rollup(ctx, w.pool, now); err != nil {
			t.Fatal(err)
		}
		if got := share(); got != 0.75 {
			t.Fatalf("at %s the day reads %v up, want 0.75", now.Format("2 Jan 15:04"), got)
		}
	}
}
