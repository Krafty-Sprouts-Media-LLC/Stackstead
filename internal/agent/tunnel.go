// Database tunnels on the helper's side: for each stream the control server
// opens, the helper connects to the database copy's port on the server and
// copies bytes both ways as binary frames on its existing connection.
package agent

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Tunnels relays streams to database copies. Nothing here waits on a
// database while the connection to the control server is being read
// (#100): bytes for a database go through a bounded queue to its own
// writer, and bytes back keep to the control server's window.
type Tunnels struct {
	dial  func(ctx context.Context, serviceID string, port int) (net.Conn, error)
	frame func(id uint32, p []byte) error
	close func(c proto.TunnelClose) error
	// Ack acknowledges bytes to the control server (flow control, #100).
	Ack func(a proto.TunnelAck) error

	mu    sync.Mutex
	conns map[uint32]*tunnel
}

// tunnel is one open stream.
type tunnel struct {
	conn net.Conn      // nil while the database is being reached; under Tunnels.mu
	win  *proto.Window // database -> control server credit
	in   *proto.Queue  // control server -> database, written by its own goroutine
	flow bool          // the control server asked for flow control
	done chan struct{}
}

// oldServerQueue bounds the queue for a control server that sends without a
// window (an older version, while helpers update): generous, since it cannot
// be asked to slow down.
const oldServerQueue = 64 << 20

// NewTunnels returns tunnels that dial databases with dial, and send bytes
// and ends back with frame and close.
func NewTunnels(dial func(ctx context.Context, serviceID string, port int) (net.Conn, error),
	frame func(id uint32, p []byte) error, close func(c proto.TunnelClose) error) *Tunnels {
	return &Tunnels{dial: dial, frame: frame, close: close, conns: map[uint32]*tunnel{}}
}

// Expect registers a stream before its database is reached, so bytes the
// computer sends meanwhile (a Postgres startup message) are queued, not
// dropped. Called on the read loop; Open follows in its own goroutine.
func (t *Tunnels) Expect(o proto.TunnelOpen) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.conns[o.StreamID] == nil {
		t.conns[o.StreamID] = t.newTunnel(o)
	}
}

func (t *Tunnels) newTunnel(o proto.TunnelOpen) *tunnel {
	limit := proto.TunnelQueueMax
	if o.Window == 0 {
		limit = oldServerQueue
	}
	return &tunnel{win: proto.NewWindow(o.Window), in: proto.NewQueue(limit),
		flow: o.Window > 0 && t.Ack != nil, done: make(chan struct{})}
}

// Open connects a stream to its database and starts copying both ways.
func (t *Tunnels) Open(ctx context.Context, o proto.TunnelOpen) {
	t.Expect(o)
	tn := t.get(o.StreamID)
	if tn == nil {
		return // ended already
	}
	conn, err := t.dial(ctx, o.ServiceID, o.Port)
	if err != nil {
		if t.end(o.StreamID, tn) {
			_ = t.close(proto.TunnelClose{StreamID: o.StreamID, Reason: "could not reach the database on the server: " + err.Error()})
		}
		return
	}
	t.mu.Lock()
	if t.conns[o.StreamID] != tn {
		t.mu.Unlock()
		_ = conn.Close() // ended while dialing
		return
	}
	tn.conn = conn
	t.mu.Unlock()
	if tn.flow {
		// Say this helper keeps to the window, so the control server keeps
		// to its own for the bytes it sends here.
		_ = t.Ack(proto.TunnelAck{StreamID: o.StreamID})
	}
	go t.toDatabase(o.StreamID, tn, conn)
	go t.fromDatabase(ctx, o.StreamID, tn, conn)
}

// fromDatabase copies the database's answers back, keeping to the window.
func (t *Tunnels) fromDatabase(ctx context.Context, id uint32, tn *tunnel, conn net.Conn) {
	buf := make([]byte, 32<<10)
	for {
		if tn.win.Wait(ctx, tn.done) != nil {
			break
		}
		n, err := conn.Read(buf)
		if n > 0 {
			tn.win.Add(proto.FrameCost(n))
			if ferr := t.frame(id, append([]byte(nil), buf[:n]...)); ferr != nil {
				break
			}
		}
		if err != nil {
			break
		}
	}
	if t.end(id, tn) {
		_ = t.close(proto.TunnelClose{StreamID: id, Reason: "the database closed the connection"})
	}
}

