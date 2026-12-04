// #1351: a part's bare Stackstead address follows the copy marked
// production, not the copy's name. Moving the mark lists what moves and
// waits for the owner's "Move production" with the list's hash; at the
// upgrade, a marked copy's old address keeps answering.
package domains_test

import (
	"context"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// moveDNS answers CNAME lookups for own domains.
type moveDNS map[string]string

func (m moveDNS) LookupHost(_ context.Context, host string) ([]string, error) {
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func (m moveDNS) LookupCNAME(_ context.Context, host string) (string, error) {
	if c, ok := m[host]; ok {
		return c + ".", nil
	}
	return host + ".", nil
}

// twoCopies gives the fixture's app (Shop, its "production" copy with web on
// main-01) a second copy, "live", with its own web on another server.
type twoCopies struct {
	project, prodEnv, liveEnv, liveWeb, liveSrv uuid.UUID
}

func (f *fixture) twoCopies(t *testing.T) twoCopies {
	t.Helper()
	ctx := context.Background()
	var c twoCopies
	if err := f.pool.QueryRow(ctx, `select e.project_id, e.id from services s join environments e on e.id = s.environment_id where s.id = $1`, f.web).
		Scan(&c.project, &c.prodEnv); err != nil {
		t.Fatal(err)
	}
	c.liveSrv = uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into servers (id, workspace_id, name, public_ip) values ($1, $2, 'live-01', '203.0.113.8')`, c.liveSrv, f.ws); err != nil {
		t.Fatal(err)
	}
	owner := admin
	owner.Role = tenancy.RoleOwner
	c.liveEnv = f.must(t, owner, "environment.create", map[string]any{"projectId": c.project, "name": "live", "serverId": c.liveSrv})["id"].(uuid.UUID)
	c.liveWeb = f.must(t, admin, "service.create", map[string]any{"environmentId": c.liveEnv, "name": "web", "image": "nginx", "tag": "1.27",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	return c
}

func (f *fixture) temporary(t *testing.T, svc uuid.UUID) string {
	t.Helper()
	s, err := services.Get(context.Background(), f.pool, admin, f.ws, svc)
	if err != nil {
		t.Fatal(err)
	}
	return domains.Temporary(context.Background(), f.pool, s)
}

func (f *fixture) mark(t *testing.T, project, env uuid.UUID) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `update projects set production_env_id = $2 where id = $1`, project, env); err != nil {
		t.Fatal(err)
	}
}

func TestAddress_BareFollowsTheMark(t *testing.T) {
	f := setup(t)
	c := f.twoCopies(t)
	if got := f.temporary(t, f.web); got != "web.203-0-113-7.sslip.io" {
		t.Fatalf("production copy before the move = %q", got)
	}
	f.mark(t, c.project, c.liveEnv)
	// The copy named production but not marked is a copy like any other.
	if got := f.temporary(t, f.web); got != "web-production.203-0-113-7.sslip.io" {
		t.Fatalf("copy named production, not marked = %q, want web-production…", got)
	}
	if got := f.temporary(t, c.liveWeb); got != "web.203-0-113-8.sslip.io" {
		t.Fatalf("marked copy named live = %q, want the bare address", got)
	}
	if _, err := f.pool.Exec(context.Background(), `update workspaces set app_domain = 'shop.app' where id = $1`, f.ws); err != nil {
		t.Fatal(err)
	}
	if got := f.temporary(t, c.liveWeb); got != "web.shop.app" {
		t.Fatalf("marked copy under the app domain = %q", got)
	}
	if got := f.temporary(t, f.web); got != "web-production.shop.app" {
		t.Fatalf("unmarked copy under the app domain = %q", got)
	}
}

func TestTakenNamesAndClashReadTheMark(t *testing.T) {
	f := setup(t)
	c := f.twoCopies(t)
	ctx := context.Background()
	f.mark(t, c.project, c.liveEnv)
	owner := admin
	owner.Role = tenancy.RoleOwner
	if _, err := f.pool.Exec(ctx, `delete from services where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	f.must(t, admin, "service.create", map[string]any{"environmentId": c.prodEnv, "name": "api", "image": "nginx", "tag": "1", "settings": map[string]any{"port": 80}})
	taken, err := apps.TakenNames(ctx, f.pool, f.ws)
	if err != nil || !slices.Equal(taken, []string{"web"}) {
		t.Fatalf("taken = %v %v, want only the marked copy's web", taken, err)
	}
	// Another app's production copy, whatever its name, shares the bare
	// address space with Shop's marked copy: its newer web gets the short id.
	p := f.must(t, owner, "project.create", map[string]any{"name": "Blog"})
	env := f.must(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "main", "serverId": f.srv})["id"].(uuid.UUID)
	blogWeb := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "web", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	pid := p["id"].(uuid.UUID).String()
	if got := f.temporary(t, blogWeb); got != "web-"+pid[len(pid)-6:]+".203-0-113-7.sslip.io" {
		t.Fatalf("Blog's web = %q, want its short id: Shop's production web is older", got)
	}
}

func TestMoveProduction_ListsWhatMoves(t *testing.T) {
	f := setup(t)
	c := f.twoCopies(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "direct.example.com"})
	dns := moveDNS{"shop.example.com": "web.shop.app"}

	// Without an app domain: sslip.io addresses, each new one a certificate.
	plan, err := domains.PlanProductionMove(ctx, f.pool, dns, f.ws, c.project, c.liveEnv)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"web.203-0-113-7.sslip.io": "web-production.203-0-113-7.sslip.io", "web-live.203-0-113-8.sslip.io": "web.203-0-113-8.sslip.io"}
	if len(plan.Addresses) != 2 {
		t.Fatalf("addresses = %+v", plan.Addresses)
	}
	for _, a := range plan.Addresses {
		if want[a.From] != a.To || a.Part != "web" {
			t.Fatalf("address move %+v, want %v", a, want)
		}
	}
	slices.Sort(plan.Certificates)
	if !slices.Equal(plan.Certificates, []string{"web-production.203-0-113-7.sslip.io", "web.203-0-113-8.sslip.io"}) || len(plan.Records) != 0 {
		t.Fatalf("certificates %v, records %v", plan.Certificates, plan.Records)
	}
	if plan.Hash == "" || plan.From.Name != "production" || plan.To.Name != "live" {
		t.Fatalf("plan = %+v", plan)
	}

	// Under an app domain: records, no certificates (the wildcard covers them).
	if _, err := f.pool.Exec(ctx, `update workspaces set app_domain = 'shop.app' where id = $1`, f.ws); err != nil {
		t.Fatal(err)
	}
	plan, err = domains.PlanProductionMove(ctx, f.pool, dns, f.ws, c.project, c.liveEnv)
	if err != nil {
		t.Fatal(err)
	}
	var recs []string
	for _, r := range plan.Records {
		recs = append(recs, r.Change+" "+r.Host+" "+r.IP)
	}
	slices.Sort(recs)
	if !slices.Equal(recs, []string{"make web-production.shop.app 203.0.113.7", "make web.shop.app 203.0.113.8", "remove web-live.shop.app "}) || len(plan.Certificates) != 0 {
		t.Fatalf("records %v, certificates %v", recs, plan.Certificates)
	}
	// An own domain reaching the app through the moving address is named,
	// with what to point it at; one pointed straight at the server is not.
	if len(plan.OwnDomains) != 1 || plan.OwnDomains[0].Host != "shop.example.com" || plan.OwnDomains[0].Via != "web.shop.app" ||
		!strings.Contains(plan.OwnDomains[0].Fix, "web-production.shop.app") {
		t.Fatalf("own domains = %+v", plan.OwnDomains)
	}
}

