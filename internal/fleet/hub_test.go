// Tests for the helper connection hub and server status.
package fleet_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type hubEnv struct {
	pool  *pgxpool.Pool
	ca    *pki.CA
	hub   *fleet.Hub
	srv   *httptest.Server
	store *servers.Store
	ws    uuid.UUID
	// stop ends the server's base context, as the control server's run
	// context ends on shutdown.
	stop context.CancelFunc
}

func newHubEnv(t *testing.T) *hubEnv {
	t.Helper()
	return newHubEnvWith(t, nil)
}

// newHubEnvWith is newHubEnv with a change to the hub's dependencies.
func newHubEnvWith(t *testing.T, change func(*fleet.Deps)) *hubEnv {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ca, _ := pki.LoadOrCreateCA(ctx, pool, box)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	store := servers.NewStore(pool)
	deps := fleet.Deps{Pool: pool, Servers: store, CA: ca, Now: time.Now, MetricsInterval: 100 * time.Millisecond}
	if change != nil {
		change(&deps)
	}
	hub := fleet.NewHub(deps)
	cfg, err := ca.HelperPortTLS([]string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /connect", hub.ConnectHandler())
	srv := httptest.NewUnstartedServer(mux)
	base, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	srv.Config.BaseContext = func(net.Listener) context.Context { return base }
	srv.TLS = cfg
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return &hubEnv{pool: pool, ca: ca, hub: hub, srv: srv, store: store, ws: ws.ID, stop: stop}
}

// newServer creates a server row and a client certificate for it.
func (e *hubEnv) newServer(t *testing.T, name string) (uuid.UUID, tls.Certificate) {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	certPEM, serial, err := e.ca.SignHelperCSR(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}), id, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `insert into servers (id, workspace_id, name, cert_serial) values ($1, $2, $3, $4)`, id, e.ws, name, serial); err != nil {
		t.Fatal(err)
	}
	b, _ := pem.Decode(certPEM)
	return id, tls.Certificate{Certificate: [][]byte{b.Bytes}, PrivateKey: key}
}

func (e *hubEnv) client(cert *tls.Certificate) *http.Client {
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(e.ca.CertPEM())
	cfg := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}
	if cert != nil {
		cfg.Certificates = []tls.Certificate{*cert}
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}}
}

func (e *hubEnv) dial(t *testing.T, cert tls.Certificate) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "wss" + strings.TrimPrefix(e.srv.URL, "https") + "/connect"
	c, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: e.client(&cert)})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	return c
}

func send(t *testing.T, c *websocket.Conn, typ string, body any) {
	t.Helper()
	b, _ := proto.Encode(typ, body)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatalf("write %s: %v", typ, err)
	}
}

func recv(t *testing.T, c *websocket.Conn) proto.Envelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	env, err := proto.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestConnect_NoClientCert403(t *testing.T) {
	e := newHubEnv(t)
	res, err := e.client(nil).Get(e.srv.URL + "/connect")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("status = %d, want 403", res.StatusCode)
	}
}

func (e *hubEnv) connectStatus(t *testing.T, cert tls.Certificate) int {
	t.Helper()
	res, err := e.client(&cert).Get(e.srv.URL + "/connect")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

// Removal is final, so it has its own status (410) that helpers stop on.
func TestConnect_RemovedServer410(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	_, _ = e.pool.Exec(context.Background(), `update servers set removed_at = now() where id = $1`, id)
	if code := e.connectStatus(t, cert); code != proto.StatusRemoved {
		t.Fatalf("status = %d, want %d", code, proto.StatusRemoved)
	}
}

func TestConnect_ReplacedCertificate410(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	_, _ = e.pool.Exec(context.Background(), `update servers set cert_serial = 'ffff' where id = $1`, id)
	if code := e.connectStatus(t, cert); code != proto.StatusRemoved {
		t.Fatalf("status = %d, want %d", code, proto.StatusRemoved)
	}
}

// A failed lookup is not a removal: answering 410 would switch healthy helpers
// off for good during a database hiccup.
func TestConnect_LookupFailure503(t *testing.T) {
	e := newHubEnv(t)
	_, cert := e.newServer(t, "edge-01")
	if _, err := e.pool.Exec(context.Background(), `alter table servers rename to servers_unavailable`); err != nil {
		t.Fatal(err)
	}
	if code := e.connectStatus(t, cert); code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", code)
	}
}

