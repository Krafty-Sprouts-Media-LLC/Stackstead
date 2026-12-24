// Tests for uptime checks: one per public address, up below 500 (and with
// the word, when set), down only after two failures in a row, nothing while
// the control server is cut off, a row a day, and certificates near expiry.
package uptime_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/uptime"
)

type uworld struct {
	pool    *pgxpool.Pool
	ws, svc uuid.UUID
	now     time.Time
	mu      sync.Mutex
	reach   bool
	gate    *alerts.Gate
	p       *uptime.Prober
}

func newUWorld(t *testing.T) *uworld {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &uworld{pool: pool, ws: ws.ID, svc: uuid.New(), now: time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC), reach: true}
	server, proj, env := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name, last_seen_at) values ($1, $2, 'edge-01', now())`, []any{server, w.ws}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{proj, w.ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, w.ws, proj, server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, live_image, status)
			values ($1, $2, $3, 'app', 'shop-web', 'nginx', '{"replicas":1,"port":80}', '{"replicas":1,"port":80}', 'nginx', 'running')`, []any{w.svc, w.ws, env}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	clock := func() time.Time { return w.now }
	e := &alerts.Engine{Pool: pool, Notify: &notify.Deps{Pool: pool, Now: clock, PublicURL: "https://control.example.com"}, Now: clock, Logf: t.Logf}
	w.gate = &alerts.Gate{Pool: pool, E: e, Now: clock, Probe: func(context.Context) bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.reach
	}}
	w.gate.Tick(ctx)
	w.p = &uptime.Prober{Pool: pool, Alerts: e, Gate: w.gate, Now: clock, Scheme: "http", Timeout: time.Second, AllowPrivate: true}
	return w
}

// check adds a check of address for the service and returns its id.
func (w *uworld) check(t *testing.T, address, path, word string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := w.pool.Exec(context.Background(), `insert into uptime_checks (id, workspace_id, service_id, address, path, word) values ($1, $2, $3, $4, $5, $6)`,
		id, w.ws, w.svc, address, path, word); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *uworld) tick(t *testing.T, d time.Duration) {
	t.Helper()
	w.now = w.now.Add(d)
	if err := w.p.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// last is the newest result of a check: up (nil when not checked) and status.
func (w *uworld) last(t *testing.T, id uuid.UUID) (*bool, int) {
	t.Helper()
	var up *bool
	var status *int
	_ = w.pool.QueryRow(context.Background(), `select up, status from uptime_results where check_id = $1 order by at desc limit 1`, id).Scan(&up, &status)
	if status == nil {
		return up, 0
	}
	return up, *status
}

func (w *uworld) siteDown(t *testing.T) int {
	t.Helper()
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from alerts where kind = 'site-down' and state = 'open'`).Scan(&n)
	return n
}

func host(srv *httptest.Server) string { return strings.TrimPrefix(srv.URL, "http://") }

func TestSyncFollowsAddresses(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	_, _ = w.pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, 'shop.example.com')`, uuid.New(), w.ws, w.svc)
	if err := uptime.Sync(ctx, w.pool); err != nil {
		t.Fatal(err)
	}
	_, _ = w.pool.Exec(ctx, `update uptime_checks set path = '/health', word = 'ok'`)
	_, _ = w.pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, 'www.shop.example.com')`, uuid.New(), w.ws, w.svc)
	_ = uptime.Sync(ctx, w.pool)
	_ = uptime.Sync(ctx, w.pool)
	rows, _ := w.pool.Query(ctx, `select address, path, word from uptime_checks order by address`)
	var got []string
	for rows.Next() {
		var a, p, word string
		_ = rows.Scan(&a, &p, &word)
		got = append(got, a+" "+p+" "+word)
	}
	rows.Close()
	if strings.Join(got, ",") != "shop.example.com /health ok,www.shop.example.com /health ok" {
		t.Fatalf("checks = %v", got)
	}
	_, _ = w.pool.Exec(ctx, `delete from domains where host = 'shop.example.com'`)
	_ = uptime.Sync(ctx, w.pool)
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from uptime_checks`).Scan(&n)
	if n != 1 {
		t.Fatalf("checks after a domain went = %d, want 1", n)
	}
}

