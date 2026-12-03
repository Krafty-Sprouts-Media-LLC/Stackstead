// Tests for the helper's log search jobs (the search itself is tested in
// internal/logkeep).
package agent

import (
	"context"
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
