// Tests for own domains: adding one puts it, and the temporary address, in
// the server's proxy routes; bad hosts are refused; the public address is
// filled in for the app.
package domains_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type recorder struct {
	mu      sync.Mutex
	desired []proto.Desired
}

func (r *recorder) Send(_ context.Context, _ uuid.UUID, typ string, body any) error {
	if typ == proto.TypeDesired {
		r.mu.Lock()
		r.desired = append(r.desired, body.(proto.Desired))
		r.mu.Unlock()
	}
	return nil
}

type fixture struct {
	pool         *pgxpool.Pool
	reg          *actions.Registry
	eng          *deploys.Engine
	hub          *recorder
	deps         *domains.Deps
	ws, srv, web uuid.UUID
	// bundles is what the engine's deploys read certificates from: they
	// run in the background, so a test that swaps Certs must not race them.
	bundles atomic.Pointer[domains.Certs]
}

// setCerts gives the domain actions and the engine's deploys certs (nil: none).
func (f *fixture) setCerts(c *domains.Certs) {
	f.deps.Certs = c
	f.bundles.Store(c)
}

// reg2 gives the domain actions certificates and Cloudflare.
func (f *fixture) reg2(_ *testing.T, certs *domains.Certs, box *secrets.Box) {
	f.setCerts(certs)
	f.deps.Box, f.deps.CloudflareURL = box, certs.CloudflareURL
}

