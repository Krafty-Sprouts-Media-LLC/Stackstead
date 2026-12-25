// Tests for the web proxy: the Caddy configuration built from routes, and
// (with Docker on Linux) loading it into a real Caddy.
package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func caddyJSON(t *testing.T, c proto.ProxyConfig) map[string]any {
	t.Helper()
	b, err := buildCaddyConfig(c, DefaultPorts)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	// Each server's last word is the 404 for what no route takes: checked
	// here, and left out of what each test compares.
	for _, name := range []string{"http", "https"} {
		srv := dig(m, "apps", "http", "servers", name).(map[string]any)
		routes := srv["routes"].([]any)
		last := routes[len(routes)-1].(map[string]any)
		if h := last["handle"].([]any)[0].(map[string]any); last["match"] != nil || h["status_code"] != float64(404) {
			t.Fatalf("%s: the last route is %v, want the 404 for everything else", name, last)
		}
		srv["routes"] = routes[:len(routes)-1]
	}
	return m
}

func dig(m any, path ...string) any {
	for _, p := range path {
		mm, ok := m.(map[string]any)
		if !ok {
			return nil
		}
		m = mm[p]
	}
	return m
}

func TestProxyConfig_RouteToUpstreams(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"shop.example.com"}, Upstreams: []string{"10.0.0.5:3000", "10.0.0.6:3000"}},
	}})
	route := map[string]any{
		"match": []any{map[string]any{"host": []any{"shop.example.com"}}},
		"handle": append(standardHandlers(100<<20),
			map[string]any{"handler": "encode", "encodings": map[string]any{"zstd": map[string]any{}, "gzip": map[string]any{}}, "prefer": []any{"zstd", "gzip"}},
			map[string]any{"handler": "reverse_proxy", "upstreams": []any{map[string]any{"dial": "10.0.0.5:3000"}, map[string]any{"dial": "10.0.0.6:3000"}}},
		),
		"terminal": true,
	}
	want := map[string]any{
		"admin": map[string]any{"listen": "unix//run/stackstead-admin/admin.sock|0600"}, // #582: a socket, never 2019
		"apps": map[string]any{"http": map[string]any{"http_port": float64(80), "https_port": float64(443), "metrics": map[string]any{"per_host": true}, "servers": map[string]any{
			"https": map[string]any{"listen": []any{":443"}, "automatic_https": map[string]any{"disable_redirects": true}, "routes": []any{route}},
			"http":  map[string]any{"listen": []any{":80"}, "routes": []any{route}},
		}}},
	}
	if !reflect.DeepEqual(got, want) {
		gb, _ := json.MarshalIndent(got, "", "  ")
		t.Fatalf("config:\n%s", gb)
	}
}

// standardHandlers is what every app's route starts with under the app
// standard (docs/superpowers/specs/2026-11-22-app-standard-design.md):
// the upload limit, then the security headers, each only when the app
// sent none of its own.
func standardHandlers(maxBody float64) []any {
	out := []any{map[string]any{"handler": "request_body", "max_size": maxBody}}
	for _, h := range [][2]string{
		{"Referrer-Policy", "strict-origin-when-cross-origin"},
		{"Strict-Transport-Security", "max-age=31536000"},
		{"X-Content-Type-Options", "nosniff"},
		{"X-Frame-Options", "SAMEORIGIN"},
	} {
		out = append(out, map[string]any{"handler": "headers", "response": map[string]any{
			"set": map[string]any{h[0]: []any{h[1]}}, "deferred": true,
			"require": map[string]any{"headers": map[string]any{h[0]: nil}},
		}})
	}
	return out
}

// A route's own upload limit replaces the 100 MB default.
func TestProxyConfig_UploadLimitPerRoute(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"happy.example.com"}, Upstreams: []string{"10.0.0.5:3000"}, MaxBodyBytes: 40 << 20},
	}})
	h := dig(got, "apps", "http", "servers", "https").(map[string]any)["routes"].([]any)[0].(map[string]any)["handle"].([]any)[0]
	if !reflect.DeepEqual(h, map[string]any{"handler": "request_body", "max_size": float64(40 << 20)}) {
		t.Fatalf("first handler %v", h)
	}
}

