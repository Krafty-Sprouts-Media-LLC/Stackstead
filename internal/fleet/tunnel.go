// Database tunnels on the control server's side. A tunnel is a stream over a
// helper's connection: bytes travel as binary frames tagged with the stream
// id, so nothing opens on the server. A tunnel closes when either side ends
// it, after 30 minutes without use, or after 8 hours.
package fleet

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Tunnel limits (design section 7).
const (
	TunnelIdle       = 30 * time.Minute
	TunnelMax        = 8 * time.Hour
	TunnelsPerPerson = 4
)

// FrameSender sends messages and binary frames to helpers (the Hub).
type FrameSender interface {
	Send(ctx context.Context, serverID uuid.UUID, typ string, body any) error
	SendFrame(ctx context.Context, serverID uuid.UUID, streamID uint32, p []byte) error
}

// Tunnels keeps the open tunnels.
type Tunnels struct {
	hub  FrameSender
	Idle time.Duration // zero means TunnelIdle
	Max  time.Duration // zero means TunnelMax

	mu      sync.Mutex
	next    uint32
	streams map[uint32]*Stream
}

// NewTunnels returns an empty set of tunnels over hub.
func NewTunnels(hub FrameSender) *Tunnels {
	return &Tunnels{hub: hub, streams: map[uint32]*Stream{}}
}

// Stream is one open tunnel.
type Stream struct {
	t      *Tunnels
	id     uint32
	server uuid.UUID
	owner  string
	in     *proto.Queue  // bytes from the database, never waited on by the hub (#100)
	send   *proto.Window // computer -> database credit, kept once the helper acknowledges (#100)
	flow   atomic.Bool   // the helper keeps to the window
	full   atomic.Bool   // the queue overflowed; the stream is ending
	read   int           // bytes the computer took since the last acknowledgement
	done   chan struct{}
	once   sync.Once
	mu     sync.Mutex
	reason string
	used   chan struct{}
	opened time.Time // when it was asked for, to tell which connection carried it
	// What the open tunnels list says of it (#116): the database part it
	// reaches, who opened it and from where. label and from are set by
	// Describe, under t.mu.
	service string
	label   string
	from    string
}

// OpenTunnel is one open tunnel as the list of a database's open tunnels
// says it (#116). Owner is the person's id, for showing a person only
// their own.
type OpenTunnel struct {
	ID       uint32    `json:"id"`
	Owner    string    `json:"-"`
	By       string    `json:"by"`
	From     string    `json:"from"`
	OpenedAt time.Time `json:"openedAt"`
}

// Describe says who opened s and from where, for the list of open tunnels.
func (s *Stream) Describe(label, from string) {
	s.t.mu.Lock()
	defer s.t.mu.Unlock()
	s.label, s.from = label, from
}

