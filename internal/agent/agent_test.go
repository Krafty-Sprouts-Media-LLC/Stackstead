// Tests for the helper: join with a checked CA, the run loop, reconnects,
// offline buffering, bye, and backoff.
package agent_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// brain is an in-process helper port (join + connect) that can be stopped and
// restarted on the same address.
type brain struct {
	t       *testing.T
	pool    *pgxpool.Pool
	ca      *pki.CA
	reg     *actions.Registry
	hub     *fleet.Hub
	ws      uuid.UUID
	addr    string
	hosts   []string
	joins   atomic.Int32
	mu      sync.Mutex
	srv     *http.Server
	caFile  string
	control string
	moved   string           // the helper address the control server now gives out, once it moved
	extra   []string         // names the helper port's certificate also covers, once it moved
	older   []string         // the last resorts the control server lists (HelperOlderURLs)
	msgs    []proto.Envelope // messages the hub passed to OnMessage
	live    []net.Conn       // helper connections taken over by websockets
	// also takes the hub's messages too, when a test needs them handled.
	also func(context.Context, uuid.UUID, proto.Envelope)
}

func newBrain(t *testing.T, hosts ...string) *brain {
	t.Helper()
	if len(hosts) == 0 {
		hosts = []string{"127.0.0.1"}
	}
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ca, _ := pki.LoadOrCreateCA(ctx, pool, box)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	store := servers.NewStore(pool)
	b := &brain{t: t, pool: pool, ca: ca, ws: ws.ID, hosts: hosts, reg: actions.NewRegistry(pool)}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b.addr = ln.Addr().String()
	b.control = "https://" + b.addr
	b.hub = fleet.NewHub(fleet.Deps{Pool: pool, Servers: store, CA: ca, HelperPublicURL: b.control, HelperURL: b.helperURL, HelperOlderURLs: b.olderURLs, Now: time.Now, MetricsInterval: 100 * time.Millisecond,
		OnMessage: func(ctx context.Context, id uuid.UUID, env proto.Envelope) {
			b.mu.Lock()
			b.msgs = append(b.msgs, env)
			also := b.also
			b.mu.Unlock()
			if also != nil {
				also(ctx, id, env)
			}
		}})
	servers.RegisterActions(b.reg, servers.ActionDeps{Store: store, CA: ca, PublicURL: "https://c.example", HelperPublicURL: b.control, OnRemove: b.hub.Disconnect})
	b.caFile = filepath.Join(t.TempDir(), "ca.pem")
	_ = os.WriteFile(b.caFile, ca.CertPEM(), 0o600)
	b.serve(ln)
	t.Cleanup(b.stop)
	return b
}

// helperURL is the address the control server gives helpers right now.
func (b *brain) helperURL() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.moved != "" {
		return b.moved
	}
	return b.control
}

// olderURLs are the last resorts the control server lists right now.
func (b *brain) olderURLs() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.older...)
}

// certHosts are the names the helper port's certificate covers right now.
func (b *brain) certHosts() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append(append([]string(nil), b.hosts...), b.extra...)
}

func (b *brain) serve(ln net.Listener) {
	cfg, err := b.ca.HelperPortTLSFor(b.certHosts)
	if err != nil {
		b.t.Fatal(err)
	}
	mux := http.NewServeMux()
	join := fleet.JoinHandler(fleet.Deps{Pool: b.pool, Servers: servers.NewStore(b.pool), CA: b.ca, HelperPublicURL: b.control, HelperURL: b.helperURL, Now: time.Now})
	mux.Handle("POST /join", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { b.joins.Add(1); join.ServeHTTP(w, r) }))
	mux.Handle("GET /connect", b.hub.ConnectHandler())
	srv := &http.Server{Handler: mux, TLSConfig: cfg, ConnState: func(c net.Conn, st http.ConnState) {
		if st == http.StateHijacked {
			b.mu.Lock()
			b.live = append(b.live, c)
			b.mu.Unlock()
		}
	}}
	b.mu.Lock()
	b.srv = srv
	b.mu.Unlock()
	go func() { _ = srv.Serve(tls.NewListener(ln, cfg)) }()
}

