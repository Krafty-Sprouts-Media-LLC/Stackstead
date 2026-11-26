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
