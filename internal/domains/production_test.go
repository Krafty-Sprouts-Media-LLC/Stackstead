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
	if err != nil || !slices.Equal(taken, []string{"api-production", "web"}) {
		t.Fatalf("taken = %v %v, want the address names the parts hold", taken, err)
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
	upgrade(t, f)
	for range 2 { // run again: it keeps one address and says so once
		if _, err := f.pool.Exec(ctx, `select keep_old_addresses()`); err != nil {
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
	_ = f.pool.QueryRow(ctx, `select count(*) from address_labels where service_id = $1 and kept`, f.web).Scan(&kept)
	if kept != 0 {
		t.Fatalf("kept %d for a copy named production", kept)
	}
	// The owner removes it; then it answers no more.
	if _, err := f.exec(owner, "address.kept.remove", map[string]any{"serviceId": web, "host": "blog-live.203-0-113-7.sslip.io"}); err != nil {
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

// app makes an app with one copy, marked by the copy trigger, and one part.
func (f *fixture) app(t *testing.T, name, copyName, part string) (project, env, svc uuid.UUID) {
	t.Helper()
	owner := admin
	owner.Role = tenancy.RoleOwner
	project = f.must(t, owner, "project.create", map[string]any{"name": name})["id"].(uuid.UUID)
	env = f.must(t, owner, "environment.create", map[string]any{"projectId": project, "name": copyName, "serverId": f.srv})["id"].(uuid.UUID)
	svc = f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": part, "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	_, _ = f.pool.Exec(context.Background(), `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, svc)
	return project, env, svc
}

func short(id uuid.UUID) string { s := id.String(); return s[len(s)-6:] }

// Moving one app's mark never changes another app's addresses: a part
// keeps the address name it was given (review of #1351).
func TestAddress_OneAppsMoveLeavesOthersAlone(t *testing.T) {
	f := setup(t)
	c := f.twoCopies(t) // Shop: web in production (marked) and live
	ctx := context.Background()
	blog, _, blogMain := f.app(t, "Blog", "main", "web")
	owner := admin
	owner.Role = tenancy.RoleOwner
	stagingEnv := f.must(t, owner, "environment.create", map[string]any{"projectId": blog, "name": "staging", "serverId": f.srv})["id"].(uuid.UUID)
	blogStaging := f.must(t, admin, "service.create", map[string]any{"environmentId": stagingEnv, "name": "web", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	// Shop's parts are shown first: they hold their names.
	f.temporary(t, f.web)
	f.temporary(t, c.liveWeb)
	want := map[uuid.UUID]string{
		blogMain:    "web-" + short(blog) + ".203-0-113-7.sslip.io",
		blogStaging: "web-staging.203-0-113-7.sslip.io",
	}
	check := func(when string) {
		t.Helper()
		for svc, w := range want {
			if got := f.temporary(t, svc); got != w {
				t.Fatalf("%s: Blog's web = %q, want %q", when, got, w)
			}
		}
	}
	check("before")
	plan, err := domains.PlanProductionMove(ctx, f.pool, nil, f.ws, c.project, c.liveEnv)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range plan.Addresses {
		if strings.Contains(a.From, short(blog)) || strings.Contains(a.To, short(blog)) {
			t.Fatalf("Shop's move lists Blog's address %+v", a)
		}
	}
	f.must(t, owner, "project.production.move", map[string]any{"projectId": c.project, "environmentId": c.liveEnv, "hash": plan.Hash})
	check("after Shop's move")
	// Shop's own: bare on live, and web-production on its old copy; nothing shares a host.
	if got := f.temporary(t, f.web); got != "web-production.203-0-113-7.sslip.io" {
		t.Fatalf("Shop's production web = %q", got)
	}
}

// At the upgrade, every address that changes keeps answering, and no two
// parts answer at one address (review of #1351).
func TestUpgrade_KeepsEveryOldAddressWithoutSharing(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	owner := admin
	owner.Role = tenancy.RoleOwner
	// Alpha (older, its copy "main") had blog-main; Beta (newer, its copy
	// "production") had the bare blog, as no other blog was in a copy named
	// production.
	alpha, _, alphaBlog := f.app(t, "Alpha", "main", "blog")
	_, _, betaBlog := f.app(t, "Beta", "production", "blog")
	// Delta and Gamma, a marked "main" each, beside Shop's older web: they
	// had web-main and web-<gamma>-main.
	_, _, delta := f.app(t, "Delta", "main", "web")
	gamma, _, gammaWeb := f.app(t, "Gamma", "main", "web")
	// Ant: api in its marked "live", then Bee's api in a marked
	// "production", then Ant's api in an unmarked "production": they had
	// api-live, api and api-<ant>.
	ant, _, antLive := f.app(t, "Ant", "live", "api")
	_, _, beeAPI := f.app(t, "Bee", "production", "api")
	antProdEnv := f.must(t, owner, "environment.create", map[string]any{"projectId": ant, "name": "production", "serverId": f.srv})["id"].(uuid.UUID)
	antProd := f.must(t, admin, "service.create", map[string]any{"environmentId": antProdEnv, "name": "api", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	_, _ = f.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, antProd)
	upgrade(t, f)
	ip := ".203-0-113-7.sslip.io"
	want := map[uuid.UUID][]string{
		// Beta keeps the bare blog; Alpha, marked, takes its short id and
		// keeps blog-main.
		alphaBlog: {"blog-" + short(alpha) + ip, "blog-main" + ip},
		betaBlog:  {"blog" + ip},
		delta:     {"web-" + short(deltaProject(t, f, delta)) + ip, "web-main" + ip},
		gammaWeb:  {"web-" + short(gamma) + ip, "web-" + short(gamma) + "-main" + ip},
		// Bee keeps api; Ant's marked live takes the short id the app had,
		// as the bare address follows the mark.
		antLive: {"api-" + short(ant) + ip, "api-live" + ip},
		beeAPI:  {"api" + ip},
		antProd: {"api-production" + ip},
	}
	all := []uuid.UUID{f.web, alphaBlog, betaBlog, delta, gammaWeb, antLive, beeAPI, antProd}
	unique := func(when string) {
		t.Helper()
		seen := map[string]uuid.UUID{}
		for _, svc := range all {
			routes := f.routesOf(t, svc)
			for _, w := range want[svc] {
				if !slices.Contains(routes, w) {
					t.Fatalf("%s: routes of %s = %v, want %s", when, svc, routes, w)
				}
			}
			for _, h := range routes {
				if other, dup := seen[h]; dup {
					t.Fatalf("%s: %s answers for two parts (%s, %s)", when, h, other, svc)
				}
				seen[h] = svc
			}
		}
	}
	unique("after the upgrade")
	taken, _ := apps.TakenNames(ctx, f.pool, f.ws)
	if !slices.Contains(taken, "blog") || !slices.Contains(taken, "web-main") {
		t.Fatalf("taken = %v, want the kept names too", taken)
	}
	// Removing a kept address moves no other part's own.
	f.must(t, owner, "address.kept.remove", map[string]any{"serviceId": alphaBlog, "host": "blog-main" + ip})
	want[alphaBlog] = want[alphaBlog][:1]
	unique("after removing blog-main")
	if got := f.temporary(t, alphaBlog); got != want[alphaBlog][0] {
		t.Fatalf("Alpha's blog = %q", got)
	}
}

// upgrade runs the upgrade's step as it runs on a database with no address
// names yet.
func upgrade(t *testing.T, f *fixture) {
	t.Helper()
	for _, q := range []string{`delete from address_labels`, `select keep_old_addresses()`} {
		if _, err := f.pool.Exec(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
}

func deltaProject(t *testing.T, f *fixture, svc uuid.UUID) uuid.UUID {
	t.Helper()
	var p uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `select e.project_id from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

// A move after the upgrade lists no record for a kept address: it answers
// before and after alike (review of #1351).
func TestMoveProduction_KeptAddressesStay(t *testing.T) {
	f := setup(t)
	c := f.twoCopies(t)
	ctx := context.Background()
	f.mark(t, c.project, c.liveEnv)
	// As at the upgrade: live answered at web-live and keeps it.
	_, _ = f.pool.Exec(ctx, `delete from address_labels`)
	if _, err := f.pool.Exec(ctx, `insert into address_labels (workspace_id, label, service_id, kept) values ($2, 'web-live', $1, true)`, c.liveWeb, f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update workspaces set app_domain = 'shop.app' where id = $1`, f.ws); err != nil {
		t.Fatal(err)
	}
	plan, err := domains.PlanProductionMove(ctx, f.pool, nil, f.ws, c.project, c.prodEnv)
	if err != nil {
		t.Fatal(err)
	}
	var recs []string
	for _, r := range plan.Records {
		recs = append(recs, r.Change+" "+r.Host+" "+r.IP)
	}
	slices.Sort(recs)
	if !slices.Equal(recs, []string{"make web.shop.app 203.0.113.7", "remove web-production.shop.app "}) {
		t.Fatalf("records = %v", recs)
	}
}

// A developer never removes a kept address.
func TestKeptAddress_RemoveNeedsAnAdmin(t *testing.T) {
	f := setup(t)
	_, _, web := f.app(t, "Blog", "live", "blog")
	upgrade(t, f)
	dev := admin
	dev.Role = tenancy.RoleDeveloper
	if _, err := f.exec(dev, "address.kept.remove", map[string]any{"serviceId": web, "host": "blog-live.203-0-113-7.sslip.io"}); err == nil {
		t.Fatal("a developer removed a kept address")
	}
	if routes := f.routesOf(t, web); !slices.Contains(routes, "blog-live.203-0-113-7.sslip.io") {
		t.Fatalf("routes = %v", routes)
	}
}

// A part whose plain name and its app's short-id name are both held takes
// its own short id: Blog's production web kept web-<blog> at the upgrade,
// and a web added later to Blog's marked live never shares it (review of
// #1351).
func TestAddress_EveryFormIsChecked(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	owner := admin
	owner.Role = tenancy.RoleOwner
	f.temporary(t, f.web) // Shop's web holds web
	blog, prodEnv, _ := f.app(t, "Blog", "production", "api")
	blogProd := f.must(t, admin, "service.create", map[string]any{"environmentId": prodEnv, "name": "web", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	_, _ = f.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, blogProd)
	liveEnv := f.must(t, owner, "environment.create", map[string]any{"projectId": blog, "name": "live", "serverId": f.srv})["id"].(uuid.UUID)
	f.mark(t, blog, liveEnv)
	upgrade(t, f)
	blogLive := f.must(t, admin, "service.create", map[string]any{"environmentId": liveEnv, "name": "web", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	_, _ = f.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, blogLive)
	id := blogLive.String()
	if got := f.temporary(t, blogLive); got != "web-"+id[len(id)-8:]+".203-0-113-7.sslip.io" {
		t.Fatalf("Blog's new live web = %q, want its own short id", got)
	}
	seen := map[string]bool{}
	for _, svc := range []uuid.UUID{f.web, blogProd, blogLive} {
		for _, h := range f.routesOf(t, svc) {
			if seen[h] {
				t.Fatalf("%s answers for two parts", h)
			}
			seen[h] = true
		}
	}
	if !seen["web-"+short(blog)+".203-0-113-7.sslip.io"] {
		t.Fatalf("Blog's production web lost its kept address: %v", seen)
	}
}

// At the upgrade, the bare address an unmarked copy named production had
// goes to the marked copy's part of that name straight away, so no other
// app's part can take it first (review of #1351).
func TestUpgrade_BareGoesToTheMarkedPart(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	owner := admin
	owner.Role = tenancy.RoleOwner
	cat, _, prodSite := f.app(t, "Cat", "production", "site")
	liveEnv := f.must(t, owner, "environment.create", map[string]any{"projectId": cat, "name": "live", "serverId": f.srv})["id"].(uuid.UUID)
	liveSite := f.must(t, admin, "service.create", map[string]any{"environmentId": liveEnv, "name": "site", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	f.mark(t, cat, liveEnv)
	upgrade(t, f)
	labels := map[string]string{}
	rows, _ := f.pool.Query(ctx, `select label, service_id::text || case when kept then ' kept' else '' end from address_labels where service_id = any($1)`,
		[]uuid.UUID{prodSite, liveSite})
	for rows.Next() {
		var l, who string
		_ = rows.Scan(&l, &who)
		labels[l] = who
	}
	rows.Close()
	// production's site takes its new name at once (owner's review of #1370).
	if labels["site"] != liveSite.String() || labels["site-live"] != liveSite.String()+" kept" || labels["site-production"] != prodSite.String() || len(labels) != 3 {
		t.Fatalf("labels = %v", labels)
	}
}

// Deleting the marked copy moves the mark to the oldest copy left (00106):
// its parts take the bare addresses and keep their old ones answering.
func TestDeletedMarkedCopy_KeepsTheNextCopysAddresses(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	c := f.twoCopies(t)
	_, _ = f.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, c.liveWeb)
	if got := f.temporary(t, c.liveWeb); got != "web-live.203-0-113-8.sslip.io" {
		t.Fatalf("live's web = %q", got)
	}
	if _, err := f.pool.Exec(ctx, `delete from services where environment_id = $1`, c.prodEnv); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `delete from environments where id = $1`, c.prodEnv); err != nil {
		t.Fatal(err)
	}
	routes := f.routesOf(t, c.liveWeb)
	if !slices.Contains(routes, "web.203-0-113-8.sslip.io") || !slices.Contains(routes, "web-live.203-0-113-8.sslip.io") {
		t.Fatalf("routes = %v, want the bare address and the kept web-live", routes)
	}
}

// Moving production onto a copy takes its secrets out of previews: they are
// production's now, and production's secrets never reach a preview (#1306).
func TestMoveProduction_SecretsLeavePreviews(t *testing.T) {
	f := setup(t)
	c := f.twoCopies(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `insert into variables (id, workspace_id, environment_id, name, next, in_previews) values ($1, $2, $3, 'STRIPE_KEY', '{"secret":true,"version":1}', true)`,
		uuid.New(), f.ws, c.liveEnv); err != nil {
		t.Fatal(err)
	}
	plan, err := domains.PlanProductionMove(ctx, f.pool, nil, f.ws, c.project, c.liveEnv)
	if err != nil {
		t.Fatal(err)
	}
	owner := admin
	owner.Role = tenancy.RoleOwner
	f.must(t, owner, "project.production.move", map[string]any{"projectId": c.project, "environmentId": c.liveEnv, "hash": plan.Hash})
	var still bool
	_ = f.pool.QueryRow(ctx, `select in_previews from variables where environment_id = $1 and name = 'STRIPE_KEY'`, c.liveEnv).Scan(&still)
	if still {
		t.Fatal("production's secret is still in previews")
	}
}

// A preview is never production (#1306).
func TestMoveProduction_NeverOntoAPreview(t *testing.T) {
	f := setup(t)
	c := f.twoCopies(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update environments set pull_request = 12 where id = $1`, c.liveEnv); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.PlanProductionMove(ctx, f.pool, nil, f.ws, c.project, c.liveEnv); err == nil || !strings.Contains(err.Error(), "never production") {
		t.Fatalf("plan onto a preview: %v", err)
	}
	if _, err := f.pool.Exec(ctx, `update projects set production_env_id = $2 where id = $1`, c.project, c.liveEnv); err == nil {
		t.Fatal("the database let a preview be production")
	}
	// Deleting the marked copy never moves the mark onto a preview.
	if _, err := f.pool.Exec(ctx, `delete from services where environment_id = $1`, c.prodEnv); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `delete from environments where id = $1`, c.prodEnv); err != nil {
		t.Fatalf("deleting production beside a preview: %v", err)
	}
	var marked *uuid.UUID
	_ = f.pool.QueryRow(ctx, `select production_env_id from projects where id = $1`, c.project).Scan(&marked)
	if marked != nil {
		t.Fatalf("the mark moved to %v, a preview", *marked)
	}
}
