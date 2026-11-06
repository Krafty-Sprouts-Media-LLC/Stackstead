// Package domains gives services their web addresses: a temporary address
// at once (from the server's IP, through sslip.io), and the owner's own
// domains, with a DNS check that recognises Cloudflare's proxy and says what
// to fix. Certificates come from the web proxy on the server.
package domains

import (
	"bufio"
	"context"
	_ "embed"
	"net"
	"net/netip"
	"slices"
	"strings"
)

// DNS states.
const (
	PointsHere        = "points-here"
	ProxiedCloudflare = "proxied-cloudflare"
	Elsewhere         = "elsewhere"
	Missing           = "missing"
)

// Resolver looks up a host's addresses (net.DefaultResolver).
type Resolver interface {
	LookupHost(ctx context.Context, host string) ([]string, error)
}

// Result is what a DNS check found, and what to do about it.
type Result struct {
	State   string   `json:"state"`
	Records []string `json:"records"`
	Fix     string   `json:"fix,omitempty"`
}

// Cloudflare's published ranges (cloudflare.com/ips-v4 and ips-v6).
var (
	//go:embed cloudflare-ips-v4.txt
	cfV4 string
	//go:embed cloudflare-ips-v6.txt
	cfV6     string
	cfRanges = parseRanges(cfV4 + "\n" + cfV6)
)

func parseRanges(s string) []netip.Prefix {
	var out []netip.Prefix
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		if p, err := netip.ParsePrefix(strings.TrimSpace(sc.Text())); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// IsCloudflare reports whether ip belongs to Cloudflare's proxy.
func IsCloudflare(ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	a = a.Unmap()
	for _, p := range cfRanges {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// TemporaryHost is a service's temporary address: <service>-<environment>
// (the environment left out for production) on the server's IP through
// sslip.io, for example booking-api.203-0-113-7.sslip.io.
func TemporaryHost(service, env string, ip net.IP) string {
	if ip == nil {
		return ""
	}
	label := service
	if env != "production" {
		label += "-" + env
	}
	dashed := strings.ReplaceAll(ip.String(), ".", "-")
	if ip.To4() == nil {
		dashed = strings.ReplaceAll(ip.String(), ":", "-")
	}
	return label + "." + dashed + ".sslip.io"
}

// Check looks host up and says whether it reaches this server.
func Check(ctx context.Context, r Resolver, host string, ours []net.IP) Result {
	addrs, err := r.LookupHost(ctx, host)
	want := ""
	if len(ours) > 0 {
		want = ours[0].String()
	}
	if err != nil || len(addrs) == 0 {
		return Result{State: Missing, Fix: "Add an A record for " + host + " pointing to " + want + "."}
	}
	res := Result{Records: addrs}
	here, cf := 0, 0
	for _, a := range addrs {
		ip := net.ParseIP(a)
		switch {
		case slices.ContainsFunc(ours, func(o net.IP) bool { return o.Equal(ip) }):
			here++
		case IsCloudflare(ip):
			cf++
		}
	}
	switch {
	case here == len(addrs):
		res.State = PointsHere
	case cf == len(addrs):
		res.State = ProxiedCloudflare
		res.Fix = "Proxied through Cloudflare. If HTTPS fails, set Cloudflare's SSL/TLS mode to Full (strict), and make sure the record behind the proxy points to " + want + "."
	default:
		res.State = Elsewhere
		res.Fix = host + " points to " + strings.Join(addrs, ", ") + ", not this server. Change its A record to " + want + "."
	}
	return res
}
