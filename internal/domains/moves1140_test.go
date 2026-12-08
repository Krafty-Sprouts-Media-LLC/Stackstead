// #1140: Stackstead moves only DNS records it made and still owns, never one
// the owner pointed elsewhere; a removal and a move never both act on one
// record; the importer's switch moves only records Stackstead tracks.
package domains_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
)

// An app address whose record the owner pointed elsewhere by hand is theirs:
// neither the next sync nor a new server address moves it back, and it is no
// longer counted as Stackstead's.
func TestAppRecordTheOwnerRepointedIsNotMoved(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 1 || recs[0]["content"] != "203.0.113.7" {
		t.Fatalf("records = %v", recs)
	}
	z.mu.Lock()
	for _, r := range z.records {
		if r["name"] == "web.apps.example.com" {
			r["content"] = "198.51.100.77" // the owner's own address now
		}
	}
	z.mu.Unlock()
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 1 || recs[0]["content"] != "198.51.100.77" {
		t.Fatalf("the next sync moved the owner's record back: %v", recs)
	}
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '203.0.113.8' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 1 || recs[0]["content"] != "198.51.100.77" {
		t.Fatalf("a new server address moved the owner's record: %v", recs)
	}
	var state string
	_ = f.pool.QueryRow(ctx, `select state from dns_records where host = 'web.apps.example.com'`).Scan(&state)
	if state != "not-ours" {
		t.Errorf("dns_records state = %q, want not-ours", state)
	}
}

// An app address whose server moves from IPv4 to IPv6 keeps its record, and
// Stackstead keeps tracking it.
func TestAppRecordMovesAcrossAddressFamilies(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::7' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	recs := z.find("web.apps.example.com")
	if len(recs) != 1 || recs[0]["type"] != "AAAA" || recs[0]["content"] != "2001:db8::7" {
		t.Fatalf("after the move to IPv6: %v", recs)
	}
	var ip string
	if err := f.pool.QueryRow(ctx, `select ip from dns_records where host = 'web.apps.example.com'`).Scan(&ip); err != nil || ip != "2001:db8::7" {
		t.Fatalf("Stackstead no longer tracks the record (ip %q, %v)", ip, err)
	}
}

