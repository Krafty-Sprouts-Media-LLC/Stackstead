// The hub keeps one live WebSocket per server. A helper connects to /connect
// on the helper port with its client certificate, says hello, then streams
// metrics; the hub can tell it to stop for good (bye) when its server is removed.
package fleet

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/coder/websocket"
	"github.com/google/uuid"
)

const helloTimeout = 10 * time.Second

// sampleBehind and sampleAhead bound a sample's time from the helper's
// clock: one outside [now-2h, now+1m] is stored as received (#47).
const (
	sampleBehind = 2 * time.Hour
	sampleAhead  = time.Minute
)

type conn struct {
	ws     *websocket.Conn
	cancel context.CancelFunc
	mu     sync.Mutex // serialises writes
	hello  proto.Hello
	host   string          // the name the helper connected to (TLS server name)
	live   *proto.Liveness // tells a busy connection from a dead one (#1136)
	since  time.Time       // when it became the server's connection
	rtt    atomic.Int64    // nanoseconds the last answered ping took; 0 until one has been
}

func (c *conn) send(ctx context.Context, typ string, body any) error {
	b, err := proto.Encode(typ, body)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.ws.Write(wctx, websocket.MessageText, b)
}

// sayAlive sends "alive" unless something else is being written: then the
// helper is hearing from this side anyway, and waiting behind a long write
// would start this one with no time left (#1136).
func (c *conn) sayAlive(ctx context.Context) {
	b, err := proto.Encode(proto.TypeAlive, struct{}{})
	if err != nil || !c.mu.TryLock() {
		return
	}
	defer c.mu.Unlock()
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_ = c.ws.Write(wctx, websocket.MessageText, b)
}

// Hub tracks connected helpers.
type Hub struct {
	d      Deps
	mu     sync.Mutex
	conns  map[uuid.UUID]*conn
	relays map[relayEnd]*relay // by the sending helper's stream
	back   map[relayEnd]*relay // by the receiving helper's stream
}

// relayEnd is one helper's stream.
type relayEnd struct {
	server uuid.UUID
	stream uint32
}

// relay is an image copy passing through: one helper's stream to another's.
type relay struct {
	from, to relayEnd
	// q holds frames on their way when both helpers keep to a window
	// (#1110); nil means none, and frames are written as they arrive.
	q    *proto.Queue
	done chan struct{}
	once sync.Once
	// whole is set when the copy's end is on its way to the receiver: the
	// sender sent everything, so it is never told the copy was stopped.
	whole atomic.Bool
}

// end stops the relay once; it reports whether this call stopped it.
func (r *relay) end() bool {
	ended := false
	r.once.Do(func() { close(r.done); ended = true })
	return ended
}

// NewHub returns a Hub.
func NewHub(d Deps) *Hub {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.MetricsInterval == 0 {
		d.MetricsInterval = 15 * time.Second
	}
	if d.Logf == nil {
		d.Logf = func(string, ...any) {}
	}
	if d.PingInterval == 0 {
		d.PingInterval = 30 * time.Second
	}
	if d.PingTimeout == 0 {
		d.PingTimeout = 20 * time.Second
	}
	return &Hub{d: d, conns: map[uuid.UUID]*conn{}, relays: map[relayEnd]*relay{}, back: map[relayEnd]*relay{}}
}

// ErrNotConnected means the server's helper is not connected right now.
var ErrNotConnected = errors.New("the server is not connected")

// Send delivers one message to a connected helper.
func (h *Hub) Send(ctx context.Context, id uuid.UUID, typ string, body any) error {
	h.mu.Lock()
	c := h.conns[id]
	h.mu.Unlock()
	if c == nil {
		return ErrNotConnected
	}
	return c.send(ctx, typ, body)
}

