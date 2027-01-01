// Tests for live service output on the control server's side: the helper is
// asked only while someone watches, lines are masked, and newcomers get the
// recent lines first.
package fleet_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type logHelper struct {
	mu   sync.Mutex
	subs []string
}

func (h *logHelper) Send(_ context.Context, _ uuid.UUID, typ string, body any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch b := body.(type) {
	case proto.LogsSubscribe:
		h.subs = append(h.subs, "sub "+b.ServiceID)
	case proto.LogsUnsubscribe:
		h.subs = append(h.subs, "unsub "+b.ServiceID)
	}
	_ = typ
	return nil
}

func lines(server uuid.UUID, svc string, texts ...string) proto.Envelope {
	var ll []proto.LogLine
	for _, t := range texts {
		ll = append(ll, proto.LogLine{At: time.Now(), Stream: "stdout", Text: t, Container: "c1"})
	}
	raw, _ := json.Marshal(proto.LogLines{ServiceID: svc, Lines: ll})
	return proto.Envelope{V: proto.Version, Type: proto.TypeLogLines, Body: raw}
}

// #2296: a helper that comes back is asked again for what is watched on its
// server, and the lines it sends again are not shown twice.
func TestLogsStream_GoesOnWhenTheHelperComesBack(t *testing.T) {
	h := &logHelper{}
	logs := fleet.NewLogs(h)
	server := uuid.New()
	v := logs.Watch(context.Background(), server, "svc1", func(s string) string { return s })
	defer v.Stop()
	first := lines(server, "svc1", "one", "two")
	logs.Handle(context.Background(), server, first)
	logs.HelperBack(context.Background(), uuid.New()) // another server's helper
	logs.HelperBack(context.Background(), server)
	if len(h.subs) != 2 || h.subs[1] != "sub svc1" {
		t.Fatalf("the helper was asked %v, want again once it is back", h.subs)
	}
	logs.Handle(context.Background(), server, first)
	logs.Handle(context.Background(), server, lines(server, "svc1", "three"))
	var got []string
	for range 3 {
		select {
		case l := <-v.Lines:
			got = append(got, l.Text)
		case <-time.After(5 * time.Second):
			t.Fatalf("got %v, then nothing", got)
		}
	}
	if strings.Join(got, " ") != "one two three" {
		t.Fatalf("lines = %v", got)
	}
}

func TestLogsStream_UnsubscribesWhenLastViewerLeaves(t *testing.T) {
	h := &logHelper{}
	logs := fleet.NewLogs(h)
	server := uuid.New()
	mask := func(s string) string { return s }
	a := logs.Watch(context.Background(), server, "svc1", mask)
	b := logs.Watch(context.Background(), server, "svc1", mask)
	if len(h.subs) != 1 || h.subs[0] != "sub svc1" {
		t.Fatalf("the helper was asked %v, want once", h.subs)
	}
	a.Stop()
	if len(h.subs) != 1 {
		t.Fatalf("unsubscribed while someone still watches: %v", h.subs)
	}
	b.Stop()
	if len(h.subs) != 2 || h.subs[1] != "unsub svc1" {
		t.Fatalf("after the last viewer left: %v", h.subs)
	}
}

func TestLogsStream_MasksSecretsAndReplaysRecent(t *testing.T) {
	h := &logHelper{}
	logs := fleet.NewLogs(h)
	server := uuid.New()
	mask := func(s string) string { return strings.ReplaceAll(s, "hunter22", "••••") }
	first := logs.Watch(context.Background(), server, "svc1", mask)
	logs.Handle(context.Background(), server, lines(server, "svc1", "connecting with password hunter22", "ready"))
	got := <-first.Lines
	if got.Text != "connecting with password ••••" {
		t.Fatalf("line = %q", got.Text)
	}
	<-first.Lines
	// Someone opening the page later sees the recent lines first, masked too.
	late := logs.Watch(context.Background(), server, "svc1", mask)
	defer late.Stop()
	defer first.Stop()
	if l := <-late.Lines; l.Text != "connecting with password ••••" {
		t.Fatalf("replayed = %q", l.Text)
	}
	// Lines for a service of another server are ignored.
	logs.Handle(context.Background(), uuid.New(), lines(server, "svc1", "spoofed"))
	select {
	case l := <-first.Lines:
		t.Fatalf("a line from another server arrived: %q", l.Text)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestLogsStream_FillsInEachLinesLevel(t *testing.T) {
	logs := fleet.NewLogs(&logHelper{})
	server := uuid.New()
	v := logs.Watch(context.Background(), server, "svc1", func(s string) string { return s })
	defer v.Stop()
	logs.Handle(context.Background(), server, lines(server, "svc1", "ready", "WARN slow", `{"level":50,"msg":"x"}`))
	for _, want := range []string{"info", "warn", "error"} {
		if l := <-v.Lines; l.Level != want {
			t.Fatalf("%q has level %q, want %q", l.Text, l.Level, want)
		}
	}
}

func bigLines(server uuid.UUID, svc string, n, size int) proto.Envelope {
	texts := make([]string, n)
	for i := range texts {
		texts[i] = strings.Repeat("x", size)
	}
	return lines(server, svc, texts...)
}

// drain reads what a viewer has queued and returns the bytes of text.
func drain(v *fleet.Viewer) (n, bytes int) {
	for {
		select {
		case l := <-v.Lines:
			n++
			bytes += len(l.Text)
		case <-time.After(200 * time.Millisecond):
			return n, bytes
		}
	}
}

// A helper that predates the cut (or misbehaves) cannot make the control
// server hold megabyte lines (#113).
func TestLogsStream_CutsALongLine(t *testing.T) {
	logs := fleet.NewLogs(&logHelper{})
	server := uuid.New()
	v := logs.Watch(context.Background(), server, "svc1", func(s string) string { return s })
	defer v.Stop()
	logs.Handle(context.Background(), server, bigLines(server, "svc1", 1, 900<<10))
	l := <-v.Lines
	if len(l.Text) > proto.LogLineMax+len(proto.LineCutMark) || !strings.HasSuffix(l.Text, strings.TrimSpace(proto.LineCutMark)) {
		t.Fatalf("line arrived as %d bytes", len(l.Text))
	}
}

func TestLogsStream_RecentLinesAreLimitedByBytes(t *testing.T) {
	logs := fleet.NewLogs(&logHelper{})
	server := uuid.New()
	first := logs.Watch(context.Background(), server, "svc1", func(s string) string { return s })
	defer first.Stop()
	for range 10 {
		logs.Handle(context.Background(), server, bigLines(server, "svc1", 50, proto.LogLineMax))
	}
	late := logs.Watch(context.Background(), server, "svc1", func(s string) string { return s })
	defer late.Stop()
	n, b := drain(late)
	if n == 0 || b > fleet.RecentBytes {
		t.Fatalf("a new viewer was replayed %d lines, %d bytes; limit %d bytes", n, b, fleet.RecentBytes)
	}
}

func TestLogsStream_ASlowViewersQueueIsLimitedByBytes(t *testing.T) {
	logs := fleet.NewLogs(&logHelper{})
	server := uuid.New()
	v := logs.Watch(context.Background(), server, "svc1", func(s string) string { return s })
	defer v.Stop()
	for range 20 {
		logs.Handle(context.Background(), server, bigLines(server, "svc1", 50, proto.LogLineMax))
	}
	n, b := drain(v)
	if n == 0 || b > fleet.ViewerMaxBytes+proto.LogLineMax {
		t.Fatalf("a viewer that did not read had %d lines, %d bytes queued; limit %d", n, b, fleet.ViewerMaxBytes)
	}
}
