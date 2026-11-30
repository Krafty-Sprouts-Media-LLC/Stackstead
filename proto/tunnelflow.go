// Flow control for byte streams that share a helper's connection (#100).
// A sender may have at most a window of bytes the other side has not yet
// acknowledged; the receiver queues frames without ever waiting, and
// acknowledges them as they are consumed. So a slow reader slows its own
// stream down, back to the database's socket, and never the connection
// every other message rides on.
package proto

import (
	"context"
	"errors"
	"sync"
)

const (
	// TunnelWindow is how many unacknowledged bytes a tunnel sender may
	// have in flight. At 50 ms between the servers that is about 20 MB/s.
	TunnelWindow = 1 << 20
	// TunnelAckEvery is how many consumed bytes a receiver gathers before
	// it acknowledges them.
	TunnelAckEvery = TunnelWindow / 4
	// TunnelQueueMax bounds a receiver's queue. Windows and queues count a
	// frame by FrameCost, so a sender that keeps to the window never comes
	// near it, whatever its frame sizes; one that does not is ended.
	TunnelQueueMax = 4 * TunnelWindow
	// MinFrameCost is what the smallest frame counts for in a queue, so a
	// flood of tiny frames is bounded too.
	MinFrameCost = 256
)

// ErrStreamDone means the stream ended while waiting.
var ErrStreamDone = errors.New("the stream has ended")

// Window counts bytes sent and not yet acknowledged. A zero size never waits.
type Window struct {
	mu   sync.Mutex
	size int
	out  int
	wake chan struct{}
}

// NewWindow returns a window of size bytes (0: no limit).
func NewWindow(size int) *Window { return &Window{size: size, wake: make(chan struct{})} }

// Wait returns once there is room to send (at least one byte of credit),
// or when done closes or ctx ends. A frame larger than the room left may
// still go: the window bounds what is in flight to a window plus a frame.
func (w *Window) Wait(ctx context.Context, done <-chan struct{}) error {
	for {
		w.mu.Lock()
		if w.size == 0 || w.out < w.size {
			w.mu.Unlock()
			return nil
		}
		wake := w.wake
		w.mu.Unlock()
		select {
		case <-wake:
		case <-done:
			return ErrStreamDone
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Add counts n bytes sent.
func (w *Window) Add(n int) {
	w.mu.Lock()
	w.out += n
	w.mu.Unlock()
}

// Give takes back n acknowledged bytes and wakes any waiting sender.
func (w *Window) Give(n int) {
	if n <= 0 {
		return
	}
	w.mu.Lock()
	w.out -= n
	if w.out < 0 {
		w.out = 0
	}
	close(w.wake)
	w.wake = make(chan struct{})
	w.mu.Unlock()
}

// Queue holds received frames in order, bounded in bytes. Put never waits.
type Queue struct {
	mu    sync.Mutex
	items [][]byte
	cost  int
	max   int
	ready chan struct{}
}

// NewQueue returns an empty queue of at most max bytes.
func NewQueue(max int) *Queue { return &Queue{max: max, ready: make(chan struct{}, 1)} }

// FrameCost is what a frame of n bytes counts for in windows, queues and
// acknowledgements: at least MinFrameCost.
func FrameCost(n int) int { return max(n, MinFrameCost) }

func frameCost(p []byte) int { return FrameCost(len(p)) }

// Put adds a frame, or reports false (and keeps nothing) when it would take
// the queue over its limit.
func (q *Queue) Put(p []byte) bool {
	c := frameCost(p)
	q.mu.Lock()
	if q.cost+c > q.max {
		q.mu.Unlock()
		return false
	}
	q.items = append(q.items, p)
	q.cost += c
	q.mu.Unlock()
	select {
	case q.ready <- struct{}{}:
	default:
	}
	return true
}

// Get returns the oldest frame, waiting for one. Frames already queued are
// still handed out after done closes, so the last bytes before an end are
// not lost; then it reports ErrStreamDone.
func (q *Queue) Get(ctx context.Context, done <-chan struct{}) ([]byte, error) {
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			p := q.items[0]
			q.items[0] = nil
			q.items = q.items[1:]
			q.cost -= frameCost(p)
			q.mu.Unlock()
			return p, nil
		}
		q.mu.Unlock()
		select {
		case <-q.ready:
		case <-done:
			q.mu.Lock()
			empty := len(q.items) == 0
			q.mu.Unlock()
			if empty {
				return nil, ErrStreamDone
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Streams sent to a helper (#1110): an upload's bytes, or an image copy's.
const (
	// InWindow is how many unacknowledged bytes may be on their way to a
	// helper on one such stream: about 80 MB/s at 50 ms between servers.
	InWindow = 4 << 20
	// InWindowMax bounds the window a helper accepts, whatever it is asked.
	InWindowMax = 64 << 20
)

// InQueueMax is how many bytes a receiver of a stream with window bytes
// queues before it ends the stream: the window plus a frame, with room to
// spare. A sender that keeps to the window never reaches it.
func InQueueMax(window int) int { return 2*window + 1<<20 }

// InAckEvery is how many consumed bytes a receiver of a stream with window
// bytes gathers before it acknowledges them.
func InAckEvery(window int) int { return max(window/4, 1) }

// Message size limits on the helper connection. A frame or message over
// the reader's limit ends the whole connection, so each side reads at
// least what the other may send: frames of 64 KiB, a 1 MiB text file as
// base64 in a job or its answer, a server's whole desired state.
const (
	// HelperReadLimit is the largest message a helper reads from the
	// control server (the WebSocket library's own default is 32 KiB).
	HelperReadLimit = 32 << 20
	// HubReadLimit is the largest message the control server reads from a
	// helper.
	HubReadLimit = 4 << 20
)
