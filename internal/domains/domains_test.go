// Tests for web addresses: temporary ones, DNS checks that know Cloudflare,
// and own domains reaching the server's proxy routes.
package domains_test

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

func TestTemporaryAddress_Format(t *testing.T) {
	for _, tc := range []struct{ svc, env, ip, want string }{
		{"booking-api", "", "203.0.113.7", "booking-api.203-0-113-7.sslip.io"},
		{"booking-api", "staging", "203.0.113.7", "booking-api-staging.203-0-113-7.sslip.io"},
		// A copy named production that isn't marked is a copy like any other (#1351).
		{"booking-api", "production", "203.0.113.7", "booking-api-production.203-0-113-7.sslip.io"},
		{"web", "", "2a01:4f8::1", "web.2a01-4f8--1.sslip.io"},
	} {
		if got := domains.TemporaryHost(tc.svc, tc.env, net.ParseIP(tc.ip)); got != tc.want {
			t.Errorf("TemporaryHost(%s, %s, %s) = %q, want %q", tc.svc, tc.env, tc.ip, got, tc.want)
		}
	}
	if domains.TemporaryHost("web", "", nil) != "" {
		t.Fatal("an address was made without the server's IP")
	}
}

type fakeDNS map[string][]string

func (f fakeDNS) LookupHost(_ context.Context, host string) ([]string, error) {
	if a, ok := f[host]; ok {
		return a, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func TestCheck_RecognisesCloudflareProxy(t *testing.T) {
	ours := []net.IP{net.ParseIP("203.0.113.7")}
	dns := fakeDNS{"shop.example.com": {"104.16.132.229", "104.16.133.229"}, "direct.example.com": {"203.0.113.7"}, "away.example.com": {"198.51.100.9"}}
	r := domains.Check(context.Background(), dns, "shop.example.com", ours)
	if r.State != domains.ProxiedCloudflare || !strings.Contains(r.Fix, "Full (strict)") {
		t.Fatalf("proxied = %+v", r)
	}
	if r := domains.Check(context.Background(), dns, "direct.example.com", ours); r.State != domains.PointsHere {
		t.Fatalf("direct = %+v", r)
	}
	if r := domains.Check(context.Background(), dns, "away.example.com", ours); r.State != domains.Elsewhere || !strings.Contains(r.Fix, "198.51.100.9") {
		t.Fatalf("elsewhere = %+v", r)
	}
}

// The dashboard's Addresses page reads the list's length: a name with no record is an empty list,
// never null, which stopped the whole page.
func TestCheck_MissingRecordIsAnEmptyList(t *testing.T) {
	r := domains.Check(context.Background(), fakeDNS{}, "shop.example.com", []net.IP{net.ParseIP("203.0.113.7")})
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"records":[]`) {
		t.Fatalf("records is not an empty list: %s", b)
	}
}

func TestCheck_MissingRecordFixMessage(t *testing.T) {
	r := domains.Check(context.Background(), fakeDNS{}, "shop.example.com", []net.IP{net.ParseIP("203.0.113.7")})
	if r.State != domains.Missing || r.Fix != "Add an A record for shop.example.com pointing to 203.0.113.7." {
		t.Fatalf("missing = %+v", r)
	}
}

// #605: the advice names the record type that holds the address, says when
// only some records point here, and does not call a CDN in front wrong.
func TestCheck_NamesTheRecordType(t *testing.T) {
	ctx := context.Background()
	v6 := []net.IP{net.ParseIP("2001:db8::7")}
	if r := domains.Check(ctx, fakeDNS{}, "shop.example.com", v6); r.Fix != "Add an AAAA record for shop.example.com pointing to 2001:db8::7." {
		t.Fatalf("missing on IPv6 = %q", r.Fix)
	}
	both := []net.IP{net.ParseIP("203.0.113.7"), net.ParseIP("2001:db8::7")}
	dns := fakeDNS{"mixed.example.com": {"203.0.113.7", "2001:db8::99"}, "cdn.example.com": {"13.32.1.1"}}
	r := domains.Check(ctx, dns, "mixed.example.com", both)
	if r.State != domains.Elsewhere || !strings.Contains(r.Fix, "also points to 2001:db8::99") || !strings.Contains(r.Fix, "AAAA record") {
		t.Fatalf("mixed = %+v", r)
	}
	r = domains.Check(ctx, dns, "cdn.example.com", both)
	if !strings.Contains(r.Fix, "CDN or load balancer") || !strings.Contains(r.Fix, "A record to 203.0.113.7 or 2001:db8::7") {
		t.Fatalf("cdn = %+v", r)
	}
}

func TestCloudflareRangesParse(t *testing.T) {
	if !domains.IsCloudflare(net.ParseIP("104.16.0.1")) || !domains.IsCloudflare(net.ParseIP("2606:4700::1")) || domains.IsCloudflare(net.ParseIP("203.0.113.7")) {
		t.Fatal("the embedded Cloudflare ranges are wrong")
	}
}

// #2127: with no address of the server known, no record is half named.
func TestCheck_WithNoServerAddressNamesNoRecord(t *testing.T) {
	ctx := context.Background()
	r := domains.Check(ctx, fakeDNS{}, "shop.example.com", nil)
	if r.State != domains.Missing || !strings.Contains(r.Fix, "not known yet") || strings.Contains(r.Fix, "pointing to") {
		t.Fatalf("missing = %+v", r)
	}
	r = domains.Check(ctx, fakeDNS{"shop.example.com": {"198.51.100.9"}}, "shop.example.com", nil)
	if r.State != domains.Elsewhere || !strings.Contains(r.Fix, "not known yet") || strings.Contains(r.Fix, "change its") {
		t.Fatalf("elsewhere = %+v", r)
	}
}