func (b *brain) stop() {
	b.mu.Lock()
	srv := b.srv
	b.srv = nil
	b.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

// drop cuts every helper connection without a goodbye, as a network fault
// would (http.Server.Close leaves websocket connections open).
func (b *brain) drop() {
	b.mu.Lock()
	live := b.live
	b.live = nil
	b.mu.Unlock()
	for _, c := range live {
		_ = c.Close()
	}
}

func (b *brain) restart() {
	var ln net.Listener
	var err error
	for i := 0; i < 50; i++ {
		if ln, err = net.Listen("tcp", b.addr); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		b.t.Fatalf("relisten: %v", err)
	}
	b.serve(ln)
}

func (b *brain) code() string {
	raw, _ := json.Marshal(map[string]any{"name": "edge-01"})
	out, err := b.reg.Execute(context.Background(), "server.join_code.create", actions.Call{
		Actor: actions.Actor{Kind: actions.ActorPerson, Label: "k", Role: tenancy.RoleOwner}, WorkspaceID: b.ws, Input: raw})
	if err != nil {
		b.t.Fatal(err)
	}
	return out.(map[string]any)["code"].(string)
}

func (b *brain) rows(id string) int {
	var n int
	_ = b.pool.QueryRow(context.Background(), `select count(*) from server_metrics where server_id = $1`, id).Scan(&n)
	return n
}

type fakeCollector struct{ n atomic.Int64 }

func (f *fakeCollector) Hello() (proto.Hello, error) {
	return proto.Hello{Hostname: "edge-01.test", OS: "linux", Arch: "amd64", CPUCount: 2, AgentVersion: "test"}, nil
}

func (f *fakeCollector) Sample(context.Context) (proto.Metrics, error) {
	f.n.Add(1)
	return proto.Metrics{At: time.Now().Truncate(time.Millisecond), CPUPct: 12}, nil
}

func joinOpts(b *brain, state string) agent.JoinOptions {
	return agent.JoinOptions{ControlURL: b.control, Code: b.code(), CASHA256: b.ca.Fingerprint(), CAFile: b.caFile, StateDir: state, Collector: &fakeCollector{}}
}

func waitFor(t *testing.T, what string, d time.Duration, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func fastBackoff(int) time.Duration { return 50 * time.Millisecond }

func TestJoin_WrongFingerprintRefusesBeforeSendingCode(t *testing.T) {
	b := newBrain(t)
	o := joinOpts(b, t.TempDir())
	o.CASHA256 = strings.Repeat("0", 64)
	err := agent.Join(context.Background(), o)
	if err == nil || !strings.Contains(err.Error(), "does not match the join command") {
		t.Fatalf("err = %v", err)
	}
	if b.joins.Load() != 0 {
		t.Fatal("the join code was sent although the CA did not match")
	}
}

// A CA file with the genuine certificate first and an attacker's certificate
// after it must not make the helper trust the attacker.
func TestJoin_ExtraCertificateInCAFileRefused(t *testing.T) {
	genuine, attacker := newBrain(t), newBrain(t)
	bundle := append(genuine.ca.CertPEM(), attacker.ca.CertPEM()...)
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, bundle, 0o600); err != nil {
		t.Fatal(err)
	}
	o := joinOpts(attacker, t.TempDir())
	o.CASHA256, o.CAFile = genuine.ca.Fingerprint(), path
	err := agent.Join(context.Background(), o)
	if err == nil || !strings.Contains(err.Error(), "does not match the join command") {
		t.Fatalf("err = %v", err)
	}
	if attacker.joins.Load() != 0 {
		t.Fatal("the join code was sent to a server signed by the extra certificate")
	}
}

func TestJoin_WrongHostnameFailsTLS(t *testing.T) {
	b := newBrain(t, "control.test")
	if err := agent.Join(context.Background(), joinOpts(b, t.TempDir())); err == nil {
		t.Fatal("join succeeded against a certificate for another host name")
	}
}

func TestJoin_SavesStateFiles(t *testing.T) {
	b := newBrain(t)
	dir := t.TempDir()
	// A server joined again (to another workspace, say) keeps none of the
	// log it kept before: its new owners never read the old ones' lines (#1259).
	old := filepath.Join(agent.OwnLogDir(dir), "helper", "2026-12-01.log.gz")
	_ = os.MkdirAll(filepath.Dir(old), 0o700)
	_ = os.WriteFile(old, []byte("x"), 0o600)
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"agent.key", "agent.crt", "ca.crt", "state.json"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("%s missing: %v", f, err)
		}
	}
	st, err := agent.LoadState(dir)
	if err != nil || st.ServerID == "" || !strings.HasPrefix(st.ConnectURL, "wss://") {
		t.Fatalf("state = %+v, %v", st, err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("the log kept before joining is still there: %v", err)
	}
}

