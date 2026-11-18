// Database tunnels on the control server's side. A tunnel is a stream over a
// helper's connection: bytes travel as binary frames tagged with the stream
// id, so nothing opens on the server. A tunnel closes when either side ends
// it, after 30 minutes without use, or after 8 hours.
package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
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
	in     chan []byte
	done   chan struct{}
	once   sync.Once
	mu     sync.Mutex
	reason string
	used   chan struct{}
}

// ErrClosed means the tunnel has ended.
var ErrClosed = errors.New("the tunnel is closed")

// Open asks the server's helper to connect a new stream to a database copy's
// port. owner names the person, for the per-person limit.
func (t *Tunnels) Open(ctx context.Context, server uuid.UUID, serviceID string, port int, owner string) (*Stream, error) {
	t.mu.Lock()
	t.next++
	id := t.next
	s := &Stream{t: t, id: id, server: server, owner: owner, in: make(chan []byte, 64), done: make(chan struct{}), used: make(chan struct{}, 1)}
	t.streams[id] = s
	t.mu.Unlock()
	if err := t.hub.Send(ctx, server, proto.TypeTunnelOpen, proto.TunnelOpen{StreamID: id, ServiceID: serviceID, Port: port}); err != nil {
		s.end("the server is not connected", false)
		return nil, err
	}
	go s.watch()
	return s, nil
}

// Count is how many tunnels a person has open.
func (t *Tunnels) Count(owner string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for _, s := range t.streams {
		if s.owner == owner {
			n++
		}
	}
	return n
}

// Frame takes bytes a helper sent for a stream (from the Hub's OnFrame).
func (t *Tunnels) Frame(server uuid.UUID, id uint32, p []byte) {
	t.mu.Lock()
	s := t.streams[id]
	t.mu.Unlock()
	if s == nil || s.server != server {
		return // not a stream of this server
	}
	s.touch()
	select {
	case s.in <- p:
	case <-s.done:
	}
}

// Handle takes tunnel messages from helpers (a stream they ended).
func (t *Tunnels) Handle(_ context.Context, server uuid.UUID, env proto.Envelope) {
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
	return s.t.hub.SendFrame(ctx, s.server, s.id, p)
}

// Recv waits for bytes from the database.
func (s *Stream) Recv(ctx context.Context) ([]byte, error) {
	select {
	case p := <-s.in:
		return p, nil
	case <-s.done:
		return nil, ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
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
