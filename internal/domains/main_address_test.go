// Tests for an app's main address (#1089, #1161): one address is main, the
// others send visitors to it or serve the app too, the Stackstead address is
// never lost, and www works both ways.
package domains_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const tempHost = "web.203-0-113-7.sslip.io"

// routes pushes the server's desired state again and returns its proxy
// routes by host.
func (f *fixture) routes(t *testing.T) map[string]proto.Route {
	t.Helper()
	if err := f.eng.PushDesired(context.Background(), f.srv, nil); err != nil {
		t.Fatal(err)
	}
	f.hub.mu.Lock()
	defer f.hub.mu.Unlock()
	out := map[string]proto.Route{}
	for _, r := range f.hub.desired[len(f.hub.desired)-1].Proxy.Routes {
		for _, h := range r.Hosts {
			if _, dup := out[h]; dup {
				t.Fatalf("two routes for %s", h)
			}
			out[h] = r
		}
	}
	return out
}

// certified reports a working HTTPS certificate for hosts, as the proxy would.
func (f *fixture) certified(t *testing.T, hosts ...string) bool {
	t.Helper()
	var cs []proto.CertState
	for _, h := range hosts {
		cs = append(cs, proto.CertState{Host: h, Issuer: "Let's Encrypt", NotAfter: time.Now().Add(60 * 24 * time.Hour)})
	}
	return domains.SaveCerts(context.Background(), f.pool, f.srv, cs)
}

func (f *fixture) roleOf(t *testing.T, host string) string {
	t.Helper()
	var role string
	if err := f.pool.QueryRow(context.Background(), `select role from domains where host = $1`, host).Scan(&role); err != nil {
		t.Fatal(err)
	}
	return role
}

// The first own domain is the main address; the Stackstead address keeps
// serving until that domain has its certificate, then sends visitors there.
func TestMainAddress_FirstDomainIsMainAndStacksteadAddressFollows(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if got := f.roleOf(t, "shop.example.com"); got != "main" {
		t.Fatalf("first domain role = %q, want main", got)
	}
	r := f.routes(t)
	if r[tempHost].RedirectTo != "" || len(r[tempHost].Upstreams) == 0 {
		t.Fatalf("before the certificate the Stackstead address must serve: %+v", r[tempHost])
	}
	if !f.certified(t, "shop.example.com") {
		t.Fatal("the main address became ready but SaveCerts did not say a push is due")
	}
	if f.certified(t, "shop.example.com") {
		t.Fatal("an unchanged certificate asked for another push")
	}
	r = f.routes(t)
	if r[tempHost].RedirectTo != "shop.example.com" || !r[tempHost].ForceHTTPS {
		t.Fatalf("Stackstead address = %+v, want a redirect to shop.example.com after HTTPS", r[tempHost])
	}
	if r["shop.example.com"].RedirectTo != "" {
		t.Fatalf("main address redirects: %+v", r["shop.example.com"])
	}
	// The domain's certificate breaks: the Stackstead address serves again.
	if !domains.SaveCerts(context.Background(), f.pool, f.srv, []proto.CertState{{Host: "shop.example.com", LastError: "no certificate"}}) {
		t.Fatal("a broken main address did not ask for a push")
	}
	if r = f.routes(t); r[tempHost].RedirectTo != "" {
		t.Fatalf("Stackstead address still redirects to a broken domain: %+v", r[tempHost])
	}
}

