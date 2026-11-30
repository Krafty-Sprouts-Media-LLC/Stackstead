// Tests for the helper following a service's output.
package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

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