func TestJoin_ReusedCodeShowsServerMessage(t *testing.T) {
	b := newBrain(t)
	o := joinOpts(b, t.TempDir())
	if err := agent.Join(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	o.StateDir = t.TempDir()
	err := agent.Join(context.Background(), o)
	if err == nil || !strings.Contains(err.Error(), "already used or has expired") {
		t.Fatalf("err = %v", err)
	}
}

func runAgent(t *testing.T, b *brain) (string, context.CancelFunc, chan error) {
	t.Helper()
	dir := t.TempDir()
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	st, _ := agent.LoadState(dir)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- agent.Run(ctx, agent.RunOptions{StateDir: dir, Collector: &fakeCollector{}, Backoff: fastBackoff})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Logf("run ended with: %v", err)
		}
	})
	return st.ServerID, cancel, done
}

func TestRun_SendsHelloAndMetrics(t *testing.T) {
	b := newBrain(t)
	id, _, _ := runAgent(t, b)
	waitFor(t, "3 metric rows", 3*time.Second, func() bool { return b.rows(id) >= 3 })
	var host string
	_ = b.pool.QueryRow(context.Background(), `select hostname from servers where id = $1`, id).Scan(&host)
	if host != "edge-01.test" {
		t.Fatalf("hostname = %q", host)
	}
}

func TestRun_ReconnectsAfterServerRestart(t *testing.T) {
	b := newBrain(t)
	id, _, _ := runAgent(t, b)
	waitFor(t, "first rows", 3*time.Second, func() bool { return b.rows(id) >= 1 })
	b.stop()
	time.Sleep(200 * time.Millisecond)
	before := b.rows(id)
	b.restart()
	waitFor(t, "rows after restart", 5*time.Second, func() bool { return b.rows(id) > before+2 })
	var n int
	_ = b.pool.QueryRow(context.Background(), `select count(*) from servers`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d server rows, want 1", n)
	}
}

func TestRun_BufferedSamplesFlushedAfterReconnect(t *testing.T) {
	b := newBrain(t)
	id, _, _ := runAgent(t, b)
	waitFor(t, "first rows", 3*time.Second, func() bool { return b.rows(id) >= 1 })
	b.stop()
	down := time.Now()
	time.Sleep(600 * time.Millisecond)
	up := time.Now()
	b.restart()
	waitFor(t, "samples taken while offline", 5*time.Second, func() bool {
		var n int
		_ = b.pool.QueryRow(context.Background(), `select count(*) from server_metrics where server_id = $1 and at > $2 and at < $3`, id, down.Add(100*time.Millisecond), up).Scan(&n)
		return n >= 2
	})
}

func TestRun_ByeStopsWithoutRetry(t *testing.T) {
	b := newBrain(t)
	id, _, done := runAgent(t, b)
	waitFor(t, "connected", 3*time.Second, func() bool { return b.hub.Connected(uuid.MustParse(id)) })
	raw, _ := json.Marshal(map[string]any{"serverId": id})
	if _, err := b.reg.Execute(context.Background(), "server.remove", actions.Call{
		Actor: actions.Actor{Kind: actions.ActorPerson, Label: "k", Role: tenancy.RoleOwner}, WorkspaceID: b.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v, want nil after bye", err)
		}
		done <- nil // let the cleanup's receive succeed
	case <-time.After(3 * time.Second):
		t.Fatal("helper kept running after its server was removed")
	}
}