// A domain removed while its record is being moved: the removal's sweep
// waits for the move (one lock: never both on one record), then removes the
// record at its new address. Acting together, the sweep could look for the
// record at the old address, miss it, and forget it, leaving it at the new
// address with nothing tracking it.
func TestRemovalDuringAMoveRemovesTheMovedRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	made := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '198.51.100.9' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	patched, release := make(chan struct{}), make(chan struct{})
	z.mu.Lock()
	z.patched, z.release = patched, release
	z.mu.Unlock()
	moved := make(chan struct{})
	go func() { certs.SyncRecords(ctx); close(moved) }()
	select {
	case <-patched: // Cloudflare has the record at the new address now
	case <-time.After(10 * time.Second):
		close(release)
		t.Fatal("the move never reached Cloudflare")
	}
	// The removal's own sweep is run below, so its finish can be waited for.
	f.setCerts(nil)
	f.must(t, admin, "domain.remove", map[string]any{"id": made["id"]})
	swept := make(chan struct{})
	go func() { certs.SweepAfterRemove(ctx); close(swept) }()
	select {
	case <-swept:
		close(release)
		<-moved
		t.Fatal("the removal's sweep acted on the record while it was being moved")
	case <-time.After(300 * time.Millisecond): // waiting for the move, as it should
	}
	close(release)
	<-moved
	<-swept
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("the removed domain's record was left at its new address: %v", recs)
	}
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from dns_records where host = 'shop.example.com'`).Scan(&n)
	if n != 0 {
		t.Fatalf("dns_records still has %d row(s) for the removed domain", n)
	}
}

// The importer's switch moves only a record Stackstead made and tracks, and
// only from the address Stackstead set; the moved address stays tracked, so
// removing the domain later removes it.
func TestMoveRecordMovesOnlyTrackedRecords(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	// A record that carries Stackstead's mark but that it does not track
	// (made by another installation, or forgotten): not moved.
	z.mu.Lock()
	z.records = append(z.records, map[string]any{"id": "stray", "type": "A", "name": "old.example.com", "content": "192.0.2.1", "comment": "managed by Stackstead"})
	z.mu.Unlock()
	if what, err := certs.MoveRecord(ctx, f.ws, "old.example.com", "198.51.100.9"); err != nil || what != "none" {
		t.Fatalf("an untracked record: %q, %v", what, err)
	}
	if recs := z.find("old.example.com"); len(recs) != 1 || recs[0]["content"] != "192.0.2.1" {
		t.Fatalf("an untracked record was moved: %v", recs)
	}

	// A tracked record still at Stackstead's address moves, and stays tracked.
	made := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if what, err := certs.MoveRecord(ctx, f.ws, "shop.example.com", "198.51.100.9"); err != nil || what != "updated" {
		t.Fatalf("a tracked record: %q, %v", what, err)
	}
	if recs := z.find("shop.example.com"); len(recs) != 1 || recs[0]["content"] != "198.51.100.9" {
		t.Fatalf("the tracked record was not moved: %v", recs)
	}
	var ip string
	if err := f.pool.QueryRow(ctx, `select ip from dns_records where host = 'shop.example.com'`).Scan(&ip); err != nil || ip != "198.51.100.9" {
		t.Fatalf("dns_records ip = %q, %v", ip, err)
	}
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '198.51.100.9' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	f.setCerts(nil) // the removal's sweep is run below, not in the background
	f.must(t, admin, "domain.remove", map[string]any{"id": made["id"]})
	certs.SweepAfterRemove(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("the moved record outlived its domain: %v", recs)
	}

	// A tracked record the owner pointed elsewhere is theirs.
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "blog.example.com"})
	z.mu.Lock()
	for _, r := range z.records {
		if r["name"] == "blog.example.com" {
			r["content"] = "198.51.100.77"
		}
	}
	z.mu.Unlock()
	if _, err := certs.MoveRecord(ctx, f.ws, "blog.example.com", "203.0.113.50"); !errors.Is(err, integrations.ErrNotOurs) {
		t.Fatalf("a re-pointed record: err = %v", err)
	}
	if recs := z.find("blog.example.com"); len(recs) != 1 || recs[0]["content"] != "198.51.100.77" {
		t.Fatalf("the owner's record was moved: %v", recs)
	}
}

// A move cut short (the new record made, the old one's delete refused), then
// the domain removed before the next try: both records go, since Stackstead
// tracked the address it was moving to as well as the one it left.
func TestHalfFinishedMoveThenRemovalLeavesNoRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	made := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::7' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	z.mu.Lock()
	z.failDeletes = 1
	z.mu.Unlock()
	certs.SyncAppRecords(ctx) // the AAAA is made, the A's delete is refused
	if recs := z.find("shop.example.com"); len(recs) != 2 {
		t.Fatalf("setup: records = %v", recs)
	}
	f.must(t, admin, "domain.remove", map[string]any{"id": made["id"]})
	certs.SweepAfterRemove(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("a record of the removed domain was left: %v", recs)
	}
}

// A second address change before a cut-short move is tried again: the record
// at the first new address is still Stackstead's, so it moves too, rather
// than the name being given up as the owner's.
func TestHalfFinishedMoveThenAnotherAddressChange(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::7' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	z.mu.Lock()
	z.failDeletes = 1
	z.mu.Unlock()
	certs.SyncAppRecords(ctx)
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::8' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	recs := z.find("shop.example.com")
	if len(recs) != 1 || recs[0]["content"] != "2001:db8::8" {
		t.Fatalf("after the second change: %v", recs)
	}
	var ip, state string
	_ = f.pool.QueryRow(ctx, `select ip, state from dns_records where host = 'shop.example.com'`).Scan(&ip, &state)
	if ip != "2001:db8::8" || state != "ours" {
		t.Fatalf("tracking %q %q", ip, state)
	}
}

// A sweep that read a leftover row before the same host was added again
// (the add rewrites the row in its transaction) does not delete the new row:
// the delete is for the address the sweep acted on only, in one statement.
func TestSweepDoesNotForgetARowRewrittenMeanwhile(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	// A leftover row: its domain is gone, its record still at the old address.
	if _, err := f.pool.Exec(ctx, `insert into dns_records (host, workspace_id, kind, ip, state) values ('shop.example.com', $1, 'domain', '203.0.113.7', 'ours')`, f.ws); err != nil {
		t.Fatal(err)
	}
	z.mu.Lock()
	z.records = append(z.records, map[string]any{"id": "new", "type": "A", "name": "shop.example.com", "content": "198.51.100.9", "comment": "managed by Stackstead"})
	z.mu.Unlock()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// As domain.add does: the record now at the new address, the row with it.
	if _, err := tx.Exec(ctx, `update dns_records set ip = '198.51.100.9' where host = 'shop.example.com'`); err != nil {
		t.Fatal(err)
	}
	swept := make(chan struct{})
	go func() { certs.SweepDomainRecords(ctx); close(swept) }()
	time.Sleep(500 * time.Millisecond) // the sweep reaches its delete, which waits for the row
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-swept
	var ip string
	if err := f.pool.QueryRow(ctx, `select ip from dns_records where host = 'shop.example.com'`).Scan(&ip); err != nil || ip != "198.51.100.9" {
		t.Fatalf("the rewritten row was forgotten: ip %q, %v", ip, err)
	}
	if recs := z.find("shop.example.com"); len(recs) != 1 {
		t.Fatalf("records = %v", recs)
	}
}

// The importer is told when the owner changed a record by hand, not that
// there is none.
func TestMoveRecordSaysWhenTheOwnerChangedIt(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "blog.example.com"})
	z.mu.Lock()
	for _, r := range z.records {
		if r["name"] == "blog.example.com" {
			r["comment"] = "" // taken over
		}
	}
	z.mu.Unlock()
	if _, err := certs.MoveRecord(ctx, f.ws, "blog.example.com", "203.0.113.50"); !errors.Is(err, integrations.ErrNotOurs) {
		t.Fatalf("first: %v", err)
	}
	if _, err := certs.MoveRecord(ctx, f.ws, "blog.example.com", "203.0.113.50"); !errors.Is(err, integrations.ErrNotOurs) {
		t.Fatalf("once marked not-ours: %v", err)
	}
}

// Two moves cut short in a row (the first's old delete refused, the second's
// change refused): every address either was going to stays tracked, so
// removing the domain removes every record of Stackstead's.
func TestTwoMovesCutShortThenRemovalLeavesNoRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	made := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::7' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	z.mu.Lock()
	z.failDeletes = 1
	z.mu.Unlock()
	certs.SyncAppRecords(ctx) // A and AAAA ::7 both there now
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::8' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	z.mu.Lock()
	z.failPatches = 1
	z.mu.Unlock()
	certs.SyncAppRecords(ctx) // moving ::7 to ::8 refused
	f.setCerts(nil)
	f.must(t, admin, "domain.remove", map[string]any{"id": made["id"]})
	certs.SweepAfterRemove(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("a record of the removed domain was left: %v", recs)
	}
}

// A row rewritten meanwhile at the same address (the host added again on the
// same server) is not deleted by a sweep that read it before.
func TestSweepDoesNotForgetARowRewrittenAtTheSameAddress(t *testing.T) {
	f, certs, _ := setupZone(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `insert into dns_records (host, workspace_id, kind, ip, state, updated_at) values ('shop.example.com', $1, 'domain', '203.0.113.7', 'ours', now() - interval '1 hour')`, f.ws); err != nil {
		t.Fatal(err)
	}
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// As domain.add's noteRecord does when the record is made again.
	if _, err := tx.Exec(ctx, `update dns_records set state = 'ours', updated_at = now() where host = 'shop.example.com'`); err != nil {
		t.Fatal(err)
	}
	swept := make(chan struct{})
	go func() { certs.SweepDomainRecords(ctx); close(swept) }()
	time.Sleep(500 * time.Millisecond)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-swept
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from dns_records where host = 'shop.example.com'`).Scan(&n)
	if n != 1 {
		t.Fatal("the rewritten row was forgotten")
	}
}