// #2007: a domain moved between parts is checked as its new part is, not at
// / and not as the part it left.
func TestAMovedDomainIsCheckedAsItsNewPart(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	paths := func() string {
		t.Helper()
		if err := uptime.Sync(ctx, w.pool); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := w.pool.QueryRow(ctx, `select string_agg(s.name || ' ' || c.address || ' ' || c.path || ' ' || c.word, ',' order by c.address)
			from uptime_checks c join services s on s.id = c.service_id`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	api := uuid.New()
	exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, live_image, status)
		select $1, workspace_id, environment_id, 'app', 'shop-api', 'api', settings, live_settings || '{"health":{"kind":"http","path":"/up"}}', 'api', 'running' from services where id = $2`, api, w.svc)
	exec(`insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, 'shop.example.com')`, uuid.New(), w.ws, api)
	exec(`insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, 'www.example.com')`, uuid.New(), w.ws, w.svc)
	if got := paths(); got != "shop-api shop.example.com /up ,shop-web www.example.com / " {
		t.Fatalf("new checks = %q, want the api's at its health check's path", got)
	}
	exec(`update uptime_checks set path = '/ready', word = 'ok' where service_id = $1`, api)
	exec(`update domains set host = 'api.example.com' where service_id = $1`, api)
	exec(`update domains set host = 'shop.example.com' where service_id = $1`, w.svc)
	if got := paths(); got != "shop-api api.example.com /ready ok,shop-web shop.example.com / " {
		t.Fatalf("after the move = %q, want each part's own path", got)
	}
}

func TestUpBelow500(t *testing.T) {
	w := newUWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(401) }))
	defer srv.Close()
	id := w.check(t, host(srv), "/", "")
	w.tick(t, 0)
	if up, status := w.last(t, id); up == nil || !*up || status != 401 {
		t.Fatalf("401 (a protected page) = up %v status %d, want up", up, status)
	}
}

// #569: a page that is gone (404, 410) is down.
func TestPageGoneIsDown(t *testing.T) {
	w := newUWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(404) }))
	defer srv.Close()
	id := w.check(t, host(srv), "/", "")
	w.tick(t, 0)
	if up, status := w.last(t, id); up == nil || *up || status != 404 {
		t.Fatalf("404 = up %v status %d, want down", up, status)
	}
}

func TestDownNeedsTwoFailures(t *testing.T) {
	w := newUWorld(t)
	var mu sync.Mutex
	code := 503
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		rw.WriteHeader(code)
	}))
	defer srv.Close()
	w.check(t, host(srv), "/", "")
	w.tick(t, 0)
	if w.siteDown(t) != 0 {
		t.Fatal("down after one failure")
	}
	w.tick(t, 10*time.Second) // not yet time for the re-check
	w.tick(t, 20*time.Second) // the re-check, 30 s after the first failure
	if w.siteDown(t) != 1 {
		t.Fatal("not down after two failures in a row")
	}
	mu.Lock()
	code = 200
	mu.Unlock()
	w.tick(t, 60*time.Second)
	if w.siteDown(t) != 1 {
		t.Fatal("Site down ended after one good check (#565: it waits until the site stays up)")
	}
	for range 5 {
		w.tick(t, 60*time.Second)
	}
	if w.siteDown(t) != 0 {
		t.Fatal("still down after 5 minutes of good checks")
	}
	var open, ended int
	_ = w.pool.QueryRow(context.Background(), `select count(*) filter (where ended_at is null), count(*) filter (where ended_at is not null) from uptime_incidents`).Scan(&open, &ended)
	if open != 0 || ended != 1 {
		t.Fatalf("incidents open %d ended %d, want one ended", open, ended)
	}
}

// #565: a site that keeps going down and up keeps one alert open, not a
// new one each time.
func TestFlappingSiteKeepsOneAlert(t *testing.T) {
	w := newUWorld(t)
	var mu sync.Mutex
	code := 503
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		rw.WriteHeader(code)
	}))
	defer srv.Close()
	set := func(c int) { mu.Lock(); code = c; mu.Unlock() }
	w.check(t, host(srv), "/", "")
	for range 4 { // down for two checks, up for two, four times over
		set(503)
		w.tick(t, 0)
		w.tick(t, 30*time.Second)
		set(200)
		w.tick(t, 60*time.Second)
		w.tick(t, 60*time.Second)
	}
	var opened int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from alerts where kind = 'site-down'`).Scan(&opened)
	if opened != 1 {
		t.Fatalf("a flapping site opened %d Site down alerts, want 1", opened)
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	w := newUWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(rw, r, "/broken", http.StatusMovedPermanently)
			return
		}
		rw.WriteHeader(500)
	}))
	defer srv.Close()
	id := w.check(t, host(srv), "/", "")
	w.tick(t, 0)
	if up, status := w.last(t, id); up == nil || !*up || status != 301 {
		t.Fatalf("redirect = up %v status %d, want up 301", up, status)
	}
}