func TestProxyConfig_PushedCertSkipsACMEForThoseHosts(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{
		Routes: []proto.Route{
			{Hosts: []string{"api.apps.example.com"}, Upstreams: []string{"10.0.0.5:3000"}},
			{Hosts: []string{"other.com"}, Upstreams: []string{"10.0.0.7:80"}},
		},
		Certs: []proto.CertBundle{{Hosts: []string{"*.apps.example.com"}, CertPEM: []byte("CERT"), KeyPEM: []byte("KEY")}},
	})
	loaded := dig(got, "apps", "tls", "certificates", "load_pem")
	if !reflect.DeepEqual(loaded, []any{map[string]any{"certificate": "CERT", "key": "KEY"}}) {
		t.Fatalf("load_pem = %v", loaded)
	}
	skip, _ := dig(got, "apps", "http", "servers", "https", "automatic_https", "skip_certificates").([]any)
	if !slices.Contains(skip, any("api.apps.example.com")) || !slices.Contains(skip, any("*.apps.example.com")) {
		t.Fatalf("skip_certificates = %v, want the pushed hosts", skip)
	}
	if slices.Contains(skip, any("other.com")) {
		t.Fatal("other.com has no pushed certificate but is skipped")
	}
}

func TestProxyConfig_WWWRedirectAndForceHTTPS(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"example.com"}, Upstreams: []string{"10.0.0.5:80"}, ForceHTTPS: true, WWWRedirect: true,
			BasicAuth: &proto.BasicAuth{Username: "team", PasswordHash: "$2a$14$hash"}},
	}})
	https, _ := dig(got, "apps", "http", "servers", "https", "routes").([]any)
	if len(https) != 2 {
		t.Fatalf("https routes = %d, want the www redirect and the app", len(https))
	}
	www, _ := json.Marshal(https[0])
	if !strings.Contains(string(www), `"host":["www.example.com"]`) || !strings.Contains(string(www), `https://example.com{http.request.uri}`) || !strings.Contains(string(www), `"status_code":301`) {
		t.Fatalf("www route = %s", www)
	}
	app, _ := json.Marshal(https[1])
	if !strings.Contains(string(app), `"handler":"authentication"`) || !strings.Contains(string(app), `"username":"team"`) {
		t.Fatalf("app route has no basic auth: %s", app)
	}
	httpRoutes, _ := json.Marshal(dig(got, "apps", "http", "servers", "http", "routes"))
	if !strings.Contains(string(httpRoutes), `https://{http.request.host}{http.request.uri}`) || strings.Contains(string(httpRoutes), "reverse_proxy") {
		t.Fatalf("plain HTTP must only redirect to HTTPS: %s", httpRoutes)
	}
}

// #1089, #1161: an address that is not the app's main one answers a
// permanent redirect to the main one, keeping the path and query, and never
// reaches the app. Plain HTTP still goes to HTTPS on the same name first.
func TestProxyConfig_RedirectRoute(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"web.203-0-113-7.sslip.io"}, Upstreams: []string{"10.0.0.5:80"}, ForceHTTPS: true, RedirectTo: "shop.example.com",
			BasicAuth: &proto.BasicAuth{Username: "team", PasswordHash: "$2a$14$hash"}},
		{Hosts: []string{"shop.example.com"}, Upstreams: []string{"10.0.0.5:80"}, ForceHTTPS: true},
	}})
	https, _ := dig(got, "apps", "http", "servers", "https", "routes").([]any)
	if len(https) != 2 {
		t.Fatalf("https routes = %d, want 2", len(https))
	}
	var redirect, main string
	for _, r := range https {
		b, _ := json.Marshal(r)
		if strings.Contains(string(b), "sslip.io") {
			redirect = string(b)
		} else {
			main = string(b)
		}
	}
	want := `"handle":[{"handler":"static_response","headers":{"Location":["https://shop.example.com{http.request.uri}"]},"status_code":301}]`
	if !strings.Contains(redirect, want) {
		t.Fatalf("redirect route = %s, want only %s", redirect, want)
	}
	if !strings.Contains(main, "reverse_proxy") {
		t.Fatalf("main route = %s, want the app", main)
	}
	httpRoutes, _ := json.Marshal(dig(got, "apps", "http", "servers", "http", "routes"))
	if !strings.Contains(string(httpRoutes), `https://{http.request.host}{http.request.uri}`) || strings.Contains(string(httpRoutes), "shop.example.com{") {
		t.Fatalf("plain HTTP must go to HTTPS on the same name first: %s", httpRoutes)
	}

	// Without forced HTTPS, plain HTTP goes straight to the main address.
	got = caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"example.com"}, Upstreams: []string{"10.0.0.5:80"}, RedirectTo: "www.example.com"},
	}})
	httpRoutes, _ = json.Marshal(dig(got, "apps", "http", "servers", "http", "routes"))
	if !strings.Contains(string(httpRoutes), `https://www.example.com{http.request.uri}`) || strings.Contains(string(httpRoutes), "reverse_proxy") {
		t.Fatalf("plain HTTP redirect = %s", httpRoutes)
	}
}