// OpenTo lists the tunnels open now to a database part, oldest first.
func (t *Tunnels) OpenTo(serviceID string) []OpenTunnel {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []OpenTunnel{}
	for _, s := range t.streams {
		if s.service == serviceID {
			out = append(out, OpenTunnel{ID: s.id, Owner: s.owner, By: s.label, From: s.from, OpenedAt: s.opened})
		}
	}
	slices.SortFunc(out, func(a, b OpenTunnel) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// ErrClosed means the tunnel has ended.
var ErrClosed = errors.New("the tunnel is closed")

// ErrTooManyTunnels means the person already has TunnelsPerPerson open.
var ErrTooManyTunnels = errors.New("too many tunnels open")

// Open asks the server's helper to connect a new stream to a database copy's
// port. owner names the person, for the per-person limit: a person with
// TunnelsPerPerson open gets ErrTooManyTunnels. The limit is checked and the
// place taken under one lock, so opens at once cannot all pass (#102).
func (t *Tunnels) Open(ctx context.Context, server uuid.UUID, serviceID string, port int, owner string) (*Stream, error) {
	t.mu.Lock()
	if t.countLocked(owner) >= TunnelsPerPerson {
		t.mu.Unlock()
		return nil, ErrTooManyTunnels
	}
	t.next++
	id := t.next
	s := &Stream{t: t, id: id, server: server, owner: owner, in: proto.NewQueue(proto.TunnelQueueMax), send: proto.NewWindow(proto.TunnelWindow), done: make(chan struct{}), used: make(chan struct{}, 1), opened: time.Now(), service: serviceID}
	t.streams[id] = s
	t.mu.Unlock()
	if err := t.hub.Send(ctx, server, proto.TypeTunnelOpen, proto.TunnelOpen{StreamID: id, ServiceID: serviceID, Port: port, Window: proto.TunnelWindow}); err != nil {
		s.end("the server is not connected", false)
		return nil, err
	}
	go s.watch()
	return s, nil
}

// connectedSince tells when a server's current helper connection started
// (the Hub).
type connectedSince interface {
	ConnectedSince(server uuid.UUID) (time.Time, bool)
}

// ServerGone ends the tunnels a helper connection carried, once that
// connection ended (the Hub's OnGone): the helper closed its side with it,
// so their places are freed now rather than after the idle timer (#1138).
// When the helper is already back on a newer connection, tunnels opened
// over the newer one stay open.
func (t *Tunnels) ServerGone(server uuid.UUID) {
	var since time.Time
	if c, ok := t.hub.(connectedSince); ok {
		since, _ = c.ConnectedSince(server)
	}
	t.mu.Lock()
	var gone []*Stream
	for _, s := range t.streams {
		if s.server == server && (since.IsZero() || s.opened.Before(since)) {
			gone = append(gone, s)
		}
	}
	t.mu.Unlock()
	// When the helper is back, it is told too: a stream that reached its
	// newer connection in the moment of the reconnect is closed there.
	for _, s := range gone {
		s.end("the server's connection to the control server ended", !since.IsZero())
	}
}

// Count is how many tunnels a person has open.
func (t *Tunnels) Count(owner string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.countLocked(owner)
}

// countLocked is Count with t.mu held.
func (t *Tunnels) countLocked(owner string) int {
	n := 0
	for _, s := range t.streams {
		if s.owner == owner {
			n++
		}
	}
	return n
}

// Frame takes bytes a helper sent for a stream (from the Hub's OnFrame). It
// runs on the hub's read loop for that server, so it never waits (#100): a
// helper keeps to the window, and one that does not ends its stream.
func (t *Tunnels) Frame(server uuid.UUID, id uint32, p []byte) {
	t.mu.Lock()
	s := t.streams[id]
	t.mu.Unlock()
	if s == nil || s.server != server {
		return // not a stream of this server
	}
	s.touch()
	if !s.in.Put(p) && s.full.CompareAndSwap(false, true) {
		// end tells the helper, which is a send: not on the read loop.
		go s.end("the computer is not reading fast enough", true)
	}
}

// Handle takes tunnel messages from helpers (a stream they ended).
func (t *Tunnels) Handle(_ context.Context, server uuid.UUID, env proto.Envelope) {
	if env.Type == proto.TypeTunnelAck {
		var a proto.TunnelAck
		if json.Unmarshal(env.Body, &a) != nil {
			return
		}
		if s := t.stream(server, a.StreamID); s != nil {
			s.flow.Store(true)
			s.send.Give(a.Bytes)
		}
		return
	}
	if env.Type != proto.TypeTunnelClose {
		return
	}
	var c proto.TunnelClose
	if json.Unmarshal(env.Body, &c) != nil {
		return
	}
	t.mu.Lock()
	s := t.streams[c.StreamID]
	t.mu.Unlock()
	if s != nil && s.server == server {
		reason := c.Reason
		if reason == "" {
			reason = "the database closed the connection"
		}
		s.end(reason, false)
	}
}

func (s *Stream) touch() {
	select {
	case s.used <- struct{}{}:
	default:
	}
}

// watch closes the stream when it is unused for too long, or too old.
func (s *Stream) watch() {
	idle, maxAge := s.t.Idle, s.t.Max
	if idle == 0 {
		idle = TunnelIdle
	}
	if maxAge == 0 {
		maxAge = TunnelMax
	}
	end := time.NewTimer(maxAge)
	defer end.Stop()
	quiet := time.NewTimer(idle)
	defer quiet.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-s.used:
			if !quiet.Stop() {
				<-quiet.C
			}
			quiet.Reset(idle)
		case <-quiet.C:
			s.end("closed after 30 minutes without use", true)
			return
		case <-end.C:
			s.end("closed after 8 hours; open a new one to keep going", true)
			return
		}
	}
}

// Send passes bytes from the person's computer to the database.
func (s *Stream) Send(ctx context.Context, p []byte) error {
	select {
	case <-s.done:
		return ErrClosed
	default:
	}
	s.touch()
	if s.flow.Load() {
		if err := s.send.Wait(ctx, s.done); err != nil {
			if errors.Is(err, proto.ErrStreamDone) {
				return ErrClosed
			}
			return err
		}
	}
	// Counted from the start, so credit is right once the helper says it
	// keeps to the window.
	s.send.Add(proto.FrameCost(len(p)))
	return s.t.hub.SendFrame(ctx, s.server, s.id, p)
}

// Recv waits for bytes from the database, and gives the helper credit back
// as the computer takes them. Bytes that arrived before the tunnel ended are
// still handed out. One reader at a time.
func (s *Stream) Recv(ctx context.Context) ([]byte, error) {
	p, err := s.in.Get(ctx, s.done)
	if errors.Is(err, proto.ErrStreamDone) {
		return nil, ErrClosed
	}
	if err != nil {
		return nil, err
	}
	s.read += proto.FrameCost(len(p))
	if s.read >= proto.TunnelAckEvery && s.flow.Load() {
		n := s.read
		s.read = 0
		_ = s.t.hub.Send(ctx, s.server, proto.TypeTunnelAck, proto.TunnelAck{StreamID: s.id, Bytes: n})
	}
	return p, nil
}

// Done is closed when the tunnel ends.
func (s *Stream) Done() <-chan struct{} { return s.done }

// Reason says why the tunnel ended.
func (s *Stream) Reason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reason
}

// Close ends the tunnel from this side and tells the helper.
func (s *Stream) Close(reason string) { s.end(reason, true) }

func (s *Stream) end(reason string, tell bool) {
	s.once.Do(func() {
		s.mu.Lock()
		s.reason = reason
		s.mu.Unlock()
		s.t.mu.Lock()
		delete(s.t.streams, s.id)
		s.t.mu.Unlock()
		// The helper is told first, so whoever waits on Done can count on it.
		if tell {
			_ = s.t.hub.Send(context.Background(), s.server, proto.TypeTunnelClose, proto.TunnelClose{StreamID: s.id, Reason: reason})
		}
		close(s.done)
	})
}

// stream returns an open stream of server, or nil.
func (t *Tunnels) stream(server uuid.UUID, id uint32) *Stream {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s := t.streams[id]; s != nil && s.server == server {
		return s
	}
	return nil
}
