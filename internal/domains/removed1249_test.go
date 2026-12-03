// #1249 item 1 (the owner's decision, 2026-12-03): a DNS record Stackstead
// made that the owner deleted at Cloudflare is not made again. Stackstead
// stops managing it, says so on the address and in Activity, and offers one
// action to add it back. A record is made again only where Stackstead
// caused the gap (it never got made).
package domains_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// drop deletes every record of name, as the owner would at Cloudflare.
func (z *zoneCF) drop(name string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	var kept []map[string]any
	for _, r := range z.records {
		if r["name"] != name {
			kept = append(kept, r)
		}
	}
	z.records = kept
}

const removedWords = "You removed this record at Cloudflare, so Stackstead stopped managing it."

func TestDomainRecordTheOwnerRemovedIsNotMadeAgain(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	certs.SyncRecords(ctx) // a second run neither makes it nor says it again
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("the record the owner removed was made again: %v", recs)
	}
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); note != removedWords {
		t.Fatalf("note = %q", note)
	}
	if !domains.RecordRemoved(ctx, f.pool, f.ws, "shop.example.com") {
		t.Fatal("the address does not offer to add the record back")
	}
	if n := activityCount(t, f, "dns.record_removed", "shop.example.com"); n != 1 {
		t.Fatalf("%d Activity lines for the removed record, want 1", n)
	}
	if n := activityCount(t, f, "dns.record_made", "shop.example.com"); n != 0 {
		t.Fatalf("%d Activity lines for a record made, want 0", n)
	}
	// Not managed any more: a move of the server leaves the name alone.
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '203.0.113.8' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("a move made the removed record again: %v", recs)
	}
}

func TestAppRecordTheOwnerRemovedIsNotMadeAgain(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	z.drop("web.apps.example.com")
	certs.SyncAppRecords(ctx)
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 0 {
		t.Fatalf("the app record the owner removed was made again: %v", recs)
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	host, note, addBack := domains.TemporaryRecord(ctx, f.pool, s)
	if host != "web.203-0-113-7.sslip.io" || addBack != "web.apps.example.com" {
		t.Fatalf("host = %q, add back = %q", host, addBack)
	}
	if !strings.Contains(note, "You removed the DNS record for web.apps.example.com at Cloudflare, so Stackstead stopped managing it.") {
		t.Fatalf("note = %q", note)
	}
	if n := activityCount(t, f, "dns.record_removed", "web.apps.example.com"); n != 1 {
		t.Fatalf("%d Activity lines for the removed record, want 1", n)
	}
}

// The one action: the record is managed again and made, as it was.
func TestAddBackMakesTheRemovedRecordAgain(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com", "proxied": true})
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	f.must(t, admin, "dns.add_back", map[string]any{"host": "shop.example.com"})
	certs.WaitBackground()
	recs := z.find("shop.example.com")
	if len(recs) != 1 || recs[0]["content"] != "203.0.113.7" || recs[0]["proxied"] != true {
		t.Fatalf("the record added back: %v", recs)
	}
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); note != "" {
		t.Fatalf("note after adding back = %q", note)
	}
	if n := activityCount(t, f, "dns.add_back", "shop.example.com"); n != 1 {
		t.Fatalf("%d Activity lines for adding it back, want 1", n)
	}
	if n := activityCount(t, f, "dns.record_made", "shop.example.com"); n != 0 {
		t.Fatalf("adding back also said Cloudflare had refused it (%d lines)", n)
	}
	// Managed again: removed once more, it is said once more.
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	if n := activityCount(t, f, "dns.record_removed", "shop.example.com"); n != 2 {
		t.Fatalf("%d Activity lines for the removed record, want 2", n)
	}
}

func TestAddBackAnAppRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.WaitBackground()
	certs.SyncAppRecords(ctx)
	z.drop("web.apps.example.com")
	certs.SyncAppRecords(ctx)
	f.must(t, admin, "dns.add_back", map[string]any{"host": "web.apps.example.com"})
	certs.WaitBackground()
	if recs := z.find("web.apps.example.com"); len(recs) != 1 || recs[0]["content"] != "203.0.113.7" {
		t.Fatalf("the app record added back: %v", recs)
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	if host, note, addBack := domains.TemporaryRecord(ctx, f.pool, s); host != "web.apps.example.com" || note != "" || addBack != "" {
		t.Fatalf("after adding back: %q %q %q", host, note, addBack)
	}
}

