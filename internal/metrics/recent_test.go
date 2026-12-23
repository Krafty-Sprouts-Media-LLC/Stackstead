package metrics_test

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"

	"github.com/google/uuid"
)

// One point per reading, even when readings come a little early or late; a
// real gap stays a gap, and a service with no readings has no line (#2155).
func TestRecent(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc, quiet := uuid.New(), uuid.New()
	now := time.Date(2026, 12, 23, 10, 0, 7, 0, time.UTC)
	add := func(ago time.Duration, cpu float64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes) values ($1, $2, $3, $4, 100)`,
			svc, server, now.Add(-ago), cpu); err != nil {
			t.Fatal(err)
		}
	}
	// Five minutes of readings 16 seconds apart, then silence two minutes long, then two more.
	for ago := 9 * time.Minute; ago > 4*time.Minute; ago -= 16 * time.Second {
		add(ago, 5)
	}
	add(20*time.Second, 8)
	add(5*time.Second, 9)
	add(time.Hour, 99) // long past
	got, err := metrics.Recent(ctx, pool, []uuid.UUID{svc, quiet}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got[quiet]; ok || len(got) != 1 {
		t.Fatalf("lines = %v, want only the measured service", got)
	}
	l := got[svc]
	if len(l.CPU) != metrics.RecentPoints || len(l.Mem) != metrics.RecentPoints {
		t.Fatalf("%d and %d points, want %d", len(l.CPU), len(l.Mem), metrics.RecentPoints)
	}
	if v := l.CPU[len(l.CPU)-1]; v == nil || *v != 9 {
		t.Fatalf("newest = %v, want 9", v)
	}
	runs, in := 0, false
	for i, v := range l.CPU {
		if (v == nil) != (l.Mem[i] == nil) {
			t.Fatalf("point %d has one measure without the other", i)
		}
		if v != nil && !in {
			runs++
		}
		in = v != nil
	}
	if runs != 2 || l.CPU[0] != nil {
		t.Fatalf("%d unbroken runs, want 2: readings 16 s apart are no gap, two silent minutes are", runs)
	}
}