func TestMoveProduction_OwnerConfirmsTheListItSaw(t *testing.T) {
	f := setup(t)
	c := f.twoCopies(t)
	ctx := context.Background()
	f.deps.Resolver = moveDNS{}
	owner := admin
	owner.Role = tenancy.RoleOwner
	plan, err := domains.PlanProductionMove(ctx, f.pool, moveDNS{}, f.ws, c.project, c.liveEnv)
	if err != nil {
		t.Fatal(err)
	}
	move := map[string]any{"projectId": c.project, "environmentId": c.liveEnv, "hash": plan.Hash}
	if _, err := f.exec(admin, "project.production.move", move); err == nil {
		t.Fatal("an admin moved production")
	}
	// Something changed after the list was shown: a new part in live.
	f.must(t, admin, "service.create", map[string]any{"environmentId": c.liveEnv, "name": "api", "image": "nginx", "tag": "1", "settings": map[string]any{"port": 80}})
	if _, err := f.exec(owner, "project.production.move", move); err == nil || !strings.Contains(err.Error(), "What would move has changed") {
		t.Fatalf("stale confirm: %v", err)
	}
	plan, _ = domains.PlanProductionMove(ctx, f.pool, moveDNS{}, f.ws, c.project, c.liveEnv)
	move["hash"] = plan.Hash
	f.must(t, owner, "project.production.move", move)
	var marked uuid.UUID
	var said string
	_ = f.pool.QueryRow(ctx, `select production_env_id from projects where id = $1`, c.project).Scan(&marked)
	_ = f.pool.QueryRow(ctx, `select summary from activity where action = 'project.production.move'`).Scan(&said)
	if marked != c.liveEnv || !strings.Contains(said, "web.203-0-113-8.sslip.io") {
		t.Fatalf("mark %s, activity %q", marked, said)
	}
	if got := f.temporary(t, c.liveWeb); got != "web.203-0-113-8.sslip.io" {
		t.Fatalf("live's web after the move = %q", got)
	}
	if _, err := f.exec(owner, "project.production.move", move); err == nil {
		t.Fatal("moved production to the copy that already is")
	}
}