// A server removed while its helper was offline is refused at connect (no bye
// is possible); the helper must stop rather than retry forever.
func TestRun_RemovedWhileOfflineStops(t *testing.T) {
	b := newBrain(t)
	dir := t.TempDir()
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	st, _ := agent.LoadState(dir)
	raw, _ := json.Marshal(map[string]any{"serverId": st.ServerID})
	if _, err := b.reg.Execute(context.Background(), "server.remove", actions.Call{
		Actor: actions.Actor{Kind: actions.ActorPerson, Label: "k", Role: tenancy.RoleOwner}, WorkspaceID: b.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- agent.Run(ctx, agent.RunOptions{StateDir: dir, Collector: &fakeCollector{}, Backoff: fastBackoff})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v, want nil for a removed server", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("helper kept retrying although the control server refused it as removed")
	}
}

// A control server that cannot check the helper (database trouble) is not a
// removal: the helper keeps retrying and connects once it can.
func TestRun_LookupFailureKeepsRetrying(t *testing.T) {
	b := newBrain(t)
	dir := t.TempDir()
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	st, _ := agent.LoadState(dir)
	ctx := context.Background()
	if _, err := b.pool.Exec(ctx, `alter table servers rename to servers_unavailable`); err != nil {
		t.Fatal(err)
	}
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- agent.Run(rctx, agent.RunOptions{StateDir: dir, Collector: &fakeCollector{}, Backoff: fastBackoff})
	}()
	select {
	case err := <-done:
		t.Fatalf("helper stopped (%v) although the server was never removed", err)
	case <-time.After(time.Second):
	}
	if _, err := b.pool.Exec(ctx, `alter table servers_unavailable rename to servers`); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "connected after the lookup recovered", 3*time.Second, func() bool { return b.hub.Connected(uuid.MustParse(st.ServerID)) })
}

func TestDefaultBackoff_BoundsAndJitter(t *testing.T) {
	for i := 0; i < 50; i++ {
		if d := agent.DefaultBackoff(0); d < 800*time.Millisecond || d > 1200*time.Millisecond {
			t.Fatalf("attempt 0 = %v", d)
		}
		if d := agent.DefaultBackoff(10); d > 72*time.Second || d < 48*time.Second {
			t.Fatalf("attempt 10 = %v", d)
		}
	}
	if d := agent.DefaultBackoff(3); d < 6400*time.Millisecond || d > 9600*time.Millisecond {
		t.Fatalf("attempt 3 = %v", d)
	}
}

func TestSystemCollector_HelloAndSample(t *testing.T) {
	c := agent.NewSystemCollector("")
	h, err := c.Hello()
	if err != nil || h.Hostname == "" || h.CPUCount < 1 || h.MemTotalBytes == 0 {
		t.Fatalf("Hello = %+v, %v", h, err)
	}
	m, err := c.Sample(context.Background())
	if err != nil || m.At.IsZero() || m.MemUsedBytes == 0 {
		t.Fatalf("Sample = %+v, %v", m, err)
	}
	_ = errors.New
}

// received returns the bodies of messages of one type the helper sent.
func (b *brain) received(typ string) []json.RawMessage {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []json.RawMessage
	for _, e := range b.msgs {
		if e.Type == typ {
			out = append(out, e.Body)
		}
	}
	return out
}

