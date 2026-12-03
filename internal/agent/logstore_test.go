// Tests for following each copy's output into the kept store (the store's
// own tests are internal/logkeep's).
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
