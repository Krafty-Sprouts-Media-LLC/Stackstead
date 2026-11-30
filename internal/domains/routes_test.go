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
	"testing"

	"github.com/google/uuid"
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
}

// reg2 gives the domain actions certificates and Cloudflare.
func (f *fixture) reg2(_ *testing.T, certs *domains.Certs, box *secrets.Box) {
	f.deps.Certs, f.deps.Box, f.deps.CloudflareURL = certs, box, certs.CloudflareURL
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
			if f.deps.Certs == nil {
				return nil, nil
			}
			return f.deps.Certs.Bundles(ctx, q, server)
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
		"shop.example.com":         "already in use",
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
