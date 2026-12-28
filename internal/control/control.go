// Package control manages the dashboard's own address. A fresh install uses an
// IP-based sslip.io address; later the owner can switch to their own domain.
// The switch is checked first (DNS must point here, a certificate must be
// issued), and older addresses keep working by redirecting to the new one.
package control

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"

	"github.com/jackc/pgx/v5"
)

// Address is the live dashboard address, read by everything that builds links.
type Address struct {
	mu    sync.RWMutex
	hosts []string
	base  url.URL // scheme and port from the configured public URL

	// The helper address (issue 882) follows the dashboard's primary address,
	// on the helper port, unless the person fixed it in the environment.
	helperPort  string // the helper port, as in the configured helper address
	helperFixed string // the helper address set by hand; it never moves

	// next numbers each address change under the instance row's lock, so
	// the numbers follow the commit order; applied is the newest set in
	// memory. Two changes at once never leave the older in place (#47).
	next    atomic.Uint64
	applied uint64 // under mu
}

// Load reads the stored addresses, seeding them from configured (the
// STACKSTEAD_PUBLIC_URL) on the first start. Later starts keep what is stored.
func Load(ctx context.Context, q db.Querier, configured string) (*Address, error) {
	u, err := url.Parse(configured)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("the public address %q is not valid", configured)
	}
	var hosts []string
	if err := q.QueryRow(ctx, `select public_hosts from instance where id = 1`).Scan(&hosts); err != nil {
		return nil, err
	}
	if len(hosts) == 0 {
		hosts = []string{strings.ToLower(u.Hostname())}
		if _, err := q.Exec(ctx, `update instance set public_hosts = $1 where id = 1`, hosts); err != nil {
			return nil, err
		}
	}
	return &Address{hosts: hosts, base: url.URL{Scheme: u.Scheme, Host: u.Host}}, nil
}

// SetHelper tells the address which helper port to use, from the configured
// helper address (STACKSTEAD_HELPER_PUBLIC_URL, or the one derived from the
// public URL). With fixed set, that address was chosen by hand: it is kept as
// it is and never follows the dashboard to a new domain. Otherwise helpers
// are sent to the primary dashboard address on the same port, so they move
// with it.
func (a *Address) SetHelper(configured string, fixed bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.helperPort, a.helperFixed = "", ""
	if u, err := url.Parse(configured); err == nil && u.Hostname() != "" {
		a.helperPort = u.Port()
		if fixed {
			a.helperFixed = strings.TrimRight(configured, "/")
		}
	}
}

// helperURLFor is the helper address on host, or "" before SetHelper.
func (a *Address) helperURLFor(host string) string {
	if a.helperPort == "" {
		return ""
	}
	return "https://" + net.JoinHostPort(host, a.helperPort)
}

// HelperURL is the address helpers dial to reach the control server, such as
// https://panel.example.com:7443. It is "" until SetHelper has been called.
func (a *Address) HelperURL() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.helperFixed != "" {
		return a.helperFixed
	}
	return a.helperURLFor(a.hosts[0])
}

// HelperURLOn is the helper address on host, when host is one of this
// installation's own addresses; otherwise "" (also when the helper address
// was fixed by hand). An update is sent to each helper through the address it
// is already connected on, so one that never moved is not sent somewhere new.
func (a *Address) HelperURLOn(host string) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.helperFixed != "" {
		return ""
	}
	host = strings.ToLower(host)
	for _, h := range a.hosts {
		if h == host {
			return a.helperURLFor(h)
		}
	}
	return ""
}

// HelperOlderURLs are the helper addresses of the older dashboard addresses.
// Helpers that joined through them still connect, because the helper port's
// certificate keeps covering every address. Empty when the address is fixed.
func (a *Address) HelperOlderURLs() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.helperFixed != "" {
		return nil
	}
	out := []string{}
	for _, h := range a.hosts[1:] {
		if u := a.helperURLFor(h); u != "" {
			out = append(out, u)
		}
	}
	return out
}