// #1174: the control server keeps the password on a redirecting route that
// still carries upstreams. A helper that knows RedirectTo answers the
// redirect without asking for it; one that does not (1.5.8, during a
// rollout) asks for the password before it serves the app there.
func TestProxyConfig_RedirectWithPasswordOldAndNewHelper(t *testing.T) {
	routes := []proto.Route{
		{Hosts: []string{"web.203-0-113-7.sslip.io"}, Upstreams: []string{"10.0.0.5:80"}, ForceHTTPS: true, RedirectTo: "shop.example.com",
			BasicAuth: &proto.BasicAuth{Username: "team", PasswordHash: "$2a$14$hash"}},
		{Hosts: []string{"www.shop.example.com"}, Upstreams: []string{"10.0.0.5:80"}, ForceHTTPS: true, RedirectTo: "shop.example.com",
			BasicAuth: &proto.BasicAuth{Username: "team", PasswordHash: "$2a$14$hash"}},
	}
	// This helper: only the 301, no password asked.
	got := caddyJSON(t, proto.ProxyConfig{Routes: routes})
	https, _ := dig(got, "apps", "http", "servers", "https", "routes").([]any)
	if len(https) != 2 {
		t.Fatalf("https routes = %d, want 2", len(https))
	}
	for _, r := range https {
		b, _ := json.Marshal(r)
		if !strings.Contains(string(b), `"status_code":301`) || strings.Contains(string(b), "authentication") || strings.Contains(string(b), "reverse_proxy") {
			t.Fatalf("redirect route = %s, want only the 301", b)
		}
	}
	// An older helper decodes the same JSON without RedirectTo.
	type oldRoute struct {
		Hosts      []string         `json:"hosts"`
		Upstreams  []string         `json:"upstreams"`
		ForceHTTPS bool             `json:"forceHttps,omitempty"`
		BasicAuth  *proto.BasicAuth `json:"basicAuth,omitempty"`
	}
	raw, _ := json.Marshal(routes)
	var old []oldRoute
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	var asOld []proto.Route
	for _, o := range old {
		asOld = append(asOld, proto.Route{Hosts: o.Hosts, Upstreams: o.Upstreams, ForceHTTPS: o.ForceHTTPS, BasicAuth: o.BasicAuth})
	}
	got = caddyJSON(t, proto.ProxyConfig{Routes: asOld})
	https, _ = dig(got, "apps", "http", "servers", "https", "routes").([]any)
	for _, r := range https {
		b, _ := json.Marshal(r)
		s := string(b)
		auth, proxy := strings.Index(s, `"handler":"authentication"`), strings.Index(s, "reverse_proxy")
		if auth < 0 || proxy < 0 || auth > proxy {
			t.Fatalf("an older helper serves the app without the password: %s", s)
		}
	}
}

// Every route that answers a redirect matches only origin-form paths
// (/...), so an opaque request target (GET http:@evil.com) cannot put
// another host into the Location (found in the security review of #1164).
func TestProxyConfig_RedirectsMatchOnlyPaths(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"old.example.com"}, Upstreams: []string{"10.0.0.5:80"}, RedirectTo: "example.com"},
		{Hosts: []string{"example.com"}, Upstreams: []string{"10.0.0.5:80"}, ForceHTTPS: true, WWWRedirect: true},
	}, DashboardUpstream: "127.0.0.1:8080", DashboardHosts: []string{"dash.example.com"}})
	for _, server := range []string{"https", "http"} {
		routes, _ := dig(got, "apps", "http", "servers", server, "routes").([]any)
		for _, r := range routes {
			b, _ := json.Marshal(r)
			if strings.Contains(string(b), `"Location"`) && !strings.Contains(string(b), `"path":["/*"]`) {
				t.Errorf("%s redirect route matches any request target: %s", server, b)
			}
		}
	}
}

