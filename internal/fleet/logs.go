// Live service output on the control server's side. A service's helper is
// asked for its output only while at least one person is watching; lines
// are masked before anyone sees them, and the newest 500 (at most 1 MiB) are
// kept so someone opening the page sees what just happened. Lines and every
// buffer are limited in bytes, not only in count (#113).
package fleet

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/loglevel"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// RecentLines is how many lines are kept per service for new viewers.
const RecentLines = 500

// RecentBytes is how much text is kept per service for new viewers, so 500
// long lines cannot hold megabytes per watched service (#113).
const RecentBytes = 1 << 20

// ViewerMaxBytes is how much text may wait for one viewer; a viewer that
// does not keep up misses lines beyond it rather than growing memory.
const ViewerMaxBytes = 2 << 20

// Sender sends messages to helpers (the Hub).
type Sender interface {
	Send(ctx context.Context, serverID uuid.UUID, typ string, body any) error
}

// Logs fans helper output out to viewers.
type Logs struct {
	hub Sender

	mu     sync.Mutex
	topics map[string]*topic // server/service
}

type topic struct {
	server  uuid.UUID
	service string
	viewers map[*Viewer]bool
	recent  []proto.LogLine // as received; masked per viewer
	kept    int             // lineCost of recent
	// last is each copy's newest line, and had the same as its helper came
	// back: it sends the last 15 minutes again, which viewers have.
	last, had map[string]time.Time
}

// lineCost is what a line is counted as against a byte limit: its text and
// name, plus a little for the rest, so empty lines are not free.
func lineCost(l proto.LogLine) int { return len(l.Text) + len(l.Container) + 64 }

// Viewer is one person watching a service's output. Lines waiting for it
// are held in a queue limited by ViewerMaxBytes and handed to Lines one at
// a time.
type Viewer struct {
	Lines chan proto.LogLine
	logs  *Logs
	key   string
	mask  func(string) string
	once  sync.Once

	qmu    sync.Mutex
	queue  []proto.LogLine
	queued int           // lineCost of queue
	wake   chan struct{} // a line was queued
	done   chan struct{} // closed by Stop
}

// push queues a masked line for the viewer, or drops it when the viewer
// already has ViewerMaxBytes waiting: a viewer that does not keep up misses
// lines rather than slowing others or growing memory.
func (v *Viewer) push(l proto.LogLine) {
	c := lineCost(l)
	v.qmu.Lock()
	if v.queued+c > ViewerMaxBytes {
		v.qmu.Unlock()
		return
	}
	v.queue = append(v.queue, l)
	v.queued += c
	v.qmu.Unlock()
	select {
	case v.wake <- struct{}{}:
	default:
	}
}

// pump hands queued lines to Lines until Stop.
func (v *Viewer) pump() {
	for {
		select {
		case <-v.done:
			return
		case <-v.wake:
		}
		for {
			v.qmu.Lock()
			if len(v.queue) == 0 {
				v.queue = nil // let the drained array go
				v.qmu.Unlock()
				break
			}
			l := v.queue[0]
			v.queue[0] = proto.LogLine{}
			v.queue = v.queue[1:]
			v.qmu.Unlock()
			select {
			case v.Lines <- l:
			case <-v.done:
				return
			}
			v.qmu.Lock()
			v.queued -= lineCost(l)
			v.qmu.Unlock()
		}
	}
}

// NewLogs returns an empty set of log topics over hub.
func NewLogs(hub Sender) *Logs { return &Logs{hub: hub, topics: map[string]*topic{}} }

func key(server uuid.UUID, service string) string { return server.String() + "/" + service }

// Watch starts watching a service's output. mask hides secrets in each line.
// Call Stop when done.
func (l *Logs) Watch(ctx context.Context, server uuid.UUID, service string, mask func(string) string) *Viewer {
	k := key(server, service)
	v := &Viewer{Lines: make(chan proto.LogLine), logs: l, key: k, mask: mask, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go v.pump()
	l.mu.Lock()
	t := l.topics[k]
	first := t == nil
	if first {
		t = &topic{server: server, service: service, viewers: map[*Viewer]bool{}, last: map[string]time.Time{}}
		l.topics[k] = t
	}
	for _, line := range t.recent {
		line.Text = mask(line.Text)
		v.push(line)
	}
	t.viewers[v] = true
	l.mu.Unlock()
	if first {
		_ = l.hub.Send(ctx, server, proto.TypeLogsSubscribe, proto.LogsSubscribe{ServiceID: service})
	}
	return v
}

// HelperBack asks a helper that connected for every output still watched on
// its server: what it followed ended with its last connection, and nobody
// would ask again while someone watches (#2296).
func (l *Logs) HelperBack(ctx context.Context, server uuid.UUID) {
	l.mu.Lock()
	var ask []string
	for _, t := range l.topics {
		if t.server == server {
			t.had = maps.Clone(t.last)
			ask = append(ask, t.service)
		}
	}
	l.mu.Unlock()
	for _, service := range ask {
		_ = l.hub.Send(ctx, server, proto.TypeLogsSubscribe, proto.LogsSubscribe{ServiceID: service})
	}
}

// Stop ends watching; the last viewer to leave stops the helper sending.
func (v *Viewer) Stop() {
	v.once.Do(func() {
		close(v.done)
		l := v.logs
		l.mu.Lock()
		t := l.topics[v.key]
		last := false
		if t != nil {
			delete(t.viewers, v)
			if len(t.viewers) == 0 {
				delete(l.topics, v.key)
				last = true
			}
		}
		l.mu.Unlock()
		if last {
			_ = l.hub.Send(context.Background(), t.server, proto.TypeLogsUnsubscribe, proto.LogsUnsubscribe{ServiceID: t.service})
		}
	})
}

// Handle takes output lines from a helper.
func (l *Logs) Handle(_ context.Context, server uuid.UUID, env proto.Envelope) {
	if env.Type != proto.TypeLogLines {
		return
	}
	var ll proto.LogLines
	if json.Unmarshal(env.Body, &ll) != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.topics[key(server, ll.ServiceID)]
	if t == nil {
		return // nobody is watching, or not this server's service
	}
	ll.Lines = slices.DeleteFunc(ll.Lines, func(line proto.LogLine) bool {
		had, again := t.had[line.Container]
		return again && !line.At.After(had)
	})
	for _, line := range ll.Lines {
		if line.At.After(t.last[line.Container]) {
			t.last[line.Container] = line.At
		}
	}
	// Every line is cut to the limit (a helper that predates it sends lines
	// of any length) and carries a level. Helpers that predate levels send
	// none, and the level is read from the text before it is masked for
	// each viewer.
	for i := range ll.Lines {
		ll.Lines[i] = proto.CutLogLine(ll.Lines[i])
		if ll.Lines[i].Level == "" {
			ll.Lines[i].Level = loglevel.Classify(ll.Lines[i].Text)
		}
	}
	t.recent = append(t.recent, ll.Lines...)
	for _, line := range ll.Lines {
		t.kept += lineCost(line)
	}
	drop := 0
	for drop < len(t.recent) && (len(t.recent)-drop > RecentLines || t.kept > RecentBytes) {
		t.kept -= lineCost(t.recent[drop])
		drop++
	}
	if drop > 0 {
		// A fresh slice, so the dropped lines' text is not held by the array.
		t.recent = slices.Clone(t.recent[drop:])
	}
	for v := range t.viewers {
		for _, line := range ll.Lines {
			line.Text = v.mask(line.Text)
			v.push(line)
		}
	}
}
