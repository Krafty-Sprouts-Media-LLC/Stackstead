// Tests for the reach check (issue 455): a server that visitors cannot
// reach on 80 and 443 gets an alert with the likely cause and a level, its
// result is stored for its page, and it clears once visitors get through.
// Also the real probe against local listeners.
package reach_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/reach"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type world struct {
	pool    *pgxpool.Pool
	ws      uuid.UUID
	server  uuid.UUID
	now     time.Time
	mu      sync.Mutex
	ports   reach.Ports
	probes  int
	proxyOK bool
	c       *reach.Checker
}

func newWorld(t *testing.T, serves bool) *world {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &world{pool: pool, ws: ws.ID, server: uuid.New(), now: time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC), proxyOK: true}
	clock := func() time.Time { return w.now }
	d := &notify.Deps{Pool: pool, Senders: map[string]notify.Sender{}, Now: clock, Logf: t.Logf, PublicURL: "https://control.example.com"}
	e := &alerts.Engine{Pool: pool, Notify: d, Now: clock, Logf: t.Logf}
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name, last_seen_at, public_ip) values ($1, $2, 'ss1', $3, '203.0.113.5')`, w.server, w.ws, w.now); err != nil {
		t.Fatal(err)
	}
	if serves {
		proj, env := uuid.New(), uuid.New()
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`insert into projects (id, workspace_id, name) values ($1, $2, 'happy')`, []any{proj, w.ws}},
			{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, w.ws, proj, w.server}},
			{`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, live_image, status)
				values ($1, $2, $3, 'app', 'web', 'nginx', '{"replicas":1,"port":80}', '{"replicas":1,"port":80}', 'nginx', 'running')`, []any{uuid.New(), w.ws, env}},
		} {
			if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.c = &reach.Checker{Pool: pool, Alerts: e, Now: clock, Recheck: time.Millisecond, Logf: t.Logf,
		Probe: func(context.Context, netip.Addr) reach.Ports {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.probes++
			return w.ports
		},
		Actual: func(uuid.UUID) (proto.Actual, bool) {
			w.mu.Lock()
			defer w.mu.Unlock()
			return proto.Actual{ProxyOK: w.proxyOK}, true
		},
	}
	return w
}

func (w *world) set(http, https string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ports = reach.Ports{HTTP: http, HTTPS: https}
}

func (w *world) check(t *testing.T) {
	t.Helper()
	if err := w.c.CheckAll(context.Background(), uuid.Nil); err != nil {
		t.Fatal(err)
	}
}

type openAlert struct {
	title, severity, strength, cause, short, action string
}

func (w *world) alert(t *testing.T) (openAlert, bool) {
	t.Helper()
	var a openAlert
	var action []byte
	err := w.pool.QueryRow(context.Background(), `select title, severity, coalesce(cause_strength, ''), coalesce(cause_text, ''), coalesce(cause_short, ''), cause_action
		from alerts where kind = $1 and subject_id = $2 and state = 'open'`, alerts.KindUnreachable, w.server).Scan(&a.title, &a.severity, &a.strength, &a.cause, &a.short, &action)
	if err != nil {
		return a, false
	}
	a.action = string(action)
	return a, true
}

func (w *world) stored(t *testing.T) reach.Result {
	t.Helper()
	var raw []byte
	if err := w.pool.QueryRow(context.Background(), `select reach from servers where id = $1`, w.server).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var r reach.Result
	_ = json.Unmarshal(raw, &r)
	return r
}

func TestBlockedServerGetsAnOutageWithTheProviderFirewallFirst(t *testing.T) {
	w := newWorld(t, true)
	w.set(reach.Blocked, reach.Blocked)
	w.check(t)
	a, ok := w.alert(t)
	if !ok {
		t.Fatal("no alert")
	}
	if a.title != "ss1 does not answer from outside on ports 80 and 443" || a.severity != alerts.Outage {
		t.Fatalf("alert = %+v", a)
	}
	if a.strength != alerts.Likely || a.short != "the provider's firewall" {
		t.Fatalf("cause = %+v", a)
	}
	if lvl := alerts.LevelOf(alerts.KindUnreachable, a.severity, false, false); lvl != notify.Wake {
		t.Fatalf("level = %v, want wake", lvl)
	}
	if w.probes != 2 {
		t.Fatalf("probes = %d, want a recheck before raising", w.probes)
	}
	if r := w.stored(t); r.Reached || r.Cause != reach.CauseProviderFirewall || !r.Serves || r.HTTP != reach.Blocked {
		t.Fatalf("stored = %+v", r)
	}
}

func TestServerFirewallFoundByTheHelperIsTheLikelyCause(t *testing.T) {
	w := newWorld(t, true)
	fw, _ := json.Marshal(proto.Firewall{Kind: proto.FirewallFirewalld, Closed: true, Detail: "firewalld is on and does not allow http and https (ports 80 and 443)."})
	_, _ = w.pool.Exec(context.Background(), `update servers set firewall = $2 where id = $1`, w.server, fw)
	w.set(reach.Blocked, reach.Blocked)
	w.check(t)
	a, _ := w.alert(t)
	if a.short != "the server's firewall" || !strings.Contains(a.cause, "firewalld") {
		t.Fatalf("cause = %+v", a)
	}
}

func TestProxyNotRunningIsAKnownCauseWithRestart(t *testing.T) {
	w := newWorld(t, true)
	w.proxyOK = false
	w.set(reach.Refused, reach.Refused)
	w.check(t)
	a, _ := w.alert(t)
	if a.strength != alerts.Known || a.short != "web proxy not running" || !strings.Contains(a.action, "Restart it") {
		t.Fatalf("cause = %+v", a)
	}
}

func TestReachedClearsTheAlert(t *testing.T) {
	w := newWorld(t, true)
	w.set(reach.Blocked, reach.Blocked)
	w.check(t)
	w.set(reach.Open, reach.Open)
	w.check(t)
	if _, ok := w.alert(t); ok {
		t.Fatal("alert still open")
	}
	if r := w.stored(t); !r.Reached || r.Cause != "" {
		t.Fatalf("stored = %+v", r)
	}
}

func TestOneFailedLookIsNotAnAlert(t *testing.T) {
	w := newWorld(t, true)
	w.set(reach.Blocked, reach.Blocked)
	w.c.Probe = func(context.Context, netip.Addr) reach.Ports {
		w.probes++
		if w.probes == 1 {
			return reach.Ports{HTTP: reach.Blocked, HTTPS: reach.Blocked}
		}
		return reach.Ports{HTTP: reach.Open, HTTPS: reach.Open}
	}
	w.check(t)
	if _, ok := w.alert(t); ok {
		t.Fatal("raised on one failed look")
	}
}

// A server with no app yet has no web proxy, so a refusal is expected; a
// dropped port is told, at Tell me today, since nobody is affected yet.
func TestServerWithoutAppsOnlyMindsBlockedPorts(t *testing.T) {
	w := newWorld(t, false)
	w.set(reach.Refused, reach.Refused)
	w.check(t)
	if _, ok := w.alert(t); ok {
		t.Fatal("alert for a server that serves nothing and refuses")
	}
	w.set(reach.Blocked, reach.Blocked)
	w.check(t)
	a, ok := w.alert(t)
	if !ok || a.severity != alerts.Action {
		t.Fatalf("alert = %+v, %v", a, ok)
	}
}

func TestPrivateAddressesAreNotChecked(t *testing.T) {
	w := newWorld(t, true)
	_, _ = w.pool.Exec(context.Background(), `update servers set public_ip = '10.0.0.5' where id = $1`, w.server)
	w.check(t)
	if w.probes != 0 {
		t.Fatalf("probed a private address")
	}
}

func TestOnePortTitle(t *testing.T) {
	a := reach.Alert(uuid.New(), uuid.New(), "ss1", reach.Result{Ports: reach.Ports{HTTP: reach.Open, HTTPS: reach.Blocked}, Serves: true}, nil)
	if a.Title != "ss1 does not answer from outside on port 443" {
		t.Fatalf("title = %q", a.Title)
	}
	if !strings.Contains(a.Todo, "provider's firewall") || strings.Index(a.Todo, "provider") > strings.Index(a.Todo, "own firewall") ||
		strings.Index(a.Todo, "own firewall") > strings.Index(a.Todo, "web proxy") {
		t.Fatalf("todo is not in order: %q", a.Todo)
	}
}

// The real probe: an HTTP answer on the first port is open, a closed port
// is refused.
func TestDialPorts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != reach.Path {
			t.Errorf("path = %q", r.URL.Path)
		}
	}))
	defer srv.Close()
	ap := netip.MustParseAddrPort(srv.Listener.Addr().String())
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := netip.MustParseAddrPort(l.Addr().String()).Port()
	_ = l.Close()
	p := reach.DialPorts(context.Background(), ap.Addr(), ap.Port(), closed)
	if p.HTTP != reach.Open || p.HTTPS != reach.Refused {
		t.Fatalf("ports = %+v", p)
	}
}

type cfDNS struct{}

func (cfDNS) LookupHost(_ context.Context, host string) ([]string, error) {
	if host == "shop.example.com" {
		return []string{"104.16.132.229"}, nil // Cloudflare's proxy
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

// #563: a server limited to Cloudflare does not answer the control server,
// but visitors reach it through Cloudflare: no outage.
func TestBehindCloudflareVisitorsReachItNoOutage(t *testing.T) {
	w := newWorld(t, true)
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host) select $1, workspace_id, id, 'shop.example.com' from services where workspace_id = $2`, uuid.New(), w.ws); err != nil {
		t.Fatal(err)
	}
	w.set(reach.Blocked, reach.Blocked)
	var asked []string
	w.c.Resolver = cfDNS{}
	w.c.ViaProxy = func(_ context.Context, hosts []string) bool { asked = hosts; return true }
	w.check(t)
	if _, ok := w.alert(t); ok {
		t.Fatal("an outage for a server visitors reach through Cloudflare")
	}
	if r := w.stored(t); !r.Reached || !r.ViaProxy || len(asked) != 1 || asked[0] != "shop.example.com" {
		t.Fatalf("stored = %+v, asked %v", r, asked)
	}
	// Cloudflare cannot reach it either (522): that is an outage.
	w.c.ViaProxy = func(context.Context, []string) bool { return false }
	w.check(t)
	if _, ok := w.alert(t); !ok {
		t.Fatal("no alert when visitors do not get through Cloudflare either")
	}
}

// #563: from a control server without IPv6, an IPv6-only server is not
// judged at all.
func TestIPv6OnlyServerNotJudgedWithoutIPv6Here(t *testing.T) {
	w := newWorld(t, true)
	if _, err := w.pool.Exec(context.Background(), `update servers set public_ip = '2001:db8::5' where id = $1`, w.server); err != nil {
		t.Fatal(err)
	}
	w.c.AllowPrivate = true // 2001:db8:: is a documentation range
	w.c.HasIPv6 = func() bool { return false }
	w.set(reach.Blocked, reach.Blocked)
	w.check(t)
	if _, ok := w.alert(t); ok || w.probes != 0 {
		t.Fatalf("judged an IPv6-only server from a machine without IPv6 (probes %d)", w.probes)
	}
	w.c.HasIPv6 = func() bool { return true }
	w.check(t)
	if _, ok := w.alert(t); !ok {
		t.Fatal("with IPv6 here, a blocked IPv6 server gets its alert")
	}
}