// A redirect's target is a bare host name: anything that could carry a
// scheme, a path, a port or a user into the Location is refused.
func TestProxyConfig_RedirectTargetMustBeAHost(t *testing.T) {
	for _, bad := range []string{"evil.com/x", "a@evil.com", "evil.com:8443", "https://evil.com", "{http.request.host}", "evil com", "evil.com?x", "evil.com#x", "\\evil.com"} {
		_, err := buildCaddyConfig(proto.ProxyConfig{Routes: []proto.Route{
			{Hosts: []string{"example.com"}, Upstreams: []string{"10.0.0.5:80"}, RedirectTo: bad},
		}}, DefaultPorts)
		if err == nil {
			t.Errorf("redirect to %q accepted", bad)
		}
	}
}

func TestProxyConfig_RouteWithoutCopiesSaysSo(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{{Hosts: []string{"a.example.com"}}}})
	b, _ := json.Marshal(dig(got, "apps", "http", "servers", "https", "routes"))
	if !strings.Contains(string(b), `"status_code":503`) || !strings.Contains(string(b), "not running right now") {
		t.Fatalf("route without copies = %s", b)
	}
}

// Upstream aliases become the addresses of the copies that answer to them;
// fixed addresses (the dashboard on 127.0.0.1) are kept.
func TestProxy_ResolvesAliases(t *testing.T) {
	p := &Proxy{Resolve: func(_ context.Context, alias string) ([]string, error) {
		if alias == "ss-aaaaaaaa-12345678" {
			return []string{"172.18.0.4", "172.18.0.5"}, nil
		}
		return nil, nil
	}}
	c, _ := p.resolve(context.Background(), proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"a.example.com"}, Upstreams: []string{"ss-aaaaaaaa-12345678:3000"}},
		{Hosts: []string{"dash.example.com"}, Upstreams: []string{"127.0.0.1:8080"}},
	}})
	if got := c.Routes[0].Upstreams; !slices.Equal(got, []string{"172.18.0.4:3000", "172.18.0.5:3000"}) {
		t.Fatalf("resolved = %v", got)
	}
	if got := c.Routes[1].Upstreams; !slices.Equal(got, []string{"127.0.0.1:8080"}) {
		t.Fatalf("fixed address changed: %v", got)
	}
}

