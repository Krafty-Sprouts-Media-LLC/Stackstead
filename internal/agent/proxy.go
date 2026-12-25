// The web proxy: Caddy in its own container (stackstead-proxy) on the host
// network, configured as a whole through its admin API on 127.0.0.1. It
// serves every route on this server with HTTPS (certificates from Let's
// Encrypt over HTTP-01, or pushed by the control server), and keeps serving
// its last routes after a reboot, before the helper reconnects (decision 0009).
package agent

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// CaddyImage is the pinned Caddy image (decision 0009: the newest 2.11.x
// patch at least 7 days old when chosen). CaddyVersion is its version.
const (
	CaddyImage   = "caddy:2.11.7"
	CaddyVersion = "v2.11.7"
)

// ProxyServiceID names the proxy container (and its service label). The
// reconciler leaves every container whose service starts with it alone.
const ProxyServiceID = "stackstead-proxy"

// Ports are where the proxy listens.
type Ports struct {
	HTTP, HTTPS int
	// Admin is a host:port on 127.0.0.1 for the admin API (tests); empty
	// puts it on a socket in the proxy's own volume, which only root on
	// the server can reach, so it never meets another Caddy's 2019 and no
	// other user or program can rewrite the routes (#582).
	Admin string
	Names string // where the helper answers app names; default NamesAddr
}

// DefaultPorts are the standard web ports, with the admin API on its socket.
var DefaultPorts = Ports{HTTP: 80, HTTPS: 443}

// adminDir is where the admin socket's volume is in the proxy's container.
const adminDir = "/run/stackstead-admin"

// adminListen is Caddy's admin address for ports.
func adminListen(ports Ports) string {
	if ports.Admin != "" {
		return ports.Admin
	}
	return "unix/" + adminDir + "/admin.sock|0600"
}

// Proxy manages the Caddy container and its routes.
type Proxy struct {
	Driver  Driver
	Resolve func(ctx context.Context, alias string) ([]string, error)
	// Names, when set, answers each app's stable name, so a version switch
	// changes an answer instead of reloading the proxy (#125).
	Names  NameTable
	Ports  Ports  // zero means DefaultPorts
	Name   string // container name; default ProxyServiceID
	Volume string // volume name prefix; default ProxyServiceID
	Image  string // default CaddyImage

	// Logf, optional, is the server's own log.
	Logf func(string, ...any)

	loading  sync.Mutex // one load of routes at a time
	mu       sync.Mutex
	www      []string // the www names routes answer too
	lastJSON []byte
	hosts    []string           // route hosts, for certificate checks
	noCert   map[string]certWhy // hosts with no certificate, by name (#2224)
}

func (p *Proxy) ports() Ports {
	if p.Ports.HTTP == 0 {
		return DefaultPorts
	}
	return p.Ports
}

// portsHeld names the web ports another program already listens on.
func portsHeld(ports Ports) []string {
	var held []string
	for _, n := range []int{ports.HTTP, ports.HTTPS} {
		l, err := net.Listen("tcp", ":"+strconv.Itoa(n))
		if err != nil {
			held = append(held, strconv.Itoa(n))
			continue
		}
		_ = l.Close()
	}
	return held
}

func (p *Proxy) name() string   { return cmp.Or(p.Name, ProxyServiceID) }
func (p *Proxy) volume() string { return cmp.Or(p.Volume, ProxyServiceID) }
func (p *Proxy) image() string  { return cmp.Or(p.Image, CaddyImage) }

// running reports whether the proxy container runs the pinned image.
func (p *Proxy) running(ctx context.Context) (bool, []proto.ContainerState, error) {
	list, err := p.Driver.List(ctx, p.name())
	if err != nil {
		return false, nil, err
	}
	for _, c := range list {
		if c.Name == p.name() && c.State == "running" && c.Image == p.image() {
			return true, list, nil
		}
	}
	return false, list, nil
}

