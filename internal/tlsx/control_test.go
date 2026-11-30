// Tests for serving the dashboard: the IP-based default address, plain HTTP,
// the internal certificate, redirects to the primary address, and the
// fallback to the internal certificate while no public one exists yet.
package tlsx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

func TestDefaultPublicURL_IPv4AndIPv6(t *testing.T) {
	for ip, want := range map[string]string{
		"49.12.188.31":      "https://49-12-188-31.sslip.io",
		"2a01:4f8:c17:1::1": "https://2a01-4f8-c17-1--1.sslip.io",
	} {
		if got := DefaultPublicURL(net.ParseIP(ip)); got != want {
			t.Errorf("DefaultPublicURL(%s) = %q, want %q", ip, got, want)
		}
	}
}

func TestParseMode(t *testing.T) {
	for in, want := range map[string]Mode{"": "", "auto": Auto, "internal": Internal, "off": Off, "proxy": Proxy} {
		if got, err := ParseMode(in); err != nil || got != want {
			t.Errorf("ParseMode(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseMode("letsencrypt"); err == nil || !strings.Contains(err.Error(), "auto, internal or off") {
		t.Fatalf("bad mode error = %v", err)
	}
}

func TestCookieSecureUnlessTLSOff(t *testing.T) {
	if Off.SecureCookies() || !Auto.SecureCookies() || !Internal.SecureCookies() {
		t.Fatal("cookies must be Secure whenever the dashboard is served over HTTPS")
	}
}

func testCA(t *testing.T) *pki.CA {
	t.Helper()
	box, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	if err != nil {
		t.Fatal(err)
	}
	ca, err := pki.LoadOrCreateCA(context.Background(), dbtest.New(t), box)
	if err != nil {
		t.Fatal(err)
	}
	return ca
}

var hello = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "dashboard") })

type addrs struct{ http, https string }

// start runs Serve and returns the bound addresses and a stop function.
func start(t *testing.T, o Options) addrs { t.Helper(); return startWith(t, o, hello) }

// startWith serves h with o on free local ports.
func startWith(t *testing.T, o Options, h http.Handler) addrs {
	t.Helper()
	o.HTTPAddr, o.HTTPSAddr = "127.0.0.1:0", "127.0.0.1:0"
	ready := make(chan addrs, 1)
	o.Ready = func(h, hs string) { ready <- addrs{h, hs} }
	o.Logf = t.Logf
	s, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, h) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Logf("Serve ended with: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("Serve did not stop")
		}
	})
	select {
	case a := <-ready:
		return a
	case err := <-done:
		t.Fatalf("Serve stopped early: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not become ready")
	}
	return addrs{}
}

