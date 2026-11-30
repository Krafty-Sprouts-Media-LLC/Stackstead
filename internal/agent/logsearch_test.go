// Tests for searching kept output: literal text only, a time range always,
// pages of at most 500 lines newest first, a time limit, and the lines
// around one line.
package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var searchDay = time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)

// filled returns a store holding texts for service "svc", one a second from searchDay.
func filled(t *testing.T, texts ...string) *LogStore {
	t.Helper()
	s := &LogStore{Root: t.TempDir()}
	for i, x := range texts {
		if err := s.Write("svc", line(searchDay.Add(time.Duration(i)*time.Second), x)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	return s
}

func query(text string) proto.LogQuery {
	return proto.LogQuery{ServiceID: "svc", From: searchDay.Add(-time.Hour), To: searchDay.Add(time.Hour), Text: text}
}

func texts(p proto.LogPage) []string {
	var out []string
	for _, l := range p.Lines {
		out = append(out, l.Text)
	}
	return out
}

func TestSearchTextIsLiteral(t *testing.T) {
	s := filled(t, "plain line", "a .* b", "ran $(x) here", "'; rm -rf /", "another plain")
	for _, q := range []string{".*", "$(x)", "'; rm -rf /"} {
		p, err := s.Search(context.Background(), query(q))
		if err != nil {
			t.Fatal(err)
		}
		if got := texts(p); len(got) != 1 || !strings.Contains(got[0], q) {
			t.Fatalf("search %q = %v, want only the line holding that exact text", q, got)
		}
	}
}

func TestSearchNeedsRange(t *testing.T) {
	s := filled(t, "x")
	if _, err := s.Search(context.Background(), proto.LogQuery{ServiceID: "svc", Text: "x"}); err == nil {
		t.Fatal("search without a time range was accepted")
	}
	q := query("x")
	q.From, q.To = q.To, q.From
	if _, err := s.Search(context.Background(), q); err == nil {
		t.Fatal("search with the range backwards was accepted")
	}
}

func TestSearchPagesAt500(t *testing.T) {
	var lines []string
	for i := range 1200 {
		lines = append(lines, fmt.Sprintf("line %04d", i))
	}
	s := filled(t, lines...)
	q := query("line")
	q.Limit = 10000
	p, err := s.Search(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Lines) != 500 || p.Lines[0].Text != "line 1199" || p.Next == "" {
		t.Fatalf("first page = %d lines starting %q, next %q; want 500 newest first", len(p.Lines), p.Lines[0].Text, p.Next)
	}
	q.Cursor = p.Next
	p2, _ := s.Search(context.Background(), q)
	if len(p2.Lines) != 500 || p2.Lines[0].Text != "line 0699" {
		t.Fatalf("second page = %d lines starting %q", len(p2.Lines), p2.Lines[0].Text)
	}
	q.Cursor = p2.Next
	p3, _ := s.Search(context.Background(), q)
	if len(p3.Lines) != 200 || p3.Lines[199].Text != "line 0000" || p3.Next != "" {
		t.Fatalf("last page = %d lines, next %q", len(p3.Lines), p3.Next)
	}
}

func TestSearchFiltersLevelAndRange(t *testing.T) {
	s := filled(t, "ERROR one", "fine", "ERROR two", "WARN three")
	q := query("")
	q.Level = "error"
	p, _ := s.Search(context.Background(), q)
	if got := texts(p); strings.Join(got, ",") != "ERROR two,ERROR one" || p.Lines[0].Level != "error" {
		t.Fatalf("errors = %v", got)
	}
	q = query("")
	q.From, q.To = searchDay.Add(time.Second), searchDay.Add(3*time.Second)
	if got := texts(mustPage(s.Search(context.Background(), q))); strings.Join(got, ",") != "ERROR two,fine" {
		t.Fatalf("range = %v", got)
	}
}

func TestSearchGivesEveryLineALevelAndFiltersByMinimum(t *testing.T) {
	s := filled(t, "listening", `level=debug msg="cache hit"`, "WARN slow", "ERROR boom")
	q := query("")
	p, _ := s.Search(context.Background(), q)
	var got []string
	for _, l := range p.Lines {
		got = append(got, l.Level)
	}
	if strings.Join(got, ",") != "error,warn,debug,info" {
		t.Fatalf("levels = %v, want every line to carry one", got)
	}
	q.MinLevel = "warn"
	if got := texts(mustPage(s.Search(context.Background(), q))); strings.Join(got, ",") != "ERROR boom,WARN slow" {
		t.Fatalf("min warn = %v", got)
	}
	q = query("")
	q.Level = "debug"
	if got := texts(mustPage(s.Search(context.Background(), q))); len(got) != 1 {
		t.Fatalf("level debug = %v", got)
	}
}

func mustPage(p proto.LogPage, err error) proto.LogPage {
	if err != nil {
		panic(err)
	}
	return p
}

func TestSearchStopsAfter10Seconds(t *testing.T) {
	s := &LogStore{Root: t.TempDir()}
	for d := range 3 {
		_ = s.Write("svc", line(searchDay.AddDate(0, 0, -d), fmt.Sprintf("day %d", d)))
	}
	_ = s.Flush()
	// A clock the test moves itself, so the budget is spent exactly when the
	// second day starts being read, however slow or busy the machine is (#324).
	s.SearchTimeout = time.Second
	fake := time.Now()
	s.clock = func() time.Time { return fake }
	read := 0
	s.onLine = func() {
		read++
		if read > 1 {
			fake = fake.Add(time.Minute) // the second day reads slowly
		}
	}
	q := query("day")
	q.From = searchDay.AddDate(0, 0, -5)
	p, err := s.Search(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Partial || !p.ReadUntil.Equal(searchDay.Truncate(24*time.Hour)) || strings.Join(texts(p), ",") != "day 0" {
		t.Fatalf("page = %+v, want partial with the newest day searched", p)
	}
}

func TestAround50EachSide(t *testing.T) {
	var lines []string
	for i := range 200 {
		lines = append(lines, fmt.Sprintf("line %03d", i))
	}
	s := filled(t, lines...)
	q := query("line 100")
	p, _ := s.Search(context.Background(), q)
	if len(p.Lines) != 1 || p.Lines[0].Cursor == "" {
		t.Fatalf("search = %+v", p)
	}
	a, err := s.Around(context.Background(), "svc", p.Lines[0].Cursor)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Lines) != 101 || a.Lines[0].Text != "line 050" || a.Lines[50].Text != "line 100" || a.Lines[100].Text != "line 150" {
		t.Fatalf("around = %d lines from %q", len(a.Lines), a.Lines[0].Text)
	}
}

func TestBucketsCoverRange(t *testing.T) {
	from := searchDay
	to := from.Add(time.Hour)
	s := &LogStore{Root: t.TempDir()}
	// Lines at 0s (error), 30s (plain), 2m+1s (error) → buckets 0 and 1.
	for _, l := range []struct {
		at   time.Duration
		text string
	}{
		{0, "ERROR start"},
		{30 * time.Second, "ok"},
		{2*time.Minute + time.Second, "ERROR later"},
	} {
		if err := s.Write("svc", line(from.Add(l.at), l.text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	q := proto.LogQuery{ServiceID: "svc", From: from, To: to, Buckets: 30}
	p, err := s.Search(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Buckets) != 30 {
		t.Fatalf("buckets = %d, want 30", len(p.Buckets))
	}
	if step := p.Buckets[1].At.Sub(p.Buckets[0].At); step != 2*time.Minute {
		t.Fatalf("step = %v, want 2m", step)
	}
	if p.Buckets[0].Matches != 2 || p.Buckets[0].Errors != 1 {
		t.Fatalf("bucket0 = %+v, want matches 2 errors 1", p.Buckets[0])
	}
	if p.Buckets[1].Matches != 1 || p.Buckets[1].Errors != 1 {
		t.Fatalf("bucket1 = %+v, want matches 1 errors 1", p.Buckets[1])
	}
	if len(p.Counts) != 1 || p.Counts[0].Matches != 3 || p.Counts[0].Errors != 2 {
		t.Fatalf("counts = %+v", p.Counts)
	}
}

func TestCountPartsWithoutBuckets(t *testing.T) {
	from := searchDay
	s := filled(t, "ERROR timeout", "ok", "timeout again")
	p, err := s.Search(context.Background(), proto.LogQuery{
		ServiceID: "svc", From: from.Add(-time.Hour), To: from.Add(time.Hour),
		Text: "timeout", CountParts: true, Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Buckets) != 0 {
		t.Fatalf("buckets = %d, want none", len(p.Buckets))
	}
	if len(p.Counts) != 1 || p.Counts[0].Matches != 2 || p.Counts[0].NewestAt.IsZero() {
		t.Fatalf("counts = %+v", p.Counts)
	}
}

func TestLogSearchJob(t *testing.T) {
	s := filled(t, "one", "two")
	r := &Reconciler{Logs: s, Now: time.Now, Logf: func(string, ...any) {}}
	q := query("two")
	res := r.RunJob(context.Background(), proto.Job{ID: "j", Kind: proto.JobLogSearch, Logs: &q})
	if !res.OK || res.Logs == nil || len(res.Logs.Lines) != 1 || res.Logs.Lines[0].Text != "two" {
		t.Fatalf("search job = %+v", res)
	}
	around := proto.LogQuery{ServiceID: "svc", Around: res.Logs.Lines[0].Cursor}
	res = r.RunJob(context.Background(), proto.Job{ID: "k", Kind: proto.JobLogAround, Logs: &around})
	if !res.OK || len(res.Logs.Lines) != 2 {
		t.Fatalf("around job = %+v", res)
	}
	if res := (&Reconciler{}).RunJob(context.Background(), proto.Job{ID: "l", Kind: proto.JobLogSearch, Logs: &q}); res.OK {
		t.Fatal("a helper keeping no output answered a search")
	}
}

// #1124: a page of long lines must fit the control server's 1 MiB read limit
// (JSON grows control characters sixfold); the next page carries on where it
// stopped, so no line is skipped.
func TestSearchPageFitsTheReadLimit(t *testing.T) {
	var lines []string
	for i := range 600 {
		lines = append(lines, fmt.Sprintf("%04d %s", i, strings.Repeat("\x01", proto.LogLineMax-8)))
	}
	s := filled(t, lines...)
	q := query("")
	seen := map[string]bool{}
	for pages := 0; ; pages++ {
		p, err := s.Search(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := proto.Encode(proto.TypeJobResult, proto.JobResult{Logs: &p})
		if len(b) >= 1<<20 {
			t.Fatalf("a page of %d lines is %d bytes, over the 1 MiB read limit", len(p.Lines), len(b))
		}
		for _, l := range p.Lines {
			seen[l.Text[:4]] = true
		}
		if p.Next == "" || pages > 200 {
			break
		}
		q.Cursor = p.Next
	}
	if len(seen) != 600 {
		t.Fatalf("paged through %d of 600 lines", len(seen))
	}
}

// #1153 review: "lines around" a line near the end of its day still holds
// that line when long lines must be dropped to fit.
func TestAroundKeepsTheLineAskedFor(t *testing.T) {
	var lines []string
	for i := range 80 {
		lines = append(lines, fmt.Sprintf("%04d %s", i, strings.Repeat("\x01", proto.LogLineMax-8)))
	}
	s := filled(t, lines...)
	p, err := s.Search(context.Background(), query(""))
	if err != nil || len(p.Lines) == 0 {
		t.Fatal(err)
	}
	newest := p.Lines[0] // "0079"
	a, err := s.Around(context.Background(), "svc", newest.Cursor)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range a.Lines {
		if l.Cursor == newest.Cursor {
			found = true
		}
	}
	if !found {
		t.Fatalf("the line asked for (%s) was dropped from %d lines around it", newest.Text[:4], len(a.Lines))
	}
}
