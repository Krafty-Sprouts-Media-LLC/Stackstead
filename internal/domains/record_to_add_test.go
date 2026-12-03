// #858 review: the record a new domain needs, said by the server.
package domains_test

import (
	"context"
	"net"
	"slices"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

func TestRecordToAdd(t *testing.T) {
	const temp = "web.203-0-113-7.sslip.io"
	v4, v6 := net.ParseIP("203.0.113.7"), net.ParseIP("2001:db8::7")
	for _, c := range []struct {
		host, stackstead string
		ip               net.IP
		typ, value       string
		ok               bool
	}{
		{"shop.example.com", temp, v4, "CNAME", temp, true},
		{"example.com", temp, v4, "A", "203.0.113.7", true},
		{"example.com", temp, v6, "AAAA", "2001:db8::7", true},
		{"example.co.uk", temp, v4, "A", "203.0.113.7", true},
		{"example.com.au", temp, v4, "A", "203.0.113.7", true},
		{"shop.example.co.uk", temp, v4, "CNAME", temp, true},
		{"example.com", "", nil, "", "", false},      // the server's address is not known yet
		{"shop.example.com", "", nil, "", "", false}, // nor its Stackstead address
		{"www.example.com.au", temp, v6, "CNAME", temp, true},
	} {
		typ, value, wait := domains.RecordToAdd(c.host, c.stackstead, c.ip)
		if ok := wait == ""; typ != c.typ || value != c.value || ok != c.ok {
			t.Errorf("RecordToAdd(%s, %s, %v) = %s %s %v, want %s %s %v", c.host, c.stackstead, c.ip, typ, value, ok, c.typ, c.value, c.ok)
		}
	}
}

func TestRecordManaged(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	managed := func(host string) bool {
		m, err := domains.ManagedHosts(ctx, f.pool, f.ws)
		if err != nil {
			t.Fatal(err)
		}
		return m(host)
	}
	if !managed("shop.example.com") {
		t.Fatal("a domain in a connected zone is not managed")
	}
	if managed("shop.other.org") {
		t.Fatal("a name in no zone is managed")
	}
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	if managed("shop.example.com") {
		t.Fatal("a record the owner removed is still managed")
	}
}

// #858 second review: "not this server" is decided by the server, against
// every address it checked (a server with an IPv4 and an IPv6 address).
func TestCheckNamesOnlyTheRecordsElsewhere(t *testing.T) {
	ours := []net.IP{net.ParseIP("203.0.113.7"), net.ParseIP("2001:db8::7")}
	dns := fakeDNS{"shop.example.com": {"203.0.113.7", "2001:db8::7", "198.51.100.9"}, "away.example.com": {"198.51.100.9", "2001:db8::99"}}
	if r := domains.Check(context.Background(), dns, "shop.example.com", ours); r.State != domains.Elsewhere || !slices.Equal(r.Elsewhere, []string{"198.51.100.9"}) {
		t.Fatalf("partly elsewhere = %+v", r)
	}
	if r := domains.Check(context.Background(), dns, "away.example.com", ours); !slices.Equal(r.Elsewhere, []string{"198.51.100.9", "2001:db8::99"}) {
		t.Fatalf("elsewhere = %+v", r)
	}
}

// #858 second review: what a missing record waits for is named.
func TestRecordToAddSaysWhatItWaitsFor(t *testing.T) {
	v4 := net.ParseIP("203.0.113.7")
	if _, _, wait := domains.RecordToAdd("shop.example.com", "", v4); wait != "stackstead" {
		t.Fatalf("a subdomain with no Stackstead address yet waits for %q", wait)
	}
	if _, _, wait := domains.RecordToAdd("shop.example.com", "", nil); wait != "server" {
		t.Fatalf("with no server address it waits for %q", wait)
	}
	if _, _, wait := domains.RecordToAdd("example.com", "", nil); wait != "server" {
		t.Fatalf("an apex with no server address waits for %q", wait)
	}
}

// #858 second review: the managed check reads the saved zones once per
// request, and opens no token.
func TestManagedHostsReadsZonesOnce(t *testing.T) {
	f, _, _ := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	managed, err := domains.ManagedHosts(ctx, f.pool, f.ws)
	if err != nil {
		t.Fatal(err)
	}
	if !managed("shop.example.com") || !managed("new.example.com") || managed("shop.other.org") {
		t.Fatal("managed hosts are wrong")
	}
}
