// Tests for the helper's connection handling (#47): the offline sample
// buffer never drops an unsent sample, and a control server that stops
// answering pings is noticed.
package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func sample(n int) proto.Metrics { return proto.Metrics{CPUPct: float64(n)} }

// A full buffer drops its oldest sample to take a new one. When that oldest
// one is the sample being sent, taking it out after sending must not take
// the next, unsent one with it.
func TestRing_PushWhileSendingKeepsTheUnsentSample(t *testing.T) {
	r := &ring{}
	for i := range BufferSize {
		r.push(sample(i))
	}
	m, id, ok := r.peek()
	if !ok || m.CPUPct != 0 {
		t.Fatalf("peek = %v %v", m.CPUPct, ok)
	}
	r.push(sample(BufferSize)) // full: sample 0, being sent, is dropped
	r.pop(id)                  // sample 0 was sent
	next, _, _ := r.peek()
	if next.CPUPct != 1 {
		t.Fatalf("after sending sample 0 the next is %v, want 1 (it was never sent)", next.CPUPct)
	}
	n := 0
	for {
		_, id, ok := r.peek()
		if !ok {
			break
		}
		r.pop(id)
		n++
	}
	if n != BufferSize {
		t.Fatalf("%d samples left to send, want %d", n, BufferSize)
	}
}

// A control server whose connection is half open never answers a ping;
// the helper must notice and reconnect rather than write into the void.
func TestKeepAlive_NoticesAControlServerThatStopsAnswering(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		<-r.Context().Done() // never reads, so never answers a ping
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws.CloseNow() }()
	go func() { _, _, _ = ws.Read(ctx) }() // the helper's read loop
	dead := keepAlive(ctx, ws, 50*time.Millisecond, 100*time.Millisecond, proto.NewLiveness())
	select {
	case err := <-dead:
		if err == nil {
			t.Fatal("reported without a reason")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a control server that answers no ping was not noticed")
	}
}

func TestKeepAlive_QuietWhileTheControlServerAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		_, _, _ = c.Read(r.Context()) // reading answers pings
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws.CloseNow() }()
	go func() { _, _, _ = ws.Read(ctx) }()
	dead := keepAlive(ctx, ws, 50*time.Millisecond, 500*time.Millisecond, proto.NewLiveness())
	select {
	case err := <-dead:
		t.Fatalf("a control server that answers was reported dead: %v", err)
	case <-time.After(600 * time.Millisecond):
	}
}

// #1136: a control server that is busy (its read loop does not read, so no
// ping is answered) but still sends is not dropped; neither is a helper whose
// own read loop is busy.
func TestKeepAlive_BusyButAliveIsKept(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for { // never reads, but says it is alive, as the control server's keep-alive does
			if c.Write(r.Context(), websocket.MessageText, []byte(`{"type":"alive"}`)) != nil {
				return
			}
			time.Sleep(40 * time.Millisecond)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws.CloseNow() }()
	live := proto.NewLiveness()
	go func() {
		for {
			live.Waiting()
			if _, _, err := ws.Read(ctx); err != nil {
				return
			}
			live.Got()
		}
	}()
	dead := keepAlive(ctx, ws, 50*time.Millisecond, 100*time.Millisecond, live)
	select {
	case err := <-dead:
		t.Fatalf("a busy control server that still sends was dropped: %v", err)
	case <-time.After(700 * time.Millisecond):
	}

	// The helper's own read loop is busy (handling a frame): never the other side's fault.
	busy := proto.NewLiveness()
	busy.Got()
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		<-r.Context().Done()
	}))
	defer silent.Close()
	ws2, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(silent.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws2.CloseNow() }()
	dead2 := keepAlive(ctx, ws2, 50*time.Millisecond, 100*time.Millisecond, busy)
	select {
	case err := <-dead2:
		t.Fatalf("dropped while its own read loop was busy: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
}
