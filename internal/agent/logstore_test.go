// Tests for the service output each helper keeps on its server: one gzip
// file per service per day, a daily cap, 14 days, and per-minute counts.
package agent

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// readDay returns the texts stored for a service on day (YYYY-MM-DD).
func readDay(t *testing.T, root, service, day string) []string {
	t.Helper()
	f, err := os.Open(filepath.Join(root, service, day+".log.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	sc := bufio.NewScanner(zr)
	for sc.Scan() {
		var l struct{ X string }
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			t.Fatalf("line %q: %v", sc.Text(), err)
		}
		out = append(out, l.X)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func line(at time.Time, text string) proto.LogLine {
	return proto.LogLine{At: at, Stream: "stdout", Text: text, Container: "ss-a-b-1"}
}

func TestLogStoreWritesDayFiles(t *testing.T) {
	s := &LogStore{Root: t.TempDir()}
	d1 := time.Date(2026, 11, 17, 23, 59, 0, 0, time.UTC)
	_ = s.Write("svc", line(d1, "late"))
	_ = s.Flush()
	_ = s.Write("svc", line(d1.Add(2*time.Minute), "early"))
	_ = s.Write("svc", line(d1.Add(3*time.Minute), "second"))
	_ = s.Flush()
	if got := readDay(t, s.Root, "svc", "2026-11-17"); strings.Join(got, ",") != "late" {
		t.Fatalf("day 1 = %v", got)
	}
	if got := readDay(t, s.Root, "svc", "2026-11-18"); strings.Join(got, ",") != "early,second" {
		t.Fatalf("day 2 = %v", got)
	}
}

func TestLogStoreDailyCap(t *testing.T) {
	s := &LogStore{Root: t.TempDir(), DailyCap: 100}
	day := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	for i := range 10 {
		_ = s.Write("svc", line(day.Add(time.Duration(i)*time.Second), strings.Repeat("x", 30)))
	}
	_ = s.Write("svc", line(day.Add(24*time.Hour), "next day"))
	_ = s.Flush()
	got := readDay(t, s.Root, "svc", "2026-11-18")
	if len(got) != 4 || !strings.Contains(got[3], "stopped keeping") {
		t.Fatalf("capped day = %d lines %v, want 3 lines then one notice", len(got), got)
	}
	if next := readDay(t, s.Root, "svc", "2026-11-19"); len(next) != 1 || next[0] != "next day" {
		t.Fatalf("next day = %v", next)
	}
}

func TestLogStorePrune14Days(t *testing.T) {
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	s := &LogStore{Root: t.TempDir(), Now: func() time.Time { return now }}
	_ = s.Write("svc", line(now.AddDate(0, 0, -15), "old"))
	_ = s.Write("svc", line(now.AddDate(0, 0, -13), "kept"))
	_ = s.Flush()
	s.Prune(14 * 24 * time.Hour)
	if _, err := os.Stat(filepath.Join(s.Root, "svc", now.AddDate(0, 0, -15).Format(time.DateOnly)+".log.gz")); !os.IsNotExist(err) {
		t.Fatalf("15-day-old file still there: %v", err)
	}
	if got := readDay(t, s.Root, "svc", now.AddDate(0, 0, -13).Format(time.DateOnly)); len(got) != 1 {
		t.Fatalf("13-day-old file = %v", got)
	}
}

func TestCountsPerMinute(t *testing.T) {
	s := &LogStore{Root: t.TempDir()}
	m := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	_ = s.Write("svc", line(m.Add(5*time.Second), "ERROR one"))
	_ = s.Write("svc", line(m.Add(10*time.Second), "ERROR two"))
	_ = s.Write("svc", line(m.Add(20*time.Second), "WARN three"))
	_ = s.Write("svc", line(m.Add(30*time.Second), "fine"))
	_ = s.Write("svc", line(m.Add(70*time.Second), "ERROR next minute"))
	got := s.Counts()
	if len(got) != 2 || got[0].Minute != m || got[0].Errors != 2 || got[0].Warns != 1 || got[1].Errors != 1 {
		t.Fatalf("counts = %+v", got)
	}
	if again := s.Counts(); len(again) != 0 {
		t.Fatalf("counts taken twice: %+v", again)
	}
}

// logDocker is a fake Docker whose copies have fixed output, honouring since.
type logDocker struct {
	*fakeDockerLite
	mu    sync.Mutex
	lines []proto.LogLine
}

type fakeDockerLite struct{ Driver }

func (d *logDocker) List(context.Context, string) ([]proto.ContainerState, error) {
	return []proto.ContainerState{{Name: "ss-a-b-1", ServiceID: "svc", State: "running"}}, nil
}

func (d *logDocker) Logs(ctx context.Context, _ string, since time.Time, _ bool) (<-chan proto.LogLine, error) {
	d.mu.Lock()
	var send []proto.LogLine
	for _, l := range d.lines {
		if !l.At.Before(since) {
			send = append(send, l)
		}
	}
	d.mu.Unlock()
	ch := make(chan proto.LogLine, len(send))
	for _, l := range send {
		ch <- l
	}
	go func() { <-ctx.Done(); close(ch) }()
	return ch, nil
}

func TestFollowerResumesWithoutDuplicates(t *testing.T) {
	root := t.TempDir()
	base := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	d := &logDocker{fakeDockerLite: &fakeDockerLite{}}
	for i := range 3 {
		d.lines = append(d.lines, line(base.Add(time.Duration(i)*time.Second), "line "+string(rune('a'+i))))
	}
	run := func(want int) {
		s := &LogStore{Root: root}
		r := &Reconciler{Driver: d, Now: time.Now, Logf: func(string, ...any) {}}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { r.KeepLogs(ctx, s, time.Hour); close(done) }()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			_ = s.Flush()
			if _, err := os.Stat(filepath.Join(root, "svc", "2026-11-18.log.gz")); err == nil && len(readDay(t, root, "svc", "2026-11-18")) >= want {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		cancel()
		<-done
		_ = s.Flush()
	}
	run(3)
	d.mu.Lock()
	for i := 3; i < 5; i++ {
		d.lines = append(d.lines, line(base.Add(time.Duration(i)*time.Second), "line "+string(rune('a'+i))))
	}
	d.mu.Unlock()
	run(5)
	if got := readDay(t, root, "svc", "2026-11-18"); strings.Join(got, ",") != "line a,line b,line c,line d,line e" {
		t.Fatalf("stored = %v, want each line once", got)
	}
}
