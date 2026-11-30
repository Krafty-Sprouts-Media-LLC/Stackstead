// Package tlsx serves the dashboard over HTTPS with no domain needed.
//
// Modes:
//   - auto: public certificates from Let's Encrypt (HTTP-01 on port 80). Until
//     a name has one, the internal certificate is served instead, so HTTPS
//     works from the first minute and switches over on its own once port 80 is
//     reachable. No restart or retry command is needed.
//   - internal: a certificate from the control server's own CA (browsers warn).
//   - off: plain HTTP, for development or behind another proxy. Behind a
//     proxy, Options.TrustedProxies names it so the visitor's address comes
//     from its X-Forwarded-For (issue 44).
//   - proxy: plain HTTP on this machine only, behind Stackstead's own web
//     proxy (Caddy) when apps run on the control server's machine. Caddy
//     holds the certificates; other addresses still redirect to the primary,
//     and the visitor's address comes from Caddy's X-Forwarded-For.
//
// In auto and internal mode, port 80 answers ACME challenges and redirects to
// HTTPS, and any address other than the primary one redirects to the primary.
package tlsx

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"

	"github.com/caddyserver/certmagic"
	"go.uber.org/zap"
)

// Mode is how the dashboard is served.
type Mode string

// The modes.
const (
	Auto     Mode = "auto"
	Internal Mode = "internal"
	Off      Mode = "off"
	Proxy    Mode = "proxy"
)

// ParseMode reads STACKSTEAD_TLS. Empty means "decide from the address".
func ParseMode(s string) (Mode, error) {
	switch m := Mode(strings.ToLower(strings.TrimSpace(s))); m {
	case "", Auto, Internal, Off, Proxy:
		return m, nil
	default:
		return "", fmt.Errorf("STACKSTEAD_TLS %q is not valid: use auto, internal or off", s)
	}
}

// SecureCookies reports whether session cookies must be marked Secure.
func (m Mode) SecureCookies() bool { return m != Off }

// SecureCookiesFor is SecureCookies, and also true when people open the
// dashboard on an https:// address: with TLS off behind someone's own HTTPS
// proxy, the browser still speaks HTTPS, so the cookie must not be sent over
// plain HTTP (issue 24).
func (m Mode) SecureCookiesFor(publicURL string) bool {
	return m.SecureCookies() || strings.HasPrefix(strings.ToLower(strings.TrimSpace(publicURL)), "https://")
}

// DefaultPublicURL is the address a fresh install uses before it has a domain:
// sslip.io resolves 49-12-188-31.sslip.io to 49.12.188.31, so a public
// certificate can be issued for a bare IP. IPv6 uses dashes, "--" for "::".
func DefaultPublicURL(ip net.IP) string {
	if v4 := ip.To4(); v4 != nil {
		return "https://" + strings.ReplaceAll(v4.String(), ".", "-") + ".sslip.io"
	}
	return "https://" + strings.ReplaceAll(ip.String(), ":", "-") + ".sslip.io"
}

// Options configure a Server.
type Options struct {
	Mode Mode
	// HTTPAddr serves the dashboard in off mode; otherwise port 80 for
	// certificate challenges and the redirect to HTTPS.
	HTTPAddr string
	// HTTPSAddr serves the dashboard in auto and internal mode.
	HTTPSAddr string
	DataDir   string
	Email     string
	// Staging uses Let's Encrypt's staging service (test certificates).
	Staging bool
	// ACMEDirectory overrides the certificate authority's address (tests).
	ACMEDirectory string
	CA            *pki.CA
	// Hosts returns the dashboard's addresses, the primary one first.
	Hosts func() []string
	Logf  func(string, ...any)
	// Ready, if set, is called with the bound addresses ("" when unused).
	Ready func(httpAddr, httpsAddr string)
	// BaseContext is the context of every request (defaults to Serve's ctx).
	BaseContext context.Context
	// TrustedProxies are the proxies in front of the dashboard in off mode
	// (STACKSTEAD_TRUSTED_PROXIES). A request from one of them is counted as
	// coming from the visitor its X-Forwarded-For names, so the sign-in
	// limits apply per visitor rather than to the proxy (issue 44). Empty
	// means the header is never believed.
	TrustedProxies []netip.Prefix
}

