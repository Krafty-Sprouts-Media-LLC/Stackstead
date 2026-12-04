// Owner's post-merge review of #1370: follow-ups to the sticky address
// names.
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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// proxiedDNS: own domains with no alias, answering from Cloudflare's proxy.
type proxiedDNS struct{ moveDNS }

func (proxiedDNS) LookupHost(_ context.Context, host string) ([]string, error) {
	return []string{"104.16.0.1"}, nil
}

// Item 1: at the upgrade, the bare address moving from the copy named
// production to the marked copy is said in Activity, with where the
// unmarked part is now.
func TestUpgrade_SaysWhereTheBareAddressWent(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	owner := admin
	owner.Role = tenancy.RoleOwner
	if _, err := f.pool.Exec(ctx, `update workspaces set app_domain = 'shop.app' where id = $1`, f.ws); err != nil {
		t.Fatal(err)
	}
	cat, _, prodSite := f.app(t, "Cat", "production", "site")
	liveEnv := f.must(t, owner, "environment.create", map[string]any{"projectId": cat, "name": "live", "serverId": f.srv})["id"].(uuid.UUID)
	f.must(t, admin, "service.create", map[string]any{"environmentId": liveEnv, "name": "site", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})
	f.mark(t, cat, liveEnv)
	upgrade(t, f)
	if _, err := f.pool.Exec(ctx, `select keep_old_addresses()`); err != nil { // again: said once
		t.Fatal(err)
	}
	var said []string
	rows, _ := f.pool.Query(ctx, `select summary from activity where action = 'address.moved' and target_id = $1`, cat.String())
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		said = append(said, s)
	}
	rows.Close()
	if len(said) != 1 || !strings.Contains(said[0], "site.shop.app now answers for live's site; production's site is at site-production.shop.app") {
		t.Fatalf("activity = %q", said)
	}
	if got := f.temporary(t, prodSite); got != "site-production.shop.app" {
		t.Fatalf("production's site = %q, want the name Activity gave", got)
	}
}

// worker adds a part with no port named name to env.
func (f *fixture) worker(t *testing.T, env uuid.UUID, name string) uuid.UUID {
	t.Helper()
	return f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": name, "image": "nginx", "tag": "1"})["id"].(uuid.UUID)
}

// Item 2: parts with no port take no names, at the upgrade or after, and a
// move frees any such part's old name.
func TestAddress_PartsWithoutAPortTakeNoName(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	// An older app's worker named web.
	_, blogEnv, _ := f.app(t, "Blog", "production", "api")
	w := f.worker(t, blogEnv, "web")
	upgrade(t, f)
	taken, err := apps.TakenNames(ctx, f.pool, f.ws)
	if err != nil || slices.Contains(taken, "web") && f.labelOf(t, w) != "" {
		t.Fatalf("taken = %v %v: a worker holds a name", taken, err)
	}
	if l := f.labelOf(t, w); l != "" {
		t.Fatalf("worker's label = %q", l)
	}
	if got := f.temporary(t, f.web); got != "web.203-0-113-7.sslip.io" {
		t.Fatalf("Shop's web = %q, want the plain name: the worker has none", got)
	}

	// A no-port part's name left from before is freed by a move.
	c := f.twoCopies(t)
	lw := f.worker(t, c.liveEnv, "jobs")
	if _, err := f.pool.Exec(ctx, `insert into address_labels (workspace_id, label, service_id) values ($1, 'jobs-live', $2)`, f.ws, lw); err != nil {
		t.Fatal(err)
	}
	owner := admin
	owner.Role = tenancy.RoleOwner
	plan, err := domains.PlanProductionMove(ctx, f.pool, nil, f.ws, c.project, c.liveEnv)
	if err != nil {
		t.Fatal(err)
	}
	f.must(t, owner, "project.production.move", map[string]any{"projectId": c.project, "environmentId": c.liveEnv, "hash": plan.Hash})
	if l := f.labelOf(t, lw); l != "" {
		t.Fatalf("the worker kept %q after the move", l)
	}
}

func (f *fixture) labelOf(t *testing.T, svc uuid.UUID) string {
	t.Helper()
	var l string
	_ = f.pool.QueryRow(context.Background(), `select label from address_labels where service_id = $1 and not kept`, svc).Scan(&l)
	return l
}

