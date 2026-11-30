// #1138: a tunnel's place is freed when the helper connection that carried
// it ends, not after the idle timer: the helper's side closed with it.
package fleet_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
)

// connHelper is an echo helper whose connection started at since (zero:
// not connected).
type connHelper struct {
	*echoHelper
	since time.Time
}

func (h *connHelper) ConnectedSince(uuid.UUID) (time.Time, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.since, !h.since.IsZero()
}

func TestTunnels_AConnectionThatEndedFreesItsPlaces(t *testing.T) {
	h := &connHelper{echoHelper: &echoHelper{}}
	tun := fleet.NewTunnels(h)
	h.t = tun
	server := uuid.New()
	var open []*fleet.Stream
	for range fleet.TunnelsPerPerson {
		s, err := tun.Open(context.Background(), server, "db", 5432, "kingsley")
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, s)
	}
	other, err := tun.Open(context.Background(), uuid.New(), "db", 5432, "dana")
	if err != nil {
		t.Fatal(err)
	}
	tun.ServerGone(server) // the helper's connection dropped; it is not back yet
	for i, s := range open {
		select {
		case <-s.Done():
		case <-time.After(time.Second):
			t.Fatalf("tunnel %d still open after its connection ended", i+1)
		}
		if s.Reason() == "" {
			t.Errorf("tunnel %d ended without a reason", i+1)
		}
	}
	if n := tun.Count("kingsley"); n != 0 {
		t.Fatalf("%d places still held", n)
	}
	select {
	case <-other.Done():
		t.Fatal("a tunnel on another server was closed")
	default:
	}
}

func TestTunnels_AReconnectKeepsTunnelsOpenedOnTheNewConnection(t *testing.T) {
	h := &connHelper{echoHelper: &echoHelper{}}
	tun := fleet.NewTunnels(h)
	h.t = tun
	server := uuid.New()
	before, _ := tun.Open(context.Background(), server, "db", 5432, "kingsley")
	time.Sleep(10 * time.Millisecond)
	h.mu.Lock()
	h.since = time.Now() // the helper reconnected
	h.mu.Unlock()
	time.Sleep(10 * time.Millisecond)
	after, _ := tun.Open(context.Background(), server, "db", 5432, "kingsley")
	tun.ServerGone(server) // the old connection's end arrives late
	select {
	case <-before.Done():
	case <-time.After(time.Second):
		t.Fatal("a tunnel on the old connection stayed open")
	}
	select {
	case <-after.Done():
		t.Fatal("a tunnel on the new connection was closed")
	default:
	}
	if n := tun.Count("kingsley"); n != 1 {
		t.Errorf("%d places held, want the one on the new connection", n)
	}
}