func TestRun_AppliesDesiredAndReportsActual(t *testing.T) {
	b := newBrain(t)
	dir := t.TempDir()
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	st, _ := agent.LoadState(dir)
	id := uuid.MustParse(st.ServerID)
	f := newFakeDocker()
	rec, err := agent.NewReconciler(f, dir)
	if err != nil {
		t.Fatal(err)
	}
	rec.LogRoot = t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- agent.Run(ctx, agent.RunOptions{StateDir: dir, Collector: &fakeCollector{}, Backoff: fastBackoff, Reconciler: rec, DockerVersion: "29.9.3"})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Logf("run ended with: %v", err)
		}
	})

	waitFor(t, "connected", 3*time.Second, func() bool { return b.hub.Connected(id) })
	hello, ok := b.hub.Hello(id)
	if !ok || !hello.SupportsApps() || hello.DockerVersion != "29.9.3" {
		t.Fatalf("hello = %+v %v, want protocol level 2 with Docker", hello, ok)
	}
	// The server's address is recorded, for its apps' temporary addresses.
	var ip *string
	_ = b.pool.QueryRow(context.Background(), `select public_ip from servers where id = $1`, id).Scan(&ip)
	if ip == nil || *ip != "127.0.0.1" {
		t.Fatalf("public_ip = %v, want 127.0.0.1", ip)
	}
	// What the server runs is reported as soon as it connects.
	waitFor(t, "first actual", 3*time.Second, func() bool { return len(b.received(proto.TypeActual)) > 0 })

	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := b.hub.Send(context.Background(), id, proto.TypeDesired, desired(1, web)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "actual at revision 1", 3*time.Second, func() bool {
		for _, raw := range b.received(proto.TypeActual) {
			var a proto.Actual
			if json.Unmarshal(raw, &a) == nil && a.Revision == 1 && len(a.Services) == 1 && len(a.Services[0].Containers) == 1 {
				return true
			}
		}
		return false
	})
	if got := f.names(web.ID); len(got) != 1 {
		t.Fatalf("copies = %v", got)
	}
	// A deploy step sent through the hub comes back as a job result.
	if err := b.hub.Send(context.Background(), id, proto.TypeJob, proto.Job{ID: "j1", Kind: proto.JobPull, Service: web, Timeout: time.Minute}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "job result", 3*time.Second, func() bool {
		for _, raw := range b.received(proto.TypeJobResult) {
			var r proto.JobResult
			if json.Unmarshal(raw, &r) == nil && r.ID == "j1" && r.OK {
				return true
			}
		}
		return false
	})
	if err := b.hub.Send(context.Background(), uuid.New(), proto.TypeDesired, desired(2)); !errors.Is(err, fleet.ErrNotConnected) {
		t.Fatalf("Send to an unknown server = %v, want ErrNotConnected", err)
	}
}

// slowList is a Docker whose container listing can be made to hang.
type slowList struct {
	*fakeDocker
	hang    atomic.Bool
	deaf    atomic.Bool // the hang ignores the context, as a wedged dockerd does
	release chan struct{}
	stuck   atomic.Int32
}

func (s *slowList) List(ctx context.Context, id string) ([]proto.ContainerState, error) {
	if s.hang.Load() {
		s.stuck.Add(1)
		if s.deaf.Load() {
			<-s.release
		} else {
			select {
			case <-s.release:
			case <-ctx.Done():
				return nil, ctx.Err() // a real client gives up with its context's error
			}
		}
	}
	return s.fakeDocker.List(ctx, id)
}

// #1953: a helper whose report is stuck in a slow Docker listing is still there, and says so. The
// control server must keep hearing from it while the main loop waits.
func TestRun_HeartbeatsContinueWhileAReportIsStuck(t *testing.T) {
	oldA, oldH := agent.ActualEvery, agent.HeartbeatEvery
	agent.ActualEvery, agent.HeartbeatEvery = 150*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { agent.ActualEvery, agent.HeartbeatEvery = oldA, oldH })
	b := newBrain(t)
	dir := t.TempDir()
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	st, _ := agent.LoadState(dir)
	id := uuid.MustParse(st.ServerID)
	d := &slowList{fakeDocker: newFakeDocker(), release: make(chan struct{})}
	rec, err := agent.NewReconciler(d, dir)
	if err != nil {
		t.Fatal(err)
	}
	rec.LogRoot = t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- agent.Run(ctx, agent.RunOptions{StateDir: dir, Collector: &fakeCollector{}, Backoff: fastBackoff, Reconciler: rec})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Logf("run ended with: %v", err)
		}
	})
	var once sync.Once
	t.Cleanup(func() { once.Do(func() { close(d.release) }) })
	waitFor(t, "first actual", 3*time.Second, func() bool { return len(b.received(proto.TypeActual)) > 0 })

	d.hang.Store(true)
	waitFor(t, "a report stuck in the listing", 3*time.Second, func() bool { return d.stuck.Load() > 0 })
	if _, err := b.pool.Exec(context.Background(), `update servers set last_seen_at = $2 where id = $1`, id, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the helper heard from while its report is stuck", 3*time.Second, func() bool {
		var seen time.Time
		_ = b.pool.QueryRow(context.Background(), `select last_seen_at from servers where id = $1`, id).Scan(&seen)
		return time.Since(seen) < 10*time.Second
	})
}