func TestConnect_HelloUpdatesFactsAndWelcomeSent(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "edge-01.lon", OS: "linux", OSVersion: "Debian 12", Arch: "arm64", CPUCount: 4, MemTotalBytes: 8 << 30, AgentVersion: "0.1.0"})
	env := recv(t, c)
	var w proto.Welcome
	_ = json.Unmarshal(env.Body, &w)
	if env.Type != proto.TypeWelcome || w.ServerID != id.String() || w.Interval() != 100*time.Millisecond {
		t.Fatalf("welcome = %s %+v", env.Type, w)
	}
	s, _ := e.store.Get(context.Background(), e.ws, id)
	if s.Hostname != "edge-01.lon" || s.Arch != "arm64" || s.LastSeenAt == nil {
		t.Fatalf("server facts = %+v", s)
	}
	eventually(t, "hub to list the server as connected", func() bool { return e.hub.Connected(id) })
}

func TestHelloSavesBackupKey(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	key := bytes.Repeat([]byte{4}, 65)
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "h", BackupKey: key})
	_ = recv(t, c)
	var got []byte
	_ = e.pool.QueryRow(context.Background(), `select public_key from helper_backup_keys where server_id = $1`, id).Scan(&got)
	if !bytes.Equal(got, key) {
		t.Fatalf("saved key = %x, want %x", got, key)
	}
}

func TestHelloKeepsFirstBackupKey(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	first := bytes.Repeat([]byte{4}, 65)
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "h", BackupKey: first})
	_ = recv(t, c)
	c2 := e.dial(t, cert)
	send(t, c2, proto.TypeHello, proto.Hello{Hostname: "h", BackupKey: bytes.Repeat([]byte{9}, 65)})
	_ = recv(t, c2)
	var got []byte
	_ = e.pool.QueryRow(context.Background(), `select public_key from helper_backup_keys where server_id = $1`, id).Scan(&got)
	if !bytes.Equal(got, first) {
		t.Fatalf("saved key = %x, want the first one", got)
	}
}

// The firewall a helper found is stored, and rules it opened are recorded in
// Activity once: a reconnect sends the same report again (issue 456).
func TestHelloSavesFirewallAndRecordsOpenedRulesOnce(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "ss1")
	fw := &proto.Firewall{Kind: proto.FirewallUFW, Opened: []string{"80/tcp", "443/tcp", "443/udp"}, CheckedAt: time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)}
	for range 2 {
		c := e.dial(t, cert)
		send(t, c, proto.TypeHello, proto.Hello{Hostname: "h", Firewall: fw})
		_ = recv(t, c)
	}
	s, _ := e.store.Get(context.Background(), e.ws, id)
	if s.Firewall == nil || s.Firewall.Kind != proto.FirewallUFW || len(s.Firewall.Opened) != 3 {
		t.Fatalf("firewall = %+v", s.Firewall)
	}
	var n int
	var summary string
	_ = e.pool.QueryRow(context.Background(), `select count(*), coalesce(max(summary), '') from activity where action = 'server.firewall.open' and target_id = $1 and workspace_id = $2`, id.String(), e.ws).Scan(&n, &summary)
	if n != 1 || !strings.Contains(summary, "ss1") || !strings.Contains(summary, "80/tcp, 443/tcp, 443/udp") {
		t.Fatalf("activity = %d %q", n, summary)
	}
}

// Another firewall is stored for the dashboard and is not an Activity entry:
// Stackstead changed nothing.
func TestHelloSavesOtherFirewallWithoutActivity(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "ss1")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "h", Firewall: &proto.Firewall{Kind: proto.FirewallFirewalld, Closed: true, Detail: "firewalld is on", CheckedAt: time.Now()}})
	_ = recv(t, c)
	s, _ := e.store.Get(context.Background(), e.ws, id)
	if s.Firewall == nil || !s.Firewall.Closed {
		t.Fatalf("firewall = %+v", s.Firewall)
	}
	var n int
	_ = e.pool.QueryRow(context.Background(), `select count(*) from activity where action like 'server.firewall%'`).Scan(&n)
	if n != 0 {
		t.Fatalf("activity entries = %d, want 0", n)
	}
}

func TestConnect_MetricsStored(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "h"})
	recv(t, c)
	at := time.Now().Truncate(time.Second)
	send(t, c, proto.TypeMetrics, proto.Metrics{At: at, CPUPct: 42.5, MemUsedBytes: 5 << 30, DiskUsedBytes: 100 << 30, Load1: 1.6})
	send(t, c, proto.TypeMetrics, proto.Metrics{At: at, CPUPct: 99}) // duplicate time: ignored
	eventually(t, "metric row", func() bool {
		var n int
		var cpu float64
		_ = e.pool.QueryRow(context.Background(), `select count(*), coalesce(max(cpu_pct), 0) from server_metrics where server_id = $1`, id).Scan(&n, &cpu)
		return n == 1 && cpu == 42.5
	})
}