// HelperLastResortURLs are what helpers keep as last resorts: the older
// helper addresses, then the IPs its IP-based addresses are made of (#965),
// so a helper whose names all fail (the owner's domain, and sslip.io's DNS)
// still reaches the control server, whose certificate covers those IPs.
// Empty when the address is fixed.
func (a *Address) HelperLastResortURLs() []string {
	out := a.HelperOlderURLs()
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.helperFixed != "" {
		return out
	}
	for _, ip := range a.ips() {
		if u := a.helperURLFor(ip); u != "" && !slices.Contains(out, u) && u != a.helperURLFor(a.hosts[0]) {
			out = append(out, u)
		}
	}
	return out
}

// ips are the IP addresses among the dashboard's addresses, or that its
// IP-based names (sslip.io, nip.io) are made of: the address the installer
// found the control server at, so the one helpers reached when they joined,
// whatever other addresses the machine has. A name that does not spell an
// IP gives none.
func (a *Address) ips() []string {
	var out []string
	for _, h := range a.hosts {
		ip := IPOfHost(h)
		// An address no other machine reaches this one at is no last
		// resort. A private one stays, for a server reached on its LAN; one
		// behind NAT is a useless but harmless entry.
		if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
			continue
		}
		if !slices.Contains(out, ip.String()) && !slices.Contains(a.hosts, ip.String()) {
			out = append(out, ip.String())
		}
	}
	return out
}

// IPOfHost is the IP an address is, or spells as an sslip.io or nip.io name
// (49-12-188-31.sslip.io, 49.12.188.31.sslip.io, panel-49-12-188-31.nip.io,
// 2a01-4f8-c17-b8f--2.sslip.io), or nil.
func IPOfHost(host string) net.IP {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if ip := net.ParseIP(host); ip != nil {
		return ip
	}
	var name string
	for _, suffix := range []string{".sslip.io", ".nip.io"} {
		if strings.HasSuffix(host, suffix) {
			name = strings.TrimSuffix(host, suffix)
		}
	}
	if name == "" {
		return nil
	}
	// The dotted form: the last four labels.
	if labels := strings.Split(name, "."); len(labels) >= 4 {
		if ip := net.ParseIP(strings.Join(labels[len(labels)-4:], ".")).To4(); ip != nil {
			return ip
		}
	}
	last := name[strings.LastIndex(name, ".")+1:]
	// The dashed form, after any prefix: its last four parts.
	if parts := strings.Split(last, "-"); len(parts) >= 4 {
		if ip := net.ParseIP(strings.Join(parts[len(parts)-4:], ".")).To4(); ip != nil {
			return ip
		}
	}
	// IPv6, dashes for colons.
	if ip := net.ParseIP(strings.ReplaceAll(last, "-", ":")); ip != nil && ip.To4() == nil {
		return ip
	}
	return nil
}

// HelperHosts are the names the helper port's certificate must cover: the
// host of the current helper address, then every dashboard address, so a
// helper keeps connecting through whichever address it saved.
func (a *Address) HelperHosts() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	var out []string
	seen := map[string]bool{}
	add := func(h string) {
		if h != "" && !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	if a.helperFixed != "" {
		if u, err := url.Parse(a.helperFixed); err == nil {
			add(strings.ToLower(u.Hostname()))
		}
	}
	for _, h := range a.hosts {
		add(h)
	}
	// And the IPs, which are last resorts for helpers (#965).
	if a.helperFixed == "" {
		for _, ip := range a.ips() {
			add(ip)
		}
	}
	return out
}

// Hosts returns every address, the primary first.
func (a *Address) Hosts() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]string(nil), a.hosts...)
}

// Primary is the address people should use.
func (a *Address) Primary() string { return a.Hosts()[0] }

// PublicURL is the dashboard's base URL on the primary address, for links.
func (a *Address) PublicURL() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.urlFor(a.hosts[0])
}

// urlFor is the base URL with host in place of the configured one.
func (a *Address) urlFor(host string) string {
	u := a.base
	if port := u.Port(); port != "" {
		u.Host = net.JoinHostPort(host, port)
	} else {
		u.Host = host
	}
	return u.String()
}