// #1953: a main loop wedged for good must not be vouched for. Its heartbeats stop once it has made
// no progress for the limit, so the server stops looking alive and the Not reporting alert can fire.
func TestRun_AWedgedLoopStopsHeartbeating(t *testing.T) {
	oldA, oldH, oldP := agent.ActualEvery, agent.HeartbeatEvery, agent.ProgressLimit
	agent.ActualEvery, agent.HeartbeatEvery, agent.ProgressLimit = 100*time.Millisecond, 50*time.Millisecond, 600*time.Millisecond
	t.Cleanup(func() { agent.ActualEvery, agent.HeartbeatEvery, agent.ProgressLimit = oldA, oldH, oldP })
	b := newBrain(t)
	dir := t.TempDir()
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	st, _ := agent.LoadState(dir)
	id := uuid.MustParse(st.ServerID)
	d := &slowList{fakeDocker: newFakeDocker(), release: make(chan struct{})}
	d.deaf.Store(true)
	rec, err := agent.NewReconciler(d, dir)
	if err != nil {
		t.Fatal(err)
	}
	rec.LogRoot = t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- agent.Run(ctx, agent.RunOptions{StateDir: dir, Collector: &fakeCollector{}, Backoff: fastBackoff, Reconciler: rec})
	}()
	var once sync.Once
	t.Cleanup(func() {
		once.Do(func() { close(d.release) })
		cancel()
		if err := <-done; err != nil {
			t.Logf("run ended with: %v", err)
		}
	})
	waitFor(t, "first actual", 3*time.Second, func() bool { return len(b.received(proto.TypeActual)) > 0 })
	d.hang.Store(true)
	waitFor(t, "a report stuck in the listing", 3*time.Second, func() bool { return d.stuck.Load() > 0 })
	time.Sleep(time.Second) // past the limit
	old := time.Now().Add(-time.Hour)
	if _, err := b.pool.Exec(context.Background(), `update servers set last_seen_at = $2 where id = $1`, id, old); err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
	var seen time.Time
	_ = b.pool.QueryRow(context.Background(), `select last_seen_at from servers where id = $1`, id).Scan(&seen)
	if time.Since(seen) < 30*time.Minute {
		t.Fatalf("a wedged helper is still heard from: last seen %v ago", time.Since(seen))
	}
}

// slowUsage is a Docker whose usage read takes a while (about a second a container on a real one).
type slowUsage struct {
	*fakeDocker
	each time.Duration
}

func (s *slowUsage) Usage(ctx context.Context, name string) (float64, int64, error) {
	select {
	case <-time.After(s.each):
		return s.fakeDocker.Usage(ctx, name)
	case <-ctx.Done():
		return 0, 0, ctx.Err()
	}
}

// runWithDocker starts a helper on d and returns the brain and the server id.
func runWithDocker(t *testing.T, d agent.Driver) (*brain, uuid.UUID) {
	t.Helper()
	b := newBrain(t)
	dir := t.TempDir()
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	st, _ := agent.LoadState(dir)
	rec, err := agent.NewReconciler(d, dir)
	if err != nil {
		t.Fatal(err)
	}
	rec.LogRoot = t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- agent.Run(ctx, agent.RunOptions{StateDir: dir, Collector: &fakeCollector{}, Backoff: fastBackoff, Reconciler: rec})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Logf("run ended with: %v", err)
		}
	})
	return b, uuid.MustParse(st.ServerID)
}