// Item 3: the plain name goes to the oldest app's part, whichever is shown
// first.
func TestAddress_OldestAppFirst(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	_, _ = f.pool.Exec(ctx, `delete from address_labels`)
	// Shop (older) has web in production; Blog (newer) too. Blog's is shown
	// first.
	blog, _, blogWeb := f.app(t, "Blog", "production", "web")
	_, _ = f.pool.Exec(ctx, `delete from address_labels`)
	if got := f.temporary(t, blogWeb); got != "web-"+short(blog)+".203-0-113-7.sslip.io" {
		t.Fatalf("Blog's web shown first = %q, want its short id: Shop is older", got)
	}
	if got := f.temporary(t, f.web); got != "web.203-0-113-7.sslip.io" {
		t.Fatalf("Shop's web = %q", got)
	}
}

// Item 5: a part never gets a name another part holds. When every form is
// held, the move is refused and the part has no address.
func TestAddress_NeverAHeldName(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	c := f.twoCopies(t)
	// Another app's part holds every form live's web could have as the
	// marked copy's.
	_, _, other := f.app(t, "Blog", "main", "api")
	id := c.liveWeb.String()
	for _, l := range []string{"web-" + short(c.project), "web-" + id[len(id)-8:]} {
		if _, err := f.pool.Exec(ctx, `insert into address_labels (workspace_id, label, service_id, kept) values ($1, $2, $3, true)`, f.ws, l, other); err != nil {
			t.Fatal(err)
		}
	}
	f.temporary(t, f.web) // Shop's production web holds web
	if _, err := domains.PlanProductionMove(ctx, f.pool, nil, f.ws, c.project, c.liveEnv); err != nil {
		t.Fatal(err) // production's web gives web up in the move
	}
	// Now web is held by another app too.
	if _, err := f.pool.Exec(ctx, `insert into address_labels (workspace_id, label, service_id, kept) values ($1, 'web', $2, true)
		on conflict (workspace_id, label) do update set service_id = $2, kept = true`, f.ws, other); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.PlanProductionMove(ctx, f.pool, nil, f.ws, c.project, c.liveEnv); err == nil || !strings.Contains(err.Error(), "Every name") {
		t.Fatalf("plan with every name held: %v", err)
	}
	f.mark(t, c.project, c.liveEnv)
	if got := f.temporary(t, c.liveWeb); got != "" {
		t.Fatalf("live's web = %q, want no address rather than another's", got)
	}
}

// Item 6: an own domain behind Cloudflare's proxy hides its alias: the move
// says it can't tell, rather than nothing.
func TestMoveProduction_ProxiedOwnDomainCantTell(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	c := f.twoCopies(t)
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	plan, err := domains.PlanProductionMove(ctx, f.pool, proxiedDNS{}, f.ws, c.project, c.liveEnv)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.OwnDomains) != 1 || !strings.HasPrefix(plan.OwnDomains[0].Fix, "Can't tell: shop.example.com is behind a proxy; check where it points.") {
		t.Fatalf("own domains = %+v", plan.OwnDomains)
	}
	// One pointed straight at the server (no proxy) gets no warning...
	plan, _ = domains.PlanProductionMove(ctx, f.pool, direct{}, f.ws, c.project, c.liveEnv)
	if len(plan.OwnDomains) != 0 {
		t.Fatalf("own domains = %+v", plan.OwnDomains)
	}
	// ...unless it is a bare domain, whose alias may be flattened.
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "example.org"})
	plan, _ = domains.PlanProductionMove(ctx, f.pool, direct{}, f.ws, c.project, c.liveEnv)
	if len(plan.OwnDomains) != 1 || !strings.HasPrefix(plan.OwnDomains[0].Fix, "Can't tell: example.org may be a flattened alias") {
		t.Fatalf("own domains = %+v", plan.OwnDomains)
	}
}

type direct struct{ moveDNS }

func (direct) LookupHost(_ context.Context, host string) ([]string, error) {
	return []string{net.ParseIP("203.0.113.7").String()}, nil
}

