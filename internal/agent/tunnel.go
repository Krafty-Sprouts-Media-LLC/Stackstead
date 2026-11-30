// Database tunnels on the helper's side: for each stream the control server
// opens, the helper connects to the database copy's port on the server and
// copies bytes both ways as binary frames on its existing connection.
package agent

import (
	"context"
	"net"
	"strconv"
	"sync"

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
	conn net.Conn
	win  *proto.Window // database -> control server credit
	in   *proto.Queue  // control server -> database, written by its own goroutine
	flow bool          // the control server asked for flow control
	done chan struct{}
}

// NewTunnels returns tunnels that dial databases with dial, and send bytes
// and ends back with frame and close.
func NewTunnels(dial func(ctx context.Context, serviceID string, port int) (net.Conn, error),
	frame func(id uint32, p []byte) error, close func(c proto.TunnelClose) error) *Tunnels {
	return &Tunnels{dial: dial, frame: frame, close: close, conns: map[uint32]*tunnel{}}
}

// Open connects a new stream to its database and starts copying both ways.
func (t *Tunnels) Open(ctx context.Context, o proto.TunnelOpen) {
	conn, err := t.dial(ctx, o.ServiceID, o.Port)
	if err != nil {
		_ = t.close(proto.TunnelClose{StreamID: o.StreamID, Reason: "could not reach the database on the server: " + err.Error()})
		return
	}
	tn := &tunnel{conn: conn, win: proto.NewWindow(o.Window), in: proto.NewQueue(proto.TunnelQueueMax),
		flow: o.Window > 0 && t.Ack != nil, done: make(chan struct{})}
	t.mu.Lock()
	t.conns[o.StreamID] = tn
	t.mu.Unlock()
	if tn.flow {
		// Say this helper keeps to the window, so the control server keeps
		// to its own for the bytes it sends here.
		_ = t.Ack(proto.TunnelAck{StreamID: o.StreamID})
	}
	go t.toDatabase(o.StreamID, tn)
	go t.fromDatabase(ctx, o.StreamID, tn)
}

// fromDatabase copies the database's answers back, keeping to the window.
func (t *Tunnels) fromDatabase(ctx context.Context, id uint32, tn *tunnel) {
	buf := make([]byte, 32<<10)
	for {
		if tn.win.Wait(ctx, tn.done) != nil {
			break
		}
		n, err := tn.conn.Read(buf)
		if n > 0 {
			tn.win.Add(n)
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
// acknowledges them as the database takes them.
func (t *Tunnels) toDatabase(id uint32, tn *tunnel) {
	took := 0
	for {
		p, err := tn.in.Get(context.Background(), tn.done)
		if err != nil {
			return
		}
		if _, err := tn.conn.Write(p); err != nil {
			if t.end(id, tn) {
				_ = t.close(proto.TunnelClose{StreamID: id, Reason: "the database connection broke"})
			}
			return
		}
		if tn.flow {
			if took += len(p); took >= proto.TunnelAckEvery {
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

// Close ends a stream the control server closed.
func (t *Tunnels) Close(id uint32) {
	if tn := t.get(id); tn != nil {
		t.end(id, tn)
	}
}

// CloseAll ends every stream (the connection to the control server dropped).
func (t *Tunnels) CloseAll() {
	t.mu.Lock()
	conns := t.conns
	t.conns = map[uint32]*tunnel{}
	t.mu.Unlock()
	for _, tn := range conns {
		close(tn.done)
		_ = tn.conn.Close()
	}
}

func (t *Tunnels) get(id uint32) *tunnel {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.conns[id]
}

// end drops a stream and closes its connection, reporting whether it was
// still open (so only one side reports the end).
func (t *Tunnels) end(id uint32, tn *tunnel) bool {
	t.mu.Lock()
	if t.conns[id] != tn {
		t.mu.Unlock()
		return false
	}
	delete(t.conns, id)
	t.mu.Unlock()
	close(tn.done)
	_ = tn.conn.Close()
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
