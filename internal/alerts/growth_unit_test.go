package alerts

import (
	"testing"
	"time"
)

func TestMonthBeforeCountsFromTheEnd(t *testing.T) {
	for in, want := range map[string]string{
		"2026-11-30T09:00:00Z": "2026-10-31T09:00:00Z", // last day to last day
		"2026-11-29T09:00:00Z": "2026-10-30T09:00:00Z",
		"2026-03-31T09:00:00Z": "2026-02-28T09:00:00Z",
		"2026-03-01T09:00:00Z": "2026-02-01T09:00:00Z", // 30 days from the end of 31: the 1st
		"2026-01-31T09:00:00Z": "2025-12-31T09:00:00Z",
	} {
		at, _ := time.Parse(time.RFC3339, in)
		if got := monthBefore(at).Format(time.RFC3339); got != want {
			t.Errorf("monthBefore(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestRepeatsComparesWithMatchingDays(t *testing.T) {
	const m = 1 << 20
	today := shape{start: 400 * m, end: 700 * m}
	flat := dayWindow{start: 400 * m, rise: 1 * m, ok: true}
	ramp := dayWindow{start: 400 * m, rise: 300 * m, ok: true}
	for _, c := range []struct {
		name string
		days []dayWindow
		want bool
	}{
		{"no yesterday", nil, true},
		{"yesterday unknown", []dayWindow{{}, ramp}, true},
		{"rose the same yesterday", []dayWindow{ramp}, true},
		{"flat every day", []dayWindow{flat, flat}, false},
		{"a week before, flat days between", []dayWindow{flat, flat, flat, flat, flat, flat, ramp}, true},
		{"started 100 MB lower two days before", []dayWindow{ramp, {start: 300 * m, rise: 300 * m, ok: true}}, false},
		{"a flat day far lower says nothing", []dayWindow{ramp, {start: 100 * m, rise: 0, ok: true}}, true},
	} {
		if got := repeats(today, c.days); got != c.want {
			t.Errorf("%s: repeats = %v, want %v", c.name, got, c.want)
		}
	}
}
