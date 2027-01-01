// Package reach checks, from the control server, that visitors can reach each
// server on ports 80 and 443 (issue 455). On ss1 (2026-11-23) an app showed
// Running while nothing from outside answered on either port; nobody was
// told. Every few minutes, and right after a helper connects, the control
// server opens a TCP connection to the server's public address on 80 and
// 443, and on 80 sends an HTTP request the web proxy answers. When visitors
// cannot get through, the server's page, its apps and an alert say so, with
// the likely cause: the provider's firewall, the server's own firewall
// (what its helper found, issue 456), or Stackstead's web proxy not running.
package reach

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Timings.
const (
	// Every is how often each server is checked.
	Every = 5 * time.Minute
	// RecheckAfter is the wait before a failed check is tried once more:
	// only two failures in a row count, so a blip says nothing.
	RecheckAfter = 30 * time.Second
	// DialTimeout bounds each connection and request.
	DialTimeout = 5 * time.Second
)

// Path is what the HTTP request asks for on port 80. The web proxy answers
// every path on port 80 (a redirect to https for a known address, an empty
// page otherwise), so any HTTP answer means a visitor got through.
const Path = "/.well-known/stackstead/reach"

// What one port looked like from outside.
const (
	Open    = "open"    // it answered
	Refused = "refused" // the server said no one listens: visitors get through, nothing serves them
	Blocked = "blocked" // nothing came back: a firewall drops it
)

// Causes, most likely first as the alert says them.
const (
	CauseProxy            = "proxy"             // Stackstead's web proxy is not running
	CauseServerFirewall   = "server-firewall"   // the server's own firewall closes the ports
	CauseProviderFirewall = "provider-firewall" // the provider's firewall drops them
)

// Ports is how ports 80 and 443 looked in one check.
type Ports struct {
	HTTP  string `json:"http"`
	HTTPS string `json:"https"`
}

// Result is a server's last check, stored on the server (servers.reach) and
// shown on its page.
type Result struct {
	CheckedAt time.Time `json:"checkedAt"`
	Ports
	// Reached means a visitor gets through to the server: both ports
	// answer, or, on a server that serves no app yet, nothing drops them.
	Reached bool `json:"reached"`
	// Serves means the server runs an app with an address, so visitors
	// are affected when they cannot reach it.
	Serves bool `json:"serves"`
	// Cause is the most likely reason when not Reached.
	Cause string `json:"cause,omitempty"`
	// ViaProxy means the server did not answer the control server
	// directly, but visitors reach it through Cloudflare (#563).
	ViaProxy bool `json:"viaProxy,omitempty"`
}

// Probe looks at ports 80 and 443 of addr from here.
type Probe func(ctx context.Context, addr netip.Addr) Ports

// Checker checks servers and raises and clears their alert.
type Checker struct {
	Pool   *pgxpool.Pool
	Alerts *alerts.Engine
	// Gate shuts the check while the control server is cut off: from
	// there every server would look unreachable.
	Gate *alerts.Gate
	// Actual is what a server's helper last reported (its proxy's state).
	Actual func(server uuid.UUID) (proto.Actual, bool)
	// Probe defaults to TCP and HTTP from this machine.
	Probe Probe
	Now   func() time.Time
	// Recheck is the wait before a failed check is tried again (RecheckAfter when zero).
	Recheck time.Duration
	// AllowPrivate checks private and local addresses too (tests). A
	// helper that reaches the control server over a private network has
	// no public address Stackstead knows, so it is not checked.
	AllowPrivate bool
	Logf         func(string, ...any)
	// HasIPv6 reports whether this control server can reach IPv6 addresses
	// at all; nil asks the system. Without it an IPv6-only server is not
	// checked: every port would look blocked from here (#563).
	HasIPv6 func() bool
	// ViaProxy reports whether visitors reach one of hosts through the CDN
	// in front of the server (Cloudflare); nil asks over HTTPS. A server
	// limited to Cloudflare on purpose does not answer this machine
	// directly, and that is no outage (#563).
	ViaProxy func(ctx context.Context, hosts []string) bool
	// Resolver looks up the server's domains; nil is the system's.
	Resolver domains.Resolver

	once  sync.Once
	kicks chan uuid.UUID
}

func (c *Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Checker) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

func (c *Checker) init() { c.once.Do(func() { c.kicks = make(chan uuid.UUID, 64) }) }

