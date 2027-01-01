package logs_test

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logs"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// keptJobs answers a search as a helper does: the newest lines strictly
// below the cursor, 500 at most, with Next while older ones are left.
type keptJobs map[string][]proto.LogLine // newest first

func (k keptJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	all, from := k[j.Logs.ServiceID], 0
	if j.Logs.Cursor != "" {
		n, err := strconv.Atoi(j.Logs.Cursor)
		if err != nil {
			return proto.JobResult{}, fmt.Errorf("cursor %q", j.Logs.Cursor)
		}
		from = n + 1
	}
	to := min(from+500, len(all))
	p := &proto.LogPage{Lines: append([]proto.LogLine{}, all[from:to]...)}
	if to < len(all) {
		p.Next = strconv.Itoa(to - 1)
	}
	return proto.JobResult{ID: j.ID, OK: true, Logs: p}, nil
}

// #2303: older lines, page by page, give every line of every part once,
// newest first.
func TestSearchPartsPagesGiveEachLineOnce(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	kept := func(part string, n int, newest time.Time, every time.Duration) (out []proto.LogLine) {
		for i := range n {
			out = append(out, proto.LogLine{At: newest.Add(-time.Duration(i) * every), Text: part + strconv.Itoa(i), Cursor: strconv.Itoa(i)})
		}
		return out
	}
	for name, c := range map[string][3][]proto.LogLine{
		"one part has far more":    {kept("a", 600, t0, time.Second), kept("b", 10, t0.Add(time.Hour), time.Second)},
		"side by side":             {kept("a", 300, t0, 2*time.Second), kept("b", 300, t0.Add(time.Second), 2*time.Second)},
		"one is all older":         {kept("a", 700, t0, time.Second), kept("b", 700, t0.Add(-24*time.Hour), time.Second)},
		"a part with no line":      {kept("a", 1200, t0, time.Second), nil},
		"everything on one page":   {kept("a", 20, t0, time.Second), kept("b", 20, t0, time.Second)},
		"exactly one page's worth": {kept("a", 250, t0, time.Second), kept("b", 250, t0, time.Second)},
	} {
		t.Run(name, func(t *testing.T) {
			jobs, server := keptJobs{}, uuid.New()
			var parts []logs.PartOn
			want := 0
			for _, l := range c {
				id := uuid.New()
				jobs[id.String()] = l
				parts = append(parts, logs.PartOn{ServiceID: id, ServerID: server})
				want += len(l)
			}
			seen := map[string]bool{}
			var last time.Time
			q := proto.LogQuery{}
			for page := 0; ; page++ {
				got, err := logs.SearchParts(context.Background(), jobs, parts, q, nil)
				if err != nil {
					t.Fatal(err)
				}
				for _, l := range got.Lines {
					if seen[l.Text] {
						t.Fatalf("page %d gives %s again", page, l.Text)
					}
					if !last.IsZero() && l.At.After(last) {
						t.Fatalf("page %d: %s is newer than the line before it", page, l.Text)
					}
					seen[l.Text], last = true, l.At
				}
				if got.Next == "" {
					break
				}
				if page > 10 {
					t.Fatal("it never ends")
				}
				q.Cursor = got.Next
			}
			if len(seen) != want {
				t.Fatalf("%d of %d lines were given", len(seen), want)
			}
		})
	}
}
