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

// Tunnels relays streams to database copies.
type Tunnels struct {
	dial  func(ctx context.Context, serviceID string, port int) (net.Conn, error)
	frame func(id uint32, p []byte) error
	close func(c proto.TunnelClose) error

	mu    sync.Mutex
	conns map[uint32]net.Conn
}

// NewTunnels returns tunnels that dial databases with dial, and send bytes
// and ends back with frame and close.
func NewTunnels(dial func(ctx context.Context, serviceID string, port int) (net.Conn, error),
	frame func(id uint32, p []byte) error, close func(c proto.TunnelClose) error) *Tunnels {
	return &Tunnels{dial: dial, frame: frame, close: close, conns: map[uint32]net.Conn{}}
}

// Open connects a new stream to its database and starts copying its answers back.
func (t *Tunnels) Open(ctx context.Context, o proto.TunnelOpen) {
	conn, err := t.dial(ctx, o.ServiceID, o.Port)
	if err != nil {
		_ = t.close(proto.TunnelClose{StreamID: o.StreamID, Reason: "could not reach the database on the server: " + err.Error()})
		return
	}
	t.mu.Lock()
	t.conns[o.StreamID] = conn
	t.mu.Unlock()
	go func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				if ferr := t.frame(o.StreamID, append([]byte(nil), buf[:n]...)); ferr != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		if t.forget(o.StreamID) {
			_ = t.close(proto.TunnelClose{StreamID: o.StreamID, Reason: "the database closed the connection"})
		}
	}()
}

// Frame writes bytes from the control server to a stream's database.
func (t *Tunnels) Frame(id uint32, p []byte) {
	t.mu.Lock()
	conn := t.conns[id]
	t.mu.Unlock()
	if conn == nil {
		return
	}
	if _, err := conn.Write(p); err != nil && t.forget(id) {
		_ = conn.Close()
		_ = t.close(proto.TunnelClose{StreamID: id, Reason: "the database connection broke"})
	}
}

// Close ends a stream the control server closed.
func (t *Tunnels) Close(id uint32) {
	t.mu.Lock()
	conn := t.conns[id]
	t.mu.Unlock()
	if conn != nil && t.forget(id) {
		_ = conn.Close()
	}
}

// CloseAll ends every stream (the connection to the control server dropped).
func (t *Tunnels) CloseAll() {
	t.mu.Lock()
	conns := t.conns
	t.conns = map[uint32]net.Conn{}
	t.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}

// forget drops a stream, reporting whether it was still open.
func (t *Tunnels) forget(id uint32) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.conns[id]; !ok {
		return false
	}
	delete(t.conns, id)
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
