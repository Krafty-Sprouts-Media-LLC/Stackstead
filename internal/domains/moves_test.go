// #1082: DNS records follow what really happened: a failed domain add leaves
// Cloudflare alone, and a server's new address takes its records along.
package domains_test

import (
	"context"
	"strings"
	"testing"
)

// A host already in use is refused before Cloudflare is touched: the live
// record keeps pointing where it did.
func TestFailedDomainAddLeavesTheRecordAlone(t *testing.T) {
	f, _, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	// The same host again, from a server that now has another address.
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '198.51.100.9' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"}); err == nil || !strings.Contains(err.Error(), "already on one of your apps") {
		t.Fatalf("adding a host in use: err = %v", err)
	}
	if recs := z.find("shop.example.com"); len(recs) != 1 || recs[0]["content"] != "203.0.113.7" {
		t.Fatalf("a refused add changed the record: %v", recs)
	}
}

// A server's new address moves its domains' records, keeps their proxy
// setting, and is kept in dns_records, so removing the domain later still
// removes its record.
func TestNewServerAddressMovesItsDomainRecords(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com", "proxied": true})
	if recs := z.find("shop.example.com"); len(recs) != 1 || recs[0]["proxied"] != true {
		t.Fatalf("the record was not made proxied: %v", recs)
	}
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '198.51.100.9' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncRecords(ctx)
	recs := z.find("shop.example.com")
	if len(recs) != 1 || recs[0]["content"] != "198.51.100.9" || recs[0]["proxied"] != true {
		t.Fatalf("after the address change: %v", recs)
	}
	var ip string
	if err := f.pool.QueryRow(ctx, `select ip from dns_records where host = 'shop.example.com'`).Scan(&ip); err != nil || ip != "198.51.100.9" {
		t.Fatalf("dns_records ip = %q, %v", ip, err)
	}
	// Removing the domain removes the moved record.
	var id string
	_ = f.pool.QueryRow(ctx, `select id::text from domains where host = 'shop.example.com'`).Scan(&id)
	f.must(t, admin, "domain.remove", map[string]any{"id": id})
	certs.SweepDomainRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("the moved record outlived its domain: %v", recs)
	}
}

// A record of Stackstead's already at its server's new address when the sync
// runs (moved in Cloudflare outside the sync) is tracked at that address, so
// it can still be removed with its domain.
func TestRecordMovedByTheImporterIsKeptInLine(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.mu.Lock()
	z.records[0]["content"] = "198.51.100.9" // moved in Cloudflare (by the importer's switch, or by hand to the new address)
	z.mu.Unlock()
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '198.51.100.9' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncRecords(ctx)
	var ip string
	if err := f.pool.QueryRow(ctx, `select ip from dns_records where host = 'shop.example.com'`).Scan(&ip); err != nil || ip != "198.51.100.9" {
		t.Fatalf("dns_records ip = %q, %v", ip, err)
	}
	var id string
	_ = f.pool.QueryRow(ctx, `select id::text from domains where host = 'shop.example.com'`).Scan(&id)
	f.must(t, admin, "domain.remove", map[string]any{"id": id})
	certs.SweepDomainRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("the moved record outlived its domain: %v", recs)
	}
}

// A record someone else took over is not moved, and is no longer counted
// as Stackstead's.
func TestRecordsNotOursAreNotMoved(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.mu.Lock()
	z.records[0]["comment"] = "" // the owner took it over
	z.mu.Unlock()
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '198.51.100.9' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 1 || recs[0]["content"] != "203.0.113.7" {
		t.Fatalf("a record that is not Stackstead's was moved: %v", recs)
	}
	var state string
	_ = f.pool.QueryRow(ctx, `select state from dns_records where host = 'shop.example.com'`).Scan(&state)
	if state != "not-ours" {
		t.Errorf("dns_records state = %q, want not-ours", state)
	}
}