// Later domains redirect by default; "serves" serves the app too; any
// address can be made main and the old main then redirects to it.
func TestMainAddress_RolesAndSwitchingMain(t *testing.T) {
	f := setup(t)
	a := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "a.example.com"})
	b := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "b.example.com"})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "c.example.com", "role": "serves"})
	if f.roleOf(t, "b.example.com") != "redirect" || f.roleOf(t, "c.example.com") != "serves" {
		t.Fatalf("roles = b %s, c %s", f.roleOf(t, "b.example.com"), f.roleOf(t, "c.example.com"))
	}
	f.certified(t, "a.example.com", "b.example.com")
	r := f.routes(t)
	if r["b.example.com"].RedirectTo != "a.example.com" || r["c.example.com"].RedirectTo != "" || r["a.example.com"].RedirectTo != "" {
		t.Fatalf("routes = %+v", r)
	}

	f.must(t, admin, "domain.set_role", map[string]any{"id": b["id"], "role": "main"})
	if f.roleOf(t, "a.example.com") != "redirect" || f.roleOf(t, "b.example.com") != "main" {
		t.Fatal("making b main did not make a redirect")
	}
	r = f.routes(t)
	if r["a.example.com"].RedirectTo != "b.example.com" || r[tempHost].RedirectTo != "b.example.com" || r["b.example.com"].RedirectTo != "" {
		t.Fatalf("after the switch = %+v", r)
	}
	// The main address cannot stop being main by itself.
	if _, err := f.exec(admin, "domain.set_role", map[string]any{"id": b["id"], "role": "redirect"}); err == nil || !strings.Contains(err.Error(), "main") {
		t.Fatalf("demoting the main address = %v", err)
	}
	if _, err := f.exec(admin, "domain.set_role", map[string]any{"id": a["id"], "role": "elsewhere"}); err == nil {
		t.Fatal("an unknown role was accepted")
	}
}

// One main address per app, enforced by the database itself.
func TestMainAddress_SecondMainRefusedByDatabase(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "a.example.com"})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "b.example.com"})
	_, err := f.pool.Exec(context.Background(), `update domains set role = 'main' where host = 'b.example.com'`)
	if err == nil || !strings.Contains(err.Error(), "domains_one_main") {
		t.Fatalf("a second main = %v, want the database to refuse it", err)
	}
	if _, err := f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "c.example.com", "role": "main"}); err != nil {
		t.Fatalf("adding a new main = %v, want the old main to step down", err)
	}
	if f.roleOf(t, "a.example.com") != "redirect" || f.roleOf(t, "c.example.com") != "main" {
		t.Fatal("adding c as main did not make a redirect")
	}
}

// The Stackstead address can be the main one; it can never be removed, and
// it becomes main again when the main domain goes.
func TestMainAddress_StacksteadAddress(t *testing.T) {
	f := setup(t)
	a := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "a.example.com"})
	f.certified(t, "a.example.com")

	// While it is main, it cannot be set to redirect or serve.
	f.must(t, admin, "domain.set_role", map[string]any{"serviceId": f.web, "role": "main"})
	if f.roleOf(t, "a.example.com") != "redirect" {
		t.Fatal("the domain did not step down")
	}
	r := f.routes(t)
	if r["a.example.com"].RedirectTo != tempHost || r[tempHost].RedirectTo != "" {
		t.Fatalf("with the Stackstead address main = %+v", r)
	}
	auto, _ := domains.Automatic(context.Background(), f.pool, mustService(t, f))
	if auto["PUBLIC_URL"].Value != "https://"+tempHost {
		t.Fatalf("PUBLIC_URL = %+v, want the main address", auto["PUBLIC_URL"])
	}
	if _, err := f.exec(admin, "domain.set_role", map[string]any{"serviceId": f.web, "role": "redirect"}); err == nil {
		t.Fatal("the main Stackstead address was set to redirect")
	}

	// Back to the domain; the Stackstead address can serve the app too.
	f.must(t, admin, "domain.set_role", map[string]any{"id": a["id"], "role": "main"})
	f.must(t, admin, "domain.set_role", map[string]any{"serviceId": f.web, "role": "serves"})
	if r = f.routes(t); r[tempHost].RedirectTo != "" {
		t.Fatalf("serving Stackstead address redirects: %+v", r[tempHost])
	}
	f.must(t, admin, "domain.set_role", map[string]any{"serviceId": f.web, "role": "redirect"})
	if r = f.routes(t); r[tempHost].RedirectTo != "a.example.com" {
		t.Fatalf("Stackstead address = %+v", r[tempHost])
	}

	// There is nothing to remove it with: no domain has its id.
	if _, err := f.exec(admin, "domain.remove", map[string]any{"id": f.web}); err == nil {
		t.Fatal("the Stackstead address was removed")
	}
	// Removing the main domain leaves the Stackstead address main, serving.
	f.must(t, admin, "domain.remove", map[string]any{"id": a["id"]})
	if r = f.routes(t); r[tempHost].RedirectTo != "" || len(r[tempHost].Upstreams) == 0 {
		t.Fatalf("Stackstead address after the main domain went = %+v", r[tempHost])
	}
}