// Ensure starts the proxy container (replacing one of another version) and
// waits for its admin API.
func (p *Proxy) Ensure(ctx context.Context) error {
	ok, list, err := p.running(ctx)
	if err != nil {
		return err
	}
	// One started before the admin socket (or answering nowhere) starts again.
	if ok && !p.adminUp(ctx) {
		ok = false
	}
	if !ok {
		for _, c := range list {
			_ = p.Driver.Stop(ctx, c.Name, 30*time.Second)
			if err := p.Driver.Remove(ctx, c.Name); err != nil {
				return err
			}
		}
		// Another program on the web ports (another Caddy, nginx, Apache) is
		// never displaced: say which, plainly.
		if held := portsHeld(p.ports()); len(held) > 0 {
			return fmt.Errorf("another program already uses port %s on this server, so Stackstead's web proxy can't start. Stop it, or move it to other ports", strings.Join(held, " and "))
		}
		for _, v := range []string{p.volume() + "-data", p.volume() + "-config", p.volume() + "-admin"} {
			if err := p.Driver.EnsureVolume(ctx, v, nil); err != nil {
				return err
			}
		}
		initial, _ := json.Marshal(map[string]any{"admin": map[string]any{"listen": adminListen(p.ports())}})
		s := proto.DesiredService{
			ID: p.name(), Name: p.name(), Image: p.image(), Network: "host", Replicas: 1,
			// --resume: after a restart Caddy serves the routes it had, even before the helper is back.
			Command: []string{"caddy", "run", "--config", "/etc/stackstead/caddy.json", "--resume"},
			Files:   []proto.File{{Path: "/etc/stackstead/caddy.json", Content: initial, Mode: 0o444}},
			Volumes: []proto.Mount{{Volume: p.volume() + "-data", Path: "/data"}, {Volume: p.volume() + "-config", Path: "/config"},
				{Volume: p.volume() + "-admin", Path: adminDir}},
		}
		if _, err := p.Driver.Start(ctx, s, p.name()); err != nil {
			if perr := p.Driver.Pull(ctx, s.Image, nil); perr != nil {
				return perr
			}
			if _, err := p.Driver.Start(ctx, s, p.name()); err != nil {
				return err
			}
		}
		p.mu.Lock()
		p.lastJSON = nil
		p.mu.Unlock()
	}
	deadline := time.Now().Add(30 * time.Second)
	for !p.adminUp(ctx) {
		if time.Now().After(deadline) {
			return errors.New("the web proxy started but its admin API did not answer within 30 s")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return nil
}

// Restart stops and removes the proxy's container, keeping its data
// (certificates), so the next Apply starts it afresh and loads every route.
func (p *Proxy) Restart(ctx context.Context) error {
	_, list, err := p.running(ctx)
	if err != nil {
		return err
	}
	for _, c := range list {
		_ = p.Driver.Stop(ctx, c.Name, 30*time.Second)
		if err := p.Driver.Remove(ctx, c.Name); err != nil {
			return err
		}
	}
	p.mu.Lock()
	p.lastJSON = nil
	p.mu.Unlock()
	return nil
}

func (p *Proxy) adminURL(path string) string {
	if a := p.ports().Admin; a != "" {
		return "http://" + a + path
	}
	return "http://caddy-admin" + path
}

// adminClient reaches the admin API: over its socket, found where the
// proxy's admin volume is on the server.
func (p *Proxy) adminClient(ctx context.Context, timeout time.Duration) *http.Client {
	c := &http.Client{Timeout: timeout}
	if p.ports().Admin != "" {
		return c
	}
	vd, ok := p.Driver.(volumeDisker)
	if !ok {
		return c
	}
	dir, err := vd.VolumeDir(ctx, p.volume()+"-admin")
	if err != nil || dir == "" {
		return c
	}
	sock := filepath.Join(dir, "admin.sock")
	c.Transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", sock)
	}}
	return c
}

func (p *Proxy) adminUp(ctx context.Context) bool {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, p.adminURL("/config/"), nil)
	resp, err := p.adminClient(ctx, 2*time.Second).Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// Apply loads c into the proxy, starting it if needed. A server with no
