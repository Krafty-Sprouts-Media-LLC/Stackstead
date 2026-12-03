// #1245 items 1 and 2, and #1204: an IPv4/IPv6 change keeps Cloudflare's
// proxy on a record; a record left alone because the owner changed it is
// said, in Activity and on the address; domain.add's Cloudflare change and
// the record sweep never act on one host at the same time, a failed commit
// leaves no record nothing tracks, and a tracked record that went missing is
// made again.
package domains_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// setProxied turns Cloudflare's proxy on for every record of name, as the
// owner would in Cloudflare's dashboard.
func (z *zoneCF) setProxied(name string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	for _, r := range z.records {
		if r["name"] == name {
			r["proxied"] = true
		}
	}
}

func (z *zoneCF) repoint(name, to string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	for _, r := range z.records {
		if r["name"] == name {
			r["content"] = to
		}
	}
}

// #1245 item 1: an app record the owner proxied stays proxied when its
// server moves from IPv4 to IPv6, so the server's address is not exposed.
func TestAppRecordKeepsItsProxyAcrossAddressFamilies(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	z.setProxied("web.apps.example.com")
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::7' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	recs := z.find("web.apps.example.com")
	if len(recs) != 1 || recs[0]["type"] != "AAAA" || recs[0]["content"] != "2001:db8::7" {
		t.Fatalf("after the move to IPv6: %v", recs)
	}
	if recs[0]["proxied"] != true {
		t.Fatalf("the move turned Cloudflare's proxy off: %v", recs[0])
	}
}

// #1245 item 1, the same for a custom domain's record.
func TestDomainRecordKeepsItsProxyAcrossAddressFamilies(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.setProxied("shop.example.com")
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::7' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncRecords(ctx)
	recs := z.find("shop.example.com")
	if len(recs) != 1 || recs[0]["type"] != "AAAA" || recs[0]["proxied"] != true {
		t.Fatalf("after the move to IPv6: %v", recs)
	}
}

func activityCount(t *testing.T, f *fixture, action, host string) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `select count(*) from activity where action = $1 and summary like '%' || $2 || '%'`, action, host).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// #1245 item 2: an app record Stackstead made that the owner re-pointed is
// said, with the right words (not "did not make"), once in Activity and on
// the address.
func TestAppRecordTheOwnerChangedIsSaid(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	z.repoint("web.apps.example.com", "198.51.100.77")
	certs.SyncAppRecords(ctx)
	certs.SyncAppRecords(ctx) // a second run says nothing new
	s, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	host, note := domains.TemporaryWithNote(ctx, f.pool, s)
	if host != "web.203-0-113-7.sslip.io" {
		t.Fatalf("host = %q", host)
	}
	if strings.Contains(note, "did not make") || !strings.Contains(note, "changed") || !strings.Contains(note, "198.51.100.77") || !strings.Contains(note, "web.apps.example.com") {
		t.Fatalf("note = %q", note)
	}
	if n := activityCount(t, f, "dns.record_left", "web.apps.example.com"); n != 1 {
		t.Fatalf("%d Activity lines for the record left alone, want 1", n)
	}
}

// #1245 item 2: a custom domain's record the owner changed is left on its
// old address when the server's address changes, and that is said.
func TestDomainRecordTheOwnerChangedIsSaid(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.repoint("shop.example.com", "198.51.100.77")
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '203.0.113.8' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 1 || recs[0]["content"] != "198.51.100.77" {
		t.Fatalf("the owner's record was moved: %v", recs)
	}
	note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com")
	if strings.Contains(note, "did not make") || !strings.Contains(note, "changed") || !strings.Contains(note, "198.51.100.77") {
		t.Fatalf("note = %q", note)
	}
	if n := activityCount(t, f, "dns.record_left", "shop.example.com"); n != 1 {
		t.Fatalf("%d Activity lines for the record left alone, want 1", n)
	}
}

// #1204: a commit that fails after domain.add made the record leaves it
// tracked, so the next sweep removes it; none is left that nothing tracks.
func TestFailedAddLeavesNoUntrackedRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	// The commit of shop.example.com's add fails, after Run made the record.
	if _, err := f.pool.Exec(ctx, `
		create function fail_shop() returns trigger language plpgsql as $$
		begin if new.host = 'shop.example.com' then raise exception 'commit refused'; end if; return null; end $$;
		create constraint trigger fail_shop after insert on domains deferrable initially deferred
			for each row execute function fail_shop();`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"}); err == nil {
		t.Fatal("the add committed")
	}
	certs.SyncRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("a record of a domain that was never added is left: %v", recs)
	}
}