func TestConnect_PingGetsPong(t *testing.T) {
	e := newHubEnv(t)
	_, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	send(t, c, proto.TypePing, struct{}{})
	if env := recv(t, c); env.Type != proto.TypePong {
		t.Fatalf("got %s, want pong", env.Type)
	}
}

func TestConnect_SecondConnectionReplacesFirst(t *testing.T) {
	e := newHubEnv(t)
	_, cert := e.newServer(t, "edge-01")
	first := e.dial(t, cert)
	send(t, first, proto.TypeHello, proto.Hello{})
	recv(t, first)
	second := e.dial(t, cert)
	send(t, second, proto.TypeHello, proto.Hello{})
	recv(t, second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, _, err := first.Read(ctx); err == nil {
		t.Fatal("first connection still open after a second one connected")
	}
	send(t, second, proto.TypePing, struct{}{})
	if env := recv(t, second); env.Type != proto.TypePong {
		t.Fatal("second connection not working")
	}
}

func TestDisconnect_SendsBye(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	eventually(t, "connected", func() bool { return e.hub.Connected(id) })
	e.hub.Disconnect(id)
	env := recv(t, c)
	var b proto.Bye
	_ = json.Unmarshal(env.Body, &b)
	if env.Type != proto.TypeBye || b.Reason != "server removed" {
		t.Fatalf("got %s %+v, want bye", env.Type, b)
	}
}

func TestStatus_Transitions(t *testing.T) {
	now := time.Date(2026, 11, 5, 14, 6, 0, 0, time.UTC)
	s := servers.Server{}
	if got := fleet.StatusOf(s, now); got != fleet.StatusWaiting {
		t.Fatalf("never seen = %s", got)
	}
	seen := now.Add(-10 * time.Second)
	s.LastSeenAt = &seen
	if got := fleet.StatusOf(s, now); got != fleet.StatusOnline {
		t.Fatalf("10 s ago = %s", got)
	}
	old := now.Add(-46 * time.Second)
	s.LastSeenAt = &old
	if got := fleet.StatusOf(s, now); got != fleet.StatusReconnecting {
		t.Fatalf("46 s ago = %s", got)
	}
	gone := now.Add(-fleet.OutageAfter - time.Second)
	s.LastSeenAt = &gone
	if got := fleet.StatusOf(s, now); got != fleet.StatusOffline {
		t.Fatalf("past the outage threshold = %s", got)
	}
}

func TestStatusSentence_PlainWordsNoEmDash(t *testing.T) {
	now := time.Date(2026, 11, 5, 14, 6, 0, 0, time.UTC)
	seen := now.Add(-3 * time.Second)
	if got := fleet.StatusSentence(servers.Server{LastSeenAt: &seen}, now); got != "Online. The helper checked in 3 s ago." {
		t.Fatalf("online = %q", got)
	}
	gone := time.Date(2026, 11, 5, 14, 2, 0, 0, time.UTC)
	got := fleet.StatusSentence(servers.Server{LastSeenAt: &gone}, now)
	if got != "Not reporting since 14:02 UTC (4 minutes). Apps on it may still be running. Check that the server is on and can reach the control server." {
		t.Fatalf("offline = %q", got)
	}
	if w := fleet.StatusSentence(servers.Server{}, now); w != "Waiting for this server to call in. Run the join command on it." {
		t.Fatalf("waiting = %q", w)
	}
	for _, s := range []string{got} {
		if strings.ContainsAny(s, "—–") {
			t.Fatalf("dash in %q", s)
		}
	}
}

func TestConnect_RemovedDuringSessionIsDropped(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	// The server is removed, but (say) its Disconnect raced the registration.
	_, _ = e.pool.Exec(context.Background(), `update servers set removed_at = now() where id = $1`, id)
	send(t, c, proto.TypeMetrics, proto.Metrics{At: time.Now(), CPUPct: 1})
	env := recv(t, c)
	if env.Type != proto.TypeBye {
		t.Fatalf("got %s, want bye for a removed server", env.Type)
	}
	var n int
	_ = e.pool.QueryRow(context.Background(), `select count(*) from server_metrics where server_id = $1`, id).Scan(&n)
	if n != 0 {
		t.Fatal("metrics stored for a removed server")
	}
	eventually(t, "removed server to be unregistered", func() bool { return !e.hub.Connected(id) })
}

func TestConnect_ReplacingUnresponsiveConnectionDoesNotBlockHub(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	first := e.dial(t, cert)
	send(t, first, proto.TypeHello, proto.Hello{})
	recv(t, first) // after this, first never reads again, so its close handshake stalls
	second := e.dial(t, cert)
	send(t, second, proto.TypeHello, proto.Hello{})
	recv(t, second)
	start := time.Now()
	done := make(chan bool, 1)
	go func() { done <- e.hub.Connected(id) }()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("second connection not registered")
		}
	case <-time.After(time.Second):
		t.Fatalf("hub blocked for over a second while closing the old connection")
	}
	_ = start
}

