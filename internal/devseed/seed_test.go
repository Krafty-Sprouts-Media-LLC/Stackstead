// Tests for the dev seed: it fills an empty installation with the sample
// workspace through the action registry, and running it again changes nothing.
package devseed_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/devseed"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func deps(t *testing.T, pool *pgxpool.Pool) devseed.Deps {
	t.Helper()
	d, _ := depsWithBox(t, pool)
	return d
}

// depsWithBox is deps with the master-key box the seed sealed its secrets with.
func depsWithBox(t *testing.T, pool *pgxpool.Pool) (devseed.Deps, *secrets.Box) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	box, err := secrets.LoadOrCreateKey(dir + "/master.key")
	if err != nil {
		t.Fatal(err)
	}
	ca, err := pki.LoadOrCreateCA(ctx, pool, box)
	if err != nil {
		t.Fatal(err)
	}
	store := tenancy.NewStore(pool)
	srv := servers.NewStore(pool)
	reg := actions.NewRegistry(pool)
	projects.RegisterActions(reg)
	services.RegisterActions(reg)
	databases.RegisterActions(reg, box)
	variables.RegisterActions(reg, box)
	domains.RegisterActions(reg, &domains.Deps{Box: box})
	servers.RegisterActions(reg, servers.ActionDeps{Store: srv, CA: ca, PublicURL: "http://localhost:8080", HelperPublicURL: "https://localhost:7443"})
	logf := func(string, ...any) {}
	nd := &notify.Deps{Pool: pool, Box: box, Now: time.Now, Logf: logf, URL: func() string { return "http://localhost:8080" }}
	fd := fleet.Deps{Pool: pool, Servers: srv, CA: ca, HelperPublicURL: "https://localhost:7443", Now: time.Now, Logf: logf}
	join := fleet.JoinHandler(fd)
	return devseed.Deps{
		Pool: pool, Reg: reg, Store: store, Servers: srv, Join: join,
		Setup:  auth.NewSetup(pool, store, dir, "http://localhost:8080", logf),
		Alerts: &alerts.Engine{Pool: pool, Notify: nd, Now: time.Now, Logf: logf},
		Now:    time.Now, Logf: logf,
	}, box
}

func count(t *testing.T, pool *pgxpool.Pool, q string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunFillsAnEmptyInstallation(t *testing.T) {
	pool := dbtest.New(t)
	d := deps(t, pool)
	ctx := context.Background()
	if err := devseed.Run(ctx, d); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{
		`select count(*) from workspaces`:                          1,
		`select count(*) from servers where removed_at is null`:    3,
		`select count(*) from projects`:                            11,
		`select count(*) from environments`:                        11,
		`select count(*) from services where kind = 'database'`:    13,
		`select count(*) from domains`:                             11,
		`select count(*) from deployments`:                         15,
		`select count(*) from deployments where status = 'failed'`: 2,
		`select count(*) from alerts where state = 'open'`:         3,
		`select count(*) from alerts where state = 'resolved'`:     3,
		// Backups: one ready storage, the default policy, every database attached, 14 nights each.
		`select count(*) from backup_storages where checked_at is not null`: 1,
		`select count(*) from backup_policies where is_default`:             1,
		`select count(*) from service_backup`:                               13,
		`select count(*) from backup_runs where status = 'succeeded'`:       182,
	} {
		if got := count(t, pool, q); got != want {
			t.Errorf("%s: got %d, want %d", q, got, want)
		}
	}
	if n := count(t, pool, `select count(*) from services where kind = 'app'`); n != 20 {
		t.Errorf("%d services that are apps' parts, want 20", n)
	}
	// Everything is live: nothing waits as a staged change, no app is "not deployed yet".
	if n := count(t, pool, `select count(*) from services where live_settings is null`); n != 0 {
		t.Errorf("%d services never went live", n)
	}
	if n := count(t, pool, `select count(*) from services where status <> 'running'`); n != 0 {
		t.Errorf("%d services not marked running", n)
	}
	// Every server is online, with a history for its charts.
	if n := count(t, pool, `select count(*) from servers where last_seen_at > now() - interval '1 minute'`); n != 3 {
		t.Errorf("%d servers online, want 3", n)
	}
	if n := count(t, pool, `select count(*) from server_metrics`); n < 3*30 {
		t.Errorf("only %d metric samples", n)
	}
	// The write path held: every project, service and server the seed made
	// has an Activity record from its action.
	for _, a := range []string{"project.create", "environment.create", "service.create", "database.create", "variable.set", "domain.add"} {
		if count(t, pool, `select count(*) from activity where action = '`+a+`'`) == 0 {
			t.Errorf("no Activity for %s: the seed wrote around the registry", a)
		}
	}
	if n := count(t, pool, `select count(*) from activity where action = 'server.join_code.create'`); n != 3 {
		t.Errorf("%d join codes, want 3", n)
	}
}

// A seeded link is a real one: the part gets its database's automatic address,
// which is what the dashboard reads to fill Linked parts (#482).
func TestSeededLinksGiveTheirAutomaticVariables(t *testing.T) {
	pool := dbtest.New(t)
	d, box := depsWithBox(t, pool)
	ctx := context.Background()
	if err := devseed.Run(ctx, d); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `select count(*) from database_links`); n == 0 {
		t.Fatal("the seed made no links")
	}
	r, err := pool.Query(ctx, `select distinct service_id from database_links`)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := pgx.CollectRows(r, pgx.RowTo[uuid.UUID])
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		var ws uuid.UUID
		if err := pool.QueryRow(ctx, `select workspace_id from services where id = $1`, id).Scan(&ws); err != nil {
			t.Fatal(err)
		}
		svc, err := services.Get(ctx, pool, actions.Actor{Kind: actions.ActorSystem}, ws, id)
		if err != nil {
			t.Fatal(err)
		}
		auto, err := databases.Automatic(box)(ctx, pool, svc)
		if err != nil {
			t.Fatal(err)
		}
		_, db := auto["DATABASE_URL"]
		_, redis := auto["REDIS_URL"]
		if !db && !redis {
			t.Errorf("%s is linked but gets no DATABASE_URL or REDIS_URL: %v", svc.Name, auto)
		}
	}
}

func TestRunTwiceChangesNothing(t *testing.T) {
	pool := dbtest.New(t)
	d := deps(t, pool)
	ctx := context.Background()
	if err := devseed.Run(ctx, d); err != nil {
		t.Fatal(err)
	}
	before := count(t, pool, `select count(*) from activity`)
	if err := devseed.Run(ctx, d); err != nil {
		t.Fatal(err)
	}
	if after := count(t, pool, `select count(*) from activity`); after != before {
		t.Errorf("a second run wrote %d more Activity records", after-before)
	}
	if n := count(t, pool, `select count(*) from projects`); n != 11 {
		t.Errorf("%d projects after two runs", n)
	}
}

func TestRunLeavesAWorkspaceWithProjectsAlone(t *testing.T) {
	pool := dbtest.New(t)
	d := deps(t, pool)
	ctx := context.Background()
	ws, err := d.Store.CreateWorkspace(ctx, pool, "Real")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into projects (id, workspace_id, name) values (gen_random_uuid(), $1, 'Mine')`, ws.ID); err != nil {
		t.Fatal(err)
	}
	if err := devseed.Run(ctx, d); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `select count(*) from projects`); n != 1 {
		t.Errorf("the seed added to someone's own workspace: %d projects", n)
	}
}
