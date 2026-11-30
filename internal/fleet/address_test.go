// #1082: a server that connects from a new address says so, so the DNS
// records made for it can follow; its first address is not a change.
package fleet_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
)

func TestNewAddressIsReported(t *testing.T) {
	var mu sync.Mutex
	var moved []uuid.UUID
	e := newHubEnvWith(t, func(d *fleet.Deps) {
		d.OnAddress = func(id uuid.UUID) {
			mu.Lock()
			moved = append(moved, id)
			mu.Unlock()
		}
	})
	id, cert := e.newServer(t, "edge-01")
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(moved)
	}
	ip := func() string {
		var s *string
		_ = e.pool.QueryRow(context.Background(), `select public_ip from servers where id = $1`, id).Scan(&s)
		if s == nil {
			return ""
		}
		return *s
	}

	// First connection: the address is learned, not changed.
	c := e.dial(t, cert)
	eventually(t, "the address is saved", func() bool { return ip() == "127.0.0.1" })
	if n := count(); n != 0 {
		t.Fatalf("a first address was reported as a change %d times", n)
	}
	_ = c.CloseNow()

	// The same address again: nothing to move.
	c = e.dial(t, cert)
	_ = c.CloseNow()

	// The server had another address before: connecting now is a change.
	if _, err := e.pool.Exec(context.Background(), `update servers set public_ip = '198.51.100.9' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	e.dial(t, cert)
	eventually(t, "the new address is saved", func() bool { return ip() == "127.0.0.1" })
	eventually(t, "the change is reported", func() bool { return count() == 1 })
	mu.Lock()
	defer mu.Unlock()
	if moved[0] != id {
		t.Errorf("reported %v, want %v", moved[0], id)
	}
}