// SendFrame sends tunnel bytes to a connected helper as a binary frame.
func (h *Hub) SendFrame(ctx context.Context, id uuid.UUID, streamID uint32, p []byte) error {
	h.mu.Lock()
	c := h.conns[id]
	h.mu.Unlock()
	if c == nil {
		return ErrNotConnected
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.ws.Write(wctx, websocket.MessageBinary, proto.EncodeFrame(streamID, p))
}

// Relay sends the binary frames helper from sends on fromStream to helper
// to, on toStream, until stop is called: an image copied between servers
// goes helper to control server to helper, on connections already open.
//
// When both helpers take windowed streams (#1110) it returns the window
// both jobs must name: the sender keeps to the receiver's credit, which
// this relay passes back, and frames wait here in a bounded queue, never
// on the sending helper's read loop. Otherwise window is 0 and a frame
// waits while the receiving helper's connection is busy, as before.
func (h *Hub) Relay(from uuid.UUID, fromStream uint32, to uuid.UUID, toStream uint32) (window int, stop func()) {
	r := &relay{from: relayEnd{from, fromStream}, to: relayEnd{to, toStream}, done: make(chan struct{})}
	h.mu.Lock()
	if a, b := h.conns[from], h.conns[to]; a != nil && b != nil && a.hello.TakesWindowedStreams() && b.hello.TakesWindowedStreams() {
		window = proto.InWindow
		r.q = proto.NewQueue(proto.InQueueMax(window))
	}
	h.relays[r.from] = r
	h.back[r.to] = r
	h.mu.Unlock()
	if r.q != nil {
		go h.forward(r)
	}
	return window, func() {
		h.mu.Lock()
		if h.relays[r.from] == r {
			delete(h.relays, r.from)
		}
		if h.back[r.to] == r {
			delete(h.back, r.to)
		}
		h.mu.Unlock()
		// Stopped early (the receiver answered first): the sender may be
		// waiting for credit, so it is told to stop. After a whole copy
		// nothing is said: it was not stopped (#1173).
		if r.end() && r.q != nil && !r.whole.Load() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				_ = h.Send(ctx, r.from.server, proto.TypeTunnelClose, proto.TunnelClose{StreamID: r.from.stream, Reason: "the copy was stopped"})
			}()
		}
	}
}

// forward writes a windowed relay's frames to the receiving helper, away
// from the sending helper's read loop.
func (h *Hub) forward(r *relay) {
	for {
		p, err := r.q.Get(context.Background(), r.done)
		if err != nil {
			return
		}
		select {
		case <-r.done:
			return // stopped or broken: the receiver no longer takes it
		default:
		}
		if len(p) == 0 {
			r.whole.Store(true)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = h.SendFrame(ctx, r.to.server, r.to.stream, p)
		cancel()
		if err != nil {
			h.d.Logf("relaying a copy from %s to %s: %v; the copy was stopped", r.from.server, r.to.server, err)
			h.breakRelay(r, "the server receiving the copy could not be reached")
			return
		}
		if len(p) == 0 {
			return // the copy's end went through
		}
	}
}

// breakRelay ends a relay that cannot go on and tells both helpers, so
// neither waits for bytes or credit that will not come.
func (h *Hub) breakRelay(r *relay, why string) {
	if !r.end() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = h.Send(ctx, r.from.server, proto.TypeTunnelClose, proto.TunnelClose{StreamID: r.from.stream, Reason: why})
	_ = h.Send(ctx, r.to.server, proto.TypeTunnelClose, proto.TunnelClose{StreamID: r.to.stream, Reason: why})
}

// relayBack passes a receiving helper's acknowledgement or close on a
// relayed stream to the helper sending it, and reports whether env was one.
func (h *Hub) relayBack(id uuid.UUID, env proto.Envelope) bool {
	if env.Type != proto.TypeTunnelAck && env.Type != proto.TypeTunnelClose {
		return false
	}
	var m struct {
		StreamID uint32 `json:"streamId"`
	}
	if json.Unmarshal(env.Body, &m) != nil {
		return false
	}
	h.mu.Lock()
	r := h.back[relayEnd{id, m.StreamID}]
	h.mu.Unlock()
	if r == nil {
		return false
	}
	if env.Type == proto.TypeTunnelClose {
		var c proto.TunnelClose
		_ = json.Unmarshal(env.Body, &c)
		if r.end() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				_ = h.Send(ctx, r.from.server, proto.TypeTunnelClose, proto.TunnelClose{StreamID: r.from.stream, Reason: c.Reason})
			}()
		}
		return true
	}
	var a proto.TunnelAck
	if json.Unmarshal(env.Body, &a) != nil || a.Bytes <= 0 {
		return true
	}
	// Off the read loop: credit may wait behind a long write to the sender.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = h.Send(ctx, r.from.server, proto.TypeTunnelAck, proto.TunnelAck{StreamID: r.from.stream, Bytes: a.Bytes})
	}()
	return true
}

// Helpers lists the connected helpers, for the update rollout.
func (h *Hub) Helpers() []HelperInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]HelperInfo, 0, len(h.conns))
	for id, c := range h.conns {
		out = append(out, HelperInfo{ID: id, Version: c.hello.AgentVersion, Arch: c.hello.Arch, Level: c.hello.ProtocolLevel, Host: c.host})
	}
	return out
}

