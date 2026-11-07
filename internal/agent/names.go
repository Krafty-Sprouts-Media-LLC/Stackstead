// The helper's name answerer: a tiny DNS server on 127.0.0.1 that tells the
// web proxy which copies of each app to send requests to. Routes in the
// proxy name an app by a stable name (ss-<service>.stackstead.internal), so a
// deploy that switches versions changes only the answer here, never the
// proxy's configuration. Reloading Caddy's configuration opens new listening
// sockets and drops connections that are still arriving from distant
// visitors (#125), so deploys must not reload it.
package agent

import (
	"context"
	"errors"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"

	"golang.org/x/net/dns/dnsmessage"
)

// NamesDomain is the private domain of the stable app names.
const NamesDomain = "stackstead.internal"

// NamesAddr is where the helper answers names. The web proxy runs on the
// host network, so it reaches this address. The port is privileged, so only
// root (the helper) can listen on it: a local user who took it could send
// app traffic anywhere. When the helper cannot listen here, it does not use
// names at all and routes name copies by address, as before.
const NamesAddr = "127.0.0.1:931"

// NamesRefresh is how often the web proxy looks a name up again, so a
// switch reaches it within this time.
const NamesRefresh = "1s"

// Names answers A lookups for app names from a table the helper keeps.
type Names struct {
	Addr string // default NamesAddr

	mu    sync.Mutex
	table map[string][]string // lower-case name without the trailing dot -> IPv4 addresses
	conn  net.PacketConn
	ln    net.Listener
}

// Start listens on UDP and TCP and answers until Stop or ctx ends.
func (n *Names) Start(ctx context.Context) error {
	addr := n.Addr
	if addr == "" {
		addr = NamesAddr
	}
	var lc net.ListenConfig
	pc, err := lc.ListenPacket(ctx, "udp", addr)
	if err != nil {
		return err
	}
	ln, err := lc.Listen(ctx, "tcp", pc.LocalAddr().String())
	if err != nil {
		_ = pc.Close()
		return err
	}
	n.mu.Lock()
	n.conn, n.ln = pc, ln
	n.mu.Unlock()
	go n.serveUDP(pc)
	go n.serveTCP(ln)
	go func() {
		<-ctx.Done()
		n.Stop()
	}()
	return nil
}

// Address is where it listens (useful with port 0).
func (n *Names) Address() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.conn == nil {
		return ""
	}
	return n.conn.LocalAddr().String()
}

// Stop closes the listeners.
func (n *Names) Stop() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.conn != nil {
		_ = n.conn.Close()
	}
	if n.ln != nil {
		_ = n.ln.Close()
	}
}

// Set replaces the table. It reports whether any answer changed.
func (n *Names) Set(table map[string][]string) bool {
	clean := make(map[string][]string, len(table))
	for k, v := range table {
		ips := slices.Clone(v)
		slices.Sort(ips)
		clean[strings.ToLower(strings.TrimSuffix(k, "."))] = ips
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	changed := !maps.EqualFunc(n.table, clean, slices.Equal[[]string])
	n.table = clean
	return changed
}

// answer returns the addresses for name.
func (n *Names) answer(name string) []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.table[strings.ToLower(strings.TrimSuffix(name, "."))])
}

func (n *Names) serveUDP(pc net.PacketConn) {
	buf := make([]byte, 1500)
	for {
		k, from, err := pc.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if out := n.reply(buf[:k]); out != nil {
			_, _ = pc.WriteTo(out, from)
		}
	}
}

func (n *Names) serveTCP(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		go func() {
			defer func() { _ = c.Close() }()
			var size [2]byte
			if _, err := readFull(c, size[:]); err != nil {
				return
			}
			msg := make([]byte, int(size[0])<<8|int(size[1]))
			if _, err := readFull(c, msg); err != nil {
				return
			}
			if out := n.reply(msg); out != nil {
				_, _ = c.Write(append([]byte{byte(len(out) >> 8), byte(len(out))}, out...))
			}
		}()
	}
}

func readFull(c net.Conn, b []byte) (int, error) {
	got := 0
	for got < len(b) {
		k, err := c.Read(b[got:])
		got += k
		if err != nil {
			return got, err
		}
	}
	return got, nil
}

// reply answers one query: A records for a known name, an empty answer for
// other types of a known name, and NXDOMAIN for anything else.
func (n *Names) reply(query []byte) []byte {
	var p dnsmessage.Parser
	h, err := p.Start(query)
	if err != nil {
		return nil
	}
	q, err := p.Question()
	if err != nil {
		return nil
	}
	name := q.Name.String()
	ips := n.answer(name)
	n.mu.Lock()
	_, known := n.table[strings.ToLower(strings.TrimSuffix(name, "."))]
	n.mu.Unlock()
	rh := dnsmessage.Header{ID: h.ID, Response: true, Authoritative: true, RecursionDesired: h.RecursionDesired}
	if !known {
		rh.RCode = dnsmessage.RCodeNameError
	}
	b := dnsmessage.NewBuilder(nil, rh)
	b.EnableCompression()
	if b.StartQuestions() != nil || b.Question(q) != nil || b.StartAnswers() != nil {
		return nil
	}
	if q.Type == dnsmessage.TypeA {
		for _, ip := range ips {
			v4 := net.ParseIP(ip).To4()
			if v4 == nil {
				continue
			}
			_ = b.AResource(dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 1}, dnsmessage.AResource{A: [4]byte(v4)})
		}
	}
	out, err := b.Finish()
	if err != nil {
		return nil
	}
	return out
}