// #1452 item 1: a record of Stackstead's at another address, which
// another workspace in the same zone may own, is not taken for an app
// address this workspace does not track yet: it is left, and said not ours.
func TestAppRecordOfAnotherAddressIsNotTaken(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	z.mu.Lock()
	z.records = append(z.records, map[string]any{"id": "other-ws", "type": "A", "name": "web.apps.example.com", "content": "198.51.100.9", "comment": "managed by Stackstead"})
	z.mu.Unlock()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 1 || recs[0]["content"] != "198.51.100.9" {
		t.Fatalf("another address's record was taken: %v", recs)
	}
	var state string
	_ = f.pool.QueryRow(ctx, `select state from dns_records where host = 'web.apps.example.com'`).Scan(&state)
	if state != "not-ours" {
		t.Errorf("dns_records state = %q, want not-ours", state)
	}
	// Not the owner's doing: never said as "You changed" (#1452 item 2).
	var detail string
	_ = f.pool.QueryRow(ctx, `select detail from dns_records where host = 'web.apps.example.com'`).Scan(&detail)
	if !strings.Contains(detail, "not by this workspace") || strings.Contains(detail, "You changed") {
		t.Errorf("detail = %q", detail)
	}
}

// #1452 item 1 follow-up: an untracked app address whose managed record is
// already at this workspace's address is adopted as its own, over IPv4 and
// IPv6, and a proxied one stays proxied.
func TestAppRecordAlreadyAtOurAddressIsAdopted(t *testing.T) {
	for _, c := range []struct {
		name, ip, typ string
		proxied       bool
	}{
		{"ipv4", "203.0.113.7", "A", false},
		{"ipv6", "2001:db8::7", "AAAA", false},
		{"proxied", "203.0.113.7", "A", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, certs, z := setupZone(t)
			ctx := context.Background()
			if _, err := f.pool.Exec(ctx, `update servers set public_ip = $2 where id = $1`, f.srv, c.ip); err != nil {
				t.Fatal(err)
			}
			z.mu.Lock()
			z.records = append(z.records, map[string]any{"id": "earlier", "type": c.typ, "name": "web.apps.example.com",
				"content": c.ip, "proxied": c.proxied, "comment": "managed by Stackstead"})
			z.mu.Unlock()
			f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
			certs.SyncAppRecords(ctx)
			recs := z.find("web.apps.example.com")
			if len(recs) != 1 || recs[0]["id"] != "earlier" || recs[0]["content"] != c.ip || recs[0]["proxied"] != c.proxied {
				t.Fatalf("the record was not adopted as it was: %v", recs)
			}
			var state string
			if err := f.pool.QueryRow(ctx, `select state from dns_records where host = 'web.apps.example.com'`).Scan(&state); err != nil || state == "not-ours" {
				t.Fatalf("dns_records state = %q, %v", state, err)
			}
		})
	}
}
