// Tests for the web proxy: the Caddy configuration built from routes, and
// (with Docker on Linux) loading it into a real Caddy.
package agent

import (
	"context"
	"encoding/json"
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
		"handle": []any{
			map[string]any{"handler": "encode", "encodings": map[string]any{"zstd": map[string]any{}, "gzip": map[string]any{}}, "prefer": []any{"zstd", "gzip"}},
			map[string]any{"handler": "reverse_proxy", "upstreams": []any{map[string]any{"dial": "10.0.0.5:3000"}, map[string]any{"dial": "10.0.0.6:3000"}}},
		},
		"terminal": true,
	}
	want := map[string]any{
		"admin": map[string]any{"listen": "127.0.0.1:2019"},
		"apps": map[string]any{"http": map[string]any{"http_port": float64(80), "https_port": float64(443), "servers": map[string]any{
			"https": map[string]any{"listen": []any{":443"}, "automatic_https": map[string]any{"disable_redirects": true}, "routes": []any{route}},
			"http":  map[string]any{"listen": []any{":80"}, "routes": []any{route}},
		}}},
	}
	if !reflect.DeepEqual(got, want) {
		gb, _ := json.MarshalIndent(got, "", "  ")
		t.Fatalf("config:\n%s", gb)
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
	if !strings.Contains(string(www), `"host":["www.example.com"]`) || !strings.Contains(string(www), `https://example.com{http.request.uri}`) || !strings.Contains(string(www), `"status_code":308`) {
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

func TestProxyConfig_RouteWithoutCopiesSaysSo(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{{Hosts: []string{"a.example.com"}}}})
	b, _ := json.Marshal(dig(got, "apps", "http", "servers", "https", "routes"))
	if !strings.Contains(string(b), `"status_code":503`) || !strings.Contains(string(b), "no running copies") {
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
	c := p.resolve(context.Background(), proto.ProxyConfig{Routes: []proto.Route{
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
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		// Basic auth: refused without the password, let through with it.
		sreq, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:18080/", nil)
		sreq.Host = "secret.localhost"
		if r, err := http.DefaultClient.Do(sreq); err != nil || r.StatusCode != http.StatusUnauthorized {
			t.Errorf("without a password = %v %v, want 401", r, err)
		}
		sreq.SetBasicAuth("team", "open sesame")
		if r, err := http.DefaultClient.Do(sreq); err != nil || r.StatusCode != http.StatusOK {
			t.Errorf("with the password = %v %v, want 200", r, err)
		}
	}()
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