func TestProxy_LoadsIntoRealCaddy(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("proxy tests run on Linux (use make test-docker)")
	}
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	const netName = "ss-test-proxy"
	if err := d.EnsureNetwork(ctx, netName, nil); err != nil {
		t.Fatal(err)
	}
	app := proto.DesiredService{ID: "proxytest-app", Image: "traefik/whoami:v1.11", Network: netName, Replicas: 1}
	if err := d.Pull(ctx, app.Image, nil); err != nil {
		t.Fatal(err)
	}
	run := Prepare(app)
	name := proto.ContainerName(app, 1)
	if _, err := d.Start(ctx, run, name); err != nil {
		t.Fatal(err)
	}
	p := &Proxy{Driver: d, Resolve: d.Resolve, Ports: Ports{HTTP: 18080, HTTPS: 18443, Admin: "127.0.0.1:12019"}, Name: "stackstead-proxy-test", Volume: "stackstead-proxy-test"}
	t.Cleanup(func() {
		_ = d.Remove(ctx, name)
		_ = d.Remove(ctx, p.Name)
		_ = d.RemoveNetwork(ctx, netName)
	})
	hash, _ := bcrypt.GenerateFromPassword([]byte("open sesame"), bcrypt.MinCost)
	err = p.Apply(ctx, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"whoami.localhost"}, Upstreams: []string{proto.UpstreamAlias(app) + ":80"}},
		{Hosts: []string{"secret.localhost"}, Upstreams: []string{proto.UpstreamAlias(app) + ":80"},
			BasicAuth: &proto.BasicAuth{Username: "team", PasswordHash: string(hash)}},
		{Hosts: []string{"old.localhost"}, Upstreams: []string{proto.UpstreamAlias(app) + ":80"}, RedirectTo: "whoami.localhost"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		// #1089: an address that is not main answers 301 to the main one,
		// with the path and query; the Host a visitor sends changes nothing.
		noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		rreq, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:18080/a/b?x=1&y=2", nil)
		rreq.Host = "old.localhost"
		r, err := noFollow.Do(rreq)
		if err != nil || r.StatusCode != http.StatusMovedPermanently || r.Header.Get("Location") != "https://whoami.localhost/a/b?x=1&y=2" {
			t.Errorf("redirect = %v %v", r, err)
		}
		// An opaque request target cannot change the Location's host.
		if conn, err := net.Dial("tcp", "127.0.0.1:18080"); err == nil {
			_, _ = conn.Write([]byte("GET http:@evil.com HTTP/1.1\r\nHost: old.localhost\r\nConnection: close\r\n\r\n"))
			b, _ := io.ReadAll(conn)
			_ = conn.Close()
			if strings.Contains(strings.ToLower(string(b)), "evil.com") {
				t.Errorf("opaque target answered %q", b)
			}
		}
		// #1185: a password is never asked over plain HTTP: port 80 only
		// sends visitors to HTTPS, without the app or the prompt.
		sreq, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:18080/a?b=1", nil)
		sreq.Host = "secret.localhost"
		sreq.SetBasicAuth("team", "open sesame")
		if r, err := noFollow.Do(sreq); err != nil || r.StatusCode != http.StatusPermanentRedirect || r.Header.Get("Location") != "https://secret.localhost/a?b=1" {
			t.Errorf("plain HTTP with a password = %v %v, want 308 to HTTPS", r, err)
		}
		// Over HTTPS (Caddy's own local certificate, so the test does not
		// check it): refused without the password, let through with it.
		tlsClient := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{ServerName: "secret.localhost", InsecureSkipVerify: true}, //nolint:gosec // a test against Caddy's local CA
		}}
		var hr *http.Response
		for range 50 {
			hreq, _ := http.NewRequest(http.MethodGet, "https://127.0.0.1:18443/", nil)
			hreq.Host = "secret.localhost"
			if hr, err = tlsClient.Do(hreq); err == nil {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if err != nil || hr.StatusCode != http.StatusUnauthorized {
			t.Errorf("HTTPS without a password = %v %v, want 401", hr, err)
		}
		hreq, _ := http.NewRequest(http.MethodGet, "https://127.0.0.1:18443/", nil)
		hreq.Host = "secret.localhost"
		hreq.SetBasicAuth("team", "open sesame")
		if r, err := tlsClient.Do(hreq); err != nil || r.StatusCode != http.StatusOK {
			t.Errorf("HTTPS with the password = %v %v, want 200", r, err)
		}
	}()
	unknown, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:18080/", nil)
	unknown.Host = "nothing.localhost"
	if r, err := http.DefaultClient.Do(unknown); err != nil || r.StatusCode != http.StatusNotFound {
		t.Errorf("a name that is not set up = %v %v, want 404", r, err)
	}
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:18080/", nil)
	req.Host = "whoami.localhost"
	var resp *http.Response
	for range 50 {
		if resp, err = http.DefaultClient.Do(req); err == nil && resp.StatusCode == 200 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("request through the proxy = %v %v", resp, err)
	}
	_ = resp.Body.Close()
	if ok, version, _ := p.State(ctx); !ok || version != CaddyVersion {
		t.Fatalf("State = %v %q", ok, version)
	}
}

