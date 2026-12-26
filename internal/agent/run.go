// The run loop: sample on a timer whether connected or not, keep the connection
// open (reconnecting with backoff), send buffered samples oldest first, stop for
// good when the control server says the server was removed. With a Reconciler
// it also runs apps: it applies desired state the control server sends, reports
// what runs (on connect and every 30 s) and reports scheduled job runs.
package agent

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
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
	// Reconciler runs apps on this server; nil when Docker is not available.
	Reconciler *Reconciler
	// DockerVersion is reported in Hello with the Reconciler.
	DockerVersion string
	// BinPath is the helper's own executable, which updates replace ("" turns updates off).
	BinPath string
	// Firewall is what CheckFirewall found when the helper started, sent in
	// every Hello; nil when it did not look.
	Firewall *proto.Firewall
	// OwnLog keeps the helper's own log (#880); own-log search jobs read
	// it, with or without Docker. nil answers that no log is kept.
	OwnLog *logkeep.Own
}

// RetryNewAddressEvery is how often a helper that fell back to the control
// server's old address tries the new one again (issue 882). It is a variable
// so tests can shorten it.
var RetryNewAddressEvery = 5 * time.Minute

// errRetryNew ends a connection made through a fallback address, so the
// helper tries the current address first again.
var errRetryNew = errors.New("trying the current control address again")

// PingEvery and PingTimeout: the helper pings the control server this often
// and reconnects when an answer does not come in time (#47).
const (
	PingEvery   = 30 * time.Second
	PingTimeout = 20 * time.Second
)

// ActualEvery is how often the helper reports what runs. A variable so tests can shorten it.
var ActualEvery = 30 * time.Second

// ProgressLimit is how long the main loop may go without finishing a turn, or Docker without
// answering a container listing, before the heartbeat stops: a wedged helper or a hung dockerd
// must not look alive (#1953). ActualTimeout is the deadline on the listing for one report, and
// UsageBudget how long reading every container's usage may take; a container not read in time
// says so, and the report is still sent. Variables so tests can shorten them.
var (
	ProgressLimit = 2 * time.Minute
	ActualTimeout = 90 * time.Second
	UsageBudget   = 60 * time.Second
	// SampleTimeout bounds one round of figures: a Docker that never answers
	// costs that round its parts' figures, never every round after (#2002).
	SampleTimeout = 3 * time.Minute
)

// HeartbeatEvery is how often the helper tells the control server it is there. It is kept well
// under fleet.OfflineAfter (45 s), and runs on its own goroutine: a slow Docker listing or a
// busy step in the main loop must not make a working helper look silent (#1953). A variable so
// tests can shorten it.
var HeartbeatEvery = 10 * time.Second

// HealEvery is how often the helper re-checks its services.
const HealEvery = 10 * time.Second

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

// ring keeps the newest BufferSize samples. Each has a number, so the one
// sent is taken out by its number: a full ring may drop the oldest sample
// while it is being sent, and the next, unsent one must stay (#47).
type ring struct {
	mu   sync.Mutex
	buf  []ringEntry
	next uint64
}

type ringEntry struct {
	id uint64
	m  proto.Metrics
}

func (r *ring) push(m proto.Metrics) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	r.buf = append(r.buf, ringEntry{r.next, m})
	if len(r.buf) > BufferSize {
		r.buf = slices.Clone(r.buf[len(r.buf)-BufferSize:])
	}
}

// peek returns the oldest sample and its number.
func (r *ring) peek() (proto.Metrics, uint64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.buf) == 0 {
		return proto.Metrics{}, 0, false
	}
	return r.buf[0].m, r.buf[0].id, true
}

// pop takes out sample id once it was sent; it does nothing when the ring
// already dropped it.
func (r *ring) pop(id uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.buf) > 0 && r.buf[0].id == id {
		r.buf = r.buf[1:]
	}
}

