// #858 review: the record a new domain needs, said by the server.
package domains_test

import (
	"context"
	"net"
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
		typ, value, ok := domains.RecordToAdd(c.host, c.stackstead, c.ip)
		if typ != c.typ || value != c.value || ok != c.ok {
			t.Errorf("RecordToAdd(%s, %s, %v) = %s %s %v, want %s %s %v", c.host, c.stackstead, c.ip, typ, value, ok, c.typ, c.value, c.ok)
		}
	}
}

func TestRecordManaged(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if !domains.RecordManaged(ctx, f.pool, certs.Box, f.ws, "shop.example.com") {
		t.Fatal("a domain in a connected zone is not managed")
	}
	if domains.RecordManaged(ctx, f.pool, certs.Box, f.ws, "shop.other.org") {
		t.Fatal("a name in no zone is managed")
	}
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	if domains.RecordManaged(ctx, f.pool, certs.Box, f.ws, "shop.example.com") {
		t.Fatal("a record the owner removed is still managed")
	}
}
