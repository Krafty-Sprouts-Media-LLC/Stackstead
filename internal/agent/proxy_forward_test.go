// #546: the server an app moved from forwards its addresses to the one it
// moved to, over HTTPS checked against Stackstead's own authority.
package agent

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// testAuthority is a certificate authority and one server certificate it
// issued for name.
func testAuthority(t *testing.T, name string) (caPEM string, leaf proto.CertBundle) {
	t.Helper()
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test authority"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(caDER)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalECPrivateKey(key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})), proto.CertBundle{Hosts: []string{name},
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), KeyPEM: pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})}
}

func TestProxyConfig_ForwardedRoute(t *testing.T) {
	ca, _ := testAuthority(t, "fwd.test")
	m := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{{Hosts: []string{"shop.example.com"}, WWWRedirect: true,
		Forward: &proto.RouteForward{HTTPS: "203.0.113.2:443", HTTP: "203.0.113.2:80", ServerName: "fwd.test", CAPEM: ca}}}})
	https := dig(m, "apps", "http", "servers", "https", "routes").([]any)
	http := dig(m, "apps", "http", "servers", "http", "routes").([]any)
	if len(https) != 1 || len(http) != 1 {
		t.Fatalf("routes = %v / %v", https, http)
	}
	hosts := dig(https[0], "match").([]any)[0].(map[string]any)["host"].([]any)
	if len(hosts) != 2 || hosts[0] != "shop.example.com" || hosts[1] != "www.shop.example.com" {
		t.Fatalf("hosts = %v", hosts)
	}
	h := dig(https[0], "handle").([]any)[0].(map[string]any)
	if h["handler"] != "reverse_proxy" || dig(h, "transport", "tls", "server_name") != "fwd.test" || dig(h, "transport", "tls", "ca", "provider") != "inline" {
		t.Fatalf("https handler = %v", h)
	}
	if dig(h, "transport", "tls", "insecure_skip_verify") != nil {
		t.Fatal("the forward skips the check")
	}
	// No password, upload limit or headers of its own: the other server
	// answers as the app.
	if len(dig(https[0], "handle").([]any)) != 1 {
		t.Fatalf("https handle = %v", dig(https[0], "handle"))
	}
	ph := dig(http[0], "handle").([]any)[0].(map[string]any)
	if ph["upstreams"].([]any)[0].(map[string]any)["dial"] != "203.0.113.2:80" || ph["transport"] != nil {
		t.Fatalf("http handler = %v", ph)
	}
	// A forward without its authority is refused, never sent unchecked.
	if _, err := buildCaddyConfig(proto.ProxyConfig{Routes: []proto.Route{{Hosts: []string{"a.example.com"},
		Forward: &proto.RouteForward{HTTPS: "x:443", HTTP: "x:80", ServerName: "fwd.test"}}}}, DefaultPorts); err == nil {
		t.Fatal("a forward with no authority was built")
	}
}

// Two real proxies: A forwards to B, which answers as the app, over HTTPS
// checked against the authority and over plain HTTP; a forward checked
// against another authority is refused.
func TestProxy_ForwardsToAnotherServer(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("proxy tests run on Linux (use make test-docker)")
	}
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	const netName = "ss-test-forward"
	if err := d.EnsureNetwork(ctx, netName, nil); err != nil {
		t.Fatal(err)
	}
	app := proto.DesiredService{ID: "forwardtest-app", Image: "traefik/whoami:v1.11", Network: netName, Replicas: 1}
	if err := d.Pull(ctx, app.Image, nil); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(app, 1)
	if _, err := d.Start(ctx, Prepare(app), name); err != nil {
		t.Fatal(err)
	}
	a := &Proxy{Driver: d, Resolve: d.Resolve, Ports: Ports{HTTP: 18081, HTTPS: 18444, Admin: "127.0.0.1:12020"}, Name: "stackstead-proxy-test-a", Volume: "stackstead-proxy-test-a"}
	b := &Proxy{Driver: d, Resolve: d.Resolve, Ports: Ports{HTTP: 28081, HTTPS: 28444, Admin: "127.0.0.1:12030"}, Name: "stackstead-proxy-test-b", Volume: "stackstead-proxy-test-b"}
	t.Cleanup(func() {
		_ = d.Remove(ctx, name)
		_ = d.Remove(ctx, a.Name)
		_ = d.Remove(ctx, b.Name)
		_ = d.RemoveNetwork(ctx, netName)
	})
	ca, leaf := testAuthority(t, "move-b.stackstead.internal")
	other, _ := testAuthority(t, "move-b.stackstead.internal")
	if err := b.Apply(ctx, proto.ProxyConfig{Certs: []proto.CertBundle{leaf}, Routes: []proto.Route{
		{Hosts: []string{"shop.localhost", "wrong.localhost"}, Upstreams: []string{proto.UpstreamAlias(app) + ":80"}},
	}}); err != nil {
		t.Fatal(err)
	}
	fw := func(ca string) *proto.RouteForward {
		return &proto.RouteForward{HTTPS: "127.0.0.1:28444", HTTP: "127.0.0.1:28081", ServerName: "move-b.stackstead.internal", CAPEM: ca}
	}
	if err := a.Apply(ctx, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"shop.localhost"}, Forward: fw(ca)},
		{Hosts: []string{"wrong.localhost"}, Forward: fw(other)},
	}}); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{ServerName: "shop.localhost", InsecureSkipVerify: true}, //nolint:gosec // A's own local certificate, not what is tested
	}}
	get := func(url, host string) (int, string, error) {
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		req.Host = host
		r, err := client.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer func() { _ = r.Body.Close() }()
		body, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(body), nil
	}
	var code int
	var body string
	for range 50 {
		if code, body, err = get("https://127.0.0.1:18444/x?y=1", "shop.localhost"); err == nil && code == 200 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if code != 200 || !strings.Contains(body, "Host: shop.localhost") || !strings.Contains(body, "GET /x?y=1") {
		t.Fatalf("HTTPS through A = %d %q %v", code, body, err)
	}
	if code, body, err = get("http://127.0.0.1:18081/.well-known/acme-challenge/abc", "shop.localhost"); err != nil || code != 200 ||
		!strings.Contains(body, "GET /.well-known/acme-challenge/abc") {
		t.Fatalf("plain HTTP through A = %d %q %v", code, body, err)
	}
	if code, _, err = get("https://127.0.0.1:18444/", "wrong.localhost"); err != nil || code != http.StatusBadGateway {
		t.Fatalf("a forward checked against another authority = %d %v, want 502", code, err)
	}
}
