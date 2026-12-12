// Tests for which new databases a deployment unit of an app's deploy from
// GitHub waits for (#1878): the request and the retry of a unit must decide
// the same, from the unit's own parts and the app's state.
package deploys_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// newBuiltPart adds a part built on GitHub to the app, with no database, in
// web's deploy group when withWebsGroup.
func (g *gitFixture) newBuiltPart(t *testing.T, name string, withWebsGroup bool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := g.service(t, g.env, name)
	g.fromGit(t, id, nil)
	if _, err := g.pool.Exec(ctx, `update services set image = 'ghcr.io/harbourpine/booking/'||name, tag = 'latest', source = jsonb_set(source, '{active}', '"registry"') where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if withWebsGroup {
		var grp uuid.UUID
		if err := g.pool.QueryRow(ctx, `select group_id from services where id = $1`, g.web).Scan(&grp); err != nil {
			t.Fatal(err)
		}
		g.must(t, dev, "service.set_group", map[string]any{"serviceId": id, "groupId": grp})
	}
	return id
}

// newDBFor adds a new database nothing has started, linked to svc.
func (g *gitFixture) newDBFor(t *testing.T, name string, svc uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := g.must(t, dev, "service.create", map[string]any{"environmentId": g.env, "name": name, "image": "postgres", "tag": "18", "settings": map[string]any{"port": 5432}})["id"].(uuid.UUID)
	if _, err := g.pool.Exec(ctx, `update services set kind = 'database' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, id, svc); err != nil {
		t.Fatal(err)
	}
	return id
}

// #1878 rule (b), shape B1: the live group {web, worker, api2} holds a new
// part (api2) with no database. A second new part (api, ungrouped) has the
// new database api-db, which is also linked to web. The group holds no
// never-ran built part linked to api-db, so it does not wait for it, on the
// request or on its retry.
func TestAppDeploy_AGroupDoesNotWaitForADatabaseNoNeverRanPartOfItIsLinkedTo(t *testing.T) {
	g := setupGit(t)
	project, tag := g.liveApp(t)
	api2 := g.newBuiltPart(t, "api2", true)
	api, apiDB := g.newBuiltPartWithDB(t, false)
	if _, err := g.pool.Exec(context.Background(), `insert into database_links (database_id, service_id) values ($1, $2)`, apiDB, g.web); err != nil {
		t.Fatal(err)
	}
	g.h.failFor["api-db/start"] = "the database could not start"
	g.h.failFor["web/release"] = "the migration could not run"
	g.h.failFor["worker/release"] = "the migration could not run"
	g.h.failFor["api2/release"] = "the migration could not run"
	call := ciCall(project, tag)
	call["digests"] = map[string]string{"web": goodDigest, "worker": workerDigest, "api": workerDigest, "api2": workerDigest}

	out := g.must(t, dev, "deploy.request", call)
	var group uuid.UUID
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		d := g.wait(t, id)
		switch {
		case slices.Contains(d.ServiceIDs, api2):
			group = id
			if d.Status != deploys.StatusFailed || d.FailedStep == "checks" {
				t.Fatalf("the group = %s at %q (%s), want it deployed as before and failed at its release", d.Status, d.FailedStep, d.Reason)
			}
		case slices.Contains(d.ServiceIDs, api):
			if d.Status != deploys.StatusFailed {
				t.Fatalf("api's deployment = %s, want held back", d.Status)
			}
		}
	}
	if group == uuid.Nil {
		t.Fatal("no deployment for the group")
	}
	delete(g.h.failFor, "web/release")
	delete(g.h.failFor, "worker/release")
	delete(g.h.failFor, "api2/release")
	before := len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": group})
	if d := g.wait(t, group); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; slices.Contains(names, "api-db") {
		t.Fatalf("the retry started %v, want nothing taken along", names)
	}
	if slices.Contains(g.get(t, group).ServiceIDs, apiDB) {
		t.Fatal("the retried group covers api-db")
	}
}