func TestWordMissingIsDown(t *testing.T) {
	w := newUWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte("Maintenance")) }))
	defer srv.Close()
	id := w.check(t, host(srv), "/", "Welcome")
	w.tick(t, 0)
	if up, _ := w.last(t, id); up == nil || *up {
		t.Fatalf("missing word = up %v, want down", up)
	}
}

func TestTimeoutIsDown(t *testing.T) {
	w := newUWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(3 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	id := w.check(t, host(srv), "/", "")
	w.tick(t, 0)
	if up, _ := w.last(t, id); up == nil || *up {
		t.Fatalf("a check past its time limit = up %v, want down", up)
	}
}

func TestGateClosedChecksNothing(t *testing.T) {
	w := newUWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(503) }))
	defer srv.Close()
	id := w.check(t, host(srv), "/", "")
	w.reach = false
	w.gate.Tick(context.Background())
	for range 4 {
		w.tick(t, 30*time.Second)
	}
	if up, _ := w.last(t, id); up != nil {
		t.Fatalf("checked while cut off: up %v", *up)
	}
	if w.siteDown(t) != 0 {
		t.Fatal("Site down while the control server was cut off")
	}
}

func TestDailyRollup(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	id := w.check(t, "x.example", "/", "")
	day := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	for i, up := range []bool{true, true, true, false} {
		_, _ = w.pool.Exec(ctx, `insert into uptime_results (check_id, at, up, status, ms) values ($1, $2, $3, 200, $4)`, id, day.Add(time.Duration(i)*time.Hour), up, 100*(i+1))
	}
	_, _ = w.pool.Exec(ctx, `insert into uptime_results (check_id, at, up) values ($1, $2, null)`, id, day.Add(5*time.Hour))
	if err := uptime.Rollup(ctx, w.pool, w.now); err != nil {
		t.Fatal(err)
	}
	var share float64
	var slowest int
	if err := w.pool.QueryRow(ctx, `select up_share, slowest_ms from uptime_days where check_id = $1 and day = '2026-11-17'`, id).Scan(&share, &slowest); err != nil || share != 0.75 || slowest != 400 {
		t.Fatalf("day = %v %v (%v), want 0.75 and 400", share, slowest, err)
	}
}

