// Which restore points a policy's keeps hold, as restic forget picks them
// (#1271): what lowering a keep would remove.
package backups

import (
	"testing"
	"time"
)

func TestKeptByFollowsResticForget(t *testing.T) {
	// Twice a day for 10 days, newest first: 03:00 and 15:00.
	var times []point
	for d := 10; d >= 1; d-- {
		for _, h := range []int{15, 3} {
			times = append(times, point{at: time.Date(2026, 12, d, h, 0, 0, 0, time.UTC)})
		}
	}
	count := func(kept []bool) int {
		n := 0
		for _, k := range kept {
			if k {
				n++
			}
		}
		return n
	}
	if n := count(keptBy(times, Keeps{Daily: 7})); n != 7 {
		t.Fatalf("keep 7 daily of twice a day keeps %d, want 7 (one a day)", n)
	}
	if n := count(keptBy(times, Keeps{Hourly: 14})); n != 14 {
		t.Fatalf("keep 14 hourly keeps %d, want 14", n)
	}
	// Daily and hourly overlap: the newest 4 hours are also the newest 2 days.
	if n := count(keptBy(times, Keeps{Hourly: 4, Daily: 3})); n != 5 {
		t.Fatalf("keep 4 hourly, 3 daily keeps %d, want 5", n)
	}
	// 2026-12-01 to 12-10 spans ISO weeks 49 and 50, and one month; a rule
	// with counts left keeps the oldest point too (restic 0.17 and later).
	if n := count(keptBy(times, Keeps{Weekly: 8, Monthly: 6})); n != 3 {
		t.Fatalf("keep 8 weekly, 6 monthly keeps %d, want 3", n)
	}
	// A point kept for good uses up its day, as restic counts it.
	pinned := append([]point{}, times...)
	pinned[0].pinned = true
	if n := count(keptBy(pinned, Keeps{Daily: 2})); n != 2 {
		t.Fatalf("keep 2 daily with the newest kept for good keeps %d, want 2", n)
	}
}

func TestLostByLowering(t *testing.T) {
	var times []point // one a month, 24 months, newest first
	for m := 0; m < 24; m++ {
		times = append(times, point{at: time.Date(2026, 12-time.Month(m), 1, 3, 0, 0, 0, time.UTC)})
	}
	if n := lostBy(times, Keeps{Monthly: 24}, Keeps{Monthly: 6}); n != 18 {
		t.Fatalf("24 monthly to 6 loses %d, want 18", n)
	}
	times[10].pinned = true
	if n := lostBy(times, Keeps{Monthly: 24}, Keeps{Monthly: 6}); n != 17 {
		t.Fatalf("with one kept for good, 24 monthly to 6 loses %d, want 17", n)
	}
	if n := lostBy(times, Keeps{Monthly: 6}, Keeps{Monthly: 24}); n != 0 {
		t.Fatalf("raising loses %d", n)
	}
}
