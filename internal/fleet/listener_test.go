// Tests for the helper port's connection limits (#47).
package fleet_test

import (
	"net"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
)

// closed reports whether the server closed c (a read returns at once).
func closed(c net.Conn) bool {
	_ = c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	_, err := c.Read(make([]byte, 1))
	ne, timeout := err.(net.Error)
	return err != nil && (!timeout || !ne.Timeout())
}

func TestLimitListener_CapsConnectionsPerAddressAndInAll(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := fleet.LimitListener(raw, 5, 3, nil)
	defer func() { _ = ln.Close() }()
	held := make(chan net.Conn, 16)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			held <- c // kept open, as a helper connection is
		}
	}()
	dialFrom := func(from string) net.Conn {
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(from)}}
		c, err := d.Dial("tcp", raw.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	dial := func() net.Conn { return dialFrom("127.0.0.1") }
	for i := range 3 {
		if c := dial(); closed(c) {
			t.Fatalf("connection %d from one address was refused under the limit", i+1)
		}
	}
	extra := dial()
	if !closed(extra) {
		t.Fatal("a fourth connection from one address was kept; the limit is 3")
	}
	// Closing one frees its place.
	_ = (<-held).Close()
	time.Sleep(50 * time.Millisecond)
	if c := dial(); closed(c) {
		t.Fatal("a freed place was not given to a new connection")
	}
	// Three are open from 127.0.0.1; two more from another address reach
	// the limit of 5 in all, and a sixth is refused.
	for range 2 {
		if c := dialFrom("127.0.0.2"); closed(c) {
			t.Fatal("a connection under the total limit was refused")
		}
	}
	if c := dialFrom("127.0.0.2"); !closed(c) {
		t.Fatal("a sixth connection was kept; the total limit is 5")
	}
}
