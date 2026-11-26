// Live service output on the control server's side. A service's helper is
// asked for its output only while at least one person is watching; lines
// are masked before anyone sees them, and the newest 500 are kept so
// someone opening the page sees what just happened.
package fleet

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/loglevel"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// RecentLines is how many lines are kept per service for new viewers.
const RecentLines = 500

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
}

// Viewer is one person watching a service's output.
type Viewer struct {
	Lines chan proto.LogLine
	logs  *Logs
	key   string
	mask  func(string) string
	once  sync.Once
}

// NewLogs returns an empty set of log topics over hub.
func NewLogs(hub Sender) *Logs { return &Logs{hub: hub, topics: map[string]*topic{}} }

func key(server uuid.UUID, service string) string { return server.String() + "/" + service }

// Watch starts watching a service's output. mask hides secrets in each line.
// Call Stop when done.
func (l *Logs) Watch(ctx context.Context, server uuid.UUID, service string, mask func(string) string) *Viewer {
	k := key(server, service)
	v := &Viewer{Lines: make(chan proto.LogLine, RecentLines+100), logs: l, key: k, mask: mask}
	l.mu.Lock()
	t := l.topics[k]
	first := t == nil
	if first {
		t = &topic{server: server, service: service, viewers: map[*Viewer]bool{}}
		l.topics[k] = t
	}
	for _, line := range t.recent {
		line.Text = mask(line.Text)
		v.Lines <- line
	}
	t.viewers[v] = true
	l.mu.Unlock()
	if first {
		_ = l.hub.Send(ctx, server, proto.TypeLogsSubscribe, proto.LogsSubscribe{ServiceID: service})
	}
	return v
}

// Stop ends watching; the last viewer to leave stops the helper sending.
func (v *Viewer) Stop() {
	v.once.Do(func() {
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
	// Every line carries a level. Helpers that predate levels send none, and
	// the level is read from the text before it is masked for each viewer.
	for i := range ll.Lines {
		if ll.Lines[i].Level == "" {
			ll.Lines[i].Level = loglevel.Classify(ll.Lines[i].Text)
		}
	}
	t.recent = append(t.recent, ll.Lines...)
	if over := len(t.recent) - RecentLines; over > 0 {
		t.recent = t.recent[over:]
	}
	for v := range t.viewers {
		for _, line := range ll.Lines {
			line.Text = v.mask(line.Text)
			select {
			case v.Lines <- line:
			default: // a viewer that does not keep up misses lines rather than slowing others
			}
		}
	}
}