// An image copy rides through the control server: frames one helper sends
// on its stream arrive on the other helper's stream, until the relay stops.
func TestRelay_FramesGoFromOneHelperToTheOther(t *testing.T) {
	e := newHubEnv(t)
	fromID, fromCert := e.newServer(t, "edge-01")
	toID, toCert := e.newServer(t, "edge-02")
	from, to := e.dial(t, fromCert), e.dial(t, toCert)
	for _, c := range []*websocket.Conn{from, to} {
		send(t, c, proto.TypeHello, proto.Hello{Hostname: "h", OS: "linux", Arch: "amd64", AgentVersion: "0.1.0"})
		recv(t, c)
	}
	eventually(t, "both helpers to be connected", func() bool { return e.hub.Connected(fromID) && e.hub.Connected(toID) })
	window, stop := e.hub.Relay(fromID, proto.CopyStreamBase+1, toID, proto.CopyStreamBase+2)
	if window != 0 {
		t.Fatalf("window %d between helpers that take none", window)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = from.Write(ctx, websocket.MessageBinary, proto.EncodeFrame(proto.CopyStreamBase+1, []byte("layer bytes")))
	for {
		typ, b, err := to.Read(ctx)
		if err != nil {
			t.Fatalf("the frame did not arrive: %v", err)
		}
		if typ != websocket.MessageBinary {
			continue // metrics interval and the like
		}
		id, p, _ := proto.DecodeFrame(b)
		if id != proto.CopyStreamBase+2 || string(p) != "layer bytes" {
			t.Fatalf("arrived on %d: %q", id, p)
		}
		break
	}
	stop()
	_ = from.Write(ctx, websocket.MessageBinary, proto.EncodeFrame(proto.CopyStreamBase+1, []byte("after the end")))
	rctx, rcancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer rcancel()
	for {
		typ, b, err := to.Read(rctx)
		if err != nil {
			return // nothing more arrived
		}
		if typ == websocket.MessageBinary {
			t.Fatalf("a frame arrived after the relay stopped: %q", b)
		}
	}
}

func TestHubStoresContainerSamplesAndDeaths(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "h"})
	recv(t, c)
	// A part that runs on this server: a death is kept only for such a part (#1013).
	svc := uuid.New()
	{
		ctx := context.Background()
		var ws uuid.UUID
		if err := e.pool.QueryRow(ctx, `select workspace_id from servers where id = $1`, id).Scan(&ws); err != nil {
			t.Fatal(err)
		}
		proj, env := uuid.New(), uuid.New()
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{proj, ws}},
			{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws, proj, id}},
			{`insert into services (id, workspace_id, environment_id, kind, name, image, settings) values ($1, $2, $3, 'app', 'web', 'nginx', '{}')`, []any{svc, ws, env}},
		} {
			if _, err := e.pool.Exec(ctx, q.sql, q.args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	at := time.Now().Truncate(time.Second)
	send(t, c, proto.TypeMetrics, proto.Metrics{At: at, CPUPct: 1,
		Containers: []proto.ContainerSample{{ServiceID: svc.String(), CPUPct: 12.5, MemBytes: 300}, {ServiceID: "not-an-id", CPUPct: 1}},
		Deaths:     []proto.Death{{ServiceID: svc.String(), Container: "ss-a-b-1", At: at, ExitCode: 137}},
		Sites:      []proto.SiteSample{{Host: "shop.example", ServiceID: svc.String(), Requests: 9, R5xx: 2, P50Ms: 40}},
	})
	eventually(t, "container sample and death", func() bool {
		var cpu float64
		var code int
		_ = e.pool.QueryRow(context.Background(), `select cpu_pct from container_samples where service_id = $1 and server_id = $2`, svc, id).Scan(&cpu)
		_ = e.pool.QueryRow(context.Background(), `select exit_code from service_deaths where service_id = $1 and server_id = $2`, svc, id).Scan(&code)
		var req int
		_ = e.pool.QueryRow(context.Background(), `select requests from site_samples where service_id = $1 and host = 'shop.example'`, svc).Scan(&req)
		return cpu == 12.5 && code == 137 && req == 9
	})
}

// When a helper's connection ends, OnGone hears of it: the helper took its
// terminals with it, so the control server ends their sessions too.
func TestConnect_OnGoneWhenTheConnectionEnds(t *testing.T) {
	gone := make(chan uuid.UUID, 1)
	e := newHubEnvWith(t, func(d *fleet.Deps) { d.OnGone = func(id uuid.UUID) { gone <- id } })
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "edge-01", Caps: &proto.HelperCaps{Terminals: true}})
	_ = recv(t, c)
	eventually(t, "the helper to be connected", func() bool { return e.hub.Connected(id) })
	if h, ok := e.hub.Hello(id); !ok || !h.SupportsTerminals() {
		t.Fatalf("hello = %+v", h)
	}
	_ = c.CloseNow()
	select {
	case got := <-gone:
		if got != id {
			t.Fatalf("gone = %s", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("OnGone was not called")
	}
}

// #26: never "(0 min)": less than a minute, then minutes, hours and days.
// #1806: a time in a sentence is UTC and says so, whatever zone the control server's clock is in
// (a database hands its times back in the server's own zone).
func TestStatusSentence_TimesAreUTCOnANonUTCClock(t *testing.T) {
	wat := time.FixedZone("WAT", 3600)
	now := time.Date(2026, 11, 5, 15, 6, 0, 0, wat)
	gone := time.Date(2026, 11, 5, 15, 2, 0, 0, wat)
	s := servers.Server{LastSeenAt: &gone}
	if got := fleet.StatusSentence(s, now); !strings.HasPrefix(got, "Not reporting since 14:02 UTC (4 minutes).") {
		t.Fatalf("sentence = %q, want 14:02 UTC", got)
	}
	ref := &fleet.Refusal{At: time.Date(2026, 11, 5, 15, 4, 0, 0, wat), Why: "its code is used up", Do: "Make a new one."}
	got := fleet.StatusSentenceWith(s, now, ref)
	if !strings.Contains(got, "since 14:02 UTC (4 minutes)") || !strings.Contains(got, "away at 14:04 UTC:") {
		t.Fatalf("sentence = %q, want both times in UTC", got)
	}
}

func TestStatusSentence_HowLongInWords(t *testing.T) {
	now := time.Date(2026, 11, 5, 14, 6, 0, 0, time.UTC)
	for since, want := range map[time.Duration]string{
		4 * time.Minute:  "(4 minutes)",
		5 * time.Minute:  "(5 minutes)",
		90 * time.Minute: "(2 hours)",
		5 * time.Hour:    "(5 hours)",
		72 * time.Hour:   "(3 days)",
	} {
		seen := now.Add(-since)
		if got := fleet.StatusSentence(servers.Server{LastSeenAt: &seen}, now); !strings.Contains(got, want) {
			t.Fatalf("%v ago = %q, want %s", since, got, want)
		}
	}
}

// Welcome carries the current helper address, and a move is announced to the
// helpers that are connected (issue 882).
func TestWelcome_CarriesTheHelperAddress(t *testing.T) {
	url := "https://old.example.net:7443"
	e := newHubEnvWith(t, func(d *fleet.Deps) { d.HelperURL = func() string { return url } })
	_, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "edge-01.lon", AgentVersion: "1"})
	var w proto.Welcome
	_ = json.Unmarshal(recv(t, c).Body, &w)
	if w.Address == nil || w.Address.ControlURL != url || w.Address.ConnectURL != "wss://old.example.net:7443/connect" {
		t.Fatalf("welcome address = %+v", w.Address)
	}
}