// Kick asks for a check of one server soon: a helper just connected, maybe
// for the first time after joining.
func (c *Checker) Kick(server uuid.UUID) {
	c.init()
	select {
	case c.kicks <- server:
	default: // the next round checks it anyway
	}
}

// Run checks every server each Every, and a kicked one at once, until ctx ends.
func (c *Checker) Run(ctx context.Context) {
	c.init()
	t := time.NewTicker(Every)
	defer t.Stop()
	c.tick(ctx, uuid.Nil)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.tick(ctx, uuid.Nil)
		case id := <-c.kicks:
			// The helper's first report of what it runs follows its hello.
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
			c.tick(ctx, id)
		}
	}
}

func (c *Checker) tick(ctx context.Context, only uuid.UUID) {
	if err := c.CheckAll(ctx, only); err != nil && ctx.Err() == nil {
		c.logf("reach: %v", err)
	}
}

// target is one server to check.
type target struct {
	id, ws   uuid.UUID
	name, ip string
	serves   bool
	firewall *proto.Firewall
}

// CheckAll checks every connected server with a public address, or only
// the one given (uuid.Nil: all).
func (c *Checker) CheckAll(ctx context.Context, only uuid.UUID) error {
	rows, err := c.Pool.Query(ctx, `select v.id, v.workspace_id, v.name, v.public_ip, v.firewall,
			exists (select 1 from services s join environments e on e.id = s.environment_id
				where e.server_id = v.id and s.kind = 'app' and s.status = 'running'
				  and coalesce((s.live_settings ->> 'port')::int, 0) > 0
				  and coalesce(s.live_settings ->> 'schedule', '') = '')
		from servers v
		where v.removed_at is null and v.public_ip is not null and v.last_seen_at > $1 and ($2 = '00000000-0000-0000-0000-000000000000'::uuid or v.id = $2)`,
		c.now().Add(-10*time.Minute), only)
	if err != nil {
		return err
	}
	var list []target
	for rows.Next() {
		var t target
		var fw []byte
		if err := rows.Scan(&t.id, &t.ws, &t.name, &t.ip, &fw, &t.serves); err != nil {
			rows.Close()
			return err
		}
		if fw != nil {
			t.firewall = &proto.Firewall{}
			_ = json.Unmarshal(fw, t.firewall)
		}
		list = append(list, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, t := range list {
		if !c.Gate.Open(t.ws) {
			continue
		}
		addr, err := netip.ParseAddr(t.ip)
		if err != nil || !c.AllowPrivate && !public(addr) {
			continue
		}
		// From a control server without IPv6, an IPv6-only server only looks
		// blocked: say nothing rather than raise a false outage (#563).
		if addr.Unmap().Is6() && !c.hasIPv6() {
			continue
		}
		errs = append(errs, c.check(ctx, t, addr))
	}
	return errors.Join(errs...)
}

func (c *Checker) hasIPv6() bool {
	if c.HasIPv6 != nil {
		return c.HasIPv6()
	}
	// A UDP "connection" sends nothing: it only needs a route.
	conn, err := net.Dial("udp6", "[2001:4860:4860::8888]:53")
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// proxiedHosts are the server's own domains that resolve to Cloudflare.
func (c *Checker) proxiedHosts(ctx context.Context, server uuid.UUID) []string {
	rows, err := c.Pool.Query(ctx, `select d.host from domains d join services s on s.id = d.service_id
		join environments e on e.id = s.environment_id where e.server_id = $1 order by d.host limit 5`, server)
	if err != nil {
		return nil
	}
	var hosts []string
	for rows.Next() {
		var h string
		if rows.Scan(&h) == nil {
			hosts = append(hosts, h)
		}
	}
	rows.Close()
	var res domains.Resolver = net.DefaultResolver
	if c.Resolver != nil {
		res = c.Resolver
	}
	var out []string
	for _, h := range hosts {
		addrs, err := res.LookupHost(ctx, h)
		if err != nil || len(addrs) == 0 {
			continue
		}
		all := true
		for _, a := range addrs {
			if !domains.IsCloudflare(net.ParseIP(a)) {
				all = false
			}
		}
		if all {
			out = append(out, h)
		}
	}
	return out
}

// viaProxy asks hosts over HTTPS. Any answer but Cloudflare's own "the
// origin did not answer" errors (520 to 527) means visitors get through.
func (c *Checker) viaProxy(ctx context.Context, hosts []string) bool {
	if c.ViaProxy != nil {
		return c.ViaProxy(ctx, hosts)
	}
	client := &http.Client{Timeout: 2 * DialTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, h := range hosts {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://"+h+"/", nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Stackstead reach check")
		res, err := client.Do(req)
		if err != nil {
			continue
		}
		_ = res.Body.Close()
		if res.StatusCode < 520 || res.StatusCode > 527 {
			return true
		}
	}
	return false
}

// public reports whether addr is one visitors on the internet could use.
func public(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && notify.PublicIP(a.AsSlice())
}

// check looks at one server, twice when the first look fails, then stores
// the result and raises or clears its alert.
func (c *Checker) check(ctx context.Context, t target, addr netip.Addr) error {
	probe := c.Probe
	if probe == nil {
		probe = Dial
	}
	ports := probe(ctx, addr)
	if !judge(ports, t.serves) {
		wait := c.Recheck
		if wait == 0 {
			wait = RecheckAfter
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		ports = probe(ctx, addr)
	}
	r := Result{CheckedAt: c.now().UTC(), Ports: ports, Serves: t.serves, Reached: judge(ports, t.serves)}
	// Blocked here but behind Cloudflare: visitors are what matters, so
	// ask through Cloudflare whether they get through (#563).
	if !r.Reached && t.serves && (ports.HTTP == Blocked || ports.HTTPS == Blocked) {
		if hosts := c.proxiedHosts(ctx, t.id); len(hosts) > 0 && c.viaProxy(ctx, hosts) {
			r.Reached, r.ViaProxy = true, true
		}
	}
	if !r.Reached {
		r.Cause = c.cause(t, ports)
	}
	raw, _ := json.Marshal(r)
	if _, err := c.Pool.Exec(ctx, `update servers set reach = $2 where id = $1`, t.id, raw); err != nil {
		return err
	}
	if r.Reached {
		return c.Alerts.Clear(ctx, &t.ws, alerts.KindUnreachable, t.id)
	}
	return c.Alerts.Raise(ctx, Alert(t.ws, t.id, t.name, r, t.firewall))
}

// judge says whether visitors get through. A server that serves an app
// must answer on both ports. One that serves nothing yet has no web proxy
// running, so a refusal is expected; only a dropped port (a firewall that
// will stop its first app) counts.
func judge(p Ports, serves bool) bool {
	if serves {
		return p.HTTP == Open && p.HTTPS == Open
	}
	return p.HTTP != Blocked && p.HTTPS != Blocked
}

// cause is the most likely reason ports p are not reached. A refusal means
// packets get through and nothing listens: the web proxy. The proxy also
// counts when its helper says it does not answer. Otherwise a firewall
// drops them: the server's own when its helper found one that closes them,
// else the provider's.
func (c *Checker) cause(t target, p Ports) string {
	proxyDown := false
	if c.Actual != nil {
		if a, ok := c.Actual(t.id); ok && !a.ProxyOK {
			proxyDown = true
		}
	}
	switch {
	case t.serves && (p.HTTP == Refused || p.HTTPS == Refused || proxyDown):
		return CauseProxy
	case t.firewall != nil && t.firewall.Closed:
		return CauseServerFirewall
	}
	return CauseProviderFirewall
}

// Alert is the "does not answer from outside" alert for server name with result r.
// fw is what its helper found in its own firewall, when it looked.
func Alert(ws, server uuid.UUID, name string, r Result, fw *proto.Firewall) alerts.Alert {
	page := "/w/" + ws.String() + "/servers/" + server.String()
	ports := closedPorts(r.Ports)
	a := alerts.Alert{
		WorkspaceID: &ws, Kind: alerts.KindUnreachable, SubjectKind: "server", SubjectID: server, Name: name,
		Severity: alerts.Outage,
		Title:    name + " does not answer from outside on " + ports,
		What: "Stackstead's control server checked " + name + " from outside, twice, and could not get through on " + ports + ". " +
			"Visitors elsewhere usually see the same; if you limit " + name + " to a CDN or load balancer on purpose, route its domains through it and this clears.",
		Matters: "Its apps keep running, but nobody can open their addresses, and new https certificates cannot be issued.",
		Todo: "Check these in order. 1. Your provider's firewall: in your provider's control panel, allow incoming TCP 80 and 443 (and UDP 443) to " + name + ". " +
			"2. The server's own firewall: Stackstead opens ufw by itself when its helper starts; another firewall (firewalld, nftables) needs 80 and 443 allowed there. " +
			"3. Stackstead's web proxy: if it is not running, use Restart it on " + name + "'s page.",
		Detail: "Port 80: " + r.HTTP + ", port 443: " + r.HTTPS + " (refused: the server answered that nothing listens; blocked: nothing came back).",
		Link:   page,
	}
	if !r.Serves {
		// Nothing is down yet: it stops the first app that gets an address.
		a.Severity = alerts.Action
		a.Matters = "No app on it has an address yet, so nobody is affected now, but the first one will not be reachable and cannot get an https certificate."
	}
	switch r.Cause {
	case CauseProxy:
		a.Cause = &alerts.Cause{Strength: alerts.Known, Short: "web proxy not running",
			Text:   "Stackstead's web proxy is not running on " + name + ", so nothing answers visitors.",
			Todo:   "Restart the web proxy from " + name + "'s page. If it stops again, its Activity says why.",
			Action: &alerts.CauseAction{Label: "Restart it", Link: page}}
	case CauseServerFirewall:
		text := name + "'s own firewall closes ports 80 and 443."
		if fw != nil && fw.Detail != "" {
			text = name + "'s own firewall closes them: " + strings.TrimSuffix(fw.Detail, ".") + "."
		}
		a.Cause = &alerts.Cause{Strength: alerts.Likely, Short: "the server's firewall", Text: text,
			Todo: "Allow incoming TCP 80 and 443 (and UDP 443) in the server's firewall. Stackstead changes only ufw, so this one is yours to open; then check your provider's firewall too."}
	default:
		a.Cause = &alerts.Cause{Strength: alerts.Likely, Short: "the provider's firewall",
			Text: "Nothing came back from " + name + " on " + ports + ", which is what a firewall at your provider does. The server's own firewall looks open."}
	}
	return a
}

// closedPorts names the ports not reached: "ports 80 and 443", "port 443".
func closedPorts(p Ports) string {
	switch {
	case p.HTTP != Open && p.HTTPS == Open:
		return "port 80"
	case p.HTTP == Open && p.HTTPS != Open:
		return "port 443"
	}
	return "ports 80 and 443"
}

// Dial is the real Probe: a TCP connection to 443, and to 80 followed by an
// HTTP request the web proxy answers.
func Dial(ctx context.Context, addr netip.Addr) Ports {
	return DialPorts(ctx, addr, 80, 443)
}

// DialPorts is Dial on other ports (tests).
func DialPorts(ctx context.Context, addr netip.Addr, httpPort, httpsPort uint16) Ports {
	var p Ports
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		p.HTTP = httpAnswer(ctx, netip.AddrPortFrom(addr, httpPort))
	}()
	go func() {
		defer wg.Done()
		p.HTTPS = connect(ctx, netip.AddrPortFrom(addr, httpsPort))
	}()
	wg.Wait()
	return p
}

// connect opens a TCP connection and closes it.
func connect(ctx context.Context, ap netip.AddrPort) string {
	d := net.Dialer{Timeout: DialTimeout}
	conn, err := d.DialContext(ctx, "tcp", ap.String())
	if err != nil {
		return classify(err)
	}
	_ = conn.Close()
	return Open
}

// httpAnswer connects and asks for Path; any HTTP answer is Open. A port
// that accepts but never answers HTTP counts as blocked: visitors wait in
// vain there too.
func httpAnswer(ctx context.Context, ap netip.AddrPort) string {
	if s := connect(ctx, ap); s != Open {
		return s
	}
	client := &http.Client{Timeout: DialTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+ap.String()+Path, nil)
	if err != nil {
		return Blocked
	}
	req.Header.Set("User-Agent", "Stackstead reach check")
	res, err := client.Do(req)
	if err != nil {
		return classify(err)
	}
	_ = res.Body.Close()
	return Open
}

// classify turns a connection error into Refused or Blocked.
func classify(err error) string {
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) {
		return Refused
	}
	if errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return Blocked
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return Blocked
	}
	// Unreachable networks and hosts: nothing gets through either.
	return Blocked
}