// toDatabase writes the control server's bytes to the database, and
// acknowledges them as the database takes them. After an end from the
// control server it still writes what was queued, then closes.
func (t *Tunnels) toDatabase(id uint32, tn *tunnel, conn net.Conn) {
	defer func() { _ = conn.Close() }()
	took := 0
	for {
		p, err := tn.in.Get(context.Background(), tn.done)
		if err != nil {
			return
		}
		if _, err := conn.Write(p); err != nil {
			if t.end(id, tn) {
				_ = t.close(proto.TunnelClose{StreamID: id, Reason: "the database connection broke"})
			}
			return
		}
		if tn.flow {
			if took += proto.FrameCost(len(p)); took >= proto.TunnelAckEvery {
				_ = t.Ack(proto.TunnelAck{StreamID: id, Bytes: took})
				took = 0
			}
		}
	}
}

// Frame takes bytes from the control server for a stream's database. It runs
// on the connection's read loop, so it never waits.
func (t *Tunnels) Frame(id uint32, p []byte) {
	tn := t.get(id)
	if tn == nil {
		return
	}
	if !tn.in.Put(p) && t.end(id, tn) {
		_ = t.close(proto.TunnelClose{StreamID: id, Reason: "the computer sent faster than the database could take it"})
	}
}

// Acked gives a stream credit back: the control server passed on n bytes.
func (t *Tunnels) Acked(id uint32, n int) {
	if tn := t.get(id); tn != nil {
		tn.win.Give(n)
	}
}

// Close ends a stream the control server closed. Bytes already queued for
// the database are still written (within drainFor), then it is closed.
func (t *Tunnels) Close(id uint32) {
	t.mu.Lock()
	tn := t.conns[id]
	if tn == nil {
		t.mu.Unlock()
		return
	}
	delete(t.conns, id)
	conn := tn.conn
	t.mu.Unlock()
	close(tn.done)
	if conn != nil {
		// The writer drains the queue and closes; a database that takes
		// nothing gets drainFor, then the write fails and it closes.
		_ = conn.SetWriteDeadline(time.Now().Add(drainFor))
		_ = conn.SetReadDeadline(time.Now().Add(drainFor))
	}
}

// drainFor is how long queued bytes get to reach the database after the
// control server ends a stream.
const drainFor = 5 * time.Second

// CloseAll ends every stream (the connection to the control server dropped).
func (t *Tunnels) CloseAll() {
	t.mu.Lock()
	all := t.conns
	t.conns = map[uint32]*tunnel{}
	conns := make([]net.Conn, 0, len(all))
	for _, tn := range all {
		if tn.conn != nil {
			conns = append(conns, tn.conn)
		}
	}
	t.mu.Unlock()
	for _, tn := range all {
		close(tn.done)
	}
	for _, c := range conns {
		_ = c.Close()
	}
}

func (t *Tunnels) get(id uint32) *tunnel {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.conns[id]
}

// end drops a stream and closes its connection at once, reporting whether it
// was still open (so only one side reports the end).
func (t *Tunnels) end(id uint32, tn *tunnel) bool {
	t.mu.Lock()
	if t.conns[id] != tn {
		t.mu.Unlock()
		return false
	}
	delete(t.conns, id)
	conn := tn.conn
	t.mu.Unlock()
	close(tn.done)
	if conn != nil {
		_ = conn.Close()
	}
	return true
}

// DialDatabase connects to a running copy of a service on its network.
func (r *Reconciler) DialDatabase(ctx context.Context, serviceID string, port int) (net.Conn, error) {
	list, err := r.Driver.List(ctx, serviceID)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.State != "running" {
			continue
		}
		addr, err := r.Driver.Address(ctx, c.Name)
		if err != nil || addr == "" {
			continue
		}
		var d net.Dialer
		return d.DialContext(ctx, "tcp", net.JoinHostPort(addr, itoa(port)))
	}
	return nil, errNoCopy
}

type tunnelError string

func (e tunnelError) Error() string { return string(e) }

const errNoCopy = tunnelError("the database is not running on this server")

func itoa(n int) string { return strconv.Itoa(n) }