// Item 7: only the owner removes a kept address.
func TestKeptAddress_RemoveIsTheOwners(t *testing.T) {
	f := setup(t)
	_, _, web := f.app(t, "Blog", "live", "blog")
	upgrade(t, f)
	in := map[string]any{"serviceId": web, "host": "blog-live.203-0-113-7.sslip.io"}
	if _, err := f.exec(admin, "address.kept.remove", in); err == nil {
		t.Fatal("an admin removed a kept address")
	}
	owner := admin
	owner.Role = tenancy.RoleOwner
	f.must(t, owner, "address.kept.remove", in)
	if routes := f.routesOf(t, web); slices.Contains(routes, "blog-live.203-0-113-7.sslip.io") {
		t.Fatalf("routes = %v", routes)
	}
}

// Item 4: when the marked copy is deleted and the mark moves on by itself,
// Activity says so, and the new copy's server is due its routes at once
// (its helper is sent them at its next report, before the records move).
func TestDeletedMarkedCopy_SaysWhereProductionWent(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	c := f.twoCopies(t)
	var rev0 int64
	_ = f.pool.QueryRow(ctx, `select desired_revision from servers where id = $1`, c.liveSrv).Scan(&rev0)
	for _, q := range []string{`delete from services where environment_id = $1`, `delete from environments where id = $1`} {
		if _, err := f.pool.Exec(ctx, q, c.prodEnv); err != nil {
			t.Fatal(err)
		}
	}
	var said string
	_ = f.pool.QueryRow(ctx, `select summary from activity where action = 'project.production.moved' and target_id = $1`, c.project.String()).Scan(&said)
	if !strings.Contains(said, "Production of Shop is now live") || !strings.Contains(said, "web.203-0-113-8.sslip.io") {
		t.Fatalf("activity = %q", said)
	}
	var rev int64
	_ = f.pool.QueryRow(ctx, `select desired_revision from servers where id = $1`, c.liveSrv).Scan(&rev)
	if rev <= rev0 {
		t.Fatalf("live's server revision %d, was %d: its routes are not due", rev, rev0)
	}
}

// Item 1 again: an old bare address with the app's short id (an older app
// had the name) is said too (review of the follow-ups).
func TestUpgrade_SaysWhereTheShortIDAddressWent(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	owner := admin
	owner.Role = tenancy.RoleOwner
	f.temporary(t, f.web) // the older Shop has web in production
	blog, _, _ := f.app(t, "Blog", "production", "web")
	stg := f.must(t, owner, "environment.create", map[string]any{"projectId": blog, "name": "staging", "serverId": f.srv})["id"].(uuid.UUID)
	stgWeb := f.must(t, admin, "service.create", map[string]any{"environmentId": stg, "name": "web", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	f.mark(t, blog, stg)
	upgrade(t, f)
	if l := f.labelOf(t, stgWeb); l != "web-"+short(blog) {
		t.Fatalf("staging's web = %q, want the short-id address production had", l)
	}
	var said string
	_ = f.pool.QueryRow(ctx, `select summary from activity where action = 'address.moved' and target_id = $1`, blog.String()).Scan(&said)
	if !strings.Contains(said, "web-"+short(blog)+" now answers for staging's web; production's web is at web-production") {
		t.Fatalf("activity = %q", said)
	}
}

// Item 5 again: with every form held, a part's kept addresses still answer.
func TestAddress_NoNameKeepsKeptAddresses(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	c := f.twoCopies(t)
	_, _ = f.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, c.liveWeb)
	_, _, other := f.app(t, "Blog", "main", "api")
	id := c.liveWeb.String()
	_, _ = f.pool.Exec(ctx, `delete from address_labels`)
	for _, l := range []string{"web", "web-" + short(c.project), "web-" + id[len(id)-8:]} {
		if _, err := f.pool.Exec(ctx, `insert into address_labels (workspace_id, label, service_id, kept) values ($1, $2, $3, true)`, f.ws, l, other); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.pool.Exec(ctx, `insert into address_labels (workspace_id, label, service_id, kept) values ($1, 'web-live', $2, true)`, f.ws, c.liveWeb); err != nil {
		t.Fatal(err)
	}
	f.mark(t, c.project, c.liveEnv)
	if routes := f.routesOf(t, c.liveWeb); !slices.Contains(routes, "web-live.203-0-113-8.sslip.io") {
		t.Fatalf("routes = %v, want the kept address", routes)
	}
}