// #1204: a domain added again while the sweep removes its old record (left
// by a removal whose delete failed) keeps a record: the add waits for the
// sweep, then makes it.
func TestReAddDuringASweepKeepsTheRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	made := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	f.deps.Certs = nil // sweeps are run below
	z.mu.Lock()
	z.failDeletes = 1
	z.mu.Unlock()
	f.must(t, admin, "domain.remove", map[string]any{"id": made["id"]})
	certs.SweepAfterRemove(ctx) // its delete is refused: row and record stay
	if recs := z.find("shop.example.com"); len(recs) != 1 {
		t.Fatalf("setup: records = %v", recs)
	}
	f.deps.Certs = certs

	gotten, release := make(chan struct{}), make(chan struct{})
	z.mu.Lock()
	z.gotten, z.releaseGet = gotten, release
	z.mu.Unlock()
	swept := make(chan struct{})
	go func() { certs.SweepAfterRemove(ctx); close(swept) }()
	select {
	case <-gotten: // the sweep has decided to remove the record, and looks it up
	case <-time.After(10 * time.Second):
		close(release)
		t.Fatal("the sweep never looked the record up")
	}
	added := make(chan error, 1)
	go func() {
		_, err := f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
		added <- err
	}()
	var err error
	done := false
	select {
	case err = <-added:
		done = true // it did not wait for the sweep
	case <-time.After(300 * time.Millisecond): // waiting for the sweep, as it should
	}
	close(release)
	<-swept
	if !done {
		err = <-added
	}
	if err != nil {
		t.Fatal(err)
	}
	if recs := z.find("shop.example.com"); len(recs) != 1 || recs[0]["content"] != "203.0.113.7" {
		t.Fatalf("the domain added again has no record: %v", recs)
	}
}

// #1204: a tracked record that went missing at Cloudflare is made again by
// the next sync, with the proxy setting it was added with.
func TestSyncRemakesAMissingTrackedRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com", "proxied": true})
	z.mu.Lock()
	z.records = nil
	z.mu.Unlock()
	certs.SyncRecords(ctx)
	recs := z.find("shop.example.com")
	if len(recs) != 1 || recs[0]["content"] != "203.0.113.7" || recs[0]["proxied"] != true {
		t.Fatalf("the missing record was not made again: %v", recs)
	}
}

// #1204 review: domain.adds waiting for a running sync hold no database
// connection, so however many there are, the sync and then every add finish.
// (Waiting inside their transactions, they could take every connection the
// sync needs, and nothing would ever finish.)
func TestManyAddsWaitingForASyncDoNotHang(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	gotten, release := make(chan struct{}), make(chan struct{})
	z.mu.Lock()
	z.gotten, z.releaseGet = gotten, release
	z.mu.Unlock()
	synced := make(chan struct{})
	go func() { certs.SyncRecords(ctx); close(synced) }()
	select {
	case <-gotten: // the sync holds its lock, waiting on Cloudflare
	case <-time.After(10 * time.Second):
		close(release)
		t.Fatal("the sync never reached Cloudflare")
	}
	n := 2*int(f.pool.Config().MaxConns) + 2
	errs := make(chan error, n)
	for i := range n {
		go func() {
			_, err := f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "x" + strings.Repeat("a", i+1) + ".example.com"})
			errs <- err
		}()
	}
	time.Sleep(500 * time.Millisecond) // the adds are all waiting now
	close(release)
	deadline := time.After(60 * time.Second)
	select {
	case <-synced:
	case <-deadline:
		t.Fatal("the sync never finished: the waiting adds hold the connections it needs")
	}
	for range n {
		select {
		case err := <-errs:
			if err != nil {
				t.Errorf("add: %v", err)
			}
		case <-deadline:
			t.Fatal("an add never finished")
		}
	}
}

// #1245 review: a tracked record from before Stackstead kept the proxy
// setting, gone from Cloudflare, is not made again (made unproxied, it could
// expose the server's address), and that is said; one still there has its
// setting learned, so it can be made again later.
func TestMissingRecordWithUnknownProxyIsNotRemade(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "blog.example.com"})
	if _, err := f.pool.Exec(ctx, `update dns_records set proxied = null`); err != nil {
		t.Fatal(err)
	}
	z.setProxied("blog.example.com")
	z.mu.Lock()
	var kept []map[string]any
	for _, r := range z.records {
		if r["name"] != "shop.example.com" {
			kept = append(kept, r)
		}
	}
	z.records = kept
	z.mu.Unlock()
	certs.SyncRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("a record whose proxy setting is not known was made again: %v", recs)
	}
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); !strings.Contains(note, "missing") {
		t.Fatalf("note = %q", note)
	}
	var proxied *bool
	if err := f.pool.QueryRow(ctx, `select proxied from dns_records where host = 'blog.example.com'`).Scan(&proxied); err != nil || proxied == nil || !*proxied {
		t.Fatalf("the setting of a record still there was not learned: %v, %v", proxied, err)
	}
	// Learned, so once gone it comes back proxied, and that is said.
	z.mu.Lock()
	z.records = nil
	z.mu.Unlock()
	certs.SyncRecords(ctx)
	if recs := z.find("blog.example.com"); len(recs) != 1 || recs[0]["proxied"] != true {
		t.Fatalf("blog's record: %v", recs)
	}
	if n := activityCount(t, f, "dns.record_remade", "blog.example.com"); n != 1 {
		t.Fatalf("%d Activity lines for the record made again, want 1", n)
	}
}

// #1245 review: the note on an address is read from the workspace's own
// row only; another workspace's row for the same name (its app address, say)
// carries that workspace's addresses and errors.
func TestRecordNoteIsTheWorkspacesOwn(t *testing.T) {
	f, _, _ := setupZone(t)
	ctx := context.Background()
	other := "0193a0a0-0000-7000-8000-0000000000aa"
	if _, err := f.pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'other')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into dns_records (host, workspace_id, kind, ip, state, detail)
		values ('shop.example.com', $1, 'app', '192.0.2.9', 'failed', 'Cloudflare refused the DNS record: their error')`, other); err != nil {
		t.Fatal(err)
	}
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); note != "" {
		t.Fatalf("another workspace's note was shown: %q", note)
	}
}
