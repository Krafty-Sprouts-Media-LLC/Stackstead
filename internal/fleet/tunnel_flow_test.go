// #100: a tunnel whose computer stops reading never holds up the helper's
// connection; flow control slows that one stream down instead.
package fleet_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// quietHelper records what the control server sends and answers nothing.
type quietHelper struct{ echoHelper }

func (h *quietHelper) SendFrame(context.Context, uuid.UUID, uint32, []byte) error { return nil }

func ack(t *testing.T, id uint32, n int) proto.Envelope {
	t.Helper()
	b, err := json.Marshal(proto.TunnelAck{StreamID: id, Bytes: n})
	if err != nil {
		t.Fatal(err)
	}
	return proto.Envelope{Type: proto.TypeTunnelAck, Body: b}
}

func TestTunnel_FrameNeverWaitsOnASlowComputer(t *testing.T) {
	h := &quietHelper{}
	tun := fleet.NewTunnels(h)
	server := uuid.New()
	s, err := tun.Open(context.Background(), server, "db1", 5432, "dev@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if h.opened[0].Window != proto.TunnelWindow {
		t.Fatalf("open asks for window %d", h.opened[0].Window)
	}
	// The computer reads nothing. A helper that ignores the window floods
	// the stream: every Frame must return at once (the hub's read loop goes
	// on), and the stream ends instead of growing without bound.
	frame := make([]byte, 32<<10)
	start := time.Now()
	for i := 0; i < 400; i++ { // 12.5 MiB, over the queue limit
		tun.Frame(server, 1, frame)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Frame waited %v for a computer that is not reading", d)
	}
	select {
	case <-s.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("an overflowing stream was not ended")
	}
	if !strings.Contains(s.Reason(), "not reading fast enough") {
		t.Fatalf("reason %q", s.Reason())
	}
}

func TestTunnel_QueuedBytesAreReadAfterTheHelperEnds(t *testing.T) {
	h := &quietHelper{}
	tun := fleet.NewTunnels(h)
	server := uuid.New()
	s, _ := tun.Open(context.Background(), server, "db1", 5432, "dev@example.com")
	tun.Frame(server, 1, []byte("last rows"))
	b, _ := json.Marshal(proto.TunnelClose{StreamID: 1})
	tun.Handle(context.Background(), server, proto.Envelope{Type: proto.TypeTunnelClose, Body: b})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if p, err := s.Recv(ctx); err != nil || string(p) != "last rows" {
		t.Fatalf("the bytes before the end were lost: %q %v", p, err)
	}
}

func TestTunnel_ComputerToDatabaseKeepsToTheWindow(t *testing.T) {
	h := &quietHelper{}
	tun := fleet.NewTunnels(h)
	server := uuid.New()
	s, _ := tun.Open(context.Background(), server, "db1", 5432, "dev@example.com")
	defer s.Close("done")
	ctx := context.Background()
	// Before the helper says it keeps to the window, sending never waits
	// (an older helper sends no acknowledgements).
	if err := s.Send(ctx, make([]byte, proto.TunnelWindow)); err != nil {
		t.Fatal(err)
	}
	tun.Handle(ctx, server, ack(t, 1, 0)) // the helper keeps to the window
	sent := make(chan error, 1)
	go func() { sent <- s.Send(ctx, []byte("more")) }()
	select {
	case err := <-sent:
		t.Fatalf("Send went past a full window: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	tun.Handle(ctx, server, ack(t, 1, proto.TunnelAckEvery))
	select {
	case err := <-sent:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("an acknowledgement did not let the next bytes go")
	}
}

func TestTunnel_AcknowledgesWhatTheComputerRead(t *testing.T) {
	h := &quietHelper{}
	tun := fleet.NewTunnels(h)
	server := uuid.New()
	s, _ := tun.Open(context.Background(), server, "db1", 5432, "dev@example.com")
	defer s.Close("done")
	ctx := context.Background()
	tun.Handle(ctx, server, ack(t, 1, 0))
	chunk := make([]byte, 64<<10)
	n := proto.TunnelAckEvery / len(chunk)
	for i := 0; i < n; i++ {
		tun.Frame(server, 1, chunk)
	}
	for i := 0; i < n; i++ {
		if _, err := s.Recv(ctx); err != nil {
			t.Fatal(err)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.acks) != 1 || h.acks[0].Bytes != proto.TunnelAckEvery || h.acks[0].StreamID != 1 {
		t.Fatalf("acks = %+v", h.acks)
	}
}

// #1079 review: each frame counts at least proto.MinFrameCost against the
// window, so tiny writes keep to it as well as large ones and the helper's
// queue (bounded by that cost) never overflows from a sender that keeps to it.
func TestTunnel_TinyFramesCountAgainstTheWindow(t *testing.T) {
	h := &quietHelper{}
	tun := fleet.NewTunnels(h)
	server := uuid.New()
	s, _ := tun.Open(context.Background(), server, "db1", 5432, "dev@example.com")
	defer s.Close("done")
	tun.Handle(context.Background(), server, ack(t, 1, 0))
	sent := make(chan int, 1)
	go func() {
		n := 0
		for s.Send(context.Background(), []byte{1}) == nil {
			n++
			select {
			case sent <- n:
			default:
				<-sent
				sent <- n
			}
		}
	}()
	time.Sleep(200 * time.Millisecond)
	if n := <-sent; n > proto.TunnelWindow/proto.MinFrameCost+1 {
		t.Fatalf("%d one-byte frames went with a window of %d", n, proto.TunnelWindow)
	}
}
