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
		t.Fatalf("%d unbroken runs, want 2: readings 16 s apart are no gap, nearly four silent minutes are", runs)
	}
}

// A server with many copies takes over a minute for each round of readings:
// the line joins them, sloping from one to the next, and reaches the newest
// point (#2464).
func TestRecentJoinsSlowReadings(t *testing.T) {
	ctx := context.Background()
	pool, server := newServer(t)
	svc := uuid.New()
	now := time.Date(2026, 12, 26, 16, 38, 0, 0, time.UTC)
	for i := range 7 {
		if _, err := pool.Exec(ctx, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes) values ($1, $2, $3, $4, 100)`,
			svc, server, now.Add(-time.Duration(70+100*i)*time.Second), 10*i); err != nil {
			t.Fatal(err)
		}
	}
	got, err := metrics.Recent(ctx, pool, []uuid.UUID{svc}, now)
	if err != nil {
		t.Fatal(err)
	}
	cpu := got[svc].CPU
	flat := 0
	for i, v := range cpu {
		if v == nil {
			t.Fatalf("point %d of %d is a gap: %v", i, len(cpu), cpu)
		}
		if i > 0 && *cpu[i-1] == *v {
			flat++
		}
	}
	// Only after the newest reading does it stay level, until the next one.
	if flat > 6 {
		t.Fatalf("%d level steps: the line does not slope between readings", flat)
	}
	if *cpu[len(cpu)-1] != 0 {
		t.Fatalf("newest = %v, want the newest reading, 0", *cpu[len(cpu)-1])
	}
}