// Welcome also lists the older helper addresses that still reach the control
// server, so a helper keeps a way back if the current one stops working
// (issue 955). The current address is never listed as older.
func TestWelcome_CarriesTheOlderAddresses(t *testing.T) {
	url := "https://panel.example.com:7443"
	e := newHubEnvWith(t, func(d *fleet.Deps) {
		d.HelperURL = func() string { return url }
		d.HelperOlderURLs = func() []string { return []string{"https://203.0.113.5:7443", url} }
	})
	_, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "edge-01.lon", AgentVersion: "1"})
	var w proto.Welcome
	_ = json.Unmarshal(recv(t, c).Body, &w)
	if w.Address == nil || len(w.Address.Older) != 1 || w.Address.Older[0] != "wss://203.0.113.5:7443/connect" {
		t.Fatalf("welcome address = %+v", w.Address)
	}
}

func TestAnnounceAddress_TellsConnectedHelpers(t *testing.T) {
	url := "https://old.example.net:7443"
	e := newHubEnvWith(t, func(d *fleet.Deps) { d.HelperURL = func() string { return url } })
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "edge-01.lon", AgentVersion: "1"})
	recv(t, c) // welcome
	eventually(t, "the helper to be connected", func() bool { return e.hub.Connected(id) })
	url = "https://panel.example.com:7443"
	e.hub.AnnounceAddress()
	env := recv(t, c)
	var a proto.Address
	_ = json.Unmarshal(env.Body, &a)
	if env.Type != proto.TypeAddress || a.ControlURL != url || a.ConnectURL != "wss://panel.example.com:7443/connect" {
		t.Fatalf("announcement = %s %+v", env.Type, a)
	}
}