// Server serves the dashboard.
type Server struct {
	o     Options
	magic *certmagic.Config
	acme  *certmagic.ACMEIssuer

	mu       sync.Mutex
	internal *tls.Certificate
	coverKey string // the hosts the internal certificate covers
}

// New prepares a Server.
func New(o Options) (*Server, error) {
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	switch o.Mode {
	case Auto, Internal, Off, Proxy:
	default:
		return nil, fmt.Errorf("unknown HTTPS mode %q: use auto, internal, off or proxy", o.Mode)
	}
	if o.Hosts == nil || len(o.Hosts()) == 0 {
		return nil, errors.New("the dashboard needs at least one address")
	}
	if o.Mode != Off && o.Mode != Proxy && o.CA == nil {
		return nil, errors.New("HTTPS needs the internal certificate authority")
	}
	s := &Server{o: o}
	if o.Mode == Auto {
		var cfg *certmagic.Config
		cache := certmagic.NewCache(certmagic.CacheOptions{
			GetConfigForCert: func(certmagic.Certificate) (*certmagic.Config, error) { return cfg, nil },
			Logger:           zap.NewNop(),
		})
		cfg = certmagic.New(cache, certmagic.Config{
			Storage: &certmagic.FileStorage{Path: filepath.Join(o.DataDir, "certs")},
			Logger:  zap.NewNop(),
			OnEvent: s.onEvent,
		})
		dir := certmagic.LetsEncryptProductionCA
		if o.Staging {
			dir = certmagic.LetsEncryptStagingCA
		}
		if o.ACMEDirectory != "" {
			dir = o.ACMEDirectory
		}
		s.acme = certmagic.NewACMEIssuer(cfg, certmagic.ACMEIssuer{
			CA: dir, Email: o.Email, Agreed: true, DisableTLSALPNChallenge: true, Logger: zap.NewNop(),
		})
		cfg.Issuers = []certmagic.Issuer{s.acme}
		s.magic = cfg
	}
	return s, nil
}

func (s *Server) onEvent(_ context.Context, event string, data map[string]any) error {
	switch event {
	case "cert_obtained":
		s.o.Logf("HTTPS certificate ready for %v.", data["identifier"])
	case "cert_failed":
		s.o.Logf("Could not get an HTTPS certificate for %v yet (%v). The dashboard uses its private certificate meanwhile and keeps trying. Port 80 must be reachable from the internet.", data["identifier"], data["error"])
	}
	return nil
}

func (s *Server) primary() string { return s.o.Hosts()[0] }

// Obtain gets a public certificate for host before it becomes the primary
// address. Only auto mode needs one; the internal certificate covers any host.
func (s *Server) Obtain(ctx context.Context, host string) error {
	if s.magic == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if err := s.magic.ManageSync(ctx, []string{host}); err != nil {
		return fmt.Errorf("could not get an HTTPS certificate for %s: %w. Check that port 80 on this server is open to the internet", host, err)
	}
	return nil
}

// internalCert returns a CA-issued certificate covering the current hosts,
// reissuing it when the hosts change.
func (s *Server) internalCert() (*tls.Certificate, error) {
	hosts := s.o.Hosts()
	key := strings.Join(hosts, ",")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.internal != nil && s.coverKey == key {
		return s.internal, nil
	}
	cert, err := s.o.CA.ServerCert("Stackstead dashboard", hosts)
	if err != nil {
		return nil, err
	}
	s.internal, s.coverKey = &cert, key
	return s.internal, nil
}

func (s *Server) getCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	if s.magic != nil && hello.ServerName != "" {
		if c, err := s.magic.GetCertificate(hello); err == nil && c != nil {
			return c, nil
		}
	}
	return s.internalCert()
}