// Hello returns what a connected helper said about itself when it connected.
func (h *Hub) Hello(id uuid.UUID) (proto.Hello, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.conns[id]
	if c == nil {
		return proto.Hello{}, false
	}
	return c.hello, true
}

// AnswersIn is how long the server's helper took to answer the last ping, and
// whether there is a connection that has answered one.
func (h *Hub) AnswersIn(id uuid.UUID) (time.Duration, bool) {
	h.mu.Lock()
	c := h.conns[id]
	h.mu.Unlock()
	if c == nil {
		return 0, false
	}
	n := c.rtt.Load()
	return time.Duration(n), n > 0
}

// ConnectedSince tells when the server's current helper connection
// started, and whether there is one.
func (h *Hub) ConnectedSince(id uuid.UUID) (time.Time, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.conns[id]
	if c == nil {
		return time.Time{}, false
	}
	return c.since, true
}

// Connected reports whether the server's helper is connected right now.
func (h *Hub) Connected(id uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.conns[id]
	return ok
}

// Disconnect tells the server's helper to stop for good (its server was
// removed) and closes the connection.
func (h *Hub) Disconnect(id uuid.UUID) {
	h.mu.Lock()
	c := h.conns[id]
	delete(h.conns, id)
	h.mu.Unlock()
	if c == nil {
		return
	}
	_ = c.send(context.Background(), proto.TypeBye, proto.Bye{Reason: "server removed"})
	// Closing waits (up to 5 s) for the helper's close reply; do it in the
	// background so the person removing the server is not kept waiting.
	go func() {
		_ = c.ws.Close(websocket.StatusNormalClosure, "server removed")
		c.cancel()
	}()
}

func (h *Hub) welcome(id uuid.UUID) proto.Welcome {
	w := proto.Welcome{ServerID: id.String(), MetricsIntervalSec: int(h.d.MetricsInterval / time.Second)}
	if h.d.MetricsInterval < time.Second {
		w.MetricsIntervalMs = int(h.d.MetricsInterval / time.Millisecond)
	}
	w.Address = h.address()
	return w
}

// address is the current helper address, with the older ones that still
// work, or nil when none is known.
func (h *Hub) address() *proto.Address {
	u := h.d.helperURL()
	if u == "" {
		return nil
	}
	a := &proto.Address{ControlURL: u, ConnectURL: connectURL(u)}
	if h.d.HelperOlderURLs != nil {
		for _, o := range h.d.HelperOlderURLs() {
			if c := connectURL(o); c != "" && c != a.ConnectURL {
				a.Older = append(a.Older, c)
			}
		}
	}
	return a
}

// AnnounceAddress tells every connected helper the current helper address,
// after the control server moved. A helper that is offline learns it when it
// next connects, from Welcome.
func (h *Hub) AnnounceAddress() {
	a := h.address()
	if a == nil {
		return
	}
	h.mu.Lock()
	conns := make([]*conn, 0, len(h.conns))
	for _, c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.Unlock()
	for _, c := range conns {
		c := c
		go func() { _ = c.send(context.Background(), proto.TypeAddress, a) }()
	}
}

// ConnectHandler serves GET /connect. It requires a client certificate issued
// by our CA for a server that exists, is not removed, and whose current
// certificate serial matches.
func (h *Hub) ConnectHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
			http.Error(w, "a helper certificate is required", http.StatusForbidden)
			return
		}
		leaf := r.TLS.VerifiedChains[0][0]
		id, err := pki.ServerIDFromCert(leaf)
		if err != nil {
			http.Error(w, "not a helper certificate", http.StatusForbidden)
			return
		}
		srv, err := h.d.Servers.GetAny(r.Context(), id)
		serial := leaf.SerialNumber.Text(16)
		known := err == nil && srv.CertSerial == serial
		if err == nil && !known {
			// The certificate a renewal replaced stays valid until the helper
			// first connects with the new one (#43).
			known, err = h.previousSerial(r.Context(), id, serial)
		}
		switch {
		case errors.Is(err, servers.ErrNotFound) || (err == nil && (srv.RemovedAt != nil || !known)):
			http.Error(w, "this server was removed or its certificate was replaced", proto.StatusRemoved)
			return
		case err != nil:
			// Not a verdict on the helper: it must retry, not stop.
			h.d.Logf("Could not check helper %s: %v", id, err)
			http.Error(w, "the control server could not check this helper right now", http.StatusServiceUnavailable)
			return
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		ws.SetReadLimit(proto.HubReadLimit)
		// The address the helper connects from is the server's public address
		// (its apps' temporary addresses are built from it).
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			h.saveAddress(r.Context(), id, host)
		}
		// Connected with the current certificate: the one a renewal replaced
		// is no longer needed, and stops being accepted.
		if srv.CertSerial == serial {
			_, _ = h.d.Pool.Exec(r.Context(), `update servers set cert_serial_prev = null where id = $1 and cert_serial = $2 and cert_serial_prev is not null`, id, serial)
		}
		h.serve(r.Context(), id, ws, r.TLS.ServerName, leaf)
	})
}

