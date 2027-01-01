// Tests for the helper following a service's output.
package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestFollowLogs_SendsEachCopysLines(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 2)
	_ = r.Apply(context.Background(), desired(1, web))
	var mu sync.Mutex
	got := map[string]bool{}
	stop := r.FollowLogs(context.Background(), web.ID, func(ll proto.LogLines) error {
		mu.Lock()
		defer mu.Unlock()
		for _, l := range ll.Lines {
			got[l.Text] = true
		}
		return nil
	})
	defer stop()
	waitUntil(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return got["hello from "+proto.ContainerName(web, 1)] && got["hello from "+proto.ContainerName(web, 2)]
	})
}

// #2279: a copy that was still starting, or between two crashes, at the
// first look is followed once it runs.
func TestFollowLogs_FollowsACopyThatStartsLater(t *testing.T) {
	agent.SetFollowScan(t, 20*time.Millisecond)
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	_ = r.Apply(context.Background(), desired(1, web))
	name := proto.ContainerName(web, 1)
	state := func(s string) {
		f.mu.Lock()
		f.containers[name].State = s
		f.mu.Unlock()
	}
	state("restarting")
	got := make(chan string, 8)
	stop := r.FollowLogs(context.Background(), web.ID, func(ll proto.LogLines) error {
		for _, l := range ll.Lines {
			got <- l.Text
		}
		return nil
	})
	defer stop()
	time.Sleep(60 * time.Millisecond)
	state("running")
	select {
	case l := <-got:
		if l != "hello from "+name {
			t.Fatalf("line %q", l)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no line of a copy that started after the first look")
	}
}

// A service writing huge lines must not build a message the control server
// refuses (its read limit is 1 MiB), which would drop the whole connection (#113).
func TestFollowLogs_CutsLongLinesAndKeepsBatchesSmall(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	_ = r.Apply(context.Background(), desired(1, web))
	name := proto.ContainerName(web, 1)
	var said []string
	for range 60 {
		said = append(said, strings.Repeat("x", 200<<10))
	}
	said = append(said, "last")
	f.mu.Lock()
	f.said = map[string][]string{name: said}
	f.mu.Unlock()
	var mu sync.Mutex
	var got []proto.LogLine
	var biggest int
	stop := r.FollowLogs(context.Background(), web.ID, func(ll proto.LogLines) error {
		raw, _ := json.Marshal(ll)
		mu.Lock()
		defer mu.Unlock()
		biggest = max(biggest, len(raw))
		got = append(got, ll.Lines...)
		return nil
	})
	defer stop()
	waitUntil(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(got) == len(said)
	})
	mu.Lock()
	defer mu.Unlock()
	if biggest > proto.LogBatchMaxBytes {
		t.Fatalf("a batch encoded to %d bytes, limit %d", biggest, proto.LogBatchMaxBytes)
	}
	for _, l := range got[:60] {
		if len(l.Text) > proto.LogLineMax+len(proto.LineCutMark) || !strings.HasSuffix(l.Text, strings.TrimSpace(proto.LineCutMark)) {
			t.Fatalf("a long line arrived as %d bytes without the cut mark", len(l.Text))
		}
	}
	if got[60].Text != "last" {
		t.Fatalf("the short line arrived as %q", got[60].Text)
	}
}