// setAt sets hosts from the change numbered seq, unless a newer change
// was set already; it says whether it set them.
func (a *Address) setAt(seq uint64, hosts []string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if seq <= a.applied {
		return false
	}
	a.applied, a.hosts = seq, hosts
	return true
}

// Resolver looks up a name's addresses (net.DefaultResolver satisfies it).
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Deps are what control.set_address needs.
type Deps struct {
	Address  *Address
	Resolver Resolver
	// OurIPs returns this server's public addresses.
	OurIPs func(ctx context.Context) ([]net.IP, error)
	// Obtain gets an HTTPS certificate for a host before it becomes primary.
	Obtain func(ctx context.Context, host string) error
	// OnMoved runs once the new address is in place, so connected helpers
	// can be told the new helper address. It must not block.
	OnMoved func()
}

var hostRE = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// normalize accepts "Panel.Example.com", "https://panel.example.com/" and the like.
func normalize(in string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(in))
	if i := strings.Index(h, "://"); i >= 0 {
		h = h[i+3:]
	}
	h = strings.TrimSuffix(strings.TrimSuffix(h, "/"), ".")
	if strings.Contains(h, ":") {
		return "", actions.Invalid("Enter the address without a port, for example panel.example.com. The dashboard always uses the standard HTTPS port.")
	}
	if net.ParseIP(h) != nil || !hostRE.MatchString(h) {
		return "", actions.Invalid("Enter a domain name, for example panel.example.com.")
	}
	return h, nil
}

func ipList(ips []net.IP) string {
	s := make([]string, len(ips))
	for i, ip := range ips {
		s[i] = ip.String()
	}
	return strings.Join(s, ", ")
}

// nameShape is what a server may be called, the control server included.
var nameShape = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// registerRename registers control.rename (#2515): the control server's name
// in the dashboard. Its address, its machine's hostname and the helpers'
// connections do not use it.
func registerRename(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "control.rename", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Name string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			name := strings.ToLower(strings.TrimSpace(in.Name))
			if !nameShape.MatchString(name) {
				return actions.Result{}, actions.Invalid("Use lowercase letters, numbers and dashes, up to 31.")
			}
			var old string
			if err := tx.QueryRow(ctx, `select control_name from instance where id = 1 for update`).Scan(&old); err != nil {
				return actions.Result{}, err
			}
			if old == name {
				return actions.Result{}, actions.Invalid("It is already called " + name + ".")
			}
			if _, err := tx.Exec(ctx, `update instance set control_name = $1 where id = 1`, name); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"name": name},
				Activity: activity.Entry{Summary: "Renamed the control server from " + old + " to " + name + ".", TargetKind: "control", TargetID: name}}, nil
		},
	})
}

