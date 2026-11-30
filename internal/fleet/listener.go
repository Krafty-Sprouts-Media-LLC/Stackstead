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
// refused (when set) is told the address, which cap, and why in plain words.
func LimitListener(ln net.Listener, total, perAddr int, refused func(ip string, perAddrCap bool, why string)) net.Listener {
	return &limitListener{Listener: ln, total: total, perAddr: perAddr, refused: refused, open: map[string]int{}}
}

type limitListener struct {
	net.Listener
	total, perAddr int
	refused        func(ip string, perAddrCap bool, why string)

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
		why, perAddrCap := "", false
		switch {
		case l.all >= l.total:
			why = fmt.Sprintf("%s were already open, the most the control server takes", plural(l.total, "helper connection", "helper connections"))
		case l.open[addr] >= l.perAddr:
			perAddrCap = true
			why = fmt.Sprintf("%s were already open from %s, the most one address may have", plural(l.perAddr, "connection", "connections"), addr)
		default:
			l.all++
			l.open[addr]++
		}
		l.mu.Unlock()
		if why != "" {
			_ = c.Close()
			if l.refused != nil {
				l.refused(addr, perAddrCap, why)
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

// How refusals are said: each address at most once per RefusalLogEvery
// (a helper retries every few seconds) and at most RefusalLogMax lines per
// RefusalLogEvery in all, with a count of the rest; the server's page while
// the last refusal is under RefusalShownFor old. At most RefusalKeep
// addresses are kept, so a flood of addresses cannot grow memory.
const (
	RefusalLogEvery = time.Minute
	RefusalLogMax   = 10
	RefusalShownFor = 15 * time.Minute
	RefusalKeep     = 1024
)

// Refusal is a helper connection the port turned away: when, why, and what
// to do about it, in plain words.
type Refusal struct {
	At  time.Time
	Why string
	Do  string
}

// Refusals keeps the last refusal per address and logs them.
type Refusals struct {
	logf func(string, ...any)
	now  func() time.Time
	mu   sync.Mutex
	last map[string]Refusal
	// logging: when each address was last logged, the lines in the
	// current period, and the refusals left out of the log in it.
	logged  map[string]time.Time
	period  time.Time
	lines   int
	skipped int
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

// Refusal advice for each cap. The caps are fixed, so what helps is fewer
// connections at once.
const (
	doPerAddr = "If more servers than that connect from this address (one network sharing an address), give some of them another address; otherwise the helper gets in once a connection from there closes."
	doTotal   = "The helper keeps trying and gets in once another helper's connection closes."
)

// Note records that a connection from ip was turned away, and why. It is
// called on the accept loop, so it does little and never scans much.
func (r *Refusals) Note(ip string, perAddrCap bool, why string) {
	do := doTotal
	if perAddrCap {
		do = doPerAddr
	}
	now := r.now()
	r.mu.Lock()
	if _, known := r.last[ip]; known || len(r.last) < RefusalKeep || r.forget(now) {
		r.last[ip] = Refusal{At: now, Why: why, Do: do}
	}
	if now.Sub(r.period) >= RefusalLogEvery {
		r.period, r.lines = now, 0
	}
	say := now.Sub(r.logged[ip]) >= RefusalLogEvery && r.lines < RefusalLogMax
	skipped := 0
	if say {
		if len(r.logged) >= RefusalKeep {
			r.forget(now)
		}
		r.logged[ip] = now
		r.lines++
		skipped, r.skipped = r.skipped, 0
	} else if now.Sub(r.logged[ip]) >= RefusalLogEvery {
		r.skipped++ // a new line held back only by the overall limit
	}
	r.mu.Unlock()
	if say {
		more := ""
		if skipped > 0 {
			more = fmt.Sprintf(" (%d more refusals from other addresses were not logged.)", skipped)
		}
		r.logf("Turned away a helper connection from %s: %s. Servers connecting from there cannot report until it gets in. %s%s", ip, why, do, more)
	}
}

// forget drops addresses not refused for RefusalShownFor, with r.mu held,
// and reports whether there is room for another. It runs only when the
// map is full.
func (r *Refusals) forget(now time.Time) bool {
	for k, v := range r.last {
		if now.Sub(v.At) > RefusalShownFor {
			delete(r.last, k)
		}
	}
	for k, t := range r.logged {
		if now.Sub(t) > RefusalLogEvery {
			delete(r.logged, k)
		}
	}
	return len(r.last) < RefusalKeep
}

// Any reports whether any address was refused within RefusalShownFor, so a
// server's page looks one up only then.
func (r *Refusals) Any() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	for _, v := range r.last {
		if now.Sub(v.At) <= RefusalShownFor {
			return true
		}
	}
	return false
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
