// Tests for the DNS records Stackstead makes: an app-domain address whose
// record is not Stackstead's is not shown (#562), and records left behind
// are removed only while they are Stackstead's and point at its IP (#559).
package domains_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// zoneCF is a Cloudflare with zone example.com that keeps its records.
type zoneCF struct {
	mu      sync.Mutex
	records []map[string]any
	n       int
	// failDeletes and failPatches make that many deletes or changes fail
	// with a server error.
	failDeletes, failPatches, failPosts, failGets int
	// patched, when set, is told of the next change of a record's address,
	// and the answer waits for release: a move held after Cloudflare took it.
	patched, release chan struct{}
	// gotten, when set, is told of the next look-up of a name's records,
	// which waits for releaseGet before it is answered.
	gotten, releaseGet chan struct{}
}

func (z *zoneCF) find(name string) []map[string]any {
	z.mu.Lock()
	defer z.mu.Unlock()
	var out []map[string]any
	for _, r := range z.records {
		if r["name"] == name {
			out = append(out, r)
		}
	}
	return out
}

func (z *zoneCF) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Path == "/zones/z1/dns_records" {
		z.mu.Lock()
		gotten, release := z.gotten, z.releaseGet
		z.gotten = nil
		z.mu.Unlock()
		if gotten != nil {
			close(gotten)
			<-release
		}
	}
	z.serve(w, r)
	if r.Method != http.MethodPatch {
		return
	}
	z.mu.Lock()
	patched, release := z.patched, z.release
	z.patched = nil
	z.mu.Unlock()
	if patched != nil {
		close(patched)
		<-release // the answer is held until the test lets it go
	}
}