// RegisterActions registers control.rename and control.set_address.
//
// The checks that wait on the outside world (DNS, and the certificate,
// up to 90 seconds) run in Before, outside the transaction; Run then
// locks the instance row and builds the hosts from what it holds, so two
// changes at once never lose one's host (#47).
func RegisterActions(reg *actions.Registry, d Deps) {
	registerRename(reg)
	hostOf := func(c actions.Call) (string, error) {
		var in struct{ Host string }
		if err := c.Decode(&in); err != nil {
			return "", err
		}
		return normalize(in.Host)
	}
	reg.Register(actions.Definition{
		Name: "control.set_address", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Before: func(ctx context.Context, c actions.Call) (func(), error) {
			host, err := hostOf(c)
			if err != nil {
				return nil, err
			}
			if host == d.Address.Primary() {
				return nil, actions.Invalid("The dashboard already uses " + host + ".")
			}
			ours, err := d.OurIPs(ctx)
			if err != nil || len(ours) == 0 {
				return nil, fmt.Errorf("could not tell this server's public address: %w", err)
			}
			found, err := d.Resolver.LookupIPAddr(ctx, host)
			var dnsErr *net.DNSError
			if errors.As(err, &dnsErr) && dnsErr.IsNotFound || err == nil && len(found) == 0 {
				return nil, actions.Invalid(fmt.Sprintf(
					"%s has no address yet. Add an A record for %s pointing to %s at your DNS provider, then try again. New records can take a few minutes to appear.",
					host, host, ipList(ours)))
			}
			if err != nil {
				return nil, actions.Invalid(fmt.Sprintf("Could not look up %s (%v). Try again in a minute.", host, err))
			}
			var theirs []net.IP
			match := false
			for _, a := range found {
				theirs = append(theirs, a.IP)
				for _, o := range ours {
					if a.IP.Equal(o) {
						match = true
					}
				}
			}
			if !match {
				return nil, actions.Invalid(fmt.Sprintf(
					"%s points to %s, not this server (%s). Add an A record for %s pointing to %s, then try again.",
					host, ipList(theirs), ipList(ours), host, ipList(ours)))
			}
			if err := d.Obtain(ctx, host); err != nil {
				return nil, actions.Invalid(err.Error())
			}
			return func() {}, nil
		},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			host, err := hostOf(c)
			if err != nil {
				return actions.Result{}, err
			}
			// What the database holds, under its lock: another change may
			// have committed since this one's checks began.
			var cur []string
			if err := tx.QueryRow(ctx, `select public_hosts from instance where id = 1 for update`).Scan(&cur); err != nil {
				return actions.Result{}, err
			}
			// Numbered under the row lock, so in commit order (#47).
			seq := d.Address.next.Add(1)
			old := d.Address.Primary()
			if len(cur) > 0 {
				old = cur[0]
			}
			if host == old {
				return actions.Result{}, actions.Invalid("The dashboard already uses " + host + ".")
			}
			hosts := []string{host}
			for _, h := range cur {
				if h != host {
					hosts = append(hosts, h)
				}
			}
			if len(cur) == 0 {
				// Nothing saved yet: the address it runs on now stays too.
				for _, h := range d.Address.Hosts() {
					if h != host {
						hosts = append(hosts, h)
					}
				}
			}
			if _, err := tx.Exec(ctx, `update instance set public_hosts = $1 where id = 1`, hosts); err != nil {
				return actions.Result{}, err
			}
			publicURL := d.Address.urlFor(host)
			return actions.Result{
				Output: map[string]any{"primary": host, "hosts": hosts, "publicUrl": publicURL},
				Activity: activity.Entry{
					Summary:    "Changed the dashboard address from " + old + " to " + host + ". The old address keeps working and redirects to the new one.",
					TargetKind: "control", TargetID: host,
				},
				AfterCommit: func() {
					if !d.Address.setAt(seq, hosts) {
						return // a newer change is in place already
					}
					if d.OnMoved != nil {
						d.OnMoved()
					}
				},
			}, nil
		},
	})
}

// AfterRebuild fits a control server rebuilt from its own backup (#782) to
// the server it now runs on: the dashboard's address becomes the configured
// one (STACKSTEAD_PUBLIC_URL), never the lost server's, which browsers and
// helpers would otherwise be sent back to; and Stackstead's own backup is
// turned off until someone turns it on again, so a rebuild that is only a
// rehearsal never writes into the live installation's backup history. It
// returns the address the lost server had.
func AfterRebuild(ctx context.Context, q db.Querier, configured string) (old string, err error) {
	u, err := url.Parse(configured)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("the public address %q is not valid", configured)
	}
	var hosts []string
	if err := q.QueryRow(ctx, `select public_hosts from instance where id = 1`).Scan(&hosts); err != nil {
		return "", err
	}
	if len(hosts) > 0 {
		old = hosts[0]
	}
	if _, err := q.Exec(ctx, `update instance set public_hosts = $1 where id = 1`, []string{strings.ToLower(u.Hostname())}); err != nil {
		return old, err
	}
	if _, err := q.Exec(ctx, `update instance_backup set enabled = false where id = 1`); err != nil {
		return old, err
	}
	return old, nil
}
