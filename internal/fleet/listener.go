// Connection limits for the helper port (#47). Every helper keeps one
// connection open, so the port caps how many connections are open in all
// and from one address; a connection over a cap is closed at once rather
// than left waiting, so one address cannot hold every place. A connection
// turned away is said in the log and on its server's page (#1138), so a
// server that keeps retrying shows why.
package fleet

import (
	"fmt"
	"net"
	"sync"
	"time"
)

// Default caps for the helper port: one connection per server, with room
// for many servers behind one address (a shared NAT) and for reconnects.
const (
	HelperConnsTotal   = 4096
	HelperConnsPerAddr = 64
)

// LimitListener wraps ln so that at most total connections are open, and at
// most perAddr from one IP address. Connections over a cap are closed, and
// refused (when set) is told the address and why, in plain words.
func LimitListener(ln net.Listener, total, perAddr int, refused func(ip, why string)) net.Listener {
	return &limitListener{Listener: ln, total: total, perAddr: perAddr, refused: refused, open: map[string]int{}}
}

type limitListener struct {
	net.Listener
	total, perAddr int
	refused        func(ip, why string)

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
		why := ""
		switch {
		case l.all >= l.total:
			why = fmt.Sprintf("%s were already open, the most the control server takes", plural(l.total, "helper connection", "helper connections"))
		case l.open[addr] >= l.perAddr:
			why = fmt.Sprintf("%s were already open from %s, the most one address may have", plural(l.perAddr, "connection", "connections"), addr)
		default:
			l.all++
			l.open[addr]++
		}
		l.mu.Unlock()
		if why != "" {
			_ = c.Close()
			if l.refused != nil {
				l.refused(addr, why)
			}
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

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// How refusals are said: the log at most once per address per
// RefusalLogEvery (a helper retries every few seconds), and the server's
// page while the last refusal is under RefusalShownFor old.
const (
	RefusalLogEvery = time.Minute
	RefusalShownFor = 15 * time.Minute
)

// Refusal is a helper connection the port turned away.
type Refusal struct {
	At  time.Time
	Why string
}

// Refusals keeps the last refusal per address and logs them.
type Refusals struct {
	logf   func(string, ...any)
	now    func() time.Time
	mu     sync.Mutex
	last   map[string]Refusal
	logged map[string]time.Time
}

// NewRefusals returns no refusals; logf writes the control server's log.
func NewRefusals(logf func(string, ...any), now func() time.Time) *Refusals {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if now == nil {
		now = time.Now
	}
	return &Refusals{logf: logf, now: now, last: map[string]Refusal{}, logged: map[string]time.Time{}}
}

// Note records that a connection from ip was turned away, and why.
func (r *Refusals) Note(ip, why string) {
	now := r.now()
	r.mu.Lock()
	r.last[ip] = Refusal{At: now, Why: why}
	say := now.Sub(r.logged[ip]) >= RefusalLogEvery
	if say {
		r.logged[ip] = now
	}
	if len(r.last) > 4096 { // forget addresses long quiet
		for k, v := range r.last {
			if now.Sub(v.At) > RefusalShownFor {
				delete(r.last, k)
				delete(r.logged, k)
			}
		}
	}
	r.mu.Unlock()
	if say {
		r.logf("Turned away a helper connection from %s: %s. Servers connecting from there cannot report until a connection closes; each helper keeps trying and gets in then.", ip, why)
	}
}

// Recent returns the last refusal of a connection from ip, when it is
// under RefusalShownFor old.
func (r *Refusals) Recent(ip string) (Refusal, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.last[ip]
	if !ok || r.now().Sub(x.At) > RefusalShownFor {
		return Refusal{}, false
	}
	return x, true
}
