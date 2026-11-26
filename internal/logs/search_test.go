// Tests for SearchParts (Phase 8 rest, task 4): merge by time, name a missing
// server, run servers in parallel, buckets and per-part counts.
package logs_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logs"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type fakeJobs struct {
	mu      sync.Mutex
	delay   time.Duration
	offline map[uuid.UUID]bool
	pages   map[string]proto.LogPage // service id -> page
	started chan struct{}
	release chan struct{}
}

func (f *fakeJobs) RunJob(ctx context.Context, server uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	if f.started != nil {
		select {
		case f.started <- struct{}{}:
		default:
		}
	}
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return proto.JobResult{}, ctx.Err()
		}
	}
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return proto.JobResult{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.offline[server] {
		return proto.JobResult{}, logs.ErrOffline
	}
	svc := ""
	if j.Logs != nil {
		svc = j.Logs.ServiceID
	}
	p := f.pages[svc]
	p2 := p
	return proto.JobResult{ID: j.ID, OK: true, Logs: &p2}, nil
}

func TestSearchPartsMergesByTime(t *testing.T) {
	s1, s2 := uuid.New(), uuid.New()
	a, b := uuid.New(), uuid.New()
	t0 := time.Date(2026, 11, 25, 14, 0, 0, 0, time.UTC)
	jobs := &fakeJobs{pages: map[string]proto.LogPage{
		a.String(): {Lines: []proto.LogLine{
			{At: t0.Add(2 * time.Second), Text: "a-new", ServiceID: a.String()},
			{At: t0, Text: "a-old", ServiceID: a.String()},
		}},
		b.String(): {Lines: []proto.LogLine{
			{At: t0.Add(time.Second), Text: "b-mid", ServiceID: b.String()},
		}},
	}}
	got, err := logs.SearchParts(context.Background(), jobs,
		[]logs.PartOn{{ServiceID: a, ServerID: s1}, {ServiceID: b, ServerID: s2}},
		proto.LogQuery{From: t0.Add(-time.Hour), To: t0.Add(time.Hour)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != 3 || got.Lines[0].Text != "a-new" || got.Lines[1].Text != "b-mid" || got.Lines[2].Text != "a-old" {
		t.Fatalf("merged = %+v", got.Lines)
	}
}

func TestSearchPartsNamesMissingServer(t *testing.T) {
	s1, s2 := uuid.New(), uuid.New()
	a, b := uuid.New(), uuid.New()
	t0 := time.Date(2026, 11, 25, 14, 0, 0, 0, time.UTC)
	jobs := &fakeJobs{
		offline: map[uuid.UUID]bool{s2: true},
		pages: map[string]proto.LogPage{
			a.String(): {Lines: []proto.LogLine{{At: t0, Text: "alive", ServiceID: a.String()}}},
			b.String(): {Lines: []proto.LogLine{{At: t0, Text: "gone", ServiceID: b.String()}}},
		},
	}
	got, err := logs.SearchParts(context.Background(), jobs,
		[]logs.PartOn{{ServiceID: a, ServerID: s1}, {ServiceID: b, ServerID: s2}},
		proto.LogQuery{From: t0.Add(-time.Hour), To: t0.Add(time.Hour)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != 1 || got.Lines[0].Text != "alive" {
		t.Fatalf("lines = %+v, want only alive", got.Lines)
	}
	if len(got.Missing) != 1 || got.Missing[0].ServerID != s2 {
		t.Fatalf("missing = %+v, want server %s", got.Missing, s2)
	}
}

func TestSearchPartsInParallel(t *testing.T) {
	s1, s2 := uuid.New(), uuid.New()
	a, b := uuid.New(), uuid.New()
	t0 := time.Now().UTC()
	jobs := &fakeJobs{
		delay: time.Second,
		pages: map[string]proto.LogPage{
			a.String(): {Lines: []proto.LogLine{{At: t0, Text: "a", ServiceID: a.String()}}},
			b.String(): {Lines: []proto.LogLine{{At: t0, Text: "b", ServiceID: b.String()}}},
		},
	}
	start := time.Now()
	got, err := logs.SearchParts(context.Background(), jobs,
		[]logs.PartOn{{ServiceID: a, ServerID: s1}, {ServiceID: b, ServerID: s2}},
		proto.LogQuery{From: t0.Add(-time.Hour), To: t0.Add(time.Hour)}, nil)
	elapsed := time.Since(start)
	if err != nil || len(got.Lines) != 2 {
		t.Fatalf("got = %+v err=%v", got, err)
	}
	if elapsed >= 1500*time.Millisecond {
		t.Fatalf("elapsed %v, want under 1.5s (parallel)", elapsed)
	}
}

func TestBucketsCoverRange(t *testing.T) {
	// Exercised through the helper in agent tests; here SearchParts sums
	// buckets from each part.
	s1 := uuid.New()
	a, b := uuid.New(), uuid.New()
	from := time.Date(2026, 11, 25, 13, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	mk := func(svc string, matches, errs int) proto.LogPage {
		buckets := make([]proto.LogBucket, 30)
		for i := range buckets {
			buckets[i].At = from.Add(time.Duration(i) * 2 * time.Minute)
		}
		buckets[0].Matches, buckets[0].Errors = matches, errs
		return proto.LogPage{
			Buckets: buckets,
			Counts:  []proto.LogCountByPart{{ServiceID: svc, Matches: matches, Errors: errs}},
		}
	}
	jobs := &fakeJobs{pages: map[string]proto.LogPage{
		a.String(): mk(a.String(), 3, 2),
		b.String(): mk(b.String(), 1, 0),
	}}
	q := proto.LogQuery{From: from, To: to, Buckets: 30}
	got, err := logs.SearchParts(context.Background(), jobs,
		[]logs.PartOn{{ServiceID: a, ServerID: s1}, {ServiceID: b, ServerID: s1}}, q, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Buckets) != 30 {
		t.Fatalf("buckets = %d, want 30", len(got.Buckets))
	}
	step := got.Buckets[1].At.Sub(got.Buckets[0].At)
	if step != 2*time.Minute {
		t.Fatalf("bucket step = %v, want 2m", step)
	}
	if got.Buckets[0].Matches != 4 || got.Buckets[0].Errors != 2 {
		t.Fatalf("first bucket = %+v, want matches 4 errors 2", got.Buckets[0])
	}
}

func TestCountsPerPart(t *testing.T) {
	s1, s2 := uuid.New(), uuid.New()
	a, b := uuid.New(), uuid.New()
	from := time.Date(2026, 11, 25, 13, 0, 0, 0, time.UTC)
	jobs := &fakeJobs{pages: map[string]proto.LogPage{
		a.String(): {Counts: []proto.LogCountByPart{{ServiceID: a.String(), Matches: 12, Errors: 12, Warnings: 0}}},
		b.String(): {Counts: []proto.LogCountByPart{{ServiceID: b.String(), Matches: 3, Errors: 0, Warnings: 3}}},
	}}
	got, err := logs.SearchParts(context.Background(), jobs,
		[]logs.PartOn{{ServiceID: a, ServerID: s1}, {ServiceID: b, ServerID: s2}},
		proto.LogQuery{From: from, To: from.Add(time.Hour), Buckets: 30}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Counts) != 2 {
		t.Fatalf("counts = %+v", got.Counts)
	}
	by := map[string]proto.LogCountByPart{}
	for _, c := range got.Counts {
		by[c.ServiceID] = c
	}
	if by[a.String()].Errors != 12 || by[b.String()].Warnings != 3 {
		t.Fatalf("by part = %+v", by)
	}
}

func TestSearchFillsLevelForHelpersWithoutOne(t *testing.T) {
	svc, server := uuid.New(), uuid.New()
	jobs := &fakeJobs{pages: map[string]proto.LogPage{svc.String(): {Lines: []proto.LogLine{
		{Text: "ready"}, {Text: "WARN slow"}, {Text: "ERROR boom", Level: "error"},
	}}}}
	page, err := logs.Search(context.Background(), jobs, server, proto.JobLogSearch, proto.LogQuery{ServiceID: svc.String()}, func(s string) string { return s })
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range page.Lines {
		got = append(got, l.Level)
	}
	if len(got) != 3 || got[0] != "info" || got[1] != "warn" || got[2] != "error" {
		t.Fatalf("levels = %v", got)
	}
}
