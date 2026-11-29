// Where the helper dials the control server (issue 882). When the control
// server moves to its own domain it tells every connected helper the new
// address. The helper saves it and keeps the old one as a fallback until a
// connection through the new one has worked, so a move that goes wrong never
// cuts a server off.
package agent

import (
	"errors"
	"fmt"
	"net/url"
	"sync"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// errMoved ends a connection so the helper reconnects at the new address.
var errMoved = errors.New("the control server moved to a new address")

// dialError is a failure to reach the control server and be welcomed by it,
// as opposed to a connection that worked and then ended. Only this kind of
// failure sends the helper to its fallback address.
type dialError struct{ err error }

func (e *dialError) Error() string { return e.err.Error() }
func (e *dialError) Unwrap() error { return e.err }

// links keeps the addresses the helper dials, and saves changes to disk.
type links struct {
	mu  sync.Mutex
	dir string
	st  State
}

func newLinks(dir string, st State) *links { return &links{dir: dir, st: st} }

// candidates are the addresses to try in order: the current one, then the
// fallback when there is one.
func (l *links) candidates() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []string{l.st.ConnectURL}
	if l.st.FallbackConnectURL != "" && l.st.FallbackConnectURL != l.st.ConnectURL {
		out = append(out, l.st.FallbackConnectURL)
	}
	return out
}

// connectHost is the host name in an address, for checking the certificate.
func connectHost(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("the saved control address %q is not valid", raw)
	}
	return u.Hostname(), nil
}

// validAddress accepts only what the control server really sends: a wss
// address ending in /connect, and an https control address, with a host
// and nothing else (no user, query or fragment).
func validAddress(a proto.Address) bool {
	c, err := url.Parse(a.ConnectURL)
	if err != nil || c.Scheme != "wss" || c.Hostname() == "" || c.Path != "/connect" || c.User != nil || c.RawQuery != "" || c.Fragment != "" {
		return false
	}
	u, err := url.Parse(a.ControlURL)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
}

// adopt saves the control server's current address, keeping the address this
// connection (using) works through as the fallback, and reports whether the
// helper should now reconnect at the new one. An address it already has, or
// one that does not look right, changes nothing.
func (l *links) adopt(a *proto.Address, using string) (bool, error) {
	if a == nil || !validAddress(*a) {
		return false, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if a.ConnectURL == l.st.ConnectURL {
		return false, nil
	}
	next := l.st
	next.ControlURL, next.ConnectURL, next.FallbackConnectURL = a.ControlURL, a.ConnectURL, using
	if using == a.ConnectURL {
		next.FallbackConnectURL = ""
	}
	if err := saveState(l.dir, next); err != nil {
		return false, err
	}
	l.st = next
	return true, nil
}

// confirm forgets the fallback once a connection through the current address
// has worked.
func (l *links) confirm(using string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.st.FallbackConnectURL == "" || using != l.st.ConnectURL {
		return nil
	}
	next := l.st
	next.FallbackConnectURL = ""
	if err := saveState(l.dir, next); err != nil {
		return err
	}
	l.st = next
	return nil
}