// Removing the main domain makes the oldest other own domain main.
func TestMainAddress_RemovingMainPromotesNext(t *testing.T) {
	f := setup(t)
	a := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "a.example.com"})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "b.example.com"})
	f.must(t, admin, "domain.remove", map[string]any{"id": a["id"]})
	if f.roleOf(t, "b.example.com") != "main" {
		t.Fatal("b did not become main")
	}
}

// A domain with a path prefix is only part of a site, so it cannot be main.
func TestMainAddress_PathPrefixCannotBeMain(t *testing.T) {
	f := setup(t)
	p := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "example.com", "pathPrefix": "/shop"})
	if f.roleOf(t, "example.com") == "main" {
		t.Fatal("a path-prefixed domain became main")
	}
	if _, err := f.exec(admin, "domain.set_role", map[string]any{"id": p["id"], "role": "main"}); err == nil {
		t.Fatal("a path-prefixed domain was made main")
	}
}

// #1161: www works both ways. The www switch on example.com sends
// www.example.com to it; on www.example.com it sends example.com there.
func TestMainAddress_WWWBothWays(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "www.example.com", "wwwRedirect": true})
	r := f.routes(t)
	if r["example.com"].RedirectTo != "www.example.com" || !r["example.com"].ForceHTTPS || r["example.com"].ServiceID != f.web.String() {
		t.Fatalf("bare name = %+v, want a redirect to www", r["example.com"])
	}
	if r["www.example.com"].RedirectTo != "" || r["www.example.com"].WWWRedirect {
		t.Fatalf("www name = %+v", r["www.example.com"])
	}

	g := setup(t)
	g.must(t, admin, "domain.add", map[string]any{"serviceId": g.web, "host": "example.org", "wwwRedirect": true})
	r = g.routes(t)
	if r["www.example.org"].RedirectTo != "example.org" || r["example.org"].RedirectTo != "" {
		t.Fatalf("www twin = %+v", r)
	}
	// A twin of a redirecting address goes straight to the main one.
	g.must(t, admin, "domain.add", map[string]any{"serviceId": g.web, "host": "old.example.org", "wwwRedirect": true})
	g.certified(t, "example.org")
	if r = g.routes(t); r["www.old.example.org"].RedirectTo != "example.org" {
		t.Fatalf("twin of a redirect = %+v", r["www.old.example.org"])
	}
}

// A role change from another workspace finds nothing.
func TestMainAddress_OtherWorkspaceNotFound(t *testing.T) {
	f := setup(t)
	a := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "a.example.com"})
	other, err := tenancy.NewStore(f.pool).CreateWorkspace(context.Background(), f.pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []map[string]any{{"id": a["id"], "role": "redirect"}, {"serviceId": f.web, "role": "main"}} {
		raw, _ := json.Marshal(in)
		if _, err := f.reg.Execute(context.Background(), "domain.set_role", actions.Call{Actor: admin, WorkspaceID: other.ID, Input: raw}); !errors.Is(err, projects.ErrNotFound) {
			t.Errorf("%v from another workspace = %v, want not found", in, err)
		}
	}
	if f.roleOf(t, "a.example.com") != "main" {
		t.Fatal("another workspace changed the role")
	}
}

// A main address that is not a plain host name (a wildcard, or a host that
// came in unchecked) never becomes a redirect target, and cannot be made
// main: one bad target would stop the proxy for the whole server.
func TestMainAddress_BadHostIsNeverATarget(t *testing.T) {
	f := setup(t)
	_, err := f.pool.Exec(context.Background(), `insert into domains (id, workspace_id, service_id, host, role) values ($1, $2, $3, '*.example.com', 'serves')`,
		uuid.Must(uuid.NewV7()), f.ws, f.web)
	if err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	_ = f.pool.QueryRow(context.Background(), `select id from domains where host = '*.example.com'`).Scan(&id)
	if _, err := f.exec(admin, "domain.set_role", map[string]any{"id": id, "role": "main"}); err == nil {
		t.Fatal("a wildcard was made main")
	}
	_, _ = f.pool.Exec(context.Background(), `update domains set role = 'main' where id = $1`, id)
	f.certified(t, "*.example.com")
	if r := f.routes(t); r[tempHost].RedirectTo != "" {
		t.Fatalf("Stackstead address redirects to a wildcard: %+v", r[tempHost])
	}
}