// tenDayCert serves TLS with a certificate that ends in 10 days.
func tenDayCert(t *testing.T, now time.Time) *httptest.Server {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "shop.example"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(10 * 24 * time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	srv.StartTLS()
	return srv
}

func TestCertUnder14DaysIsAdvisory(t *testing.T) {
	w := newUWorld(t)
	// The connection checks the certificate against the real clock, so the
	// prober's clock is the real one here too; a fixed date made this test
	// fail once the calendar passed it.
	w.now = time.Now()
	srv := tenDayCert(t, w.now)
	defer srv.Close()
	w.p.RootCAs = x509.NewCertPool()
	w.p.RootCAs.AddCert(srv.Certificate())
	w.check(t, strings.TrimPrefix(srv.URL, "https://"), "/", "")
	if err := w.p.CertCheck(context.Background()); err != nil {
		t.Fatal(err)
	}
	var sev string
	if err := w.pool.QueryRow(context.Background(), `select severity from alerts where kind = 'cert-expiring' and state = 'open'`).Scan(&sev); err != nil || sev != alerts.Advisory {
		t.Fatalf("certificate alert = %q (%v), want advisory", sev, err)
	}
}

// #2023: behind Cloudflare's proxy the certificate seen is Cloudflare's own;
// the server's is the one that counts.
func TestCertBehindCloudflareIsTheServers(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	w.now = time.Now()
	srv := tenDayCert(t, w.now)
	defer srv.Close()
	w.p.RootCAs = x509.NewCertPool()
	w.p.RootCAs.AddCert(srv.Certificate())
	w.p.Proxied = func(net.IP) bool { return true }
	addr := strings.TrimPrefix(srv.URL, "https://")
	id := w.check(t, addr, "/", "")
	name, _, _ := net.SplitHostPort(addr)
	if _, err := w.pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host, cert) values ($1, $2, $3, $4, '{"host":"x","notAfter":"0001-01-01T00:00:00Z","lastError":"remote error: tls: internal error"}')`,
		uuid.New(), w.ws, w.svc, name); err != nil {
		t.Fatal(err)
	}
	read := func() *time.Time {
		t.Helper()
		if err := w.p.CertCheck(ctx); err != nil {
			t.Fatal(err)
		}
		var ends *time.Time
		if err := w.pool.QueryRow(ctx, `select cert_expires_at from uptime_checks where id = $1`, id).Scan(&ends); err != nil {
			t.Fatal(err)
		}
		return ends
	}
	if ends := read(); ends != nil {
		t.Fatalf("no certificate on the server, yet it ends at %v: Cloudflare's was read", ends)
	}
	own := w.now.Add(60 * 24 * time.Hour).UTC().Truncate(time.Second)
	if _, err := w.pool.Exec(ctx, `update domains set cert = jsonb_build_object('host', 'x', 'issuer', 'Let''s Encrypt', 'notAfter', $1::text)`, own.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if ends := read(); ends == nil || !ends.Equal(own) {
		t.Fatalf("certificate ends %v, want the server's, %v", ends, own)
	}
	var open int
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts where kind = 'cert-expiring' and state = 'open'`).Scan(&open)
	if open != 0 {
		t.Fatal("an alert was raised about Cloudflare's certificate")
	}
}

// #2023: Cloudflare's 525 and 526 are said in words, with what to do.
func TestCloudflares525IsExplained(t *testing.T) {
	w := newUWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(525) }))
	defer srv.Close()
	w.check(t, host(srv), "/", "")
	w.tick(t, 0)
	w.tick(t, time.Minute)
	var what, todo string
	if err := w.pool.QueryRow(context.Background(), `select what, todo from alerts where kind = 'site-down' and state = 'open'`).Scan(&what, &todo); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(what, "no valid certificate for this domain") || !strings.Contains(todo, "Cloudflare zone") {
		t.Fatalf("alert = %q, todo %q", what, todo)
	}
}