// client talks to addr whatever the URL's host, trusting roots, never following redirects.
func client(addr string, roots *x509.CertPool) *http.Client {
	d := &net.Dialer{}
	return &http.Client{
		Transport: &http.Transport{
			DialContext:     func(ctx context.Context, n, _ string) (net.Conn, error) { return d.DialContext(ctx, n, addr) },
			TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       10 * time.Second,
	}
}

func TestServe_OffServesPlainHTTP(t *testing.T) {
	a := start(t, Options{Mode: Off, Hosts: func() []string { return []string{"localhost"} }})
	if a.https != "" {
		t.Fatalf("off mode opened an HTTPS port: %s", a.https)
	}
	res, err := client(a.http, nil).Get("http://localhost/anything")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || string(b) != "dashboard" {
		t.Fatalf("off = %d %q", res.StatusCode, b)
	}
}

func TestServe_InternalServesCAIssuedCertAndRedirects(t *testing.T) {
	ca := testCA(t)
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca.CertPEM())
	a := start(t, Options{Mode: Internal, CA: ca, Hosts: func() []string { return []string{"dash.test", "old.test"} }})

	c := client(a.https, roots)
	res, err := c.Get("https://dash.test/servers")
	if err != nil {
		t.Fatalf("internal certificate not trusted by the CA: %v", err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || string(b) != "dashboard" {
		t.Fatalf("primary = %d %q", res.StatusCode, b)
	}

	// An older address keeps working by sending people to the current one.
	res, err = c.Get("https://old.test/servers?x=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != "https://dash.test/servers?x=1" {
		t.Fatalf("old address = %d %q", res.StatusCode, res.Header.Get("Location"))
	}

	// Port 80 sends everyone to HTTPS.
	res, err = client(a.http, nil).Get("http://dash.test/setup?token=abc")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != "https://dash.test/setup?token=abc" {
		t.Fatalf("http = %d %q", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestServe_InternalCertFollowsNewPrimary(t *testing.T) {
	ca := testCA(t)
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca.CertPEM())
	var primary atomic.Value
	primary.Store("first.test")
	a := start(t, Options{Mode: Internal, CA: ca, Hosts: func() []string { return []string{primary.Load().(string), "first.test"} }})
	primary.Store("second.test")
	res, err := client(a.https, roots).Get("https://second.test/")
	if err != nil {
		t.Fatalf("certificate does not cover the new primary address: %v", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("new primary = %d", res.StatusCode)
	}
}

// With no public certificate yet (here the ACME server is unreachable), the
// dashboard still answers over HTTPS with the internal certificate.
func TestServe_AutoFallsBackToInternalCert(t *testing.T) {
	ca := testCA(t)
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca.CertPEM())
	a := start(t, Options{
		Mode: Auto, CA: ca, DataDir: t.TempDir(), ACMEDirectory: "https://127.0.0.1:1/directory",
		Hosts: func() []string { return []string{"dash.test"} },
	})
	res, err := client(a.https, roots).Get("https://dash.test/")
	if err != nil {
		t.Fatalf("no HTTPS while waiting for a public certificate: %v", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("auto fallback = %d", res.StatusCode)
	}
}

// Behind the shared proxy: plain HTTP on this machine only, other addresses
// redirect to the primary, and the visitor's address comes from the proxy's
// X-Forwarded-For only when the request comes from this machine.
func TestServe_ProxyModeTrustsLocalProxyOnly(t *testing.T) {
	var seen atomic.Value
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Store(r.RemoteAddr)
		_, _ = io.WriteString(w, "dashboard")
	})
	a := startWith(t, Options{Mode: Proxy, HTTPAddr: "127.0.0.1:0", Hosts: func() []string { return []string{"control.example.com", "old.example.com"} }}, h)
	if a.https != "" {
		t.Fatalf("proxy mode opened an HTTPS port: %s", a.https)
	}
	req, _ := http.NewRequest(http.MethodGet, "http://control.example.com/x", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	res, err := client(a.http, nil).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(seen.Load().(string), "203.0.113.7") {
		t.Fatalf("through the proxy = %d, client %v", res.StatusCode, seen.Load())
	}
	res, err = client(a.http, nil).Get("http://old.example.com/x?y=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != "https://control.example.com/x?y=1" {
		t.Fatalf("old address = %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if got := proxiedAddr(&http.Request{RemoteAddr: "198.51.100.9:5555", Header: http.Header{"X-Forwarded-For": {"203.0.113.7"}}}); got != "198.51.100.9:5555" {
		t.Fatalf("a header from another machine was trusted: %s", got)
	}
	if got := proxiedAddr(&http.Request{RemoteAddr: "127.0.0.1:5555", Header: http.Header{"X-Forwarded-For": {"10.0.0.1, 203.0.113.7"}}}); got != "203.0.113.7:0" {
		t.Fatalf("last hop = %s", got)
	}
}

// Behind someone's own HTTPS proxy, TLS is off here but people use an
// https:// address: the session cookie must still be Secure (issue 24).
func TestSecureCookiesFor(t *testing.T) {
	for _, c := range []struct {
		mode Mode
		url  string
		want bool
	}{
		{Off, "http://localhost:8080", false},
		{Off, "https://panel.example.com", true},
		{Off, "HTTPS://panel.example.com", true},
		{Auto, "https://panel.example.com", true},
		{Internal, "http://203.0.113.7", true},
		{Proxy, "https://panel.example.com", true},
	} {
		if got := c.mode.SecureCookiesFor(c.url); got != c.want {
			t.Errorf("%s with %s = %v, want %v", c.mode, c.url, got, c.want)
		}
	}
}

// Behind someone's own proxy (TLS off), the visitor's address comes from
// X-Forwarded-For only when the connection is from a configured proxy, so the
// sign-in limits count visitors, not the proxy (issue 44).
func TestServe_OffTrustsConfiguredProxiesOnly(t *testing.T) {
	var seen atomic.Value
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Store(r.RemoteAddr)
		_, _ = io.WriteString(w, "dashboard")
	})
	get := func(a addrs) string {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, "http://"+a.http+"/x", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		res, err := client(a.http, nil).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return seen.Load().(string)
	}
	hosts := func() []string { return []string{"control.example.com"} }
	trusted := startWith(t, Options{Mode: Off, Hosts: hosts, TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}, h)
	if got := get(trusted); !strings.HasPrefix(got, "203.0.113.7:") {
		t.Fatalf("from a trusted proxy, client = %s", got)
	}
	plain := startWith(t, Options{Mode: Off, Hosts: hosts}, h)
	if got := get(plain); !strings.HasPrefix(got, "127.0.0.1:") {
		t.Fatalf("with no trusted proxies the header was believed: %s", got)
	}
}

func TestTrustedAddr(t *testing.T) {
	nets := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.1/32")}
	for _, c := range []struct{ remote, xff, want string }{
		// Not from a proxy: the header is anyone's to forge.
		{"198.51.100.9:5555", "203.0.113.7", "198.51.100.9:5555"},
		// One proxy.
		{"10.1.2.3:5555", "203.0.113.7", "203.0.113.7:0"},
		// A forged entry to the left of the real visitor is ignored.
		{"10.1.2.3:5555", "1.1.1.1, 203.0.113.7", "203.0.113.7:0"},
		// Two proxies in a row: walk past both.
		{"192.0.2.1:5555", "1.1.1.1, 203.0.113.7, 10.9.9.9", "203.0.113.7:0"},
		// No header: the proxy itself.
		{"10.1.2.3:5555", "", "10.1.2.3:5555"},
		// Garbage stops the walk at the last address a proxy vouched for.
		{"10.1.2.3:5555", "203.0.113.7, nonsense", "10.1.2.3:5555"},
		// Every hop is a proxy: the leftmost one.
		{"10.1.2.3:5555", "10.0.0.5, 10.0.0.6", "10.0.0.5:0"},
		// IPv4 in IPv6 form still matches.
		{"[::ffff:10.1.2.3]:5555", "203.0.113.7", "203.0.113.7:0"},
	} {
		r := &http.Request{RemoteAddr: c.remote, Header: http.Header{}}
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := trustedAddr(r, nets); got != c.want {
			t.Errorf("%s with %q = %s, want %s", c.remote, c.xff, got, c.want)
		}
	}
	// Several headers count as one list, in order.
	r := &http.Request{RemoteAddr: "10.1.2.3:5555", Header: http.Header{"X-Forwarded-For": {"1.1.1.1", "203.0.113.7"}}}
	if got := trustedAddr(r, nets); got != "203.0.113.7:0" {
		t.Errorf("two headers = %s", got)
	}
}