// saveAddress keeps the address a helper connects from as its server's
// public address. When it changed from an earlier one, the DNS records
// Stackstead made for the server are moved to it (#1082): the old address
// may belong to someone else now.
func (h *Hub) saveAddress(ctx context.Context, id uuid.UUID, ip string) {
	var old *string
	err := h.d.Pool.QueryRow(ctx, `update servers sv set public_ip = $2 from servers prev
		where sv.id = $1 and prev.id = sv.id and sv.public_ip is distinct from $2
		returning prev.public_ip`, id, ip).Scan(&old)
	if err == nil && old != nil && h.d.OnAddress != nil {
		h.d.OnAddress(id)
	}
}

func (h *Hub) serve(parent context.Context, id uuid.UUID, ws *websocket.Conn, host string, leaf *x509.Certificate) {
	// The request's context ends with the control server's run context, so
	// a shutdown ends every helper connection too (#47).
	ctx, cancel := context.WithCancel(parent)
	go func() {
		// A read whose context ends waits for a close handshake the helper
		// may never answer; on shutdown the socket is closed at once.
		select {
		case <-parent.Done():
			_ = ws.CloseNow()
		case <-ctx.Done():
		}
	}()
	defer cancel()
	c := &conn{ws: ws, cancel: cancel, host: host, live: proto.NewLiveness()}
	defer func() { _ = ws.CloseNow() }()

	hctx, hcancel := context.WithTimeout(ctx, helloTimeout)
	_, b, err := ws.Read(hctx)
	hcancel()
	if err != nil {
		return
	}
	env, err := proto.Decode(b)
	if err != nil || env.Type != proto.TypeHello {
		_ = ws.Close(websocket.StatusPolicyViolation, "expected hello")
		return
	}
	var hello proto.Hello
	_ = json.Unmarshal(env.Body, &hello)
	c.hello = hello
	if err := h.d.Servers.ApplyHello(ctx, id, hello, h.d.Now()); err != nil {
		return
	}
	if len(hello.BackupKey) > 0 {
		if kept, err := h.d.Servers.SaveBackupKey(ctx, id, hello.BackupKey); err != nil {
			h.d.Logf("helper %s: could not save its backup key: %v", id, err)
		} else if !kept {
			h.d.Logf("helper %s sent a different backup key; the first one is kept until the server is removed", id)
		}
	}
	if hello.Firewall != nil {
		if err := h.d.Servers.SaveFirewall(ctx, id, *hello.Firewall); err != nil {
			h.d.Logf("helper %s: could not save what it found in the server's firewall: %v", id, err)
		}
	}
	if err := c.send(ctx, proto.TypeWelcome, h.welcome(id)); err != nil {
		return
	}
	if h.d.OnHello != nil {
		h.d.OnHello(id)
	}

	// One live connection per server: a newer one replaces an older one. The
	// old connection is taken out under the lock but closed outside it, because
	// closing waits for the other side and must not stall the hub.
	h.mu.Lock()
	old := h.conns[id]
	c.since = time.Now()
	h.conns[id] = c
	h.mu.Unlock()
	if old != nil {
		go func() {
			old.cancel()
			_ = old.ws.Close(websocket.StatusGoingAway, "replaced by a newer connection")
		}()
	}
	defer func() {
		h.mu.Lock()
		if h.conns[id] == c {
			delete(h.conns, id)
		}
		// A copy this connection carried cannot go on: its frames or its
		// credit went with it. Both sides are told, so neither waits.
		var broken []*relay
		for _, r := range h.relays {
			if r.q != nil && (r.from.server == id || r.to.server == id) {
				broken = append(broken, r)
			}
		}
		h.mu.Unlock()
		for _, r := range broken {
			go h.breakRelay(r, "a server's connection to the control server ended during the copy")
		}
		if h.d.OnGone != nil {
			h.d.OnGone(id)
		}
	}()

	// Re-check after registering: if the server was removed between the
	// certificate check and now, its Disconnect may have found nothing to close.
	// Only a server that is really gone gets bye, which stops its helper for
	// good. A failed lookup (the database restarting, the pool full) closes
	// with "try again later", so the helper reconnects.
	srv, err := h.d.Servers.GetAny(ctx, id)
	switch {
	case errors.Is(err, servers.ErrNotFound) || err == nil && srv.RemovedAt != nil:
		h.bye(ctx, c)
		return
	case err != nil && ctx.Err() != nil:
		// The control server is shutting down: the socket is closed at
		// once (above), with no close handshake to wait for (#47).
		return
	case err != nil:
		h.d.Logf("helper %s: could not re-check the server after connecting: %v", id, err)
		_ = c.ws.Close(websocket.StatusTryAgainLater, "temporary problem on the control server")
		c.cancel()
		return
	}

	go h.keepAlive(ctx, c)
	var touched time.Time // when last_seen_at was last written for a message other than a ping or metrics
	for {
		c.live.Waiting()
		typ, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		c.live.Got()
		if typ == websocket.MessageBinary {
			sid, p, err := proto.DecodeFrame(b)
			if err != nil {
				continue
			}
			h.mu.Lock()
			r := h.relays[relayEnd{id, sid}]
			h.mu.Unlock()
			switch {
			case r != nil && r.q != nil:
				select {
				case <-r.done: // stopped: what still comes is dropped
				default:
					if !r.q.Put(p) {
						h.d.Logf("helper %s sent an image copy past its window; the copy was stopped", id)
						go h.breakRelay(r, "the copy was sent faster than it was taken")
					}
				}
			case r != nil:
				if err := h.SendFrame(ctx, r.to.server, r.to.stream, p); err != nil {
					h.d.Logf("relaying a copy from %s to %s: %v", id, r.to.server, err)
				}
			case h.d.OnFrame != nil:
				h.d.OnFrame(id, sid, p)
			}
			continue
		}
		env, err := proto.Decode(b)
		if err != nil {
			continue
		}
		switch env.Type {
		case proto.TypeRenew:
			var rq proto.Renew
			if json.Unmarshal(env.Body, &rq) != nil {
				continue
			}
			_ = c.send(ctx, proto.TypeRenewed, h.renew(ctx, id, leaf, rq))
		case proto.TypeMetrics, proto.TypePing:
			// Every message checks the server still exists; a removed server's
			// helper is told to stop and nothing more is stored.
			alive, err := h.d.Servers.Touch(ctx, id, h.d.Now())
			if err != nil {
				continue
			}
			if !alive {
				h.bye(ctx, c)
				return
			}
			if env.Type == proto.TypePing {
				_ = c.send(ctx, proto.TypePong, struct{}{})
				continue
			}
			var m proto.Metrics
			if json.Unmarshal(env.Body, &m) != nil {
				continue
			}
			if now := h.d.Now(); m.At.Before(now.Add(-sampleBehind)) || m.At.After(now.Add(sampleAhead)) {
				m.At = now // no time, or a skewed clock's
			}
			_ = metrics.Insert(ctx, h.d.Pool, id, m)
			_ = metrics.InsertContainers(ctx, h.d.Pool, id, m.At, m.Containers)
			_ = metrics.InsertPeakFinals(ctx, h.d.Pool, id, m.PeakFinals)
			_ = metrics.InsertDeaths(ctx, h.d.Pool, id, m.Deaths)
			_ = metrics.InsertOOMKills(ctx, h.d.Pool, id, m.At, time.Now(), m.OOMKills)
			_ = metrics.InsertStoppedCopiesLogged(ctx, h.d.Pool, id, m.StoppedCopies, h.d.StoppedCleaner, h.d.Logf)
			_ = metrics.InsertSites(ctx, h.d.Pool, id, m.At, m.Sites)
			_ = metrics.InsertLogCounts(ctx, h.d.Pool, id, m.LogCounts)
			_ = metrics.InsertDatabases(ctx, h.d.Pool, id, m.At, m.Databases)
		default:
			// Any message proves the helper is there (#1953): a helper busy with
			// a long step may send its sample or ping late, but its job output or
			// report still arrives. At most one write in TouchEvery.
			if now := h.d.Now(); now.Sub(touched) >= TouchEvery {
				touched = now
				if alive, err := h.d.Servers.Touch(ctx, id, now); err == nil && !alive {
					h.bye(ctx, c)
					return
				}
			}
			if h.relayBack(id, env) {
				continue
			}
			if h.d.OnMessage != nil {
				h.d.OnMessage(ctx, id, env)
			}
		}
	}
}

