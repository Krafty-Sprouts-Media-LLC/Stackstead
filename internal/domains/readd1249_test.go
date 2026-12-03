// #1249 review of #1258: a domain removed while its record was marked as
// removed by the owner, its row left by a sweep that failed, then added
// again, is a new address: it never says "You removed this record".
package domains_test

import (
	"context"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

// removedThenLeft leaves shop.example.com's row in state removed with no
// domain, as a sweep that failed to reach Cloudflare would.
func removedThenLeft(t *testing.T, f *fixture, certs *domains.Certs, z *zoneCF) {
	t.Helper()
	ctx := context.Background()
	made := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	if !domains.RecordRemoved(ctx, f.pool, f.ws, "shop.example.com") {
		t.Fatal("setup: the record is not marked removed")
	}
	f.setCerts(nil) // the sweep is run below
	z.mu.Lock()
	z.failGets = 1
	z.mu.Unlock()
	f.must(t, admin, "domain.remove", map[string]any{"id": made["id"]})
	certs.SweepAfterRemove(ctx)
	f.setCerts(certs)
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from dns_records where host = 'shop.example.com' and state = 'removed'`).Scan(&n)
	if n != 1 {
		t.Fatalf("setup: %d removed rows left, want 1", n)
	}
}

func TestReAddedDomainBeforeItsServerConnectsIsNotRemoved(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	removedThenLeft(t, f, certs, z)
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = null where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if domains.RecordRemoved(ctx, f.pool, f.ws, "shop.example.com") {
		t.Fatal("the new address offers to add its record back")
	}
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '203.0.113.7' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 1 {
		t.Fatalf("records once the server connected = %v", recs)
	}
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); note != "" {
		t.Fatalf("note = %q", note)
	}
}

func TestReAddedDomainWhoseRecordFailsSaysItFailed(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	removedThenLeft(t, f, certs, z)
	z.mu.Lock()
	z.failPosts = 1
	z.mu.Unlock()
	_, _ = f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if domains.RecordRemoved(ctx, f.pool, f.ws, "shop.example.com") {
		t.Fatal("the address says the owner removed a record Cloudflare refused")
	}
}

func TestReAddedDomainWithoutAZoneIsNotRemoved(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	removedThenLeft(t, f, certs, z)
	if _, err := f.pool.Exec(ctx, `delete from integrations where workspace_id = $1`, f.ws); err != nil {
		t.Fatal(err)
	}
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if domains.RecordRemoved(ctx, f.pool, f.ws, "shop.example.com") {
		t.Fatal("a domain added again with no Cloudflare zone offers to add its record back")
	}
}