// routes does not get a proxy, so ports 80 and 443 stay free. An unchanged
// configuration is not loaded again.
func (p *Proxy) Apply(ctx context.Context, c proto.ProxyConfig) error {
	rc, table := p.resolve(ctx, c)
	ports := p.ports()
	if p.Names != nil {
		ports.Names = cmp.Or(p.Names.Address(), NamesAddr)
		changed, err := p.Names.Set(table)
		if err != nil {
			// The switch did not happen: say so, so old copies keep running.
			return err
		}
		if changed {
			// A switch: the proxy looks the names up again within
			// NamesRefresh (after the answerer service reads the table, within
			// NamesPoll). Old copies stop after Apply returns, so wait for it.
			defer waitRefresh(ctx)
		}
	}
	b, err := buildCaddyConfig(rc, ports)
	if err != nil {
		return err
	}
	var hosts, www []string
	for _, r := range c.Routes {
		hosts = append(hosts, r.Hosts...)
		for _, h := range r.Hosts {
			if r.WWWRedirect && !strings.HasPrefix(h, "www.") && !strings.HasPrefix(h, "*.") {
				www = append(www, "www."+h)
			}
		}
	}
	p.mu.Lock()
	p.hosts, p.www = hosts, www
	same := bytes.Equal(b, p.lastJSON)
	p.mu.Unlock()

	up, _, err := p.running(ctx)
	if err != nil {
		return err
	}
	if !up && !needsProxy(c) {
		return nil
	}
	if same && up && p.adminUp(ctx) {
		return nil
	}
	if err := p.Ensure(ctx); err != nil {
		return err
	}
	p.loading.Lock()
	defer p.loading.Unlock()
	return p.load(ctx, b, false)
}

// load gives the proxy its routes; again has it take the ones it has once
// more. Call with loading.
func (p *Proxy) load(ctx context.Context, b []byte, again bool) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.adminURL("/load"), bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if again {
		req.Header.Set("Cache-Control", "must-revalidate") // Caddy's word for "even when unchanged"
	}
	resp, err := p.adminClient(ctx, 30*time.Second).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		var msg bytes.Buffer
		_, _ = msg.ReadFrom(resp.Body)
		return fmt.Errorf("the web proxy refused its new routes: %s", strings.TrimSpace(msg.String()))
	}
	p.mu.Lock()
	p.lastJSON = b
	p.mu.Unlock()
	return nil
}

// waitRefresh waits until the proxy has looked app names up again.
func waitRefresh(ctx context.Context) {
	d, _ := time.ParseDuration(NamesRefresh)
	select {
	case <-ctx.Done():
	case <-time.After(d + NamesPoll + time.Second):
	}
}

// stableName is an app's name that does not change with its version:
// ss-<service>-<version> becomes ss-<service>.stackstead.internal.
func stableName(alias string) (string, bool) {
	rest, ok := strings.CutPrefix(alias, "ss-")
	if !ok {
		return "", false
	}
	svc, _, ok := strings.Cut(rest, "-")
	if !ok || svc == "" {
		return "", false
	}
	return "ss-" + svc + "." + NamesDomain, true
}

// resolve turns upstream aliases (ss-...:port) into the addresses of the
// copies answering to them. With Names, they become the app's stable name
// instead, and the table says which addresses each name answers. Fixed
// addresses are kept as they are.
func (p *Proxy) resolve(ctx context.Context, c proto.ProxyConfig) (proto.ProxyConfig, map[string][]string) {
	out := c
	table := map[string][]string{}
	out.Routes = make([]proto.Route, len(c.Routes))
	for i, r := range c.Routes {
		r.Upstreams = nil
		for _, u := range c.Routes[i].Upstreams {
			host, port, err := net.SplitHostPort(u)
			if err != nil || !strings.HasPrefix(host, "ss-") || p.Resolve == nil {
				r.Upstreams = append(r.Upstreams, u)
				continue
			}
			ips, _ := p.Resolve(ctx, host)
			if name, ok := stableName(host); ok && p.Names != nil {
				if len(ips) > 0 {
					table[name] = ips
					r.Upstreams = append(r.Upstreams, net.JoinHostPort(name, port))
				}
				continue
			}
			for _, ip := range ips {
				r.Upstreams = append(r.Upstreams, net.JoinHostPort(ip, port))
			}
		}
		out.Routes[i] = r
	}
	return out, table
}