// toPrimary redirects requests for any other address to the primary one.
func (s *Server) toPrimary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if p := s.primary(); !strings.EqualFold(host, p) {
			http.Redirect(w, r, "https://"+p+r.URL.RequestURI(), http.StatusMovedPermanently)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Serve runs until ctx ends, then shuts down within 10 seconds.
func (s *Server) Serve(ctx context.Context, h http.Handler) error {
	base := s.o.BaseContext
	if base == nil {
		base = ctx
	}
	baseCtx := func(net.Listener) context.Context { return base }
	var servers []*http.Server
	errc := make(chan error, 2)
	listen := func(addr string) (net.Listener, error) {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return nil, fmt.Errorf("could not listen on %s: %w", addr, err)
		}
		return ln, nil
	}

	httpLn, err := listen(s.o.HTTPAddr)
	if err != nil {
		return err
	}
	var httpsLn net.Listener
	if s.o.Mode == Off || s.o.Mode == Proxy {
		if s.o.Mode == Proxy {
			h = fromProxy(s.toPrimary(h))
		} else if len(s.o.TrustedProxies) > 0 {
			h = fromTrusted(h, s.o.TrustedProxies)
		}
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, BaseContext: baseCtx}
		servers = append(servers, srv)
		go func() { errc <- srv.Serve(httpLn) }()
	} else {
		if httpsLn, err = listen(s.o.HTTPSAddr); err != nil {
			_ = httpLn.Close()
			return err
		}
		var plain http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://"+s.primary()+r.URL.RequestURI(), http.StatusMovedPermanently)
		})
		if s.acme != nil {
			plain = s.acme.HTTPChallengeHandler(plain)
		}
		redirect := &http.Server{Handler: plain, ReadHeaderTimeout: 10 * time.Second, BaseContext: baseCtx}
		tlsCfg := &tls.Config{GetCertificate: s.getCertificate, MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}}
		secure := &http.Server{
			Handler: s.toPrimary(h), TLSConfig: tlsCfg, ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout: 2 * time.Minute, BaseContext: baseCtx,
		}
		servers = append(servers, redirect, secure)
		go func() { errc <- redirect.Serve(httpLn) }()
		go func() { errc <- secure.ServeTLS(httpsLn, "", "") }()
		if s.magic != nil {
			// Obtain and renew in the background; until then the internal certificate answers.
			if err := s.magic.ManageAsync(ctx, s.o.Hosts()); err != nil {
				s.o.Logf("Could not start HTTPS certificate management: %v", err)
			}
		}
	}

	if s.o.Ready != nil {
		httpsAddr := ""
		if httpsLn != nil {
			httpsAddr = httpsLn.Addr().String()
		}
		s.o.Ready(httpLn.Addr().String(), httpsAddr)
	}

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-errc:
	}
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var errs []error
	for _, srv := range servers {
		errs = append(errs, srv.Shutdown(sctx))
	}
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	return errors.Join(errs...)
}

// fromProxy takes the visitor's address from the proxy's X-Forwarded-For,
// but only for requests from this machine, where the proxy runs.
func fromProxy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = proxiedAddr(r)
		next.ServeHTTP(w, r)
	})
}

// proxiedAddr is the visitor's address: the last X-Forwarded-For entry when
// the request came from this machine (Caddy replaces any header the visitor
// sent), otherwise the connection's own address.
func proxiedAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return r.RemoteAddr
	}
	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return r.RemoteAddr
	}
	parts := strings.Split(xff, ",")
	last := strings.TrimSpace(parts[len(parts)-1])
	if net.ParseIP(last) == nil {
		return r.RemoteAddr
	}
	return net.JoinHostPort(last, "0")
}

// fromTrusted takes the visitor's address from X-Forwarded-For when the
// request came through one of the configured proxies (off mode).
func fromTrusted(next http.Handler, nets []netip.Prefix) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = trustedAddr(r, nets)
		next.ServeHTTP(w, r)
	})
}

// trustedAddr is the visitor's address behind the configured proxies. It
// walks X-Forwarded-For from the right, the end the nearest proxy appended,
// and stops at the first address that is not one of the proxies: everything
// to the left of that came from the visitor and may be forged. A connection
// that is not from a proxy keeps its own address, whatever the header says.
func trustedAddr(r *http.Request, nets []netip.Prefix) string {
	trusted := func(a netip.Addr) bool {
		a = a.Unmap()
		for _, n := range nets {
			if n.Contains(a) {
				return true
			}
		}
		return false
	}
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !trusted(ap.Addr()) {
		return r.RemoteAddr
	}
	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(v, ",")...)
	}
	got := r.RemoteAddr
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		got = net.JoinHostPort(a.Unmap().String(), "0")
		if !trusted(a) {
			break
		}
	}
	return got
}
