// Tests for a control server that moves to its own domain (issue 882): helpers
// are told the new address, save it, keep the old one until the new one has
// worked, fall back and say so when it does not, and move back the same way.
package agent_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/google/uuid"
)

// moveTo makes the control server give out url as its helper address and tells
// the connected helpers. certHosts are names the helper port's certificate
// now also covers.
func (b *brain) moveTo(url string, certHosts ...string) {
	b.mu.Lock()
	b.moved = url
	b.extra = append(b.extra, certHosts...)
	b.mu.Unlock()
	b.hub.AnnounceAddress()
}

func (b *brain) coverHost(host string) {
	b.mu.Lock()
	b.extra = append(b.extra, host)
	b.mu.Unlock()
}

func (b *brain) port() string {
	_, p, _ := net.SplitHostPort(b.addr)
	return p
}

// runHelper joins and runs a helper, returning its state folder.
func runHelper(t *testing.T, b *brain) (id, dir string) {
	t.Helper()
	dir = t.TempDir()
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	st, _ := agent.LoadState(dir)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- agent.Run(ctx, agent.RunOptions{StateDir: dir, Collector: &fakeCollector{}, Backoff: fastBackoff})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Logf("run ended with: %v", err)
		}
	})
	return st.ServerID, dir
}

func stateIs(dir, connect, fallback string) bool {
	st, err := agent.LoadState(dir)
	return err == nil && st.ConnectURL == connect && st.FallbackConnectURL == fallback
}

func TestMove_HelperFollowsTheControlServerToItsDomainAndBack(t *testing.T) {
	b := newBrain(t) // certificate covers 127.0.0.1 only, at first
	id, dir := runHelper(t, b)
	oldWS := "wss://127.0.0.1:" + b.port() + "/connect"
	newWS := "wss://localhost:" + b.port() + "/connect"
	waitFor(t, "first rows", 3*time.Second, func() bool { return b.rows(id) >= 2 })

	// The control server moves: the certificate covers both, and helpers are told.
	b.moveTo("https://localhost:"+b.port(), "localhost")
	waitFor(t, "the helper to save the new address and connect through it", 10*time.Second, func() bool { return stateIs(dir, newWS, "") })
	before := b.rows(id)
	waitFor(t, "samples after the move", 5*time.Second, func() bool { return b.rows(id) > before+2 })
	if h, ok := b.hub.Hello(uuid.MustParse(id)); !ok || h.Link != nil {
		t.Fatalf("hello after the move = %+v, %v; want connected, with no fallback note", h.Link, ok)
	}

	// The control server knows which name this helper connected to, so an
	// update is sent through it.
	waitFor(t, "the control server to see the name the helper connected to", 5*time.Second, func() bool {
		for _, h := range b.hub.Helpers() {
			if h.ID.String() == id && h.Host == "localhost" {
				return true
			}
		}
		return false
	})

	// And back to the first address.
	b.moveTo(b.control)
	waitFor(t, "the helper to move back", 10*time.Second, func() bool { return stateIs(dir, oldWS, "") })
	before = b.rows(id)
	waitFor(t, "samples after moving back", 5*time.Second, func() bool { return b.rows(id) > before+2 })

	var n int
	_ = b.pool.QueryRow(context.Background(), `select count(*) from servers`).Scan(&n)
	if n != 1 || b.joins.Load() != 1 {
		t.Fatalf("%d servers, %d joins; moving must not add or re-join anything", n, b.joins.Load())
	}
}

func TestMove_FallsBackWhenTheNewAddressCannotBeReachedAndSaysSo(t *testing.T) {
	old := agent.RetryNewAddressEvery
	agent.RetryNewAddressEvery = 300 * time.Millisecond
	t.Cleanup(func() { agent.RetryNewAddressEvery = old })
	b := newBrain(t)
	id, dir := runHelper(t, b)
	oldWS := "wss://127.0.0.1:" + b.port() + "/connect"
	newWS := "wss://localhost:" + b.port() + "/connect"
	waitFor(t, "first rows", 3*time.Second, func() bool { return b.rows(id) >= 2 })

	// The new address answers, but its certificate does not cover the name yet.
	b.moveTo("https://localhost:" + b.port())
	waitFor(t, "the helper to save the new address and keep the old as its fallback", 10*time.Second, func() bool { return stateIs(dir, newWS, oldWS) })
	sid := uuid.MustParse(id)
	waitFor(t, "the control server to be told about the fallback", 10*time.Second, func() bool {
		h, ok := b.hub.Hello(sid)
		return ok && h.Link != nil && h.Link.Using == oldWS && h.Link.Wanted == newWS && h.Link.Why != ""
	})
	before := b.rows(id)
	waitFor(t, "samples while on the fallback", 5*time.Second, func() bool { return b.rows(id) > before+2 })

	// The certificate is fixed: the helper tries the new address again, it works,
	// the old one is forgotten and the note goes away.
	b.coverHost("localhost")
	waitFor(t, "the helper to connect on the new address", 10*time.Second, func() bool { return stateIs(dir, newWS, "") })
	waitFor(t, "the fallback note to go away", 5*time.Second, func() bool {
		h, ok := b.hub.Hello(sid)
		return ok && h.Link == nil
	})
}