// A whole deploy through the real proxy, with requests sent the whole time:
// start the new copy beside the old one, check it, switch, stop the old one.
// Not one request may fail.
func TestJobs_StartHealthSwitchStop_NoDowntime(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("proxy tests run on Linux (use make test-docker)")
	}
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	const netName = "ss-test-nodowntime"
	r, err := NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The proxy looks the app up at the helper's name answerer, so the
	// switch changes an answer, not the proxy's configuration (#125).
	names := &Names{Addr: "127.0.0.1:15353"}
	if err := names.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(names.Stop)
	r.Proxy = &Proxy{Driver: d, Resolve: d.Resolve, Names: names, Ports: Ports{HTTP: 18081, HTTPS: 18444, Admin: "127.0.0.1:12020"}, Name: "stackstead-proxy-nodowntime", Volume: "stackstead-proxy-nodowntime"}
	svc := func(version string) proto.DesiredService {
		return proto.DesiredService{ID: "nodowntime-app", Name: "app", Image: "traefik/whoami:v1.11", Network: netName, Replicas: 1,
			Env: map[string]string{"VERSION": version}, StopGrace: 2 * time.Second,
			Health: proto.HealthCheck{Kind: "http", Port: 80, Path: "/", Timeout: time.Minute}}
	}
	route := func(s proto.DesiredService) proto.ProxyConfig {
		return proto.ProxyConfig{Routes: []proto.Route{{Hosts: []string{"app.localhost"}, Upstreams: []string{proto.UpstreamAlias(s) + ":80"}}}}
	}
	des := func(rev int64, s proto.DesiredService) proto.Desired {
		return proto.Desired{Revision: rev, Networks: []proto.Network{{Name: netName}}, Services: []proto.DesiredService{s}, Proxy: route(s)}
	}
	t.Cleanup(func() {
		for _, c := range must(d.List(ctx, "nodowntime-app")) {
			_ = d.Remove(ctx, c.Name)
		}
		_ = d.Remove(ctx, r.Proxy.(*Proxy).name())
		_ = d.RemoveNetwork(ctx, netName)
	})
	v1, v2 := svc("one"), svc("two")
	if err := d.Pull(ctx, v1.Image, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(ctx, des(1, v1)); err != nil {
		t.Fatal(err)
	}
	get := func() int {
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:18081/", nil)
		req.Host = "app.localhost"
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	for i := 0; get() != 200; i++ {
		if i > 100 {
			t.Fatal("version one never answered through the proxy")
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop := make(chan struct{})
	failures, total := make(chan int, 1), make(chan int, 1)
	go func() {
		bad, n := 0, 0
		for {
			select {
			case <-stop:
				failures <- bad
				total <- n
				return
			default:
			}
			if get() != 200 {
				bad++
			}
			n++
		}
	}()
	started := r.RunJob(ctx, proto.Job{ID: "s", Kind: proto.JobStart, Service: v2, Timeout: time.Minute})
	if !started.OK {
		t.Fatalf("start = %+v", started)
	}
	if res := r.RunJob(ctx, proto.Job{ID: "h", Kind: proto.JobHealth, Service: v2, Old: started.Containers, Timeout: time.Minute}); !res.OK {
		t.Fatalf("health = %+v", res)
	}
	px := r.Proxy.(*Proxy)
	px.mu.Lock()
	before := slices.Clone(px.lastJSON)
	px.mu.Unlock()
	if err := r.Apply(ctx, des(2, v2)); err != nil { // the switch
		t.Fatal(err)
	}
	px.mu.Lock()
	after := slices.Clone(px.lastJSON)
	px.mu.Unlock()
	if !bytes.Equal(before, after) {
		t.Fatal("the switch reloaded the proxy; it should only change the app's name answer")
	}
	if res := r.RunJob(ctx, proto.Job{ID: "x", Kind: proto.JobStop, Service: v2, Timeout: time.Minute}); !res.OK {
		t.Fatalf("stop = %+v", res)
	}
	time.Sleep(500 * time.Millisecond)
	close(stop)
	if bad, n := <-failures, <-total; bad != 0 || n < 20 {
		t.Fatalf("%d of %d requests failed during the deploy", bad, n)
	}
	if got := must(d.List(ctx, "nodowntime-app")); len(got) != 1 || got[0].Name != proto.ContainerName(v2, 1) {
		t.Fatalf("copies after the deploy = %+v", got)
	}
}

func must[T any](v T, _ error) T { return v }

// On the control server's own machine, the proxy passes the dashboard's
// addresses to the control server, always over HTTPS.
func TestProxyConfig_DashboardRoute(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{DashboardUpstream: "127.0.0.1:8080", DashboardHosts: []string{"2-29-115-157.sslip.io", "panel.example.com"}})
	b, _ := json.Marshal(dig(got, "apps", "http", "servers", "https", "routes"))
	if !strings.Contains(string(b), `"host":["2-29-115-157.sslip.io","panel.example.com"]`) || !strings.Contains(string(b), `"dial":"127.0.0.1:8080"`) {
		t.Fatalf("https routes = %s", b)
	}
	h, _ := json.Marshal(dig(got, "apps", "http", "servers", "http", "routes"))
	if strings.Contains(string(h), "reverse_proxy") {
		t.Fatalf("the dashboard is served over plain HTTP: %s", h)
	}
}

// A server with no app routes needs no proxy, unless the dashboard goes through it.
func TestProxy_NeededForDashboardAlone(t *testing.T) {
	if needsProxy(proto.ProxyConfig{}) {
		t.Fatal("an empty server starts a proxy")
	}
	if !needsProxy(proto.ProxyConfig{DashboardUpstream: "127.0.0.1:8080", DashboardHosts: []string{"2-29-115-157.sslip.io"}}) {
		t.Fatal("the control server's machine gets no proxy for its dashboard")
	}
	if !needsProxy(proto.ProxyConfig{Routes: []proto.Route{{Hosts: []string{"a.example.com"}}}}) {
		t.Fatal("a server with an app route gets no proxy")
	}
}

// #1185: a route that asks for a password is never served over plain HTTP,
// whatever its Force HTTPS: port 80 only sends visitors to HTTPS, so the
// password never crosses the network in the clear. A route without one
// keeps its choice.
func TestProxyConfig_PasswordIsAskedOnlyOverHTTPS(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"team.example.com"}, Upstreams: []string{"10.0.0.5:80"}, WWWRedirect: true,
			BasicAuth: &proto.BasicAuth{Username: "team", PasswordHash: "$2a$14$hash"}},
		{Hosts: []string{"old.example.com"}, Upstreams: []string{"10.0.0.5:80"}, RedirectTo: "team.example.com",
			BasicAuth: &proto.BasicAuth{Username: "team", PasswordHash: "$2a$14$hash"}},
		{Hosts: []string{"open.example.com"}, Upstreams: []string{"10.0.0.6:80"}},
	}})
	routes, _ := dig(got, "apps", "http", "servers", "http", "routes").([]any)
	var open bool
	for _, r := range routes {
		b, _ := json.Marshal(r)
		s := string(b)
		switch {
		case strings.Contains(s, "open.example.com"):
			open = strings.Contains(s, "reverse_proxy")
			if strings.Contains(s, "team.example.com") || strings.Contains(s, "old.example.com") {
				t.Fatalf("an open address shares a plain HTTP route with protected ones: %s", s)
			}
		case strings.Contains(s, "authentication") || strings.Contains(s, "reverse_proxy") || !strings.Contains(s, `"Location":["https://`):
			t.Fatalf("a protected address on plain HTTP must only send visitors to HTTPS: %s", s)
		}
	}
	if !open {
		t.Fatalf("open.example.com without Force HTTPS is still served over HTTP: %v", routes)
	}
	for _, h := range []string{"team.example.com", "www.team.example.com", "old.example.com"} {
		b, _ := json.Marshal(routes)
		if !strings.Contains(string(b), `"`+h+`"`) {
			t.Fatalf("%s has no plain HTTP route sending it to HTTPS: %s", h, b)
		}
	}
}

