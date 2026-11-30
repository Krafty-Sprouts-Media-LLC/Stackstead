// Telling a dead connection from a busy one (#1136). A WebSocket ping is
// answered only while the other side's read loop reads, and some of the
// read loop's work waits on purpose (an image copy, terminal output, a slow
// database), so an unanswered ping alone does not mean the connection is
// gone. It is dead when its own read loop is waiting for data and nothing
// has arrived for a while: what a half-open connection looks like.
package proto

import (
	"sync/atomic"
	"time"
)

// TypeAlive is sent by the control server on its own, away from its read
// loop, so a helper hears from it while that loop is busy. Older helpers
// ignore it.
const TypeAlive = "alive"

// Liveness is what a connection's read loop and its keep-alive share.
type Liveness struct {
	last atomic.Int64 // when anything last arrived, in Unix nanoseconds
	busy atomic.Bool  // the read loop is handling what arrived, not reading
}

// NewLiveness starts counting from now.
func NewLiveness() *Liveness {
	l := &Liveness{}
	l.last.Store(time.Now().UnixNano())
	return l
}

// Got is called by the read loop when something arrives.
func (l *Liveness) Got() {
	l.last.Store(time.Now().UnixNano())
	l.busy.Store(true)
}

// Waiting is called by the read loop just before it reads again.
func (l *Liveness) Waiting() { l.busy.Store(false) }

// Dead reports whether a connection whose ping went unanswered should be
// dropped: its read loop is waiting for data, and nothing arrived within
// quiet. A busy read loop is never the other side's fault.
func (l *Liveness) Dead(quiet time.Duration) bool {
	if l.busy.Load() {
		return false
	}
	return time.Since(time.Unix(0, l.last.Load())) > quiet
}