// Only a record the owner removed can be added back, and only in its own
// workspace; a developer cannot.
func TestAddBackIsRefusedOtherwise(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if _, err := f.exec(admin, "dns.add_back", map[string]any{"host": "shop.example.com"}); err == nil {
		t.Fatal("a record still there was 'added back'")
	}
	if _, err := f.exec(admin, "dns.add_back", map[string]any{"host": "nothing.example.com"}); err == nil {
		t.Fatal("a name Stackstead never kept was 'added back'")
	}
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	dev := admin
	dev.Role = "developer"
	if _, err := f.exec(dev, "dns.add_back", map[string]any{"host": "shop.example.com"}); err == nil {
		t.Fatal("a developer added a record back")
	}
	other := "0193a0a0-0000-7000-8000-0000000000ab"
	if _, err := f.pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'other')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update dns_records set workspace_id = $1 where host = 'shop.example.com'`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(admin, "dns.add_back", map[string]any{"host": "shop.example.com"}); err == nil {
		t.Fatal("another workspace's record was added back")
	}
}

// Where Stackstead caused the gap, it still fills it: an add whose record
// Cloudflare refused is made by the next sync.
func TestARecordNeverMadeIsMadeByTheNextSync(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	z.mu.Lock()
	z.failPosts = 1
	z.mu.Unlock()
	if _, err := f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com", "proxied": true}); err == nil {
		t.Fatal("the add went through although Cloudflare refused its record")
	}
	// The domain was kept by a later add that Cloudflare took for another
	// name; here the domain row is put in place as an add that committed
	// would have left it, its record never made.
	if _, err := f.pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host) values (gen_random_uuid(), $1, $2, 'shop.example.com')`, f.ws, f.web); err != nil {
		t.Fatal(err)
	}
	certs.SyncRecords(ctx)
	recs := z.find("shop.example.com")
	if len(recs) != 1 || recs[0]["proxied"] != true {
		t.Fatalf("the record Stackstead never made was not made: %v", recs)
	}
	if n := activityCount(t, f, "dns.record_removed", "shop.example.com"); n != 0 {
		t.Fatal("a record Stackstead never made was said to be removed by the owner")
	}
}

// A failed look-up at Cloudflare is not a record removed.
func TestAFailedLookUpIsNotARemovedRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.mu.Lock()
	z.failGets = 3
	z.mu.Unlock()
	certs.SyncRecords(ctx)
	if domains.RecordRemoved(ctx, f.pool, f.ws, "shop.example.com") {
		t.Fatal("a failed look-up marked the record removed")
	}
}

// A record marked removed keeps its last address: should it still be there,
// removing the domain still removes it (#559), and the importer's move
// leaves it alone. One the owner made again by hand is never touched.
func TestARemovedRecordKeepsItsAddressForTheSweep(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	out := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	saved := z.find("shop.example.com")
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	if what, err := certs.MoveRecord(ctx, f.ws, "shop.example.com", "203.0.113.9"); err != nil || what != "none" {
		t.Fatalf("the importer's move of a removed record = %q, %v", what, err)
	}
	// It was there after all (a wrong empty answer): the sweep still
	// removes it once the domain goes.
	z.mu.Lock()
	z.records = append(z.records, saved...)
	z.mu.Unlock()
	f.must(t, admin, "domain.remove", map[string]any{"id": out["id"]})
	certs.WaitBackground()
	certs.SweepDomainRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("the record was left behind: %v", recs)
	}
}

func TestOwnersOwnRecordAfterRemovalIsLeftAlone(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	out := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	z.mu.Lock()
	z.records = append(z.records, map[string]any{"id": "own1", "type": "A", "name": "shop.example.com", "content": "203.0.113.7", "proxied": false})
	z.mu.Unlock()
	if _, err := f.exec(admin, "dns.add_back", map[string]any{"host": "shop.example.com"}); err != nil {
		t.Fatal(err)
	}
	certs.WaitBackground()
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); !strings.Contains(note, "did not make") {
		t.Fatalf("note = %q", note)
	}
	f.must(t, admin, "domain.remove", map[string]any{"id": out["id"]})
	certs.WaitBackground()
	certs.SweepDomainRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 1 {
		t.Fatalf("the owner's own record was touched: %v", recs)
	}
}

// Without knowing whether it was proxied, it is not added back.
func TestAddBackWithAnUnknownProxyIsRefused(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.drop("shop.example.com")
	certs.SyncRecords(ctx)
	if _, err := f.pool.Exec(ctx, `update dns_records set proxied = null`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(admin, "dns.add_back", map[string]any{"host": "shop.example.com"}); err == nil || !strings.Contains(err.Error(), "proxied") {
		t.Fatalf("add back = %v", err)
	}
}