var admin = actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	f := &fixture{pool: pool, reg: actions.NewRegistry(pool), hub: &recorder{}, ws: ws.ID, srv: uuid.Must(uuid.NewV7())}
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name, public_ip) values ($1, $2, 'main-01', '203.0.113.7')`, f.srv, ws.ID)
	f.deps = &domains.Deps{}
	eng, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: pool, Box: box, Hub: f.hub, Routes: domains.Routes,
		Certs: func(ctx context.Context, q db.Querier, server uuid.UUID) ([]proto.CertBundle, error) {
			c := f.bundles.Load()
			if c == nil {
				return nil, nil
			}
			return c.Bundles(ctx, q, server)
		}})
	if err != nil {
		t.Fatal(err)
	}
	f.eng = eng
	projects.RegisterActions(f.reg)
	services.RegisterActions(f.reg)
	f.deps.Push = func(ctx context.Context, server uuid.UUID) { _ = eng.PushDesired(ctx, server, nil) }
	domains.RegisterActions(f.reg, f.deps)
	owner := admin
	owner.Role = tenancy.RoleOwner
	p := f.must(t, owner, "project.create", map[string]any{"name": "Shop"})
	env := f.must(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": f.srv})["id"].(uuid.UUID)
	f.web = f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "web", "image": "nginx", "tag": "1.27", "settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	_, _ = pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, f.web)
	return f
}

func (f *fixture) exec(a actions.Actor, name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

func (f *fixture) must(t *testing.T, a actions.Actor, name string, in any) map[string]any {
	t.Helper()
	out, err := f.exec(a, name, in)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

func TestDomainAdd_RouteInDesired(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "Shop.Example.com", "wwwRedirect": true})
	f.hub.mu.Lock()
	defer f.hub.mu.Unlock()
	if len(f.hub.desired) == 0 {
		t.Fatal("adding a domain did not update the server")
	}
	d := f.hub.desired[len(f.hub.desired)-1]
	alias := proto.UpstreamAlias(d.Services[0]) + ":80"
	var hosts []string
	for _, r := range d.Proxy.Routes {
		hosts = append(hosts, r.Hosts...)
		if !slices.Equal(r.Upstreams, []string{alias}) || !r.ForceHTTPS {
			t.Fatalf("route = %+v, want upstream %s with HTTPS forced", r, alias)
		}
	}
	slices.Sort(hosts)
	// The www switch is its own route now, sending www. to the domain (#1161).
	if !slices.Equal(hosts, []string{"shop.example.com", "web.203-0-113-7.sslip.io", "www.shop.example.com"}) {
		t.Fatalf("hosts = %v", hosts)
	}
	auto, _ := domains.Automatic(context.Background(), f.pool, mustService(t, f))
	if auto["PUBLIC_URL"].Value != "https://shop.example.com" {
		t.Fatalf("PUBLIC_URL = %+v", auto["PUBLIC_URL"])
	}
}

func mustService(t *testing.T, f *fixture) services.Service {
	t.Helper()
	s, err := services.Get(context.Background(), f.pool, admin, f.ws, f.web)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDomainAdd_RefusesBadHosts(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	for host, want := range map[string]string{
		"shop.example.com":         "already on one of your apps",
		"web.203-0-113-7.sslip.io": "temporary address",
		"not a host":               "not a domain name",
		"http://x.example.com/a":   "",
	} {
		_, err := f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": host})
		if want == "" {
			if err != nil {
				t.Errorf("%q = %v, want accepted (the address is tidied)", host, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q = %v, want %q", host, err, want)
		}
	}
}

// A password on any of a service's domains protects its temporary address
// too, or the site is open there (issue #103).
func TestDomainBasicAuth_ProtectsTemporaryAddress(t *testing.T) {
	f := setup(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	f.hub.mu.Lock()
	defer f.hub.mu.Unlock()
	d := f.hub.desired[len(f.hub.desired)-1]
	for _, r := range d.Proxy.Routes {
		if r.BasicAuth == nil || r.BasicAuth.Username != "team" {
			t.Fatalf("route %v is not protected", r.Hosts)
		}
	}
}

// #726: an address's upload limit reaches its route on the server, and a
// limit out of range is refused.
func TestDomainUploadLimit(t *testing.T) {
	f := setup(t)
	added := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	f.must(t, admin, "domain.upload_limit", map[string]any{"id": added["id"], "bytes": 250 << 20})
	limitOf := func() int64 {
		f.hub.mu.Lock()
		defer f.hub.mu.Unlock()
		d := f.hub.desired[len(f.hub.desired)-1]
		for _, r := range d.Proxy.Routes {
			if slices.Contains(r.Hosts, "shop.example.com") {
				return r.MaxBodyBytes
			}
		}
		return -1
	}
	waitFor(t, func() bool { return limitOf() == 250<<20 })
	for _, bad := range []int64{-1, 1000, 11 << 30} {
		if _, err := f.exec(admin, "domain.upload_limit", map[string]any{"id": added["id"], "bytes": bad}); err == nil {
			t.Fatalf("limit %d accepted", bad)
		}
	}
	developer := admin
	developer.Role = tenancy.RoleDeveloper
	if _, err := f.exec(developer, "domain.upload_limit", map[string]any{"id": added["id"], "bytes": 0}); err == nil {
		t.Fatal("a developer changed the upload limit")
	}
	f.must(t, admin, "domain.upload_limit", map[string]any{"id": added["id"], "bytes": 0})
	waitFor(t, func() bool { return limitOf() == 0 })
}

// #1196: a part with no address of its own (a worker) gets its app's public
// address as PUBLIC_URL, so Add an app's BETTER_AUTH_URL=${PUBLIC_URL} is the
// web part's address on web and the worker, and it follows a domain change.
// The app's parts are the worker's deploy group: among several, the one named
// web, else the one with a domain of its own; with no way to tell, none. A
// part in no group, or alone in one, takes no other part's address, which
// may be another app's (#1216).
func TestAutomatic_PartWithoutAddressGetsTheAppsAddress(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var env uuid.UUID
	if err := f.pool.QueryRow(ctx, `select environment_id from services where id = $1`, f.web).Scan(&env); err != nil {
		t.Fatal(err)
	}
	worker := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "worker", "image": "nginx", "tag": "1.27"})["id"].(uuid.UUID)
	auto := func(id uuid.UUID) string {
		t.Helper()
		s, err := services.Get(ctx, f.pool, admin, f.ws, id)
		if err != nil {
			t.Fatal(err)
		}
		a, err := domains.Automatic(ctx, f.pool, s)
		if err != nil {
			t.Fatal(err)
		}
		return a["PUBLIC_URL"].Value
	}
	group := func(name string, ids ...uuid.UUID) {
		t.Helper()
		g := uuid.Must(uuid.NewV7())
		if _, err := f.pool.Exec(ctx, `insert into deploy_groups (id, workspace_id, environment_id, name) values ($1, $2, $3, $4)`, g, f.ws, env, name); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx, `update services set group_id = $1 where id = any($2)`, g, ids); err != nil {
			t.Fatal(err)
		}
	}
	// In no group, web may be another app's: nothing is taken.
	if got := auto(worker); got != "" {
		t.Fatalf("in no group, worker PUBLIC_URL = %q, want none", got)
	}
	group("shop", f.web, worker)
	if got := auto(worker); got != "https://web.203-0-113-7.sslip.io" {
		t.Fatalf("grouped with web, worker PUBLIC_URL = %q, want web's address", got)
	}
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	if got := auto(worker); got != "https://shop.example.com" {
		t.Fatalf("after a domain, worker PUBLIC_URL = %q, want it to follow", got)
	}

	// Add an app's shared BETTER_AUTH_URL=${PUBLIC_URL} is web's address on
	// web and on the worker.
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k1196"))
	if err := variables.Insert(ctx, f.pool, box, f.ws, env, nil, "BETTER_AUTH_URL", "${PUBLIC_URL}", variables.Meta{Version: 1, Expand: true}); err != nil {
		t.Fatal(err)
	}
	resolve := func(id uuid.UUID) variables.Resolved {
		t.Helper()
		s, err := services.Get(ctx, f.pool, admin, f.ws, id)
		if err != nil {
			t.Fatal(err)
		}
		a, err := domains.Automatic(ctx, f.pool, s)
		if err != nil {
			t.Fatal(err)
		}
		r, err := variables.Resolve(ctx, f.pool, box, f.ws, id, a, variables.Next)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, id := range []uuid.UUID{f.web, worker} {
		if got := resolve(id).Env["BETTER_AUTH_URL"]; got != "https://shop.example.com" {
			t.Fatalf("BETTER_AUTH_URL = %q, want web's address on web and worker", got)
		}
	}

	// #1216: the same typed on the worker itself, as the dashboard sends it
	// (no "expand"), is filled in: variable.set works it out with the same
	// rule as the deploy.
	variables.RegisterActions(f.reg, box, variables.Options{Automatic: func(ctx context.Context, tx pgx.Tx, ws, id uuid.UUID) (map[string]variables.Automatic, error) {
		s, err := services.Get(ctx, tx, admin, ws, id)
		if err != nil {
			return nil, err
		}
		return domains.Automatic(ctx, tx, s)
	}})
	out := f.must(t, admin, "variable.set", map[string]any{"environmentId": env, "serviceId": worker, "name": "LINKS", "value": "${PUBLIC_URL}/l"})
	if out["expand"] != true {
		t.Fatalf("a worker's own ${PUBLIC_URL} answers expand %v, want it filled in", out["expand"])
	}
	if got := resolve(worker).Env["LINKS"]; got != "https://shop.example.com/l" {
		t.Fatalf("worker LINKS = %q, want web's address", got)
	}

	// Another app's web part in the same environment: a worker of no group
	// is never given its address, and its deploy would be held (#1216).
	other := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "blog", "image": "nginx", "tag": "1.27", "settings": map[string]any{"port": 8080}})["id"].(uuid.UUID)
	group("blog", other)
	loose := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "mailer", "image": "nginx", "tag": "1.27"})["id"].(uuid.UUID)
	if r := resolve(loose); r.Env["BETTER_AUTH_URL"] != "" || len(r.NoAppAddress) != 1 || r.NoAppAddress[0] != "BETTER_AUTH_URL" {
		t.Fatalf("a worker in no group: BETTER_AUTH_URL = %q, NoAppAddress = %v; want none, named", r.Env["BETTER_AUTH_URL"], r.NoAppAddress)
	}
	group("alone", loose)
	if got := auto(loose); got != "" {
		t.Fatalf("alone in a group, PUBLIC_URL = %q, want none", got)
	}

	// Several parts with an address in its group: the part named web, even
	// when another has a domain of its own.
	api := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "api", "image": "nginx", "tag": "1.27", "settings": map[string]any{"port": 8080}})["id"].(uuid.UUID)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": api, "host": "api.example.com"})
	group("shop2", f.web, api, worker)
	if got := auto(worker); got != "https://shop.example.com" {
		t.Fatalf("beside api, worker PUBLIC_URL = %q, want web's", got)
	}
	if got := auto(api); got != "https://api.example.com" {
		t.Fatalf("api keeps its own address, got %q", got)
	}
	// With no web, the one with a domain of its own.
	a0 := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "admin0", "image": "nginx", "tag": "1.27", "settings": map[string]any{"port": 8080}})["id"].(uuid.UUID)
	group("api-admin", api, a0, worker)
	if got := auto(worker); got != "https://api.example.com" {
		t.Fatalf("grouped with api and admin, worker PUBLIC_URL = %q, want api's domain", got)
	}
	// Nothing to tell two parts apart: none is guessed.
	a1 := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "admin", "image": "nginx", "tag": "1.27", "settings": map[string]any{"port": 8080}})["id"].(uuid.UUID)
	a2 := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "admin2", "image": "nginx", "tag": "1.27", "settings": map[string]any{"port": 8080}})["id"].(uuid.UUID)
	group("admins", a1, a2, worker)
	if got := auto(worker); got != "" {
		t.Fatalf("with two parts and no way to tell, worker PUBLIC_URL = %q, want none", got)
	}
}
