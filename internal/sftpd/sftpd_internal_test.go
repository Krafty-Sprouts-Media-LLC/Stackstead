package sftpd

import (
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

// A change under a path near MaxPath, full of bytes JSON writes as six,
// still fits one line the helper reads (#815 review).
func TestFit_KeepsEveryEventOnOneLine(t *testing.T) {
	long := strings.Repeat("\x01", MaxPath)
	e := fit(Event{Kind: EventChange, Op: "rename", Path: "/" + long, To: "/" + long})
	b, err := json.Marshal(e)
	if err != nil || len(b) > eventMax || !strings.HasPrefix(e.Path, "/") || !strings.HasSuffix(e.To, "…") {
		t.Fatalf("%d bytes, %v", len(b), err)
	}
	short := Event{Kind: EventChange, Op: "write", Path: "/a.txt"}
	if fit(short) != short {
		t.Fatal("a short event was changed")
	}
}

// fromConn is a connection that says it comes from addr.
type fromConn struct {
	net.Conn
	addr   string
	closed bool
}

func (c *fromConn) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.ParseIP(c.addr), Port: 40000}
}
func (c *fromConn) Close() error { c.closed = true; return nil }

// #1493 item 9: one address holds at most two connections that have not
// signed in; when every place is taken, the oldest that has not signed in
// gives way; places held by people who signed in are never taken.
func TestAdmitCapsPendingPerAddressAndEvictsTheOldest(t *testing.T) {
	s := &Server{open: map[net.Conn]*connState{}}
	conn := func(addr string) *fromConn { return &fromConn{addr: addr} }

	a1, a2, a3 := conn("203.0.113.1"), conn("203.0.113.1"), conn("203.0.113.1")
	if !s.admit(a1) {
		t.Fatal("the first connection was refused")
	}
	// Clearly later, even on a coarse clock (Windows): a1 is the oldest.
	time.Sleep(20 * time.Millisecond)
	if !s.admit(a2) {
		t.Fatal("the first two from one address were refused")
	}
	if s.admit(a3) {
		t.Fatal("a third connection that has not signed in was taken from the same address")
	}

	// Two more addresses fill the places; the next one makes the oldest
	// pending one (a1) give way.
	b, c := conn("203.0.113.2"), conn("203.0.113.3")
	if !s.admit(b) || !s.admit(c) {
		t.Fatal("other addresses were refused while places were free")
	}
	time.Sleep(time.Millisecond)
	d := conn("198.51.100.7")
	if !s.admit(d) {
		t.Fatal("a new address was refused while connections that never signed in held every place")
	}
	if !a1.closed || s.open[a1] != nil {
		t.Fatal("the oldest pending connection did not give way")
	}

	// Signed-in places are never taken.
	for oc, st := range s.open {
		st.signedIn = true
		_ = oc
	}
	if s.admit(conn("198.51.100.8")) {
		t.Fatal("a place held by a signed-in person was taken")
	}
	for oc := range s.open {
		if oc.(*fromConn).closed {
			t.Fatal("a signed-in connection was closed")
		}
	}
}