// State reports whether the proxy answers, its version, and the certificate
// each route host is served with (by asking for it, as a browser would).
func (p *Proxy) State(ctx context.Context) (bool, string, []proto.CertState) {
	if !p.adminUp(ctx) {
		return false, "", nil
	}
	p.mu.Lock()
	hosts := slices.Clone(p.hosts)
	p.mu.Unlock()
	var certs []proto.CertState
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(p.ports().HTTPS))
	for _, h := range hosts {
		cs := proto.CertState{Host: h}
		if cert, err := servedCert(ctx, addr, h); err != nil {
			cs.LastError = p.whyNoCert(h, err, time.Now())
			p.rescue(ctx, h, time.Now())
		} else {
			p.CertSaid(h, "", "")
			cs.NotAfter = cert.NotAfter
			cs.Issuer = cmp.Or(strings.Join(cert.Issuer.Organization, ", "), cert.Issuer.CommonName)
		}
		certs = append(certs, cs)
	}
	// The www names have no line of their own: they are only got again.
	p.mu.Lock()
	www := slices.DeleteFunc(slices.Clone(p.www), func(h string) bool { w := p.noCert[h]; return !w.lost && !w.gaveUp })
	p.mu.Unlock()
	for _, h := range www {
		if _, err := servedCert(ctx, addr, h); err != nil {
			p.rescue(ctx, h, time.Now())
		} else {
			p.CertSaid(h, "", "")
		}
	}
	return true, CaddyVersion, certs
}