// #2192: a site someone stopped is not down, and has a moment to come back.
func TestAStoppedSiteIsNotDown(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { asked++; rw.WriteHeader(503) }))
	defer srv.Close()
	w.check(t, host(srv), "/", "")
	w.tick(t, 0)
	w.tick(t, time.Minute)
	if w.siteDown(t) != 1 {
		t.Fatal("no alert to begin with")
	}
	set := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	set(`update services set live_settings = live_settings || '{"paused": true}'`)
	before := asked
	w.tick(t, time.Minute)
	w.tick(t, time.Hour)
	if w.siteDown(t) != 0 || asked != before {
		t.Fatalf("stopped: %d alerts open, asked %d times more", w.siteDown(t), asked-before)
	}
	set(`update services set live_settings = live_settings - 'paused', resumed_at = $1`, w.now)
	w.tick(t, time.Minute)
	if asked != before {
		t.Fatal("asked while it was still starting")
	}
	w.tick(t, 3*time.Minute)
	w.tick(t, time.Minute)
	if asked == before || w.siteDown(t) != 1 {
		t.Fatalf("started again and failing: asked %d times, %d alerts", asked-before, w.siteDown(t))
	}
}

func TestCheckSetNeedsAdmin(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	id := w.check(t, "shop.example", "/", "")
	reg := actions.NewRegistry(w.pool)
	uptime.RegisterActions(reg, func() time.Time { return w.now }, func() string { return "https://control.example.com" })
	raw, _ := json.Marshal(map[string]any{"id": id, "path": "/health", "word": "ok"})
	dev := actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleDeveloper}
	if _, err := reg.Execute(ctx, "uptime.check.set", actions.Call{Actor: dev, WorkspaceID: w.ws, Input: raw}); err == nil {
		t.Fatal("a developer changed a check")
	}
	admin := actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}
	if _, err := reg.Execute(ctx, "uptime.check.set", actions.Call{Actor: admin, WorkspaceID: w.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	bad, _ := json.Marshal(map[string]any{"id": id, "path": "health check"})
	if _, err := reg.Execute(ctx, "uptime.check.set", actions.Call{Actor: admin, WorkspaceID: w.ws, Input: bad}); err == nil {
		t.Fatal("a path with a space was accepted")
	}
}

func TestPrivateAddressNotVisited(t *testing.T) {
	w := newUWorld(t)
	w.p.AllowPrivate = false
	visited := false
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { visited = true }))
	defer srv.Close()
	id := w.check(t, host(srv), "/", "")
	w.tick(t, 0)
	w.tick(t, time.Minute)
	if visited {
		t.Fatal("a check visited an address on a local network")
	}
	if up, _ := w.last(t, id); up != nil || w.siteDown(t) != 0 {
		t.Fatalf("up = %v, site down %d; want not checked and no alert", up, w.siteDown(t))
	}
}

func TestSiteDownNotRaisedWhenCutBeginsBetweenGateTicks(t *testing.T) {
	w := newUWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(503) }))
	defer srv.Close()
	w.check(t, host(srv), "/", "")
	w.mu.Lock()
	w.reach = false // the cut begins after the gate's last look
	w.mu.Unlock()
	w.tick(t, 0)
	w.tick(t, 30*time.Second)
	w.tick(t, 30*time.Second)
	if w.siteDown(t) != 0 {
		t.Fatal("Site down raised while the control server was cut off")
	}
}

