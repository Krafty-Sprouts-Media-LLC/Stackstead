package deploys_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// #2451: a deploy of a whole app carries the version of the app's own part,
// not of the search engine that comes first in its list.
func TestDeploy_AWholeAppIsNamedByItsOwnPart(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	search := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "meilisearch", "image": "getmeili/meilisearch", "tag": "v1.49.0", "settings": map[string]any{"port": 7700}})["id"].(uuid.UUID)
	g := f.group(t, nil, search, f.web)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if len(d.ServiceIDs) != 2 || d.Tag != "v1" {
		t.Fatalf("a deploy of %d parts is named %q (%s: %s), want 2 parts and web's v1", len(d.ServiceIDs), d.Tag, d.FailedStep, d.Reason)
	}
}

func TestMigration_SavedDeploysTakeTheAppsOwnVersion(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 196); err != nil {
		t.Fatal(err)
	}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	server, project, env, search, web := id(), id(), id(), id(), id()
	exec(`insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, server, ws.ID)
	exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, project, ws.ID)
	exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env, ws.ID, project, server)
	for name, s := range map[string]uuid.UUID{"meilisearch": search, "web": web} {
		exec(`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', $4, 'x')`, s, ws.ID, env, name)
	}
	searchPart := `"` + search.String() + `": {"image": "getmeili/meilisearch", "tag": "v1.49.0", "settings": {"port": 7700}}`
	webPart := `"` + web.String() + `": {"image": "ghcr.io/org/shop", "tag": "2.8.0", "settings": {"port": 3000}}`
	add := func(tag, source, snapshot string, parts ...uuid.UUID) uuid.UUID {
		t.Helper()
		d := id()
		exec(`insert into deployments (id, workspace_id, environment_id, service_ids, trigger, tag, source, snapshot, status, started_by) values ($1, $2, $3, $4, 'dashboard', $5, $6, $7, 'succeeded', 'K')`,
			d, ws.ID, env, parts, tag, source, snapshot)
		return d
	}
	whole := add("v1.49.0", "registry", "{"+searchPart+","+webPart+"}", search, web)
	alone := add("v1.49.0", "registry", "{"+searchPart+"}", search)
	right := add("2.8.0", "registry", "{"+searchPart+","+webPart+"}", search, web)
	given := add("nightly", "registry", "{"+searchPart+","+webPart+"}", search, web)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for d, want := range map[uuid.UUID]string{whole: "2.8.0", alone: "v1.49.0", right: "2.8.0", given: "nightly"} {
		var tag string
		if err := pool.QueryRow(ctx, `select tag from deployments where id = $1`, d).Scan(&tag); err != nil || tag != want {
			t.Errorf("tag = %q (%v), want %q", tag, err, want)
		}
	}
}
