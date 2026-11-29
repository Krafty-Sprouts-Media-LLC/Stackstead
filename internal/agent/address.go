// Where the helper dials the control server (issue 882). When the control
// server moves to its own domain it tells every connected helper the new
// address. The helper saves it and keeps the old one as a fallback until a
// connection through the new one has worked, so a move that goes wrong never
// cuts a server off. It also keeps older addresses for good, as a last resort
// (issue 955): a domain that later stops reaching the control server (its
// proxy turned on, its record changed, the domain lapsed) never cuts every
// server off, because the helper still knows a way back.
package agent

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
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

// maxLastResorts bounds the last-resort list, so a control server that moved
// many times does not make every reconnect try a long list.
const maxLastResorts = 8

// newLinks starts from the saved state. A state file from before issue 955
// has no last-resort list: a fallback it still holds becomes the first entry
// (it is saved at the next change).
func newLinks(dir string, st State) *links {
	if len(st.LastResortConnectURLs) == 0 && st.FallbackConnectURL != "" {
		st.LastResortConnectURLs = []string{st.FallbackConnectURL}
	}
	return &links{dir: dir, st: st}
}

// candidates are the addresses to try in order: the current one, then the
// fallback when there is one, then the last resorts.
func (l *links) candidates() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []string{l.st.ConnectURL}
	add := func(u string) {
		if u != "" && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	add(l.st.FallbackConnectURL)
	for _, u := range l.st.LastResortConnectURLs {
		add(u)
	}
	return out
}

// lastResort reports whether u is one of the kept older addresses rather than
// the current address or the fallback of a move still in progress.
func (l *links) lastResort(u string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return u != l.st.ConnectURL && u != l.st.FallbackConnectURL
}

// withLastResorts adds the addresses to the list, keeping order. When the
// list is full, the oldest entry after the first (the address the helper
// joined through) makes room: a full list never drops the address just
// added, such as the one the helper just moved away from (#964).
func withLastResorts(list []string, add ...string) []string {
	out := slices.Clone(list)
	for _, u := range add {
		if u == "" || slices.Contains(out, u) {
			continue
		}
		if len(out) >= maxLastResorts {
			out = slices.Delete(out, 1, 2)
		}
		out = append(out, u)
	}
	return out
}

// stillServed keeps the last resorts the control server still serves: its
// older addresses (the names its certificate still covers), the current
// address and keep (the address being left on a move). An address it no
// longer lists would only fail its certificate check (#964). The first entry,
// the address the helper joined through, always stays: it is the way back
// of last resort. An empty older list says nothing (the address was fixed by
// hand, or there are no older ones), so nothing is dropped then.
func stillServed(list, older []string, current, keep string) []string {
	if len(older) == 0 || len(list) == 0 {
		return list
	}
	rest := slices.DeleteFunc(slices.Clone(list[1:]), func(u string) bool {
		return u != current && u != keep && !slices.Contains(older, u)
	})
	return append([]string{list[0]}, rest...)
}

// validConnect accepts a helper address as the control server sends it: wss,
// a host, the /connect path and nothing else.
func validConnect(raw string) bool {
	c, err := url.Parse(raw)
	return err == nil && c.Scheme == "wss" && c.Hostname() != "" && c.Path == "/connect" && c.User == nil && c.RawQuery == "" && c.Fragment == ""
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
	if !validConnect(a.ConnectURL) {
		return false
	}
	u, err := url.Parse(a.ControlURL)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
}

// adopt saves the control server's current address, keeping the address this
// connection (using) works through as the fallback and as a last resort, and
// reports whether the helper should now reconnect at the new one. The older
// addresses the control server lists join the last resorts. An address it
// already has, or one that does not look right, moves nothing.
func (l *links) adopt(a *proto.Address, using string) (bool, error) {
	if a == nil || !validAddress(*a) {
		return false, nil
	}
	var older []string
	for _, u := range a.Older {
		if validConnect(u) {
			older = append(older, u)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	next := l.st
	moved := a.ConnectURL != l.st.ConnectURL
	if moved {
		next.ControlURL, next.ConnectURL, next.FallbackConnectURL = a.ControlURL, a.ConnectURL, using
		if using == a.ConnectURL {
			next.FallbackConnectURL = ""
		}
		next.LastResortConnectURLs = withLastResorts(next.LastResortConnectURLs, using)
	}
	keep := ""
	if moved {
		keep = using
	}
	next.LastResortConnectURLs = withLastResorts(stillServed(next.LastResortConnectURLs, older, a.ConnectURL, keep), older...)
	if !moved && slices.Equal(next.LastResortConnectURLs, l.st.LastResortConnectURLs) {
		return false, nil
	}
	if err := saveState(l.dir, next); err != nil {
		return false, err
	}
	l.st = next
	return moved, nil
}

// confirm forgets the fallback once a connection through the current address
// has worked. The last resorts stay: they are never dropped (issue 955).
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