// The www twin is skipped when another app has that name as its own domain.
func TestMainAddress_WWWTwinOfAnotherApp(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "example.com"})
	var env uuid.UUID
	_ = f.pool.QueryRow(context.Background(), `select environment_id from services where id = $1`, f.web).Scan(&env)
	api := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "api", "image": "nginx", "tag": "1.27", "settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	_, _ = f.pool.Exec(context.Background(), `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, api)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": api, "host": "www.example.com", "wwwRedirect": true})
	r := f.routes(t) // fails on two routes for one host
	if r["example.com"].ServiceID != f.web.String() || r["example.com"].RedirectTo != "" {
		t.Fatalf("example.com = %+v, want web's own route", r["example.com"])
	}
}

// #1174: removing the main domain promotes only a host that the migration
// would have made main: a plain host name, never a wildcard or a host that
// came in unchecked (an import). Those are skipped for the next good one.
func TestMainAddress_RemovingMainSkipsBadHosts(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "a.example.com"})
	for i, h := range []string{"*.example.com", "bad_host.example.com"} {
		if _, err := f.pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host, role, created_at)
			values ($1, $2, $3, $4, 'serves', now() + make_interval(secs => $5))`, uuid.Must(uuid.NewV7()), f.ws, f.web, h, i+1); err != nil {
			t.Fatal(err)
		}
	}
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "c.example.com"})
	_, _ = f.pool.Exec(ctx, `update domains set created_at = now() + interval '1 minute' where host = 'c.example.com'`)
	f.must(t, admin, "domain.remove", map[string]any{"id": a["id"]})
	for _, h := range []string{"*.example.com", "bad_host.example.com"} {
		if f.roleOf(t, h) == "main" {
			t.Fatalf("%s became main", h)
		}
	}
	if f.roleOf(t, "c.example.com") != "main" {
		t.Fatalf("c.example.com = %s, want main", f.roleOf(t, "c.example.com"))
	}

	// With only bad hosts left, the Stackstead address is main.
	var c uuid.UUID
	_ = f.pool.QueryRow(ctx, `select id from domains where host = 'c.example.com'`).Scan(&c)
	f.must(t, admin, "domain.remove", map[string]any{"id": c})
	var mains int
	_ = f.pool.QueryRow(ctx, `select count(*) from domains where service_id = $1 and role = 'main'`, f.web).Scan(&mains)
	if mains != 0 {
		t.Fatalf("%d own domains are main, want the Stackstead address", mains)
	}
}

// #1174: domain.set_role and domain.remove on the same app take their row
// locks in one order, so running them at once never deadlocks (Postgres
// would abort one with a raw error). Each either succeeds or says plainly
// why not.
func TestMainAddress_SetRoleAndRemoveTogether(t *testing.T) {
	f := setup(t)
	for round := 0; round < 20; round++ {
		f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": fmt.Sprintf("a%d.example.com", round)})
		b := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": fmt.Sprintf("b%d.example.com", round)})
		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, errs[0] = f.exec(admin, "domain.set_role", map[string]any{"id": b["id"], "role": "main"})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, errs[1] = f.exec(admin, "domain.remove", map[string]any{"id": b["id"]})
		}()
		close(start)
		wg.Wait()
		for _, err := range errs {
			if err == nil || errors.Is(err, projects.ErrNotFound) {
				continue
			}
			var inv *actions.InvalidError
			if errors.As(err, &inv) {
				continue
			}
			t.Fatalf("round %d: %v", round, err)
		}
		// Clean up for the next round.
		_, _ = f.pool.Exec(context.Background(), `delete from domains where service_id = $1`, f.web)
	}
}

// #1179: the www twin of a path-prefixed domain keeps the prefix, so a
// helper that does not know RedirectTo serves the app on www only under
// the prefix, never for the whole host.
func TestWWWTwinOfAPathPrefixKeepsThePrefix(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "example.com", "pathPrefix": "/shop", "wwwRedirect": true})
	w, ok := f.routes(t)["www.example.com"]
	if !ok {
		t.Fatal("no www twin")
	}
	if w.PathPrefix != "/shop" || w.RedirectTo != "example.com" {
		t.Fatalf("www twin = %+v, want a redirect under /shop only", w)
	}
}