// TouchEvery is the most often a message other than a ping or metrics writes
// when the helper was last heard from.
const TouchEvery = 5 * time.Second

// keepAlive pings the helper every PingInterval and drops the connection
// when an answer does not come within PingTimeout: on a half-open
// connection reads never fail, and the helper would count as connected
// while everything sent to it is lost (#47). Every helper answers: the
// WebSocket library replies to pings while it reads.
func (h *Hub) keepAlive(ctx context.Context, c *conn) {
	t := time.NewTicker(h.d.PingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		// Said from here, not the read loop, so a helper hears from this
		// side while its read loop is busy (#1136). Older helpers ignore it.
		c.sayAlive(ctx)
		pctx, cancel := context.WithTimeout(ctx, h.d.PingTimeout)
		began := time.Now()
		err := c.ws.Ping(pctx)
		cancel()
		if err == nil {
			c.rtt.Store(max(1, int64(time.Since(began))))
		}
		if err != nil {
			// Busy, or still sending: not dead. A half-open connection is
			// quiet while this side waits to read.
			if !c.live.Dead(h.d.PingInterval + h.d.PingTimeout) {
				continue
			}
			if ctx.Err() == nil {
				h.d.Logf("helper connection %s did not answer a ping in %s; dropping it so the helper reconnects", c.host, h.d.PingTimeout)
			}
			c.cancel()
			_ = c.ws.CloseNow()
			return
		}
	}
}

