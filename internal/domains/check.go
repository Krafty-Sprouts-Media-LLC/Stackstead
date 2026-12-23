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

	"golang.org/x/net/publicsuffix"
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
	// Elsewhere are the records that are not this server's, against every
	// address it has (#858 second review).
	Elsewhere []string `json:"elsewhere,omitempty"`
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

// TemporaryHost is a service's temporary address: <service>-<copy> on the
// server's IP through sslip.io, for example booking-api.203-0-113-7.sslip.io.
// copy is "" for the copy marked production, which gets the bare name
// (#1351: the mark, not the copy's name, decides).
func TemporaryHost(service, slot string, ip net.IP) string {
	if ip == nil {
		return ""
	}
	label := service
	if slot != "" {
		label += "-" + slot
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
	if (err != nil || len(addrs) == 0) && want == "" {
		// Nothing to point a record at, so none is named (#2127).
		return Result{State: Missing, Records: []string{}, Fix: "No DNS record for " + host + " was found. This server's address is not known yet, so there is no record to add yet."}
	}
	if err != nil || len(addrs) == 0 {
		return Result{State: Missing, Records: []string{}, Fix: "Add " + article(recordType(want)) + " record for " + host + " pointing to " + want + "."}
	}
	res := Result{Records: addrs}
	here, cf := 0, 0
	var others []string
	for _, a := range addrs {
		ip := net.ParseIP(a)
		switch {
		case slices.ContainsFunc(ours, func(o net.IP) bool { return o.Equal(ip) }):
			here++
		case IsCloudflare(ip):
			cf++
		default:
			others = append(others, a)
		}
	}
	switch {
	case want == "" && cf < len(addrs):
		res.State, res.Elsewhere = Elsewhere, addrs
		res.Fix = host + " points to " + strings.Join(addrs, ", ") + ". This server's address is not known yet, so Stackstead cannot tell whether that is this server."
	case here == len(addrs):
		res.State = PointsHere
	case cf == len(addrs):
		res.State = ProxiedCloudflare
		if want == "" {
			want = "this server"
		}
		res.Fix = "Proxied through Cloudflare. If HTTPS fails, set Cloudflare's SSL/TLS mode to Full (strict), and make sure the record behind the proxy points to " + want + "."
	case here > 0:
		// Some records point here and some elsewhere (often an old AAAA
		// record): visitors who get the others do not reach this server.
		res.State, res.Elsewhere = Elsewhere, others
		res.Fix = host + " also points to " + strings.Join(others, ", ") + ". Visitors who get " + them(len(others)) + " do not reach this server: remove " +
			recordWords(others) + " or point " + them(len(others)) + " to this server (" + oursWords(ours) + ")."
	default:
		res.State, res.Elsewhere = Elsewhere, addrs
		res.Fix = host + " points to " + strings.Join(addrs, ", ") + ", not this server. If that is a CDN or load balancer in front of this server (CloudFront, Fastly, and the like), it is fine as long as it sends visitors on to " +
			want + ". Otherwise change its " + recordWords(addrs) + " to " + oursWords(ours) + "."
	}
	return res
}

// recordType is the DNS record that holds addr: A for IPv4, AAAA for IPv6.
func recordType(addr string) string {
	if ip := net.ParseIP(addr); ip != nil && ip.To4() == nil {
		return "AAAA"
	}
	return "A"
}

func article(rt string) string {
	if rt == "A" {
		return "an A"
	}
	return "an AAAA"
}

// recordWords names the records that hold addrs: "A record", "AAAA
// record", or "A and AAAA records".
func recordWords(addrs []string) string {
	var a, aaaa int
	for _, x := range addrs {
		if recordType(x) == "A" {
			a++
		} else {
			aaaa++
		}
	}
	switch {
	case a > 0 && aaaa > 0:
		return "A and AAAA records"
	case aaaa > 1:
		return "AAAA records"
	case aaaa == 1:
		return "AAAA record"
	case a > 1:
		return "A records"
	}
	return "A record"
}

// oursWords lists this server's addresses for the advice.
func oursWords(ours []net.IP) string {
	var s []string
	for _, o := range ours {
		s = append(s, o.String())
	}
	return strings.Join(s, " or ")
}

func them(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

// RecordToAdd is the DNS record a new domain host needs to reach the app
// (#858): an apex domain (one level under its public suffix: example.com,
// example.co.uk) takes an A or AAAA record to the server's address, since an
// apex cannot hold a CNAME; any other name a CNAME to the app's Stackstead
// address, which always exists and follows the server. Without one, wait
// says what it waits for: "server" while the server's address is not known,
// "stackstead" while the app's Stackstead address is not there yet.
func RecordToAdd(host, stackstead string, ip net.IP) (typ, value, wait string) {
	if ip == nil {
		return "", "", "server"
	}
	if apex(host) {
		return recordType(ip.String()), ip.String(), ""
	}
	if stackstead == "" {
		return "", "", "stackstead"
	}
	return "CNAME", stackstead, ""
}

// apex reports whether host is a registrable domain itself, by the public
// suffix list; a name the list cannot place counts as one, so it never gets
// a CNAME.
func apex(host string) bool {
	top, err := publicsuffix.EffectiveTLDPlusOne(strings.TrimSuffix(host, "."))
	return err != nil || top == strings.TrimSuffix(host, ".")
}
