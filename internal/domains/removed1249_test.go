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
	if n := activityCount(t, f, "dns.record_remade", "shop.example.com"); n != 0 {
		t.Fatalf("%d Activity lines for a record made again, want 0", n)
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
