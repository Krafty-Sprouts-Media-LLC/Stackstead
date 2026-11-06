// Tests for web addresses: temporary ones, DNS checks that know Cloudflare,
// and own domains reaching the server's proxy routes.
package domains_test

import (
	"context"
	"net"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

func TestTemporaryAddress_Format(t *testing.T) {
	for _, tc := range []struct{ svc, env, ip, want string }{
		{"booking-api", "production", "203.0.113.7", "booking-api.203-0-113-7.sslip.io"},
		{"booking-api", "staging", "203.0.113.7", "booking-api-staging.203-0-113-7.sslip.io"},
		{"web", "production", "2a01:4f8::1", "web.2a01-4f8--1.sslip.io"},
	} {
		if got := domains.TemporaryHost(tc.svc, tc.env, net.ParseIP(tc.ip)); got != tc.want {
			t.Errorf("TemporaryHost(%s, %s, %s) = %q, want %q", tc.svc, tc.env, tc.ip, got, tc.want)
		}
	}
	if domains.TemporaryHost("web", "production", nil) != "" {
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

func TestCheck_MissingRecordFixMessage(t *testing.T) {
	r := domains.Check(context.Background(), fakeDNS{}, "shop.example.com", []net.IP{net.ParseIP("203.0.113.7")})
	if r.State != domains.Missing || r.Fix != "Add an A record for shop.example.com pointing to 203.0.113.7." {
		t.Fatalf("missing = %+v", r)
	}
}

func TestCloudflareRangesParse(t *testing.T) {
	if !domains.IsCloudflare(net.ParseIP("104.16.0.1")) || !domains.IsCloudflare(net.ParseIP("2606:4700::1")) || domains.IsCloudflare(net.ParseIP("203.0.113.7")) {
		t.Fatal("the embedded Cloudflare ranges are wrong")
	}
}