// servedCert returns the certificate the proxy serves for host, as a browser
// would see it. Verification stays on: when the certificate does not verify
// (not issued yet, expired, a private one), the handshake error carries the
// certificate that was presented, which is all this needs.
func servedCert(ctx context.Context, addr, host string) (*x509.Certificate, error) {
	d := &tls.Dialer{Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}
	dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := d.DialContext(dctx, "tcp", addr)
	if err != nil {
		var ve *tls.CertificateVerificationError
		if errors.As(err, &ve) && len(ve.UnverifiedCertificates) > 0 {
			return ve.UnverifiedCertificates[0], nil
		}
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	pc := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(pc) == 0 {
		return nil, errors.New("no certificate was served")
	}
	return pc[0], nil
}

// covered reports whether host is named by a certificate host (exactly, or
// by a one-label wildcard).
func covered(host string, certHosts []string) bool {
	for _, c := range certHosts {
		if c == host {
			return true
		}
		if rest, ok := strings.CutPrefix(c, "*."); ok {
			if _, after, ok := strings.Cut(host, "."); ok && after == rest {
				return true
			}
		}
	}
	return false
}

type obj = map[string]any

// redirect answers 308 (the method and body are kept), for plain HTTP to HTTPS
// on the same name.
func redirect(location string) obj {
	return obj{"handler": "static_response", "status_code": 308, "headers": obj{"Location": []string{location}}}
}

// notHere answers 404 to whatever no route before it took.
func notHere() obj {
	return obj{"handle": []any{obj{"handler": "static_response", "status_code": 404,
		"headers": obj{"Content-Type": []string{"text/plain; charset=utf-8"}}, "body": "Nothing is set up at this address."}}}
}

// moved answers 301 to the same path and query on host: an address that is
// not the app's main one (#1089, #1161). host is checked by redirectHost.
func moved(host string) obj {
	return obj{"handler": "static_response", "status_code": 301, "headers": obj{"Location": []string{"https://" + host + "{http.request.uri}"}}}
}

// onlyPaths limits a redirecting route to origin-form request targets
// (/...). {http.request.uri} is the target as sent, so an opaque one such as
// "http:@evil.com" would otherwise end up after the host in the Location and
// change where it points (security review of #1164).
var onlyPaths = []string{"/*"}

// redirectHostRE is a plain DNS name: letters, digits, hyphens and dots.
var redirectHostRE = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// redirectHost refuses a redirect target that is anything but a host name,
// so nothing (a path, a port, a user, a placeholder) can change where the
// Location sends a visitor.
func redirectHost(h string) error {
	if len(h) > 253 || !redirectHostRE.MatchString(h) {
		return fmt.Errorf("a route redirects to %q, which is not a host name", h)
	}
	return nil
}

// basicAuth asks for the route's password first, when it has one.
func basicAuth(r proto.Route) []any {
	if r.BasicAuth == nil {
		return nil
	}
	return []any{obj{"handler": "authentication", "providers": obj{"http_basic": obj{
		"accounts": []any{obj{"username": r.BasicAuth.Username, "password": r.BasicAuth.PasswordHash}},
		"hash":     obj{"algorithm": "bcrypt"},
	}}}}
}

// DefaultMaxBody is the upload limit of a route that sets none.
const DefaultMaxBody = 100 << 20

// securityHeaders are set on every app's answers, each only when the app
// sent none of its own, so nothing it relies on changes (the app standard,
// docs/superpowers/specs/2026-11-22-app-standard-design.md).
var securityHeaders = [][2]string{
	{"Referrer-Policy", "strict-origin-when-cross-origin"},
	{"Strict-Transport-Security", "max-age=31536000"},
	{"X-Content-Type-Options", "nosniff"},
	{"X-Frame-Options", "SAMEORIGIN"},
}

// standard is what the proxy does for every app, so no app brings its own
// proxy for it: the upload limit and the security headers. Compression
// follows it in the route.
func standard(r proto.Route) []any {
	limit := r.MaxBodyBytes
	if limit <= 0 {
		limit = DefaultMaxBody
	}
	out := []any{obj{"handler": "request_body", "max_size": limit}}
	for _, h := range securityHeaders {
		out = append(out, obj{"handler": "headers", "response": obj{
			"set": obj{h[0]: []string{h[1]}}, "deferred": true,
			"require": obj{"headers": obj{h[0]: nil}},
		}})
	}
	return out
}

// buildCaddyConfig turns proxy routes (with upstreams already resolved to
// addresses) into Caddy's JSON configuration: an HTTPS server with every
// route, and an HTTP server that redirects to HTTPS or serves the same
// routes when HTTPS is not forced and no password is asked.
func buildCaddyConfig(c proto.ProxyConfig, ports Ports) ([]byte, error) {
	routes := slices.Clone(c.Routes)
	// Longer path prefixes first, so /api wins over / on the same host.
	slices.SortStableFunc(routes, func(a, b proto.Route) int { return len(b.PathPrefix) - len(a.PathPrefix) })

	var certHosts []string
	for _, b := range c.Certs {
		certHosts = append(certHosts, b.Hosts...)
	}
	skip := slices.Clone(certHosts)
	httpsRoutes, httpRoutes := []any{}, []any{}
	for _, r := range routes {
		if len(r.Hosts) == 0 {
			return nil, errors.New("a route has no host names")
		}
		if r.Forward != nil {
			// The server an app moved from: every request goes on to the
			// one it moved to, with nothing answered here (#546).
			fw, fwHTTP, err := forwardRoutes(r)
			if err != nil {
				return nil, err
			}
			httpsRoutes, httpRoutes = append(httpsRoutes, fw), append(httpRoutes, fwHTTP)
			continue
		}
		match := obj{"host": r.Hosts}
		if r.PathPrefix != "" {
			p := "/" + strings.Trim(r.PathPrefix, "/")
			match["path"] = []string{p, p + "/*"}
		} else if r.RedirectTo != "" {
			match["path"] = onlyPaths
		}
		var handle []any
		if r.NoIndex {
			// Set first, not deferred, so it is on the response before the
			// password check or the app answers: search engines keep out of a
			// pull request's preview (#1306).
			handle = append(handle, obj{"handler": "headers", "response": obj{"set": obj{"X-Robots-Tag": []string{"noindex"}}}})
		}
		switch {
		case r.RedirectTo != "":
			// Not the main address: only the redirect, never the app, so a
			// password or an upload limit has nothing to guard here.
			if err := redirectHost(r.RedirectTo); err != nil {
				return nil, err
			}
			handle = append(handle, moved(r.RedirectTo))
		case len(r.Upstreams) == 0:
			handle = append(handle, basicAuth(r)...)
			handle = append(handle, obj{"handler": "static_response", "status_code": 503, "headers": obj{"Content-Type": []string{"text/plain; charset=utf-8"}, "Retry-After": []string{"600"}}, "body": "This site is not running right now."})
		default:
			handle = append(handle, basicAuth(r)...)
			handle = append(handle, standard(r)...)
			handle = append(handle,
				obj{"handler": "encode", "encodings": obj{"zstd": obj{}, "gzip": obj{}}, "prefer": []string{"zstd", "gzip"}},
				reverseProxy(r.Upstreams, ports))
		}
		app := obj{"match": []any{match}, "handle": handle, "terminal": true}

		var wwwRoutes []any
		var wwwHosts []string
		if r.WWWRedirect {
			for _, h := range r.Hosts {
				if strings.HasPrefix(h, "www.") || strings.HasPrefix(h, "*.") {
					continue
				}
				wwwHosts = append(wwwHosts, "www."+h)
				wwwRoutes = append(wwwRoutes, obj{"match": []any{obj{"host": []string{"www." + h}, "path": onlyPaths}}, "handle": []any{moved(h)}, "terminal": true})
			}
		}
		httpsRoutes = append(append(httpsRoutes, wwwRoutes...), app)
		// A route that asks for a password is never served over plain
		// HTTP, whatever the control server said: the password would cross
		// the network unencrypted (#1185).
		if r.ForceHTTPS || r.BasicAuth != nil {
			// Only its own path: another part may serve the rest of the host
			// over plain HTTP (#2062). Its www twin redirects every path.
			toHTTPS := []any{redirect("https://{http.request.host}{http.request.uri}")}
			if p, ok := match["path"].([]string); ok && r.PathPrefix != "" {
				httpRoutes = append(httpRoutes, obj{"match": []any{obj{"host": slices.Clone(r.Hosts), "path": p}}, "handle": toHTTPS, "terminal": true})
				if len(wwwHosts) > 0 {
					httpRoutes = append(httpRoutes, obj{"match": []any{obj{"host": wwwHosts, "path": onlyPaths}}, "handle": toHTTPS, "terminal": true})
				}
			} else {
				httpRoutes = append(httpRoutes, obj{"match": []any{obj{"host": append(slices.Clone(r.Hosts), wwwHosts...), "path": onlyPaths}}, "handle": toHTTPS, "terminal": true})
			}
		} else {
			httpRoutes = append(append(httpRoutes, wwwRoutes...), app)
		}
		for _, h := range append(slices.Clone(r.Hosts), wwwHosts...) {
			if covered(h, certHosts) {
				skip = append(skip, h)
			}
		}
	}
	// On the control server's machine, the dashboard's own addresses go to it, always over HTTPS.
	if c.DashboardUpstream != "" && len(c.DashboardHosts) > 0 {
		dash := obj{"match": []any{obj{"host": c.DashboardHosts}}, "handle": []any{obj{"handler": "reverse_proxy", "upstreams": []any{obj{"dial": c.DashboardUpstream}}}}, "terminal": true}
		httpsRoutes = append([]any{dash}, httpsRoutes...)
		httpRoutes = append([]any{obj{"match": []any{obj{"host": c.DashboardHosts, "path": onlyPaths}}, "handle": []any{redirect("https://{http.request.host}{http.request.uri}")}, "terminal": true}}, httpRoutes...)
	}
	// What no route takes is not a site: without a last word Caddy answers 200
	// with nothing in it (#2249).
	httpsRoutes, httpRoutes = append(httpsRoutes, notHere()), append(httpRoutes, notHere())
	slices.Sort(skip)
	skip = slices.Compact(skip)

	auto := obj{"disable_redirects": true}
	if len(skip) > 0 {
		auto["skip_certificates"] = skip
	}
	// Caddy turns HTTPS off only for servers on its http_port, so both ports are stated.
	// Per-host metrics let the helper report each site's requests (sitemetrics.go).
	apps := obj{"http": obj{"http_port": ports.HTTP, "https_port": ports.HTTPS, "metrics": obj{"per_host": true}, "servers": obj{
		"https": obj{"listen": []string{":" + strconv.Itoa(ports.HTTPS)}, "automatic_https": auto, "routes": httpsRoutes},
		"http":  obj{"listen": []string{":" + strconv.Itoa(ports.HTTP)}, "routes": httpRoutes},
	}}}
	if len(c.Certs) > 0 {
		var pems []any
		for _, b := range c.Certs {
			pems = append(pems, obj{"certificate": string(b.CertPEM), "key": string(b.KeyPEM)})
		}
		apps["tls"] = obj{"certificates": obj{"load_pem": pems}}
	}
	return json.Marshal(obj{"admin": obj{"listen": adminListen(ports)}, "apps": apps})
}

// forwardRoutes are a forwarded route's HTTPS and HTTP routes: HTTPS goes
// on over TLS checked against Stackstead's own authority for the other
// server's name, and plain HTTP goes on as it is (certificate challenges
// for the host reach the other server). The visitor's Host is kept, so the
// other server routes it as its own.
func forwardRoutes(r proto.Route) (https, http obj, err error) {
	f := r.Forward
	if f.HTTPS == "" || f.HTTP == "" || f.ServerName == "" {
		return nil, nil, errors.New("a forwarded route needs both addresses and the server's name")
	}
	var roots []string
	rest := []byte(f.CAPEM)
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			break
		}
		if b.Type == "CERTIFICATE" {
			roots = append(roots, base64.StdEncoding.EncodeToString(b.Bytes))
		}
	}
	if len(roots) == 0 {
		return nil, nil, errors.New("a forwarded route needs the certificate authority to check the other server against")
	}
	hosts := slices.Clone(r.Hosts)
	if r.WWWRedirect {
		for _, h := range r.Hosts {
			if !strings.HasPrefix(h, "www.") && !strings.HasPrefix(h, "*.") {
				hosts = append(hosts, "www."+h)
			}
		}
	}
	match := []any{obj{"host": hosts}}
	https = obj{"match": match, "terminal": true, "handle": []any{obj{"handler": "reverse_proxy",
		"upstreams": []any{obj{"dial": f.HTTPS}},
		// Caddy sends an HTTPS upstream its own address as Host: the
		// visitor's goes on instead, so the other server routes it.
		"headers": obj{"request": obj{"set": obj{"Host": []string{"{http.request.host}"}}}},
		"transport": obj{"protocol": "http", "tls": obj{"server_name": f.ServerName,
			"ca": obj{"provider": "inline", "trusted_ca_certs": roots}}}}}}
	http = obj{"match": match, "terminal": true, "handle": []any{obj{"handler": "reverse_proxy",
		"upstreams": []any{obj{"dial": f.HTTP}}}}}
	return https, http, nil
}

