package booking_test

import (
	"testing"
	"time"
)

// A server counts its own busiest moment (#2039): parts busy at different
// hours count less than their peaks added up, busy in the same hour their
// sum; never above the sum of their bookings, never below the largest.
func TestAServerCountsItsOwnBusiestMoment(t *testing.T) {
	w := setup(t)
	gb := `{"memoryBytes": 2147483648}`
	a := w.part(w.env, "a", "app", gb, false)
	b := w.part(w.env, "b", "app", gb, false)
	// a is busy the first day, b the second: 1 GB each at their peak, 128 MB otherwise.
	peaks := func(busyFirst bool) []int64 {
		out := flat(48, 128*mib)
		for i := range 24 {
			if busyFirst {
				out[i] = 1024 * mib
			} else {
				out[24+i] = 1024 * mib
			}
		}
		return out
	}
	w.hours(a, "c1", peaks(true)...)
	w.hours(b, "c1", peaks(false)...)
	w.refresh()
	// Each books 1280 MB; together the busiest hour is 1152 MB, 15 % more 1344 MB.
	if got, want := w.onServer(), int64(1344)*mib; got != want {
		t.Fatalf("apart: server counts %d MiB, want %d", got/mib, want/mib)
	}

	// Busy in the same hours: 2048 MB in an hour, 15 % more 2368 MB, under
	// their bookings (2560 MB).
	w.exec(`delete from copy_memory`)
	w.hours(a, "c1", peaks(true)...)
	w.hours(b, "c1", peaks(true)...)
	w.refresh()
	if got, want := w.onServer(), int64(2368)*mib; got != want {
		t.Fatalf("together: server counts %d MiB, want %d", got/mib, want/mib)
	}

	// Never below the largest part's own booking.
	w.exec(`delete from services where id = $1`, b)
	if got, want := w.onServer(), int64(1280)*mib; got != want {
		t.Fatalf("one part: server counts %d MiB, want %d", got/mib, want/mib)
	}
}

// Parts still learning, kept full and scheduled count their own booking
// on top of the measured parts' busiest moment; what they use now counts too.
func TestLearningFullAndScheduledCountOnTop(t *testing.T) {
	w := setup(t)
	gb := `{"memoryBytes": 2147483648}`
	a := w.part(w.env, "a", "app", gb, false)
	b := w.part(w.env, "b", "app", gb, false)
	w.hours(a, "c1", flat(48, 512*mib)...)
	w.hours(b, "c1", flat(48, 512*mib)...)
	w.part(w.env, "new", "app", `{"memoryBytes": 1073741824}`, false)                          // half: 512 MB
	w.part(w.env, "cron", "app", `{"memoryBytes": 536870912, "schedule": "0 * * * *"}`, false) // half: 256 MB
	full := w.part(w.env, "full", "app", `{"memoryBytes": 1073741824}`, false)
	w.hours(full, "c1", flat(48, 128*mib)...)
	w.exec(`update services set book_full = true where id = $1`, full) // its limit: 1 GB
	w.refresh()
	// a and b: 1024 MB in each hour, 15 % more 1216 MB (each books 640).
	if got, want := w.onServer(), int64(1216+512+256+1024)*mib; got != want {
		t.Fatalf("server counts %d MiB, want %d", got/mib, want/mib)
	}
	// Busy now: a uses 1.5 GB, so it books 1920 MB at once; together they
	// count their use now, 15 % more (1792 MB), never under a's own 1920 MB.
	w.exec(`insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 0, $4, 0)`,
		a, w.server, time.Now(), 1536*mib)
	if got, want := w.onServer(), int64(1920+512+256+1024)*mib; got != want {
		t.Fatalf("busy now: server counts %d MiB, want %d", got/mib, want/mib)
	}
}

// A deploy runs the new container beside the old one: in that hour the part is
// still one copy, and counts its largest container's peak, not both (#2045).
func TestADeployHourCountsThePartOnce(t *testing.T) {
	w := setup(t)
	gb := `{"memoryBytes": 2147483648}`
	a := w.part(w.env, "a", "app", gb, false)
	b := w.part(w.env, "b", "app", gb, false)
	w.hours(a, "c1", flat(48, 1024*mib)...)
	w.hours(b, "c1", flat(48, 1024*mib)...)
	// The newest hour, a deploy of each: a second container at the same peak.
	w.exec(`insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, samples) values ($1, $2, 'c2', $3, 3600, $3, $4, $4, 10), ($5, $2, 'c2', $3, 3600, $3, $4, $4, 10)`,
		a, w.server, w.now.Add(-time.Hour), 1024*mib, b)
	w.refresh()
	// 2048 MB in each hour, 15 % more 2368 MB; summing the containers would say 4096 MB.
	if got, want := w.onServer(), int64(2368)*mib; got != want {
		t.Fatalf("server counts %d MiB, want %d", got/mib, want/mib)
	}
}

// A part still in its first day stores its estimate, so its page can say why
// it counts what it does (#2045).
func TestALearningPartStoresItsEstimate(t *testing.T) {
	w := setup(t)
	svc := w.part(w.env, "web", "app", `{"memoryBytes": 1073741824}`, false)
	w.hours(svc, "c1", flat(5, 300*mib)...)
	w.refresh()
	s := w.stored(svc)
	if s.why == nil || *s.why != "half" || s.bytes == nil || *s.bytes != 512*mib {
		t.Fatalf("stored %v %v, want half 512 MiB", s.why, s.bytes)
	}
}