func TestMove_AnUnchangedAddressChangesNothing(t *testing.T) {
	b := newBrain(t)
	id, dir := runHelper(t, b)
	before, _ := os.ReadFile(filepath.Join(dir, "state.json"))
	waitFor(t, "rows", 3*time.Second, func() bool { return b.rows(id) >= 3 })
	b.hub.AnnounceAddress() // same address as the helper has
	time.Sleep(300 * time.Millisecond)
	after, _ := os.ReadFile(filepath.Join(dir, "state.json"))
	if string(before) != string(after) {
		t.Fatalf("state changed though the address did not:\n%s\n%s", before, after)
	}
}

// uncoverHost stops the helper port's certificate covering host, as when a
// domain stops reaching the control server (issue 955).
func (b *brain) uncoverHost(host string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	keep := b.extra[:0]
	for _, h := range b.extra {
		if h != host {
			keep = append(keep, h)
		}
	}
	b.extra = keep
}

// Issue 955: after the move has worked, the domain stops reaching the control
// server. The helper still knows the address it joined through, reconnects
// there, and says it is on its last resort; the state keeps it for good.
func TestMove_ADomainThatStopsWorkingAfterTheMoveFallsBackToTheOldAddress(t *testing.T) {
	old := agent.RetryNewAddressEvery
	agent.RetryNewAddressEvery = 300 * time.Millisecond
	t.Cleanup(func() { agent.RetryNewAddressEvery = old })
	b := newBrain(t)
	id, dir := runHelper(t, b)
	oldWS := "wss://127.0.0.1:" + b.port() + "/connect"
	newWS := "wss://localhost:" + b.port() + "/connect"
	sid := uuid.MustParse(id)
	waitFor(t, "first rows", 3*time.Second, func() bool { return b.rows(id) >= 2 })

	b.moveTo("https://localhost:"+b.port(), "localhost")
	waitFor(t, "the helper to confirm the new address", 10*time.Second, func() bool { return stateIs(dir, newWS, "") })
	if st, _ := agent.LoadState(dir); len(st.LastResortConnectURLs) == 0 || st.LastResortConnectURLs[0] != oldWS {
		t.Fatalf("last resorts after the move = %v; want the address it joined through", st.LastResortConnectURLs)
	}

	// The domain stops reaching the control server, and the connection drops.
	b.uncoverHost("localhost")
	b.drop()
	waitFor(t, "the helper to reconnect through its last resort and say so", 10*time.Second, func() bool {
		h, ok := b.hub.Hello(sid)
		return ok && h.Link != nil && h.Link.Using == oldWS && h.Link.Wanted == newWS && h.Link.LastResort
	})
	before := b.rows(id)
	waitFor(t, "samples while on the last resort", 5*time.Second, func() bool { return b.rows(id) > before+2 })
	if !stateIs(dir, newWS, "") {
		st, _ := agent.LoadState(dir)
		t.Fatalf("state = %+v; the current address must stay what the control server gives out", st)
	}

	// The domain works again: the helper goes back to it and the note goes away.
	b.coverHost("localhost")
	waitFor(t, "the note to go away once the domain works again", 10*time.Second, func() bool {
		h, ok := b.hub.Hello(sid)
		return ok && h.Link == nil
	})
	if st, _ := agent.LoadState(dir); len(st.LastResortConnectURLs) == 0 || st.LastResortConnectURLs[0] != oldWS {
		t.Fatalf("last resorts = %v; never dropped", st.LastResortConnectURLs)
	}
}

// #965: a helper that joined through a name learns the control server's IP
// as a last resort, and with every name failing reconnects through it.
func TestMove_EveryNameFailingTheHelperReconnectsThroughTheIP(t *testing.T) {
	b := newBrain(t)
	b.coverHost("localhost")
	b.control = "https://localhost:" + b.port()
	ipWS := "wss://127.0.0.1:" + b.port() + "/connect"
	b.mu.Lock()
	b.older = []string{"https://127.0.0.1:" + b.port()} // as control.HelperLastResortURLs gives it
	b.mu.Unlock()
	id, dir := runHelper(t, b)
	sid := uuid.MustParse(id)
	nameWS := "wss://localhost:" + b.port() + "/connect"
	waitFor(t, "the helper to learn the IP as a last resort", 10*time.Second, func() bool {
		st, err := agent.LoadState(dir)
		return err == nil && st.ConnectURL == nameWS && slices.Contains(st.LastResortConnectURLs, ipWS)
	})
	// The name stops reaching the control server, and the connection drops.
	b.uncoverHost("localhost")
	b.drop()
	waitFor(t, "the helper to reconnect through the IP", 10*time.Second, func() bool {
		h, ok := b.hub.Hello(sid)
		return ok && h.Link != nil && h.Link.Using == ipWS && h.Link.LastResort
	})
	before := b.rows(id)
	waitFor(t, "samples through the IP", 5*time.Second, func() bool { return b.rows(id) > before+2 })
}