// #1306 4d: a preview's route tells search engines to keep out on every
// answer, before the password prompt; another route sends no such header.
func TestProxyConfig_PreviewIsNoindex(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"web-pr-12.example.app"}, Upstreams: []string{"10.0.0.5:80"}, ForceHTTPS: true, NoIndex: true,
			BasicAuth: &proto.BasicAuth{Username: "preview", PasswordHash: "$2a$14$hash"}},
		{Hosts: []string{"web.example.app"}, Upstreams: []string{"10.0.0.6:80"}},
	}})
	routes, _ := dig(got, "apps", "http", "servers", "https", "routes").([]any)
	var seen int
	for _, r := range routes {
		b, _ := json.Marshal(r)
		s := string(b)
		switch {
		case strings.Contains(s, "web-pr-12.example.app"):
			seen++
			robots, auth := strings.Index(s, `"X-Robots-Tag":["noindex"]`), strings.Index(s, "authentication")
			if robots < 0 || auth < 0 || robots > auth {
				t.Fatalf("the preview's route is not noindex before its password: %s", s)
			}
		case strings.Contains(s, "X-Robots-Tag"):
			t.Fatalf("another route got noindex: %s", s)
		}
	}
	if seen != 1 {
		t.Fatalf("preview routes %d", seen)
	}
}
