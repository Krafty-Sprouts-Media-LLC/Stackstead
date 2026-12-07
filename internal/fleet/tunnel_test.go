// Tests for database tunnels on the control server's side: bytes go both
// ways as frames, idle tunnels close, and the helper can end one.
package fleet_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// echoHelper answers every frame with the same bytes, like a database
// behind a helper that repeats what it gets.
type echoHelper struct {
	mu     sync.Mutex
	t      *fleet.Tunnels
	opened []proto.TunnelOpen
	closed []proto.TunnelClose
	acks   []proto.TunnelAck
}

func (h *echoHelper) Send(_ context.Context, _ uuid.UUID, typ string, body any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch typ {
	case proto.TypeTunnelOpen:
		h.opened = append(h.opened, body.(proto.TunnelOpen))
	case proto.TypeTunnelClose:
		h.closed = append(h.closed, body.(proto.TunnelClose))
	case proto.TypeTunnelAck:
		h.acks = append(h.acks, body.(proto.TunnelAck))
	}
	return nil
}

func (h *echoHelper) SendFrame(_ context.Context, server uuid.UUID, id uint32, p []byte) error {
	back := append([]byte(nil), p...)
	go h.t.Frame(server, id, back)
	return nil
}

func TestTunnel_BytesRoundTrip(t *testing.T) {
	h := &echoHelper{}
	tun := fleet.NewTunnels(h)
	h.t = tun
	ctx := context.Background()
	s, err := tun.Open(ctx, uuid.New(), "db1", 5432, "dev@example.com")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close("done")
	if len(h.opened) != 1 || h.opened[0].Port != 5432 || h.opened[0].ServiceID != "db1" {
		t.Fatalf("open messages = %+v", h.opened)
	}
	if err := s.Send(ctx, []byte("SELECT 1;")); err != nil {
		t.Fatal(err)
	}
	rctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	got, err := s.Recv(rctx)
	if err != nil || string(got) != "SELECT 1;" {
		t.Fatalf("Recv = %q %v", got, err)
	}
	if n := tun.Count("dev@example.com"); n != 1 {
		t.Fatalf("open tunnels for the person = %d", n)
	}
}

func TestTunnel_IdleClose(t *testing.T) {
	h := &echoHelper{}
	tun := fleet.NewTunnels(h)
	h.t = tun
	tun.Idle = 100 * time.Millisecond
	s, err := tun.Open(context.Background(), uuid.New(), "db1", 5432, "dev@example.com")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("an idle tunnel stayed open")
	}
	if !strings.Contains(s.Reason(), "without use") {
		t.Fatalf("reason = %q", s.Reason())
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.closed) != 1 {
		t.Fatalf("the helper was not told: %+v", h.closed)
	}
	if tun.Count("dev@example.com") != 0 {
		t.Fatal("a closed tunnel still counts")
	}
}

func TestTunnel_HelperCloses(t *testing.T) {
	h := &echoHelper{}
	tun := fleet.NewTunnels(h)
	h.t = tun
	server := uuid.New()
	s, _ := tun.Open(context.Background(), server, "db1", 5432, "dev@example.com")
	raw, _ := json.Marshal(proto.TunnelClose{StreamID: h.opened[0].StreamID, Reason: "the database refused the connection"})
	tun.Handle(context.Background(), server, proto.Envelope{V: proto.Version, Type: proto.TypeTunnelClose, Body: raw})
	select {
	case <-s.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the tunnel stayed open after the helper closed it")
	}
	if s.Reason() != "the database refused the connection" {
		t.Fatalf("reason = %q", s.Reason())
	}
}

// #102: the per-person limit is checked and the place reserved in one step,
// so many opens at once cannot all pass a separate count.
func TestTunnel_OpensAtOnceKeepThePerPersonLimit(t *testing.T) {
	h := &echoHelper{}
	tun := fleet.NewTunnels(h)
	h.t = tun
	var wg sync.WaitGroup
	var mu sync.Mutex
	opened, refused := 0, 0
	start := make(chan struct{})
	for range 10 {
		wg.Go(func() {
			<-start
			s, err := tun.Open(context.Background(), uuid.New(), "db1", 5432, "dev@example.com")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				opened++
				t.Cleanup(func() { s.Close("done") })
			case errors.Is(err, fleet.ErrTooManyTunnels):
				refused++
			default:
				t.Errorf("open: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()
	if opened != fleet.TunnelsPerPerson || refused != 10-fleet.TunnelsPerPerson {
		t.Fatalf("%d opened, %d refused; want %d and %d", opened, refused, fleet.TunnelsPerPerson, 10-fleet.TunnelsPerPerson)
	}
	if n := tun.Count("dev@example.com"); n != fleet.TunnelsPerPerson {
		t.Fatalf("count = %d", n)
	}
	// Another person is not affected.
	s, err := tun.Open(context.Background(), uuid.New(), "db1", 5432, "ops@example.com")
	if err != nil {
		t.Fatalf("another person's open: %v", err)
	}
	s.Close("done")
}

// #116: the tunnels open to a database are listed with who opened them and
// from where, and leave the list when they close.
func TestTunnel_OpenToListsADatabasesTunnels(t *testing.T) {
	h := &echoHelper{}
	tun := fleet.NewTunnels(h)
	h.t = tun
	ctx := context.Background()
	a, _ := tun.Open(ctx, uuid.New(), "db1", 5432, "u1")
	a.Describe("dev@example.com", "203.0.113.9")
	b, _ := tun.Open(ctx, uuid.New(), "db2", 5432, "u1")
	defer b.Close("done")
	got := tun.OpenTo("db1")
	if len(got) != 1 || got[0].By != "dev@example.com" || got[0].From != "203.0.113.9" || got[0].Owner != "u1" || got[0].OpenedAt.IsZero() {
		t.Fatalf("open to db1 = %+v", got)
	}
	a.Close("done")
	if got := tun.OpenTo("db1"); len(got) != 0 {
		t.Fatalf("a closed tunnel is listed: %+v", got)
	}
}