func TestWelcome_NoAddressWhenNoneIsKnown(t *testing.T) {
	e := newHubEnv(t)
	_, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "edge-01.lon", AgentVersion: "1"})
	var w proto.Welcome
	_ = json.Unmarshal(recv(t, c).Body, &w)
	if w.Address != nil {
		t.Fatalf("welcome address = %+v, want none", w.Address)
	}
}

// renewOver asks for a new certificate over c for a new key, and returns it
// with the new key (#43).
func renewOver(t *testing.T, c *websocket.Conn) (proto.Renewed, tls.Certificate) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	send(t, c, proto.TypeRenew, proto.Renew{CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))})
	for {
		env := recv(t, c)
		if env.Type != proto.TypeRenewed {
			continue
		}
		var rn proto.Renewed
		_ = json.Unmarshal(env.Body, &rn)
		var cert tls.Certificate
		if b, _ := pem.Decode([]byte(rn.CertPEM)); b != nil {
			cert = tls.Certificate{Certificate: [][]byte{b.Bytes}, PrivateKey: key}
		}
		return rn, cert
	}
}

// #43: a helper renews its certificate over its connection. The new one is
// for the same server; the old one still connects until the helper first
// connects with the new one, and is refused after that.
func TestRenew_NewCertificateForTheSameServer(t *testing.T) {
	e := newHubEnv(t)
	id, old := e.newServer(t, "edge-01")
	c := e.dial(t, old)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "edge-01"})
	if env := recv(t, c); env.Type != proto.TypeWelcome {
		t.Fatalf("got %s, want welcome", env.Type)
	}
	rn, renewed := renewOver(t, c)
	if rn.Error != "" || len(renewed.Certificate) == 0 {
		t.Fatalf("renewed = %+v", rn)
	}
	leaf, err := x509.ParseCertificate(renewed.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := pki.ServerIDFromCert(leaf); got != id {
		t.Fatalf("renewed certificate is for %s, want %s", got, id)
	}
	if time.Until(leaf.NotAfter) < fleet.HelperCertTTL-time.Hour {
		t.Fatalf("renewed certificate ends %s, want about %s from now", leaf.NotAfter, fleet.HelperCertTTL)
	}
	_ = c.CloseNow()

	// The helper may not have saved it yet: the old certificate still works.
	c2 := e.dial(t, old)
	send(t, c2, proto.TypeHello, proto.Hello{Hostname: "edge-01"})
	if env := recv(t, c2); env.Type != proto.TypeWelcome {
		t.Fatalf("the replaced certificate was refused before the new one was used: %s", env.Type)
	}
	_ = c2.CloseNow()

	// Once the new one connects, the old one is refused.
	c3 := e.dial(t, renewed)
	send(t, c3, proto.TypeHello, proto.Hello{Hostname: "edge-01"})
	if env := recv(t, c3); env.Type != proto.TypeWelcome {
		t.Fatalf("the renewed certificate was refused: %s", env.Type)
	}
	if code := e.connectStatus(t, old); code != proto.StatusRemoved {
		t.Fatalf("the replaced certificate still connects after the new one was used: %d", code)
	}
}

