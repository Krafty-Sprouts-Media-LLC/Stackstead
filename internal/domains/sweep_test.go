// #105: nothing Stackstead made outlives what it was for.
package domains_test

import (
	"context"
	"slices"
	"testing"
)

// A removed server's apps lose their app-domain records: the address may be
// reused by someone else, and a record left pointing at it is a takeover.
func TestRemovedServerLosesItsAppRecords(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	if len(z.find("web.apps.example.com")) != 1 {
		t.Fatalf("the record was not made: %v", z.records)
	}
	if _, err := f.pool.Exec(ctx, `update servers set removed_at = now() where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 0 {
		t.Fatalf("a removed server's app kept its record: %v", recs)
	}
}

// A certificate whose domain was removed, or for an app domain no longer
// used, is deleted (so it is neither renewed nor sent to servers); the ones
// in use stay.
func TestUnusedCertificatesAreDeleted(t *testing.T) {
	f, certs, _ := setupCerts(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "keep.example.com"})
	gone := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "gone.example.com"})
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	waitFor(t, func() bool { b, _ := certs.Bundles(ctx, f.pool, f.srv); return len(b) == 3 })
	f.must(t, admin, "domain.remove", map[string]any{"id": gone["id"]})
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps2.example.com"})
	waitFor(t, func() bool { b, _ := certs.Bundles(ctx, f.pool, f.srv); return len(b) == 4 })

	certs.SweepCertificates(ctx)
	b, _ := certs.Bundles(ctx, f.pool, f.srv)
	var hosts []string
	for _, x := range b {
		hosts = append(hosts, x.Hosts...)
	}
	slices.Sort(hosts)
	if !slices.Equal(hosts, []string{"*.apps2.example.com", "keep.example.com"}) {
		t.Fatalf("certificates left: %v", hosts)
	}
	// The servers get the smaller set.
	waitFor(t, func() bool {
		f.hub.mu.Lock()
		defer f.hub.mu.Unlock()
		d := f.hub.desired[len(f.hub.desired)-1]
		return len(d.Proxy.Certs) == 2
	})
}

// #1081 review: a removed server's custom domains lose their records too.
func TestRemovedServerLosesItsDomainRecords(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if len(z.find("shop.example.com")) != 1 {
		t.Fatalf("the record was not made: %v", z.records)
	}
	if _, err := f.pool.Exec(ctx, `update servers set removed_at = now() where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SweepDomainRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("a removed server's domain kept its record: %v", recs)
	}
}