// #1953: a big server's usage reads (about a second each) must not stop its report. What is not read in
// time is said to be unknown, not zero, and the report is still sent.
func TestRun_ManyContainersWithSlowStatsStillReport(t *testing.T) {
	oldA, oldU := agent.ActualEvery, agent.UsageBudget
	agent.ActualEvery, agent.UsageBudget = 150*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() { agent.ActualEvery, agent.UsageBudget = oldA, oldU })
	f := newFakeDocker()
	b, id := runWithDocker(t, &slowUsage{fakeDocker: f, each: 100 * time.Millisecond})
	waitFor(t, "connected", 3*time.Second, func() bool { return b.hub.Connected(id) })
	if err := b.hub.Send(context.Background(), id, proto.TypeDesired, desired(1, svc("aaaaaaaa-0000", "web:v1", 60))); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a report with every container, some usage unknown", 5*time.Second, func() bool {
		for _, raw := range b.received(proto.TypeActual) {
			var a proto.Actual
			if json.Unmarshal(raw, &a) != nil {
				continue
			}
			n, unknown := 0, 0
			for _, s := range a.Services {
				for _, c := range s.Containers {
					n++
					if c.UsageUnknown {
						unknown++
						if c.MemoryBytes != 0 || c.CPUPercent != 0 {
							t.Errorf("an unread container sends numbers: %+v", c)
						}
					}
				}
			}
			if n == 60 && unknown > 0 {
				return true
			}
		}
		return false
	})
}

// #1953: a hung dockerd, whose listing honours its context and just never answers, must stop looking
// alive: the reports are skipped, and once Docker has been silent for the limit so is the heartbeat.
func TestRun_AHungDockerStopsHeartbeating(t *testing.T) {
	oldA, oldH, oldP, oldT := agent.ActualEvery, agent.HeartbeatEvery, agent.ProgressLimit, agent.ActualTimeout
	agent.ActualEvery, agent.HeartbeatEvery, agent.ProgressLimit, agent.ActualTimeout = 100*time.Millisecond, 50*time.Millisecond, 600*time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() {
		agent.ActualEvery, agent.HeartbeatEvery, agent.ProgressLimit, agent.ActualTimeout = oldA, oldH, oldP, oldT
	})
	d := &slowList{fakeDocker: newFakeDocker(), release: make(chan struct{})} // honours ctx
	var once sync.Once
	t.Cleanup(func() { once.Do(func() { close(d.release) }) })
	b, id := runWithDocker(t, d)
	waitFor(t, "first actual", 3*time.Second, func() bool { return len(b.received(proto.TypeActual)) > 0 })
	d.hang.Store(true)
	waitFor(t, "a listing that never answers", 3*time.Second, func() bool { return d.stuck.Load() > 1 })
	time.Sleep(1200 * time.Millisecond) // past the limit
	if _, err := b.pool.Exec(context.Background(), `update servers set last_seen_at = $2 where id = $1`, id, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
	var seen time.Time
	_ = b.pool.QueryRow(context.Background(), `select last_seen_at from servers where id = $1`, id).Scan(&seen)
	if time.Since(seen) < 30*time.Minute {
		t.Fatalf("a helper whose Docker never answers is still heard from: last seen %v ago", time.Since(seen))
	}
}

// #2002: a listing that never answers costs one round of figures, not the
// server's own figures from then on.
func TestRun_AHungDockerDoesNotStopTheFigures(t *testing.T) {
	// The report has its own limit, and figures are sent after it.
	oldS, oldA := agent.SampleTimeout, agent.ActualTimeout
	agent.SampleTimeout, agent.ActualTimeout = 200*time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() { agent.SampleTimeout, agent.ActualTimeout = oldS, oldA })
	d := &slowList{fakeDocker: newFakeDocker(), release: make(chan struct{})} // honours ctx
	var once sync.Once
	t.Cleanup(func() { once.Do(func() { close(d.release) }) })
	d.hang.Store(true)
	b, id := runWithDocker(t, d)
	waitFor(t, "the server's figures while Docker hangs", 10*time.Second, func() bool {
		var n int
		_ = b.pool.QueryRow(context.Background(), `select count(*) from server_metrics where server_id = $1`, id).Scan(&n)
		return n > 0
	})
}

