// The schedules of #987: when each kind of plan was last due and is next
// due, and how long it may go without a backup before it is late.
package backups

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestScheduleSlots(t *testing.T) {
	d := func(y int, mo time.Month, day, h, m int) time.Time {
		return time.Date(y, mo, day, h, m, 0, 0, time.UTC)
	}
	for _, c := range []struct {
		name       string
		p          Policy
		now        time.Time
		last, next time.Time
	}{
		{"every hour (a plan from before)", Policy{Every: "hour"}, d(2026, 12, 2, 13, 30), d(2026, 12, 2, 13, 0), d(2026, 12, 2, 14, 0)},
		{"every 6 hours", Policy{Every: "hour", Hours: 6}, d(2026, 12, 2, 13, 30), d(2026, 12, 2, 12, 0), d(2026, 12, 2, 18, 0)},
		{"every 12 hours, before midnight", Policy{Every: "hour", Hours: 12}, d(2026, 12, 2, 23, 59), d(2026, 12, 2, 12, 0), d(2026, 12, 3, 0, 0)},
		{"every day (a plan from before)", Policy{Every: "day", At: "03:00"}, d(2026, 12, 2, 2, 0), d(2026, 12, 1, 3, 0), d(2026, 12, 2, 3, 0)},
		{"twice a day", Policy{Every: "day", At: "15:00", At2: "03:00"}, d(2026, 12, 2, 10, 0), d(2026, 12, 2, 3, 0), d(2026, 12, 2, 15, 0)},
		{"twice a day, late evening", Policy{Every: "day", At: "03:00", At2: "15:00"}, d(2026, 12, 2, 20, 0), d(2026, 12, 2, 15, 0), d(2026, 12, 3, 3, 0)},
		// 2026-12-06 is a Sunday.
		{"Mon, Wed, Fri", Policy{Every: "day", At: "02:00", Days: []int{1, 3, 5}}, d(2026, 12, 6, 10, 0), d(2026, 12, 4, 2, 0), d(2026, 12, 7, 2, 0)},
		{"Mon, Wed, Fri, on a Wednesday before the time", Policy{Every: "day", At: "02:00", Days: []int{1, 3, 5}}, d(2026, 12, 2, 1, 0), d(2026, 11, 30, 2, 0), d(2026, 12, 2, 2, 0)},
		{"weekly on Sunday", Policy{Every: "week", At: "04:00", Days: []int{0}}, d(2026, 12, 2, 9, 0), d(2026, 11, 29, 4, 0), d(2026, 12, 6, 4, 0)},
		{"weekly on Sunday, on the Sunday after", Policy{Every: "week", At: "04:00", Days: []int{0}}, d(2026, 12, 6, 4, 0), d(2026, 12, 6, 4, 0), d(2026, 12, 13, 4, 0)},
		{"monthly on the 15th", Policy{Every: "month", At: "01:00", MonthDay: 15}, d(2026, 12, 15, 0, 30), d(2026, 11, 15, 1, 0), d(2026, 12, 15, 1, 0)},
		{"monthly on the last day, in February", Policy{Every: "month", At: "01:00", MonthDay: -1}, d(2027, 2, 15, 0, 0), d(2027, 1, 31, 1, 0), d(2027, 2, 28, 1, 0)},
		{"monthly on the last day, in a leap year", Policy{Every: "month", At: "01:00", MonthDay: -1}, d(2028, 3, 1, 0, 0), d(2028, 2, 29, 1, 0), d(2028, 3, 31, 1, 0)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.p.lastSlot(uuid.Nil, c.now); !got.Equal(c.last) {
				t.Errorf("last = %s, want %s", got, c.last)
			}
			if got := c.p.nextSlot(uuid.Nil, c.now); !got.Equal(c.next) {
				t.Errorf("next = %s, want %s", got, c.next)
			}
		})
	}
}

func TestScheduleSlotsKeepTheServiceSpread(t *testing.T) {
	svc := uuid.MustParse("00000000-0000-0000-0000-00000000012c") // 300 s: 5 minutes
	p := Policy{Every: "week", At: "04:00", Days: []int{0}}
	now := time.Date(2026, 12, 6, 4, 3, 0, 0, time.UTC)
	if got, want := p.lastSlot(svc, now), time.Date(2026, 11, 29, 4, 5, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("last = %s, want %s", got, want)
	}
	if got, want := p.nextSlot(svc, now), time.Date(2026, 12, 6, 4, 5, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("next = %s, want %s", got, want)
	}
}

func TestScheduleLateWindow(t *testing.T) {
	for _, c := range []struct {
		p    Policy
		want time.Duration
	}{
		{Policy{Every: "hour"}, 26 * time.Hour},
		{Policy{Every: "hour", Hours: 12}, 26 * time.Hour},
		{Policy{Every: "day", At: "03:00"}, 26 * time.Hour},
		{Policy{Every: "day", At: "03:00", At2: "15:00"}, 26 * time.Hour},
		{Policy{Every: "day", At: "03:00", Days: []int{1, 3, 5}}, 74 * time.Hour},
		{Policy{Every: "day", At: "03:00", Days: []int{2}}, 7*24*time.Hour + 2*time.Hour},
		{Policy{Every: "week", At: "03:00", Days: []int{0}}, 7*24*time.Hour + 2*time.Hour},
		{Policy{Every: "month", At: "03:00", MonthDay: 1}, 31*24*time.Hour + 2*time.Hour},
	} {
		if got := c.p.lateWindow(); got != c.want {
			t.Errorf("%+v: late after %s, want %s", c.p, got, c.want)
		}
	}
}

// A slot of yesterday that the spread pushes past midnight is still next
// (#987 review).
func TestNextSlotAfterMidnightSpread(t *testing.T) {
	svc := uuid.MustParse("00000000-0000-0000-0000-00000000021c") // 540 s: 9 minutes
	p := Policy{Every: "day", At: "23:55"}
	now := time.Date(2026, 12, 3, 0, 2, 0, 0, time.UTC)
	if got, want := p.nextSlot(svc, now), time.Date(2026, 12, 3, 0, 4, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("next = %s, want %s", got, want)
	}
}