func (z *zoneCF) serve(w http.ResponseWriter, r *http.Request) {
	z.mu.Lock()
	defer z.mu.Unlock()
	ok := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": v}) }
	switch {
	case r.URL.Path == "/user/tokens/verify":
		ok(map[string]any{"status": "active"})
	case r.URL.Path == "/zones":
		ok([]map[string]any{{"id": "z1", "name": "example.com"}})
	case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodGet && z.failGets > 0:
		z.failGets--
		w.WriteHeader(http.StatusInternalServerError)
	case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodGet:
		out := []map[string]any{}
		for _, rec := range z.records {
			if rec["name"] == r.URL.Query().Get("name") {
				out = append(out, rec)
			}
		}
		ok(out)
	case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodPost:
		if z.failPosts > 0 {
			z.failPosts--
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var rec map[string]any
		_ = json.NewDecoder(r.Body).Decode(&rec)
		z.n++
		rec["id"] = "r" + strconv.Itoa(z.n)
		z.records = append(z.records, rec)
		ok(rec)
	case strings.HasPrefix(r.URL.Path, "/zones/z1/dns_records/"):
		id := strings.TrimPrefix(r.URL.Path, "/zones/z1/dns_records/")
		for i, rec := range z.records {
			if rec["id"] != id {
				continue
			}
			if r.Method == http.MethodDelete {
				if z.failDeletes > 0 {
					z.failDeletes--
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				z.records = append(z.records[:i], z.records[i+1:]...)
			} else {
				if z.failPatches > 0 {
					z.failPatches--
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				var patch map[string]any
				_ = json.NewDecoder(r.Body).Decode(&patch)
				for k, v := range patch {
					rec[k] = v
				}
			}
			ok(rec)
			return
		}
		w.WriteHeader(404)
	default:
		ok(map[string]any{})
	}
}

func setupZone(t *testing.T) (*fixture, *domains.Certs, *zoneCF) {
	t.Helper()
	f := setup(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k3"))
	z := &zoneCF{}
	srv := httptest.NewServer(z)
	t.Cleanup(srv.Close)
	certs := &domains.Certs{Pool: f.pool, Box: box, Issuer: &fakeIssuer{}, CloudflareURL: srv.URL, Logf: t.Logf,
		Push: func(ctx context.Context, server uuid.UUID) { _ = f.eng.PushDesired(ctx, server, nil) }}
	integrations.RegisterActions(f.reg, box, integrations.Options{Registry: registry.Client{Insecure: true, AllowPrivate: true}, CloudflareURL: srv.URL})
	f.reg2(t, certs, box)
	f.must(t, admin, "integration.cloudflare.add", map[string]any{"name": "main", "token": "cf-token"})
	return f, certs, z
}

func TestAppDomainNotOursShowsTheWorkingAddress(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	// Someone else's record already holds the app's name under the app domain.
	z.records = append(z.records, map[string]any{"id": "theirs", "type": "A", "name": "web.apps.example.com", "content": "198.51.100.40", "comment": ""})
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	s, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	host, note := domains.TemporaryWithNote(ctx, f.pool, s)
	if host != "web.203-0-113-7.sslip.io" || !strings.Contains(note, "did not make") || !strings.Contains(note, "web.apps.example.com") {
		t.Fatalf("with someone else's record: %q, %q", host, note)
	}
	// Once that record is gone, Stackstead makes its own, and the app-domain
	// address is the app's address.
	z.mu.Lock()
	z.records = nil
	z.mu.Unlock()
	certs.SyncAppRecords(ctx)
	if host, note := domains.TemporaryWithNote(ctx, f.pool, s); host != "web.apps.example.com" || note != "" {
		t.Fatalf("with Stackstead's record: %q, %q", host, note)
	}
	if recs := z.find("web.apps.example.com"); len(recs) != 1 || recs[0]["content"] != "203.0.113.7" {
		t.Fatalf("records = %v", recs)
	}
	// The app stops having an address: its record goes.
	if _, err := f.pool.Exec(ctx, `update services set settings = settings || '{"port":0}', live_settings = live_settings || '{"port":0}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 0 {
		t.Fatalf("the record of an app with no address is left: %v", recs)
	}
}

func TestRemovedDomainLosesOnlyItsOwnRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	gone := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	moved := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "blog.example.com"})
	if len(z.find("shop.example.com")) != 1 || len(z.find("blog.example.com")) != 1 {
		t.Fatalf("records were not made: %v", z.records)
	}
	// The owner pointed blog somewhere else by hand: it is theirs now.
	z.mu.Lock()
	for _, r := range z.records {
		if r["name"] == "blog.example.com" {
			r["content"] = "198.51.100.77"
		}
	}
	z.mu.Unlock()
	f.must(t, admin, "domain.remove", map[string]any{"id": gone["id"]})
	f.must(t, admin, "domain.remove", map[string]any{"id": moved["id"]})
	certs.SweepDomainRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("a removed domain's record is left: %v", recs)
	}
	if recs := z.find("blog.example.com"); len(recs) != 1 {
		t.Fatalf("a record the owner changed was removed: %v", recs)
	}
}

// #1140: a server whose address changes from IPv4 to IPv6 keeps its domains'
// records: Stackstead's A record becomes an AAAA record at the new address,
// never forgotten (a forgotten record left on an old address is a takeover).
func TestDomainRecordMovesAcrossAddressFamilies(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if recs := z.find("shop.example.com"); len(recs) != 1 || recs[0]["type"] != "A" {
		t.Fatalf("records = %v", recs)
	}
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::7' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	recs := z.find("shop.example.com")
	if len(recs) != 1 || recs[0]["type"] != "AAAA" || recs[0]["content"] != "2001:db8::7" {
		t.Fatalf("after the move to IPv6: %v", recs)
	}
	var ip string
	if err := f.pool.QueryRow(ctx, `select ip from dns_records where host = 'shop.example.com'`).Scan(&ip); err != nil || ip != "2001:db8::7" {
		t.Fatalf("Stackstead no longer tracks the record (ip %q, %v)", ip, err)
	}
}

// #1140: a record the owner pointed elsewhere by hand is theirs (#559): an
// address change does not move it back.
func TestDomainRecordTheOwnerRepointedIsNotMoved(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.mu.Lock()
	for _, r := range z.records {
		if r["name"] == "shop.example.com" {
			r["content"] = "198.51.100.77"
		}
	}
	z.mu.Unlock()
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '203.0.113.8' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 1 || recs[0]["content"] != "198.51.100.77" {
		t.Fatalf("the owner's record was moved: %v", recs)
	}
}

// #1155 review: when the old record's delete fails during a move to the other
// family, nothing forgets it: the next sync deletes it, and only then does
// Stackstead track the new address.
func TestDomainRecordMoveRetriesAFailedDelete(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if _, err := f.pool.Exec(ctx, `update servers set public_ip = '2001:db8::7' where id = $1`, f.srv); err != nil {
		t.Fatal(err)
	}
	z.mu.Lock()
	z.failDeletes = 1
	z.mu.Unlock()
	certs.SyncAppRecords(ctx) // the AAAA is made, the A's delete fails
	certs.SyncAppRecords(ctx) // tried again
	recs := z.find("shop.example.com")
	if len(recs) != 1 || recs[0]["type"] != "AAAA" {
		t.Fatalf("a record was left on the old address: %v", recs)
	}
	var ip string
	if err := f.pool.QueryRow(ctx, `select ip from dns_records where host = 'shop.example.com'`).Scan(&ip); err != nil || ip != "2001:db8::7" {
		t.Fatalf("tracking ip %q (%v)", ip, err)
	}
}

// #1376: a part with no name it may answer at (every form held) has no
// record, and it no longer stops the workspace's stale records going.
func TestNamelessPartDoesNotStopTheSweep(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 1 {
		t.Fatalf("records = %v", recs)
	}
	// Blog's api can have no name: web holds every form of it.
	blog, _, api := f.app(t, "Blog", "production", "api")
	id := api.String()
	for _, l := range []string{"api", "api-" + short(blog), "api-" + id[len(id)-8:]} {
		if _, err := f.pool.Exec(ctx, `insert into address_labels (workspace_id, label, service_id, kept) values ($1, $2, $3, true)`, f.ws, l, f.web); err != nil {
			t.Fatal(err)
		}
	}
	// web stops having an address: its record is stale.
	if _, err := f.pool.Exec(ctx, `update services set settings = settings || '{"port":0}', live_settings = live_settings || '{"port":0}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 0 {
		t.Fatalf("a nameless part kept a stale record: %v", recs)
	}
}

// #1376: a renamed part with no name of its new one keeps only the record
// of the label it still has stored; other stale records still go.
func TestRenamedNamelessPartKeepsOnlyItsOwnRecord(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	_, _, api := f.app(t, "Blog", "production", "api")
	certs.SyncAppRecords(ctx)
	if len(z.find("web.apps.example.com")) != 1 || len(z.find("api.apps.example.com")) != 1 {
		t.Fatalf("records = %v", z.records)
	}
	// web becomes site, every form of which another part holds; its
	// stored label stays web.
	var project uuid.UUID
	if err := f.pool.QueryRow(ctx, `select e.project_id from services s join environments e on e.id = s.environment_id where s.id = $1`, f.web).Scan(&project); err != nil {
		t.Fatal(err)
	}
	id := f.web.String()
	for _, l := range []string{"site", "site-" + short(project), "site-" + id[len(id)-8:]} {
		if _, err := f.pool.Exec(ctx, `insert into address_labels (workspace_id, label, service_id, kept) values ($1, $2, $3, true)`, f.ws, l, api); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.pool.Exec(ctx, `update services set name = 'site' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	// api stops having an address: its record is stale.
	if _, err := f.pool.Exec(ctx, `update services set settings = settings || '{"port":0}', live_settings = live_settings || '{"port":0}' where id = $1`, api); err != nil {
		t.Fatal(err)
	}
	certs.SyncAppRecords(ctx)
	if recs := z.find("api.apps.example.com"); len(recs) != 0 {
		t.Fatalf("a renamed nameless part kept another stale record: %v", recs)
	}
	if recs := z.find("web.apps.example.com"); len(recs) != 1 {
		t.Fatalf("the renamed part's own record went: %v", z.records)
	}
}
