package backups

// When a policy runs (#987): every N hours; every day at one or two times,
// on every day or on chosen weekdays; weekly on one weekday; or monthly on
// one day of the month (or its last day). Times are UTC. Each service's
// runs are spread by up to 10 minutes after the time (jitter).

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// slotDays is how far lastSlot and nextSlot look for a day the policy runs
// on: two months, more than the longest gap (a month).
const slotDays = 62

// everyHours is the N of an every-N-hours policy; 1 for a plan from before.
func (p Policy) everyHours() int { return max(p.Hours, 1) }

// times are the times of day the policy runs at, earliest first.
func (p Policy) times() []time.Duration {
	out := []time.Duration{clockTime(p.At)}
	if p.Every == "day" && p.At2 != "" {
		out = append(out, clockTime(p.At2))
	}
	slices.Sort(out)
	return out
}

// clockTime is "HH:MM" as time since midnight; 03:00 when it is not one.
func clockTime(at string) time.Duration {
	h, m := 3, 0
	if hh, mm, ok := strings.Cut(at, ":"); ok && clock.MatchString(at) {
		h, _ = strconv.Atoi(hh)
		m, _ = strconv.Atoi(mm)
	}
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
}

// runsOn reports whether the policy runs on the day that starts at day.
func (p Policy) runsOn(day time.Time) bool {
	wd := int(day.Weekday())
	switch p.Every {
	case "week":
		return len(p.Days) == 0 && wd == 0 || len(p.Days) > 0 && wd == p.Days[0]
	case "month":
		if p.MonthDay < 0 {
			return day.AddDate(0, 0, 1).Day() == 1
		}
		return day.Day() == max(p.MonthDay, 1)
	default:
		return len(p.Days) == 0 || slices.Contains(p.Days, wd)
	}
}

// lastSlot is the latest time the policy's run was due for a service, at
// or before now.
func (p Policy) lastSlot(service uuid.UUID, now time.Time) time.Time {
	now = now.UTC()
	if p.Every == "hour" {
		n := p.everyHours()
		base := now.Truncate(time.Hour)
		for base.Hour()%n != 0 {
			base = base.Add(-time.Hour)
		}
		slot := base.Add(jitter(service))
		if now.Before(slot) {
			slot = slot.Add(-time.Duration(n) * time.Hour)
		}
		return slot
	}
	times := p.times()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for i := 0; i <= slotDays; i++ {
		day := today.AddDate(0, 0, -i)
		if !p.runsOn(day) {
			continue
		}
		for j := len(times) - 1; j >= 0; j-- {
			if slot := day.Add(times[j]).Add(jitter(service)); !now.Before(slot) {
				return slot
			}
		}
	}
	return today.AddDate(0, 0, -slotDays)
}

// nextSlot is the first time after now the policy's run is due for a
// service.
func (p Policy) nextSlot(service uuid.UUID, now time.Time) time.Time {
	now = now.UTC()
	if p.Every == "hour" {
		return p.lastSlot(service, now).Add(time.Duration(p.everyHours()) * time.Hour)
	}
	times := p.times()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for i := -1; i <= slotDays; i++ { // from yesterday: its slot's spread can pass midnight
		day := today.AddDate(0, 0, i)
		if !p.runsOn(day) {
			continue
		}
		for _, t := range times {
			if slot := day.Add(t).Add(jitter(service)); slot.After(now) {
				return slot
			}
		}
	}
	return today.AddDate(0, 0, slotDays)
}

// lateWindow is how long a service may go without a backup before it is
// late: the longest gap between two of the policy's runs, plus 2 hours for
// a run that waits its turn; never under 26 hours, as before.
func (p Policy) lateWindow() time.Duration {
	gap := 24 * time.Hour
	switch p.Every {
	case "week":
		gap = 7 * 24 * time.Hour
	case "month":
		gap = 31 * 24 * time.Hour
	case "day":
		if len(p.Days) > 0 {
			days := slices.Sorted(slices.Values(p.Days))
			most := days[0] + 7 - days[len(days)-1] // from the last weekday round to the first
			for i := 1; i < len(days); i++ {
				most = max(most, days[i]-days[i-1])
			}
			gap = time.Duration(most) * 24 * time.Hour
		}
	}
	return max(gap+2*time.Hour, lateAfter)
}

// NextRun is when the policy runs next, before each service's spread of up
// to 10 minutes.
func (p Policy) NextRun(now time.Time) time.Time { return p.nextSlot(uuid.Nil, now) }