// keepAlive pings the control server every `every` and reports on the
// returned channel when an answer does not come within timeout: on a
// half-open connection writes still succeed, and samples would be sent
// into the void for many minutes (#47). The connection's read loop must be
// running, as it receives the answers.
func keepAlive(ctx context.Context, ws *websocket.Conn, every, timeout time.Duration, live *proto.Liveness) <-chan error {
	dead := make(chan error, 1)
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			pctx, cancel := context.WithTimeout(ctx, timeout)
			err := ws.Ping(pctx)
			cancel()
			if err != nil {
				// Busy, or still sending: not dead (#1136). A half-open
				// connection is quiet while this side waits to read.
				if !live.Dead(every + timeout) {
					continue
				}
				if ctx.Err() == nil {
					dead <- fmt.Errorf("the control server did not answer a ping within %s: %w", timeout, err)
				}
				return
			}
		}
	}()
	return dead
}

// keepFlushing writes kept output to disk every second and deletes days past
// LogKeep once at start and then daily, until ctx ends.
func keepFlushing(ctx context.Context, s *LogStore, logf func(string, ...any)) {
	flush := time.NewTicker(time.Second)
	defer flush.Stop()
	var pruned time.Time
	for {
		if time.Since(pruned) >= 24*time.Hour {
			s.Prune(LogKeep)
			pruned = time.Now()
		}
		select {
		case <-ctx.Done():
			_ = s.Flush()
			return
		case <-flush.C:
			if err := s.Flush(); err != nil {
				logf("Could not write kept app output to disk: %v", err)
			}
		}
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
	hello.Firewall = o.Firewall
	hello.Caps = helperCaps(o.Reconciler, o.DockerVersion)
	// Helpers that joined before backups existed make their key pair here.
	if bk, err := LoadOrCreateBackupKey(o.StateDir); err == nil {
		hello.BackupKey = bk.PublicKey().Bytes()
	} else {
		o.Logf("could not make the backup key pair, so backups will wait: %v", err)
	}
	// A version that just replaced another must reach the control server
	// within TrialPeriod, or the previous one comes back.
	up := Updater{BinPath: o.BinPath, HTTP: httpClient(tlsCfg)}
	if o.Reconciler != nil {
		up.Held = o.Reconciler.MoveHold
		up.Busy = o.Reconciler.BackupHold(time.Now)
	}
	trial := o.BinPath != "" && up.OnTrial()
	connected := make(chan struct{}, 1)
	restart := make(chan struct{})
	ctx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	if trial {
		go func() {
			if up.watchTrial(ctx, connected, TrialPeriod, trialRetry, o.Logf) {
				close(restart)
				cancelRun()
			}
		}()
	}
	rec := o.Reconciler
	if rec != nil {
		hello.ProtocolLevel = proto.ProtocolLevel
		hello.DockerVersion = o.DockerVersion
		rec.Logf = o.Logf
		if p, ok := rec.Proxy.(*Proxy); ok {
			p.Logf = o.Logf
		}
		go rec.Loop(ctx, HealEvery)
		go rec.KeepLease(ctx)
		go rec.ServeMoveEnd(ctx)
	}

	buf := &ring{}
	var sites *SiteReader
	var logs *LogStore
	if rec != nil {
		sites = rec.SiteReader()
		logs = &LogStore{Root: cmp.Or(rec.LogRoot, LogRoot)}
		rec.Logs = logs
		go rec.KeepLogs(ctx, logs, HealEvery)
		go keepFlushing(ctx, logs, o.Logf)
		// The proxy's errors, in the helper's own log (#1748).
		go rec.FollowProxyErrors(ctx, HealEvery)
	}
	var interval atomic.Int64
	interval.Store(int64(15 * time.Second))
	fresh := make(chan struct{}, 1)
	changed := make(chan struct{}, 1) // the control server set a new interval
	go func() {                       // sample whether or not the control server is reachable
		for {
			began := time.Now()
			if m, err := o.Collector.Sample(ctx); err == nil {
				if rec != nil {
					sctx, cancel := context.WithTimeout(ctx, SampleTimeout)
					m.Containers = rec.Containers(sctx)
					m.PeakFinals = rec.PeakFinals()
					m.Deaths = rec.TakeDeaths()
					m.StoppedCopies = rec.TakeStopped()
					if sites != nil {
						m.Sites, _ = sites.Read(sctx, rec.SiteHosts())
					}
					m.LogCounts = logs.Counts()
					m.Databases = rec.DatabaseStats(sctx)
					m.Own = rec.OwnUse(sctx)
					if rec.OOM != nil {
						m.OOMKills = rec.OOM.Sample(sctx)
					}
					cancel()
				}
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
			// Counted from when the round began, so a slow one is not followed
			// by the whole wait as well (#2464); never without a rest.
			case <-time.After(nextSample(time.Duration(interval.Load()), time.Since(began))):
			}
		}
	}()

	ls := newLinks(o.StateDir, st)
	attempt := 0
	for ctx.Err() == nil {
		start := time.Now()
		var err error
		cands := ls.candidates()
		for i, cu := range cands {
			host, herr := connectHost(cu)
			if herr == nil {
				var cfg *tls.Config
				if cfg, herr = clientTLS(o.StateDir, host); herr == nil {
					h := hello
					if rec != nil {
						h.MoveLease = rec.LeaseState()
					}
					if i > 0 {
						h.Link = &proto.LinkNote{Using: cu, Wanted: cands[0], Why: err.Error(), LastResort: ls.lastResort(cu)}
					}
					err = session(ctx, cu, cfg, h, buf, &interval, fresh, changed, rec, o.Logf, up, connected, ls, o.OwnLog)
				}
			}
			if herr != nil {
				err = herr
			}
			var de *dialError
			if errors.As(err, &de) && i+1 < len(cands) {
				o.Logf("Could not reach the control server at %s (%v). Trying its older address %s.", cu, err, cands[i+1])
				continue
			}
			break
		}
		if errors.Is(err, errMoved) {
			o.Logf("The control server has a new address. Connecting to it.")
			attempt = 0
			continue
		}
		if errors.Is(err, errRetryNew) {
			attempt = 0
			continue
		}
		if errors.Is(err, ErrRestart) {
			return ErrRestart
		}
		select {
		case <-restart:
			return ErrRestart
		default:
		}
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

func session(ctx context.Context, connectURL string, tlsCfg *tls.Config, hello proto.Hello, buf *ring, interval *atomic.Int64, fresh, changed chan struct{}, rec *Reconciler, logf func(string, ...any), up Updater, connected chan struct{}, ls *links, own *logkeep.Own) error {
	up.HTTP = httpClient(tlsCfg) // updates download over the address this connection uses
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
		return &dialError{err}
	}
	defer func() { _ = ws.CloseNow() }()
	// Uploads and image copies arrive in 64 KiB frames, and a job can carry
	// a 1 MiB text file: the library's 32 KiB default would end the
	// connection on the first of them.
	ws.SetReadLimit(proto.HelperReadLimit)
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
		return &dialError{err}
	}
	_, b, err := ws.Read(dctx)
	if err != nil {
		return &dialError{err}
	}
	env, err := proto.Decode(b)
	if err != nil {
		return &dialError{err}
	}
	if env.Type == proto.TypeBye {
		return errBye
	}
	var w proto.Welcome
	_ = json.Unmarshal(env.Body, &w)
	select {
	case connected <- struct{}{}:
	default:
	}
	if err := ls.confirm(connectURL); err != nil {
		logf("Could not save that the control server's new address works: %v", err)
	}
	// The control server says where it is now. A new address is saved, with
	// this one kept as the fallback, and the helper reconnects there at once.
	if moved, err := ls.adopt(w.Address, connectURL); err != nil {
		logf("Could not save the control server's new address: %v", err)
	} else if moved {
		return errMoved
	}
	if d := int64(w.Interval()); interval.Swap(d) != d {
		select {
		case changed <- struct{}{}:
		default:
		}
	}

	// A certificate close to its end is renewed over this connection (#43).
	// The new one is saved for the next connection; this one goes on as it is.
	var renewMu sync.Mutex
	var renewKey *ecdsa.PrivateKey
	if len(tlsCfg.Certificates) > 0 && dueForRenewal(tlsCfg.Certificates[0], time.Now()) {
		// Said on each try, so a control server too old to renew leaves a trace
		// in the helper's log long before the certificate ends.
		if l, err := x509.ParseCertificate(tlsCfg.Certificates[0].Certificate[0]); err == nil {
			logf("This helper's certificate ends %s; asking the control server for a new one.", l.NotAfter.Format("2006-01-02"))
		}
		key, rq, err := newRenewal()
		if err == nil {
			err = send(proto.TypeRenew, rq)
		}
		if err != nil {
			logf("Could not ask for a new certificate; it is asked again on the next connection: %v", err)
		} else {
			renewMu.Lock()
			renewKey = key
			renewMu.Unlock()
		}
	}

	// Database tunnels and image copies ride this connection as binary frames.
	var tunnels *Tunnels
	if rec != nil {
		rec.Streams = NewStreams()
		rec.Streams.Ack = func(a proto.TunnelAck) error { return send(proto.TypeTunnelAck, a) }
		rec.Streams.Gone = func(c proto.TunnelClose) error { return send(proto.TypeTunnelClose, c) }
		defer rec.Streams.EndAll("the connection to the control server ended")
		rec.FilesFlow = NewFilesFlow(func(a proto.TunnelAck) error { return send(proto.TypeTunnelAck, a) })
		rec.SendFrame = func(id uint32, p []byte) error {
			wctx, c := context.WithTimeout(sctx, 30*time.Second)
			defer c()
			return ws.Write(wctx, websocket.MessageBinary, proto.EncodeFrame(id, p))
		}
		tunnels = NewTunnels(rec.DialDatabase,
			func(id uint32, p []byte) error {
				wctx, c := context.WithTimeout(sctx, 30*time.Second)
				defer c()
				return ws.Write(wctx, websocket.MessageBinary, proto.EncodeFrame(id, p))
			},
			func(c proto.TunnelClose) error { return send(proto.TypeTunnelClose, c) })
		tunnels.Ack = func(a proto.TunnelAck) error { return send(proto.TypeTunnelAck, a) }
		defer tunnels.CloseAll()
	}

	// Terminals ride this connection too, and end with it: nobody keeps
	// typing into a shell the control server no longer records.
	terms := &Terminals{Host: HostShell, Send: send,
		Frame: func(id uint32, p []byte) error {
			wctx, c := context.WithTimeout(sctx, 30*time.Second)
			defer c()
			return ws.Write(wctx, websocket.MessageBinary, proto.EncodeFrame(id, p))
		}}
	if rec != nil {
		terms.Copies = rec.Driver.List
		if d, ok := rec.Driver.(*docker.Driver); ok {
			terms.Docker = DockerTerms(d)
		}
	}
	defer terms.CloseAll()

	// Live output the control server is watching, by service.
	var followMu sync.Mutex
	following := map[string]func(){}
	defer func() {
		followMu.Lock()
		for _, stop := range following {
			stop()
		}
		followMu.Unlock()
	}()

	// Desired state is applied off the read loop (starting containers takes
	// time), one at a time, newest wins.
	desired := make(chan proto.Desired, 1)
	var progress, listed atomic.Int64 // when the loop last turned, and Docker last answered a listing
	progress.Store(time.Now().UnixNano())
	listed.Store(time.Now().UnixNano())
	// wedged is true when the loop has made no progress, or Docker has not answered a listing,
	// for ProgressLimit: the helper then stops saying it is there, in pings and in samples, so
	// the server goes Reconnecting, then Offline, then alerts (#1953).
	limit := ProgressLimit
	wedged := func() bool {
		return time.Since(time.Unix(0, progress.Load())) > limit || rec != nil && time.Since(time.Unix(0, listed.Load())) > limit
	}
	live := proto.NewLiveness()
	readErr := make(chan error, 1)
	// fail ends the session with err; it never blocks once the session is over.
	fail := func(err error) {
		select {
		case readErr <- err:
		case <-sctx.Done():
		}
	}
	go func() {
		for {
			live.Waiting()
			typ, b, err := ws.Read(sctx)
			if err != nil {
				fail(err)
				return
			}
			live.Got()
			if typ == websocket.MessageBinary {
				id, p, err := proto.DecodeFrame(b)
				switch {
				case err != nil:
				case id >= proto.CopyStreamBase && rec != nil:
					rec.Streams.Frame(id, p)
				case id >= proto.TermStreamBase && id < proto.CopyStreamBase:
					terms.Input(id, p)
				case tunnels != nil:
					tunnels.Frame(id, p)
				}
				continue
			}
			env, err := proto.Decode(b)
			if err != nil {
				continue
			}
			switch env.Type {
			case proto.TypeBye:
				fail(errBye)
				return
			case proto.TypeRenewed:
				var rn proto.Renewed
				if json.Unmarshal(env.Body, &rn) != nil {
					continue
				}
				renewMu.Lock()
				key := renewKey
				renewKey = nil
				renewMu.Unlock()
				switch {
				case key == nil:
				case rn.Error != "":
					logf("The control server did not renew this helper's certificate, so it asks again on the next connection: %s", rn.Error)
				default:
					if err := saveRenewal(ls.dir, key, rn.CertPEM, time.Now()); err != nil {
						logf("Could not save the renewed certificate; the current one is kept and a new one asked for on the next connection: %v", err)
					} else {
						logf("This helper's certificate was renewed; the next connection uses it.")
					}
				}
			case proto.TypeAddress:
				var a proto.Address
				if json.Unmarshal(env.Body, &a) != nil {
					continue
				}
				if moved, err := ls.adopt(&a, connectURL); err != nil {
					logf("Could not save the control server's new address: %v", err)
				} else if moved {
					fail(errMoved)
					return
				}
			case proto.TypeTunnelOpen:
				var o proto.TunnelOpen
				if json.Unmarshal(env.Body, &o) != nil {
					continue
				}
				if tunnels == nil {
					_ = send(proto.TypeTunnelClose, proto.TunnelClose{StreamID: o.StreamID, Reason: "this server cannot run apps (Docker is not available)"})
					continue
				}
				tunnels.Expect(o) // bytes that follow at once are kept
				go tunnels.Open(sctx, o)
			case proto.TypeTunnelClose:
				var c proto.TunnelClose
				switch {
				case json.Unmarshal(env.Body, &c) != nil:
				case c.StreamID >= proto.CopyStreamBase:
					if rec != nil {
						// A download nobody reads (#1078), an image copy whose
						// receiver left, or a stream sent here that ended on the
						// way (#1110).
						rec.FilesFlow.Stop(c.StreamID)
						rec.Streams.Fail(c.StreamID, c.Reason)
					}
				case tunnels != nil:
					tunnels.Close(c.StreamID)
				}
			case proto.TypeTunnelAck:
				var a proto.TunnelAck
				switch {
				case json.Unmarshal(env.Body, &a) != nil:
				case a.StreamID >= proto.CopyStreamBase:
					if rec != nil {
						rec.FilesFlow.Acked(a.StreamID, a.Bytes)
					}
				case tunnels != nil:
					tunnels.Acked(a.StreamID, a.Bytes)
				}
			case proto.TypeTermOpen:
				var o proto.TermOpen
				if json.Unmarshal(env.Body, &o) == nil {
					go terms.Open(sctx, o)
				}
			case proto.TypeTermResize:
				var r proto.TermResize
				if json.Unmarshal(env.Body, &r) == nil {
					terms.Resize(r)
				}
			case proto.TypeTermClose:
				var c proto.TermClose
				if json.Unmarshal(env.Body, &c) == nil {
					terms.Close(c.StreamID)
				}
			case proto.TypeTermAnswer:
				var a proto.TermAnswer
				if json.Unmarshal(env.Body, &a) == nil {
					terms.Answer(a)
				}
			case proto.TypeLogsSubscribe, proto.TypeLogsUnsubscribe:
				var ls proto.LogsSubscribe
				if rec == nil || json.Unmarshal(env.Body, &ls) != nil {
					continue
				}
				followMu.Lock()
				if stop := following[ls.ServiceID]; stop != nil {
					stop()
					delete(following, ls.ServiceID)
				}
				if env.Type == proto.TypeLogsSubscribe {
					following[ls.ServiceID] = rec.FollowLogs(sctx, ls.ServiceID, func(ll proto.LogLines) error { return send(proto.TypeLogLines, ll) })
				}
				followMu.Unlock()
			case proto.TypeUpdate:
				var u proto.Update
				if json.Unmarshal(env.Body, &u) != nil || up.BinPath == "" {
					continue
				}
				go func() {
					res := proto.UpdateResult{Version: u.Version, OK: true, Message: "updated; restarting"}
					if err := up.Install(sctx, u); err != nil {
						res.OK, res.Message = false, err.Error()
						var held *HeldError
						res.Held = errors.As(err, &held)
					}
					_ = send(proto.TypeUpdateResult, res)
					if res.OK {
						logf("Updated to %s; restarting.", u.Version)
						fail(ErrRestart)
					}
				}()
			case proto.TypeJob:
				var j proto.Job
				if json.Unmarshal(env.Body, &j) != nil {
					continue
				}
				if rec != nil {
					// Opened before the next frame is read: the bytes may follow at once.
					switch {
					case j.Kind == proto.JobImageImport && j.Copy != nil:
						rec.Streams.Prepare(j.Stream, j.Copy.Window)
					case j.Kind == proto.JobFiles && j.Files != nil && j.Files.Op == proto.FilesPut:
						rec.Streams.Prepare(j.Stream, j.Files.Window)
					case j.Kind == proto.JobImageExport && j.Copy != nil:
						// The receiver's credit may follow at once (#1110).
						rec.FilesFlow.Expect(j.Stream, min(j.Copy.Window, proto.InWindowMax)) // as the receiver caps it
					}
				}
				if rec != nil && j.Kind == proto.JobFiles && j.Files != nil && (j.Files.Op == proto.FilesGet || j.Files.Op == proto.FilesTar) {
					// Registered before the next message is read: credit may follow at once.
					rec.FilesFlow.Expect(j.Stream, j.Files.Window)
				}
				go func() {
					res := proto.JobResult{ID: j.ID, Step: string(j.Kind), Message: "This server cannot run apps: Docker is not available on it. Install Docker, then restart the helper."}
					if j.Kind == proto.JobOwnLogSearch || j.Kind == proto.JobOwnLogAround {
						res = OwnLogJob(sctx, own, j)
					} else if rec != nil {
						res = rec.RunJobWith(sctx, j, func(l proto.JobLog) error { return send(proto.TypeJobLog, l) })
					}
					if err := send(proto.TypeJobResult, res); err != nil {
						logf("Could not report a deploy step: %v", err)
					}
				}()
			case proto.TypeDesired:
				var d proto.Desired
				if rec == nil || json.Unmarshal(env.Body, &d) != nil {
					continue
				}
				select {
				case <-desired: // drop an older one still waiting
				default:
				}
				desired <- d
			}
		}
	}()
	sendActual := func() error {
		if rec == nil {
			return nil
		}
		a, ok := rec.ActualWithin(sctx, ActualTimeout, UsageBudget)
		if !ok {
			// Docker answered that it is not running: the helper is fine and keeps
			// saying so, with Docker's words, so the server is not Offline (#1961).
			if msg := rec.DockerDown(); msg != "" {
				listed.Store(time.Now().UnixNano())
				return send(proto.TypeDockerDown, proto.DockerDown{Error: msg})
			}
			// A report with no listing would say nothing runs: it is not sent, and
			// the heartbeat stops if Docker stays silent past the limit.
			return nil
		}
		listed.Store(time.Now().UnixNano())
		return send(proto.TypeActual, a)
	}
	sendRuns := func() error {
		if rec == nil {
			return nil
		}
		for _, run := range rec.PendingRuns() {
			if err := send(proto.TypeJobRun, run); err != nil {
				return err
			}
			if err := rec.AckRuns(1); err != nil {
				return err
			}
		}
		return nil
	}
	sendSFTP := func() error {
		if rec == nil {
			return nil
		}
		for _, e := range rec.PendingSFTP() {
			if err := send(proto.TypeSFTPEvent, e); err != nil {
				return err
			}
			if err := rec.AckSFTP(1); err != nil {
				return err
			}
		}
		return nil
	}
	var runsWaiting, sftpWaiting <-chan struct{}
	applied := make(chan struct{}, 1)
	if rec != nil {
		runsWaiting = rec.RunsWaiting()
		sftpWaiting = rec.SFTPWaiting()
		go func() {
			for {
				select {
				case <-sctx.Done():
					return
				case d := <-desired:
					if err := rec.Apply(sctx, d); err != nil && sctx.Err() == nil {
						logf("Could not apply everything the control server asked for: %v", err)
					}
					select {
					case applied <- struct{}{}:
					default:
					}
				}
			}
		}()
	}
	// Heartbeats do not wait behind the loop below, which can sit in a slow Docker
	// listing or the proxy's answer for a minute (#1953). They stop while that loop
	// makes no progress, so a wedged helper does not look healthy. Errors are left to
	// the read loop and keepAlive, which see a dead connection.
	every := HeartbeatEvery
	var beat sync.WaitGroup
	beat.Add(1)
	go func() {
		defer beat.Done()
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-sctx.Done():
				return
			case <-t.C:
			}
			if wedged() {
				continue
			}
			_ = send(proto.TypePing, struct{}{})
		}
	}()
	defer func() {
		scancel()
		beat.Wait()
	}()
	if err := sendActual(); err != nil {
		return err
	}
	if err := sendRuns(); err != nil {
		return err
	}
	if err := sendSFTP(); err != nil {
		return err
	}
	actual := time.NewTicker(ActualEvery)
	defer actual.Stop()

	flush := func() error {
		if wedged() {
			return nil // kept, and sent when Docker answers again
		}
		for {
			m, id, ok := buf.peek()
			if !ok {
				return nil
			}
			if err := send(proto.TypeMetrics, m); err != nil {
				return err
			}
			buf.pop(id)
		}
	}
	if err := flush(); err != nil {
		return err
	}
	dead := keepAlive(sctx, ws, PingEvery, PingTimeout, live)
	var retryNew <-chan time.Time
	if hello.Link != nil {
		t := time.NewTicker(RetryNewAddressEvery)
		defer t.Stop()
		retryNew = t.C
	}
	for {
		progress.Store(time.Now().UnixNano())
		select {
		case <-ctx.Done():
			_ = ws.Close(websocket.StatusNormalClosure, "helper stopping")
			return ctx.Err()
		case <-retryNew:
			return errRetryNew
		case err := <-readErr:
			return err
		case err := <-dead:
			logf("%v; reconnecting.", err)
			return err
		case <-fresh:
			if err := flush(); err != nil {
				return err
			}
		case <-applied:
			if err := sendActual(); err != nil {
				return err
			}
		case <-actual.C:
			if err := sendActual(); err != nil {
				return err
			}
		case <-runsWaiting:
			if err := sendRuns(); err != nil {
				return err
			}
		case <-sftpWaiting:
			if err := sendSFTP(); err != nil {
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

// helperCaps is what this helper tells the control server it can do.
// Previews need Docker 26 or newer; preview builds also need the preview
// builder (owner's review of #1403, 1).
func helperCaps(rec *Reconciler, dockerVersion string) *proto.HelperCaps {
	previews := rec != nil && PreviewDocker(dockerVersion)
	return &proto.HelperCaps{Terminals: true, InWindow: true, FilesGuard: true, MoveCheck: true, MoveLease: true, MoveRestore: true, MoveForward: true, PGVector: true,
		MySQLParts:      true,
		ClickHouseParts: true,
		PreviewWalls:    previews,
		PreviewBuilder:  previews && rec.PreviewBuilder != nil,
		SFTP:            rec != nil}
}

// nextSample is how long to rest after a round that took took: what is left
// of the interval, and at least a fifth of it.
func nextSample(interval, took time.Duration) time.Duration {
	return max(interval-took, interval/5)
}