// bye tells a helper its server is gone and closes the connection in the background.
func (h *Hub) bye(ctx context.Context, c *conn) {
	_ = c.send(ctx, proto.TypeBye, proto.Bye{Reason: "server removed"})
	go func() {
		_ = c.ws.Close(websocket.StatusNormalClosure, "server removed")
		c.cancel()
	}()
}

// renew signs a helper's new certificate request for the server this
// connection belongs to (never a name from the request), and makes it the
// server's current certificate. The one the helper connects with stays
// valid until it first connects with the new one, so a helper that never
// saves the new certificate keeps working and asks again (#43).
func (h *Hub) renew(ctx context.Context, id uuid.UUID, leaf *x509.Certificate, rq proto.Renew) proto.Renewed {
	if leaf == nil || h.d.CA == nil {
		return proto.Renewed{Error: "this connection cannot renew its certificate"}
	}
	// Only a certificate close to its end is renewed, as the helper asks: a
	// stolen key cannot mint itself a fresh 90 days the day it is taken
	// (#1067 review). A day's slack covers a helper clock a little ahead.
	if left := leaf.NotAfter.Sub(h.d.Now()); left > proto.RenewBefore+24*time.Hour {
		return proto.Renewed{Error: "this certificate is not due for renewal yet"}
	}
	certPEM, serial, err := h.d.CA.SignHelperCSR([]byte(rq.CSRPEM), id, HelperCertTTL)
	if err != nil {
		return proto.Renewed{Error: "the certificate request is not valid"}
	}
	old := leaf.SerialNumber.Text(16)
	tag, err := h.d.Pool.Exec(ctx, `update servers set cert_serial = $2, cert_serial_prev = $3
		where id = $1 and removed_at is null and (cert_serial = $3 or cert_serial_prev = $3)`, id, serial, old)
	if err != nil {
		h.d.Logf("helper %s: could not renew its certificate: %v", id, err)
		return proto.Renewed{Error: "the control server could not save the new certificate; try again later"}
	}
	if tag.RowsAffected() != 1 {
		return proto.Renewed{Error: "this certificate is no longer this server's"}
	}
	h.d.Logf("helper %s: certificate renewed until %s", id, h.d.Now().Add(HelperCertTTL).Format("2006-01-02"))
	return proto.Renewed{CertPEM: string(certPEM)}
}

// previousSerial reports whether serial is the certificate a renewal
// replaced, still accepted until the helper connects with the new one.
func (h *Hub) previousSerial(ctx context.Context, id uuid.UUID, serial string) (bool, error) {
	var prev string
	err := h.d.Pool.QueryRow(ctx, `select coalesce(cert_serial_prev, '') from servers where id = $1`, id).Scan(&prev)
	if err != nil {
		return false, err
	}
	return prev != "" && prev == serial, nil
}
