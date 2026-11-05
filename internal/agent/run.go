// The run loop: sample on a timer whether connected or not, keep the connection
// open (reconnecting with backoff), send buffered samples oldest first, stop for
// good when the control server says the server was removed.
package agent

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/coder/websocket"
)

// BufferSize is how many samples are kept while offline (1 hour at 15 s).
const BufferSize = 240

var errBye = errors.New("server removed")

// RunOptions configure Run.
type RunOptions struct {
	StateDir  string
	Collector Collector
	// Backoff returns the wait before reconnect attempt n (0-based); nil means DefaultBackoff.
	Backoff func(attempt int) time.Duration
	Logf    func(string, ...any)
}

// DefaultBackoff is 1 s doubling to 60 s, with ±20% jitter.
func DefaultBackoff(attempt int) time.Duration {
	d := time.Second
	for i := 0; i < attempt && d < time.Minute; i++ {
		d *= 2
	}
	if d > time.Minute {
		d = time.Minute
	}
	jitter := 0.8 + rand.Float64()*0.4
	return time.Duration(float64(d) * jitter)
}

// ring keeps the newest BufferSize samples.
type ring struct {
	mu  sync.Mutex
	buf []proto.Metrics
}

func (r *ring) push(m proto.Metrics) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, m)
	if len(r.buf) > BufferSize {
		r.buf = r.buf[len(r.buf)-BufferSize:]
	}
}

func (r *ring) peek() (proto.Metrics, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.buf) == 0 {
		return proto.Metrics{}, false
	}
	return r.buf[0], true
}

func (r *ring) pop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.buf) > 0 {
		r.buf = r.buf[1:]
	}
}

// Run keeps the helper connected until ctx ends or the server is removed.
func Run(ctx context.Context, o RunOptions) error {
	if o.Backoff == nil {
		o.Backoff = DefaultBackoff
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	st, err := LoadState(o.StateDir)
	if err != nil {
		return err
	}
	u, err := url.Parse(st.ConnectURL)
	if err != nil {
		return fmt.Errorf("saved connect address is not valid: %w", err)
	}
	tlsCfg, err := clientTLS(o.StateDir, u.Hostname())
	if err != nil {
		return err
	}
	hello, err := o.Collector.Hello()
	if err != nil {
		return err
	}

	buf := &ring{}
	var interval atomic.Int64
	interval.Store(int64(15 * time.Second))
	fresh := make(chan struct{}, 1)
	changed := make(chan struct{}, 1) // the control server set a new interval
	go func() {                       // sample whether or not the control server is reachable
		for {
			if m, err := o.Collector.Sample(ctx); err == nil {
				buf.push(m)
				select {
				case fresh <- struct{}{}:
				default:
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-changed:
			case <-time.After(time.Duration(interval.Load())):
			}
		}
	}()

	attempt := 0
	for ctx.Err() == nil {
		start := time.Now()
		err := session(ctx, st.ConnectURL, tlsCfg, hello, buf, &interval, fresh, changed)
		if errors.Is(err, errBye) {
			o.Logf("The control server says this server was removed. The helper is stopping and will not reconnect.")
			return nil
		}
		if ctx.Err() != nil {
			break
		}
		if time.Since(start) > time.Minute {
			attempt = 0
		}
		o.Logf("Lost the connection to the control server (%v). Trying again.", err)
		select {
		case <-ctx.Done():
		case <-time.After(o.Backoff(attempt)):
		}
		attempt++
	}
	return nil
}

func session(ctx context.Context, connectURL string, tlsCfg *tls.Config, hello proto.Hello, buf *ring, interval *atomic.Int64, fresh, changed chan struct{}) error {
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	ws, res, err := websocket.Dial(dctx, connectURL, &websocket.DialOptions{HTTPClient: httpClient(tlsCfg)})
	if err != nil {
		// The verified control server says this server was removed (or its
		// certificate replaced) while the helper was offline: as final as a bye.
		// Any other refusal, such as 503 while it cannot check, is retried.
		if res != nil && res.StatusCode == proto.StatusRemoved {
			return errBye
		}
		return err
	}
	defer func() { _ = ws.CloseNow() }()
	sctx, scancel := context.WithCancel(ctx)
	defer scancel()

	send := func(typ string, body any) error {
		b, err := proto.Encode(typ, body)
		if err != nil {
			return err
		}
		wctx, c := context.WithTimeout(sctx, 10*time.Second)
		defer c()
		return ws.Write(wctx, websocket.MessageText, b)
	}
	if err := send(proto.TypeHello, hello); err != nil {
		return err
	}
	_, b, err := ws.Read(dctx)
	if err != nil {
		return err
	}
	env, err := proto.Decode(b)
	if err != nil {
		return err
	}
	if env.Type == proto.TypeBye {
		return errBye
	}
	var w proto.Welcome
	_ = json.Unmarshal(env.Body, &w)
	if d := int64(w.Interval()); interval.Swap(d) != d {
		select {
		case changed <- struct{}{}:
		default:
		}
	}

	readErr := make(chan error, 1)
	go func() {
		for {
			_, b, err := ws.Read(sctx)
			if err != nil {
				readErr <- err
				return
			}
			if env, err := proto.Decode(b); err == nil && env.Type == proto.TypeBye {
				readErr <- errBye
				return
			}
		}
	}()

	flush := func() error {
		for {
			m, ok := buf.peek()
			if !ok {
				return nil
			}
			if err := send(proto.TypeMetrics, m); err != nil {
				return err
			}
			buf.pop()
		}
	}
	if err := flush(); err != nil {
		return err
	}
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = ws.Close(websocket.StatusNormalClosure, "helper stopping")
			return ctx.Err()
		case err := <-readErr:
			return err
		case <-fresh:
			if err := flush(); err != nil {
				return err
			}
		case <-ping.C:
			if err := send(proto.TypePing, struct{}{}); err != nil {
				return err
			}
		}
	}
}

func httpClient(tlsCfg *tls.Config) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = tlsCfg
	return &http.Client{Transport: t}
}