// #298: when every address on one server fails at once, one alert about the
// server is sent, and each site's own alert waits under it. When the server
// is back, the alert ends, and a site still down is then sent on its own.
func TestAllSitesOnAServerDownIsOneAlert(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	var mu sync.Mutex
	codes := map[string]int{}
	site := func(name string) *httptest.Server {
		codes[name] = 200
		return httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			rw.WriteHeader(codes[name])
		}))
	}
	a, b := site("a"), site("b")
	defer a.Close()
	defer b.Close()
	set := func(name string, c int) { mu.Lock(); codes[name] = c; mu.Unlock() }
	ca, cb := w.check(t, host(a), "/", ""), w.check(t, host(b), "/", "")
	w.tick(t, 0)
	set("a", 503)
	set("b", 503)
	w.tick(t, 60*time.Second)
	w.tick(t, 30*time.Second)
	var serverAlerts int
	var title string
	_ = w.pool.QueryRow(ctx, `select count(*), coalesce(max(title), '') from alerts where kind = 'sites-down' and state = 'open'`).Scan(&serverAlerts, &title)
	if serverAlerts != 1 || title != "All 2 sites on edge-01 stopped answering" {
		t.Fatalf("server alerts %d %q, want one about edge-01", serverAlerts, title)
	}
	held := func(id uuid.UUID) (open, isHeld bool) {
		_ = w.pool.QueryRow(ctx, `select true, held from alerts where kind = 'site-down' and subject_id = $1 and state = 'open'`, id).Scan(&open, &isHeld)
		return open, isHeld
	}
	for _, id := range []uuid.UUID{ca, cb} {
		if open, h := held(id); !open || !h {
			t.Fatalf("a site's own alert is open %v held %v, want open and held under the server's", open, h)
		}
	}
	// a answers again and stays up: the server's alert ends, and b, still
	// down, is sent on its own.
	set("a", 200)
	for range 6 {
		w.tick(t, 60*time.Second)
	}
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts where kind = 'sites-down' and state = 'open'`).Scan(&serverAlerts)
	if serverAlerts != 0 {
		t.Fatal("the server's alert stays open while one of its sites has answered for 5 minutes")
	}
	if open, h := held(cb); !open || h {
		t.Fatalf("the site still down is open %v held %v, want sent once the server's alert ended", open, h)
	}
}

// Sites checked at different moments, 20 seconds apart, still give one
// alert: the first to fail has the others checked at once (#298).
func TestServerDownSeenAsOneWhenChecksAreApart(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	var mu sync.Mutex
	code := 200
	h := http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { mu.Lock(); defer mu.Unlock(); rw.WriteHeader(code) })
	a, b := httptest.NewServer(h), httptest.NewServer(h)
	defer a.Close()
	defer b.Close()
	w.check(t, host(a), "/", "")
	w.tick(t, 0)
	w.check(t, host(b), "/", "")
	w.tick(t, 20*time.Second)
	mu.Lock()
	code = 503
	mu.Unlock()
	for range 12 { // two minutes, a tick every 10 seconds
		w.tick(t, 10*time.Second)
	}
	var server, sent int
	_ = w.pool.QueryRow(ctx, `select count(*) filter (where kind = 'sites-down'), count(*) filter (where kind = 'site-down' and not held)
		from alerts where state = 'open'`).Scan(&server, &sent)
	if server != 1 || sent != 0 {
		t.Fatalf("server alerts %d, sites' own sent %d: want one server alert and every site's own held", server, sent)
	}
}

// While the server's Unreachable alert is open, no second server alert is
// raised: the sites wait under the one already there.
func TestSitesDownNotRaisedUnderUnreachable(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	h := http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(503) })
	a, b := httptest.NewServer(h), httptest.NewServer(h)
	defer a.Close()
	defer b.Close()
	var server uuid.UUID
	_ = w.pool.QueryRow(ctx, `select id from servers where name = 'edge-01'`).Scan(&server)
	if err := w.p.Alerts.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindUnreachable, SubjectKind: "server", SubjectID: server, Name: "edge-01",
		Severity: alerts.Outage, Title: "x", What: "x"}); err != nil {
		t.Fatal(err)
	}
	w.check(t, host(a), "/", "")
	w.check(t, host(b), "/", "")
	w.tick(t, 0)
	w.tick(t, 30*time.Second)
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts where kind = 'sites-down'`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d sites-down alerts under an open Unreachable, want none", n)
	}
}

