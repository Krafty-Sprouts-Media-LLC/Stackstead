// Connection limits for the helper port (#47). Every helper keeps one
// connection open, so the port caps how many connections are open in all
// and from one address; a connection over a cap is closed at once rather
// than left waiting, so one address cannot hold every place.
package fleet

import (
	"net"
	"sync"
)

// Default caps for the helper port: one connection per server, with room
// for many servers behind one address (a shared NAT) and for reconnects.
const (
	HelperConnsTotal   = 4096
	HelperConnsPerAddr = 64
)

// LimitListener wraps ln so that at most total connections are open, and at
// most perAddr from one IP address. Connections over a cap are closed.
func LimitListener(ln net.Listener, total, perAddr int) net.Listener {
	return &limitListener{Listener: ln, total: total, perAddr: perAddr, open: map[string]int{}}
}

type limitListener struct {
	net.Listener
	total, perAddr int

	mu   sync.Mutex
	all  int
	open map[string]int
}

// Accept returns the next connection within the caps.
func (l *limitListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		addr := remoteIP(c)
		l.mu.Lock()
		ok := l.all < l.total && l.open[addr] < l.perAddr
		if ok {
			l.all++
			l.open[addr]++
		}
		l.mu.Unlock()
		if !ok {
			_ = c.Close()
			continue
		}
		return &limitConn{Conn: c, l: l, addr: addr}, nil
	}
}

func (l *limitListener) release(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all--
	if l.open[addr]--; l.open[addr] <= 0 {
		delete(l.open, addr)
	}
}

func remoteIP(c net.Conn) string {
	if a, ok := c.RemoteAddr().(*net.TCPAddr); ok {
		return a.IP.String()
	}
	host, _, err := net.SplitHostPort(c.RemoteAddr().String())
	if err != nil {
		return c.RemoteAddr().String()
	}
	return host
}

// limitConn gives its place back once, when closed.
type limitConn struct {
	net.Conn
	l    *limitListener
	addr string
	once sync.Once
}

// Close closes the connection and frees its place.
func (c *limitConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() { c.l.release(c.addr) })
	return err
}