func TestUpgrade_MarkedCopysOldAddressKeepsAnswering(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	// An app whose only copy is "live": migration 00106 marked it, and until
	// now it answered at web-live.
	owner := admin
	owner.Role = tenancy.RoleOwner
	p := f.must(t, owner, "project.create", map[string]any{"name": "Blog"})
	env := f.must(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "live", "serverId": f.srv})["id"].(uuid.UUID)
	web := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "blog", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	_, _ = f.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, web)
	for range 2 { // run twice: it keeps one address and says so once
		if _, err := f.pool.Exec(ctx, `select keep_marked_copy_addresses()`); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.temporary(t, web); got != "blog.203-0-113-7.sslip.io" {
		t.Fatalf("address = %q, want the bare one", got)
	}
	routes := f.routesOf(t, web)
	if !slices.Contains(routes, "blog.203-0-113-7.sslip.io") || !slices.Contains(routes, "blog-live.203-0-113-7.sslip.io") {
		t.Fatalf("routes = %v, want the bare address and the kept old one", routes)
	}
	var said int
	_ = f.pool.QueryRow(ctx, `select count(*) from activity where action = 'address.kept' and target_id = $1`, p["id"].(uuid.UUID).String()).Scan(&said)
	if said != 1 {
		t.Fatalf("said %d times, want once", said)
	}
	// The production app the fixture made, its copy named production, keeps
	// what it had: nothing is kept for it.
	var kept int
	_ = f.pool.QueryRow(ctx, `select count(*) from kept_addresses where service_id = $1`, f.web).Scan(&kept)
	if kept != 0 {
		t.Fatalf("kept %d for a copy named production", kept)
	}
	// An admin removes it; then it answers no more.
	if _, err := f.exec(admin, "address.kept.remove", map[string]any{"serviceId": web, "host": "blog-live.203-0-113-7.sslip.io"}); err != nil {
		t.Fatal(err)
	}
	if routes := f.routesOf(t, web); slices.Contains(routes, "blog-live.203-0-113-7.sslip.io") {
		t.Fatalf("removed kept address still routed: %v", routes)
	}
}

// routesOf is every host the server's proxy serves for svc, from its
// desired state now.
func (f *fixture) routesOf(t *testing.T, svc uuid.UUID) []string {
	t.Helper()
	var server uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `select e.server_id from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server); err != nil {
		t.Fatal(err)
	}
	if err := f.eng.PushDesired(context.Background(), server, nil); err != nil {
		t.Fatal(err)
	}
	f.hub.mu.Lock()
	defer f.hub.mu.Unlock()
	d := f.hub.desired[len(f.hub.desired)-1]
	var hosts []string
	for _, r := range d.Proxy.Routes {
		if r.ServiceID == svc.String() {
			hosts = append(hosts, r.Hosts...)
		}
	}
	return hosts
}