// A site dead for long and a blip on the other are two problems, not a
// server that stopped at once (#1365 review).
func TestLongDeadSiteAndABlipIsNotServerDown(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	var mu sync.Mutex
	codes := map[string]int{"a": 200, "b": 200}
	site := func(name string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			rw.WriteHeader(codes[name])
		}))
	}
	a, b := site("a"), site("b")
	defer a.Close()
	defer b.Close()
	set := func(name string, c int) { mu.Lock(); codes[name] = c; mu.Unlock() }
	w.check(t, host(a), "/", "")
	w.check(t, host(b), "/", "")
	w.tick(t, 0)
	set("a", 503)
	for range 21 * 6 { // a is down for 21 minutes, a tick every 10 seconds
		w.tick(t, 10*time.Second)
	}
	set("b", 503)
	for range 12 {
		w.tick(t, 10*time.Second)
	}
	var server, sent int
	_ = w.pool.QueryRow(ctx, `select count(*) filter (where kind = 'sites-down'), count(*) filter (where kind = 'site-down' and not held)
		from alerts where state = 'open'`).Scan(&server, &sent)
	if server != 0 || sent != 2 {
		t.Fatalf("server alerts %d, sites' own sent %d: want none and both sent", server, sent)
	}
}

// A gap in checking (here, 20 minutes with no checks) does not age a
// failure: a server that died during it is still one alert (#1365 review).
func TestServerDownAfterAGapInChecking(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	var mu sync.Mutex
	code := 200
	h := http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { mu.Lock(); defer mu.Unlock(); rw.WriteHeader(code) })
	a, b := httptest.NewServer(h), httptest.NewServer(h)
	defer a.Close()
	defer b.Close()
	w.check(t, host(a), "/", "")
	w.check(t, host(b), "/", "")
	w.tick(t, 0)
	mu.Lock()
	code = 503
	mu.Unlock()
	w.tick(t, 20*time.Minute)
	w.tick(t, 30*time.Second)
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts where kind = 'sites-down' and state = 'open'`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d server alerts after a gap in checking, want one", n)
	}
}

// A whole server down for hours keeps its alert raised, so it is repeated
// like any alert, and the sites stay held under it (#1365 review).
func TestLongServerOutageIsRepeated(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	rules := &alerts.Rules{E: w.p.Alerts, Pool: w.pool, Now: func() time.Time { return w.now }}
	w.p.Cause = rules.SiteCause
	var mu sync.Mutex
	code := 200
	h := http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { mu.Lock(); defer mu.Unlock(); rw.WriteHeader(code) })
	a, b := httptest.NewServer(h), httptest.NewServer(h)
	defer a.Close()
	defer b.Close()
	w.check(t, host(a), "/", "")
	w.check(t, host(b), "/", "")
	w.tick(t, 0)
	mu.Lock()
	code = 503
	mu.Unlock()
	w.tick(t, time.Minute)
	w.tick(t, 30*time.Second)
	var first time.Time
	_ = w.pool.QueryRow(ctx, `select last_sent_at from alerts where kind = 'sites-down' and state = 'open'`).Scan(&first)
	if first.IsZero() {
		t.Fatal("no server alert sent")
	}
	for range 75 {
		w.tick(t, time.Minute)
	}
	var last time.Time
	var sent int
	_ = w.pool.QueryRow(ctx, `select last_sent_at from alerts where kind = 'sites-down' and state = 'open'`).Scan(&last)
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts where kind = 'site-down' and state = 'open' and not held`).Scan(&sent)
	if !last.After(first) || sent != 0 {
		t.Fatalf("after 75 minutes: repeated %v (last sent %v), sites' own sent %d; want repeated and none sent", last.After(first), last, sent)
	}
}

// One site down among several, or a server with one address, is that
// site's own alert, sent at once.
func TestOneSiteDownIsItsOwnAlert(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	down := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(503) }))
	up := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {}))
	defer down.Close()
	defer up.Close()
	w.check(t, host(down), "/", "")
	w.check(t, host(up), "/", "")
	w.tick(t, 0)
	w.tick(t, 30*time.Second)
	var serverAlerts, sent int
	_ = w.pool.QueryRow(ctx, `select count(*) filter (where kind = 'sites-down'), count(*) filter (where kind = 'site-down' and not held)
		from alerts where state = 'open'`).Scan(&serverAlerts, &sent)
	if serverAlerts != 0 || sent != 1 {
		t.Fatalf("server alerts %d, sites sent %d: want none and one", serverAlerts, sent)
	}
}