// #43: a removed server's helper gets no new certificate.
func TestRenew_RemovedServerGetsNone(t *testing.T) {
	e := newHubEnv(t)
	id, old := e.newServer(t, "edge-01")
	c := e.dial(t, old)
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "edge-01"})
	_ = recv(t, c)
	if _, err := e.pool.Exec(context.Background(), `update servers set removed_at = now() where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	// The hub may first notice the removal on the connection's own check-in
	// and say goodbye; either way no certificate is given.
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	b, _ := proto.Encode(proto.TypeRenew, proto.Renew{CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))})
	wctx, wcancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer wcancel()
	if err := c.Write(wctx, websocket.MessageText, b); err != nil {
		return // closed already: removed, and nothing given
	}
	for {
		rctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, raw, err := c.Read(rctx)
		cancel()
		if err != nil {
			return // closed: removed, and nothing given
		}
		env, err := proto.Decode(raw)
		if err != nil || env.Type == proto.TypeBye {
			return
		}
		if env.Type == proto.TypeRenewed {
			var rn proto.Renewed
			_ = json.Unmarshal(env.Body, &rn)
			if rn.Error == "" || rn.CertPEM != "" {
				t.Fatalf("a removed server was given a certificate: %+v", rn)
			}
			return
		}
	}
}

// #1067 review: a certificate far from its end is not renewed, so a stolen
// key cannot mint itself a fresh 90 days.
func TestRenew_NotDueIsRefused(t *testing.T) {
	e := newHubEnv(t)
	id := uuid.Must(uuid.NewV7())
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	certPEM, serial, err := e.ca.SignHelperCSR(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}), id, fleet.HelperCertTTL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `insert into servers (id, workspace_id, name, cert_serial) values ($1, $2, 'edge-01', $3)`, id, e.ws, serial); err != nil {
		t.Fatal(err)
	}
	b, _ := pem.Decode(certPEM)
	c := e.dial(t, tls.Certificate{Certificate: [][]byte{b.Bytes}, PrivateKey: key})
	send(t, c, proto.TypeHello, proto.Hello{Hostname: "edge-01"})
	_ = recv(t, c)
	if rn, cert := renewOver(t, c); rn.Error == "" || len(cert.Certificate) != 0 {
		t.Fatalf("a certificate 90 days from its end was renewed: %+v", rn)
	}
	var now string
	_ = e.pool.QueryRow(context.Background(), `select cert_serial from servers where id = $1`, id).Scan(&now)
	if now != serial {
		t.Fatal("a refused renewal changed the server's certificate")
	}
}

// #47: a helper's connection ends when the control server shuts down; it
// used to run on a context of its own and outlive the shutdown.
func TestConnect_EndsWhenTheControlServerStops(t *testing.T) {
	gone := make(chan uuid.UUID, 1)
	e := newHubEnvWith(t, func(d *fleet.Deps) { d.OnGone = func(id uuid.UUID) { gone <- id } })
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	eventually(t, "the helper to be connected", func() bool { return e.hub.Connected(id) })
	e.stop()
	select {
	case <-gone:
	case <-time.After(3 * time.Second):
		t.Fatal("the helper's connection outlived the control server's shutdown")
	}
}

// #47: a helper that stops answering (a half-open connection) is noticed
// by pings and dropped, rather than counted as connected for many minutes.
func TestConnect_DropsAHelperThatStopsAnsweringPings(t *testing.T) {
	gone := make(chan uuid.UUID, 1)
	e := newHubEnvWith(t, func(d *fleet.Deps) {
		d.OnGone = func(id uuid.UUID) { gone <- id }
		d.PingInterval = 100 * time.Millisecond
		d.PingTimeout = 200 * time.Millisecond
	})
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	eventually(t, "the helper to be connected", func() bool { return e.hub.Connected(id) })
	// The helper no longer reads, so it answers no ping.
	select {
	case <-gone:
	case <-time.After(3 * time.Second):
		t.Fatal("a helper that answers no ping was kept")
	}
}

// A helper that reads answers the pings and stays.
func TestConnect_KeepsAHelperThatAnswersPings(t *testing.T) {
	e := newHubEnvWith(t, func(d *fleet.Deps) {
		d.PingInterval = 50 * time.Millisecond
		d.PingTimeout = 200 * time.Millisecond
	})
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	// Reading answers pings, as a helper reads all the time (it also gets
	// the control server's "alive" messages, #1136); a Read whose context
	// ends closes the connection, so it reads in the background.
	go func() {
		for {
			if _, _, err := c.Read(context.Background()); err != nil {
				return
			}
		}
	}()
	time.Sleep(700 * time.Millisecond)
	if !e.hub.Connected(id) {
		t.Fatal("a helper that answered every ping was dropped")
	}
}

// The time a ping takes to come back is what the helper "answers in" (V7,
// servers): unknown until the first ping has been answered, then a real figure.
func TestConnect_RemembersHowFastAHelperAnswers(t *testing.T) {
	e := newHubEnvWith(t, func(d *fleet.Deps) {
		d.PingInterval = 50 * time.Millisecond
		d.PingTimeout = 200 * time.Millisecond
	})
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	if _, ok := e.hub.AnswersIn(id); ok {
		t.Fatal("a time was reported before any ping was answered")
	}
	go func() {
		for {
			if _, _, err := c.Read(context.Background()); err != nil {
				return
			}
		}
	}()
	eventually(t, "a ping to be answered", func() bool {
		d, ok := e.hub.AnswersIn(id)
		return ok && d > 0 && d < time.Second
	})
}

// #47: a sample's time comes from the helper's clock; one far off is
// stored at the time it arrived, so a skewed clock cannot plant rows in
// the future or rewrite the past.
func TestConnect_SkewedSampleTimesAreStoredAsReceived(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	before := time.Now()
	send(t, c, proto.TypeMetrics, proto.Metrics{At: before.Add(48 * time.Hour), CPUPct: 1})
	send(t, c, proto.TypeMetrics, proto.Metrics{At: before.Add(-30 * 24 * time.Hour), CPUPct: 2})
	eventually(t, "two metric rows", func() bool {
		var n int
		_ = e.pool.QueryRow(context.Background(), `select count(*) from server_metrics where server_id = $1`, id).Scan(&n)
		return n == 2
	})
	var lo, hi time.Time
	_ = e.pool.QueryRow(context.Background(), `select min(at), max(at) from server_metrics where server_id = $1`, id).Scan(&lo, &hi)
	if hi.After(time.Now().Add(time.Minute)) || lo.Before(before.Add(-2*time.Hour)) {
		t.Fatalf("samples stored from %s to %s; sent around %s", lo, hi, before)
	}
}

// #1136: a helper that answers no ping (its read loop is busy) but still
// sends is kept.
func TestConnect_KeepsABusyHelperThatStillSends(t *testing.T) {
	e := newHubEnvWith(t, func(d *fleet.Deps) {
		d.PingInterval = 50 * time.Millisecond
		d.PingTimeout = 100 * time.Millisecond
	})
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	stop := time.After(700 * time.Millisecond)
	for done := false; !done; {
		select {
		case <-stop:
			done = true
		case <-time.After(40 * time.Millisecond):
			send(t, c, proto.TypePing, struct{}{}) // never reads: no ping is answered
		}
	}
	if !e.hub.Connected(id) {
		t.Fatal("a helper that kept sending was dropped")
	}
}

// #1136: while the control server's own read loop is busy (a slow handler,
// a database stall), the helper is not dropped, and it keeps hearing that the
// control server is alive.
func TestConnect_BusyReadLoopKeepsTheHelperAndSaysAlive(t *testing.T) {
	release := make(chan struct{})
	e := newHubEnvWith(t, func(d *fleet.Deps) {
		d.PingInterval = 50 * time.Millisecond
		d.PingTimeout = 100 * time.Millisecond
		d.OnMessage = func(context.Context, uuid.UUID, proto.Envelope) { <-release }
	})
	defer close(release)
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	alive := make(chan struct{}, 1)
	go func() {
		for {
			_, b, err := c.Read(context.Background())
			if err != nil {
				return
			}
			if env, err := proto.Decode(b); err == nil && env.Type == proto.TypeAlive {
				select {
				case alive <- struct{}{}:
				default:
				}
			}
		}
	}()
	send(t, c, "jobResult", struct{}{}) // the hub's read loop now waits in OnMessage
	time.Sleep(700 * time.Millisecond)
	if !e.hub.Connected(id) {
		t.Fatal("the helper was dropped while the control server itself was busy")
	}
	select {
	case <-alive:
	case <-time.After(time.Second):
		t.Fatal("the helper heard nothing while the control server was busy")
	}
}

// #1953: any message from the helper counts as hearing from it, not only a ping or a sample. A
// helper busy with a long step still sends its job output, and must not look silent meanwhile.
func TestConnect_AnyMessageCountsAsHeardFrom(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	old := time.Now().Add(-2 * time.Minute)
	if _, err := e.pool.Exec(context.Background(), `update servers set last_seen_at = $2 where id = $1`, id, old); err != nil {
		t.Fatal(err)
	}
	send(t, c, proto.TypeJobLog, proto.JobLog{})
	eventually(t, "last_seen_at is refreshed by a job log", func() bool {
		var seen time.Time
		_ = e.pool.QueryRow(context.Background(), `select last_seen_at from servers where id = $1`, id).Scan(&seen)
		return time.Since(seen) < 30*time.Second
	})
}