// #1878 rule (b), shape B2: on a live app a new group {api (new built part),
// cache (ready-made, not live)}; cache is linked to a new database. Only the
// never-ran built parts' databases count, so neither the request nor the
// retry takes cache-db along.
func TestAppDeploy_ARetryTakesOnlyTheNeverRanBuiltPartsDatabasesNotAReadyMadeMembers(t *testing.T) {
	g := setupGit(t)
	project, tag := g.liveApp(t)
	ctx := context.Background()
	api := g.newBuiltPart(t, "api", false)
	cache := g.service(t, g.env, "cache")
	cacheDB := g.newDBFor(t, "cache-db", cache)
	grp := g.must(t, dev, "group.create", map[string]any{"environmentId": g.env, "name": "api", "imageRepo": "ghcr.io/harbourpine/booking/api"})["id"].(uuid.UUID)
	g.must(t, dev, "group.set_release", map[string]any{"groupId": grp, "command": []string{"npx", "prisma", "migrate", "deploy"}})
	g.must(t, dev, "service.set_group", map[string]any{"serviceId": api, "groupId": grp})
	if _, err := g.pool.Exec(ctx, `update services set group_id = $2 where id = $1`, cache, grp); err != nil {
		t.Fatal(err)
	}
	g.h.failFor["api/release"] = "the migration could not run"
	before := len(startedNames(g.h, proto.JobStart))

	call := ciCall(project, tag)
	call["digests"] = map[string]string{"web": goodDigest, "worker": workerDigest, "api": workerDigest}
	out := g.must(t, dev, "deploy.request", call)
	var failed uuid.UUID
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); slices.Contains(d.ServiceIDs, api) {
			failed = id
		}
	}
	if d := g.get(t, failed); d.Status != deploys.StatusFailed || d.FailedStep != "release" {
		t.Fatalf("the new group = %s at %q, want failed at release", d.Status, d.FailedStep)
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; slices.Contains(names, "cache-db") {
		t.Fatalf("the request started %v, want cache-db left alone", names)
	}
	delete(g.h.failFor, "api/release")
	before = len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": failed})
	if d := g.wait(t, failed); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; slices.Contains(names, "cache-db") {
		t.Fatalf("the retry started %v, want cache-db left alone", names)
	}
	if slices.Contains(g.get(t, failed).ServiceIDs, cacheDB) {
		t.Fatal("the retried deployment covers cache-db")
	}
}

// A whole-app first deploy: the request takes the new databases of the
// built parts and of the ready-made parts nothing has started, not those of
// a ready-made part that already runs; the retry takes exactly the same.
func TestAppDeploy_WholeAppFirstDeployRetryLeavesALiveReadyMadePartsNewDatabaseAlone(t *testing.T) {
	g := setupGit(t)
	project, tag, database := g.twoBuiltAndADatabase(t)
	cache := g.service(t, g.env, "cache")
	if _, err := g.pool.Exec(context.Background(), `update services set group_id = (select group_id from services where id = $2),
		live_image = 'redis', live_tag = '7', live_settings = settings where id = $1`, cache, g.web); err != nil {
		t.Fatal(err)
	}
	cacheDB := g.newDBFor(t, "cache-db", cache)
	failed := g.firstRunFailedAtRelease(t, project, tag, database, true)
	if names := startedNames(g.h, proto.JobStart); slices.Contains(names, "cache-db") {
		t.Fatalf("the request started %v, want cache-db left alone", names)
	}
	before := len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": failed})
	if d := g.wait(t, failed); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	names := startedNames(g.h, proto.JobStart)[before:]
	if !slices.Contains(names, "web-db") || slices.Contains(names, "cache-db") {
		t.Fatalf("the retry started %v, want web-db and not cache-db", names)
	}
	if slices.Contains(g.get(t, failed).ServiceIDs, cacheDB) {
		t.Fatal("the retried deployment covers cache-db")
	}
}