// askedProxy counts how often it is asked how it is doing.
type askedProxy struct {
	agent.ProxyApplier
	asked atomic.Int32
}

func (p *askedProxy) State(context.Context) (bool, string, []proto.CertState) {
	p.asked.Add(1)
	return true, "", nil
}

// #2002: a report with no listing is not sent, so nothing else is asked for it.
func TestActualWithin_AsksNothingMoreWithoutAListing(t *testing.T) {
	d := &slowList{fakeDocker: newFakeDocker(), release: make(chan struct{})}
	rec, err := agent.NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &askedProxy{}
	rec.Proxy = p
	d.hang.Store(true)
	if _, ok := rec.ActualWithin(context.Background(), 20*time.Millisecond, time.Second); ok || p.asked.Load() != 0 {
		t.Fatalf("ok = %v, proxy asked %d times; want neither", ok, p.asked.Load())
	}
	d.hang.Store(false)
	if _, ok := rec.ActualWithin(context.Background(), time.Second, time.Second); !ok || p.asked.Load() != 1 {
		t.Fatalf("ok = %v, proxy asked %d times; want one report", ok, p.asked.Load())
	}
}

// stoppedList is a Docker that answers at once that it is not running, as a
// stopped dockerd does (#1961).
type stoppedList struct {
	*fakeDocker
	down atomic.Bool
}

func (s *stoppedList) List(ctx context.Context, id string) ([]proto.ContainerState, error) {
	if s.down.Load() {
		return nil, errors.New("Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?")
	}
	return s.fakeDocker.List(ctx, id)
}

// #1961: a stopped Docker is not a silent helper. The helper keeps saying it
// is there, and says Docker is not answering, with Docker's own words; the
// server then reads Docker's error, and it clears when Docker answers again.
func TestRun_AStoppedDockerIsSaidAndTheHelperStaysHeard(t *testing.T) {
	oldA, oldH, oldP, oldT := agent.ActualEvery, agent.HeartbeatEvery, agent.ProgressLimit, agent.ActualTimeout
	agent.ActualEvery, agent.HeartbeatEvery, agent.ProgressLimit, agent.ActualTimeout = 100*time.Millisecond, 50*time.Millisecond, 600*time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() {
		agent.ActualEvery, agent.HeartbeatEvery, agent.ProgressLimit, agent.ActualTimeout = oldA, oldH, oldP, oldT
	})
	d := &stoppedList{fakeDocker: newFakeDocker()}
	b, id := runWithDocker(t, d)
	waitFor(t, "first actual", 3*time.Second, func() bool { return len(b.received(proto.TypeActual)) > 0 })
	d.down.Store(true)
	time.Sleep(1200 * time.Millisecond) // past the limit
	if _, err := b.pool.Exec(context.Background(), `update servers set last_seen_at = $2 where id = $1`, id, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the helper still heard from", 3*time.Second, func() bool {
		var seen time.Time
		_ = b.pool.QueryRow(context.Background(), `select last_seen_at from servers where id = $1`, id).Scan(&seen)
		return time.Since(seen) < time.Minute
	})
	// The control server is told, in Docker's own words (deploys keeps it on the server).
	waitFor(t, "Docker's error said to the control server", 3*time.Second, func() bool {
		for _, raw := range b.received(proto.TypeDockerDown) {
			var d proto.DockerDown
			if json.Unmarshal(raw, &d) == nil && strings.Contains(d.Error, "Is the docker daemon running?") {
				return true
			}
		}
		return false
	})
	reports := len(b.received(proto.TypeActual))
	d.down.Store(false)
	waitFor(t, "reports again once Docker answers", 3*time.Second, func() bool { return len(b.received(proto.TypeActual)) > reports })
}