// reverseProxy sends requests to upstreams. App names (ss-....stackstead.internal)
// are looked up at the helper every NamesRefresh, so the configuration stays
// the same when the app's copies change; fixed addresses are dialled as they are.
func reverseProxy(upstreams []string, ports Ports) obj {
	var sources []any
	for _, u := range upstreams {
		host, port, err := net.SplitHostPort(u)
		if err != nil || !strings.HasSuffix(host, "."+NamesDomain) {
			continue
		}
		sources = append(sources, obj{"source": "a", "name": host, "port": port, "refresh": NamesRefresh,
			"resolver": obj{"addresses": []string{cmp.Or(ports.Names, NamesAddr)}}, "versions": obj{"ipv4": true}})
	}
	if len(sources) == len(upstreams) && len(sources) > 0 {
		if len(sources) == 1 {
			return obj{"handler": "reverse_proxy", "dynamic_upstreams": sources[0]}
		}
		return obj{"handler": "reverse_proxy", "dynamic_upstreams": obj{"source": "multi", "sources": sources}}
	}
	ups := make([]any, 0, len(upstreams))
	for _, u := range upstreams {
		ups = append(ups, obj{"dial": u})
	}
	return obj{"handler": "reverse_proxy", "upstreams": ups}
}

// needsProxy reports whether a server needs the proxy at all: for an app
// route, or for the dashboard on the control server's own machine.
func needsProxy(c proto.ProxyConfig) bool {
	return len(c.Routes) > 0 || c.DashboardUpstream != "" && len(c.DashboardHosts) > 0
}
