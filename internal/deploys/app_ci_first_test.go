// Tests for an app's first deploy from GitHub (#1841): its never-deployed
// ready-made parts (a database) start first, as a dashboard first deploy
// starts them, so the release step has something to reach; a later run
// leaves them alone.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// workerDigest is what the fixture's run built for worker.
const workerDigest = "sha256:" + "2222222222222222222222222222222222222222222222222222222222222222"

// twoBuiltAndADatabase makes the fixture's app web and worker (built on
// GitHub, one deploy group with a release step) and a database nothing has
// started yet.
func (g *gitFixture) twoBuiltAndADatabase(t *testing.T) (project uuid.UUID, tag string, database uuid.UUID) {
	t.Helper()
	project = g.onGitHub(t)
	worker := g.service(t, g.env, "worker")
	g.fromGit(t, worker, nil)
	if _, err := g.pool.Exec(context.Background(), `update services set image = 'ghcr.io/harbourpine/booking/worker', tag = 'latest', source = jsonb_set(source, '{active}', '"registry"') where id = $1`, worker); err != nil {
		t.Fatal(err)
	}
	database = g.addLinkedDB(t, "web-db")
	g.group(t, []string{"npx", "prisma", "migrate", "deploy"}, g.web, worker)
	tag = commit('a')
	g.onBranch("main", tag, "identical")
	return project, tag, database
}

// ciCall is the workflow's call for both built parts.
func ciCall(project uuid.UUID, tag string) map[string]any {
	return map[string]any{"projectId": project, "tag": tag, "run": "https://github.com/harbourpine/booking/actions/runs/9", "digests": map[string]string{"web": goodDigest, "worker": workerDigest}}
}

// order lists the start, health and release jobs the helper got, in order.
func order(h *fakeHelper) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, j := range h.jobs {
		if j.Kind == proto.JobStart || j.Kind == proto.JobHealth || j.Kind == proto.JobRelease {
			out = append(out, string(j.Kind)+":"+j.Service.Name)
		}
	}
	return out
}

func TestAppDeploy_FirstDeployStartsTheNeverDeployedReadyMadePartsFirst(t *testing.T) {
	g := setupGit(t)
	project, tag, _ := g.twoBuiltAndADatabase(t)

	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); d.Status != deploys.StatusSucceeded {
			t.Fatalf("deployment %s = %s (%s: %s)", id, d.Status, d.FailedStep, d.Reason)
		}
	}
	got := order(g.h)
	// The database starts and is healthy before anything else, the release
	// step runs after it, and the built parts start after the release step.
	if len(got) < 4 || got[0] != "start:web-db" || got[1] != "health:web-db" {
		t.Fatalf("order = %v, want the database started and healthy first", got)
	}
	rel := slices.Index(got, "release:web")
	if rel < 0 {
		rel = slices.Index(got, "release:worker")
	}
	if rel < 2 || rel > slices.Index(got, "start:web") || rel > slices.Index(got, "start:worker") {
		t.Fatalf("order = %v, want the release step after the database and before the built parts start", got)
	}
	if n := len(startedNames(g.h, proto.JobStart)); n != 3 {
		t.Fatalf("started %v, want the database, web and worker once each", startedNames(g.h, proto.JobStart))
	}

	// A second run leaves the ready-made part alone.
	before := len(startedNames(g.h, proto.JobStart))
	out = g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); d.Status != deploys.StatusSucceeded {
			t.Fatalf("second run: deployment %s = %s (%s: %s)", id, d.Status, d.FailedStep, d.Reason)
		}
	}
	names := startedNames(g.h, proto.JobStart)[before:]
	if slices.Contains(names, "web-db") {
		t.Fatalf("the second run started %v, want the database left alone", names)
	}
	if !slices.Contains(names, "web") || !slices.Contains(names, "worker") {
		t.Fatalf("the second run started %v, want web and worker", names)
	}
}

// Only the first deploy starts ready-made parts: on an app that already
// runs, a part its owner added and has not deployed yet (a Redis being set
// up) is not started by the next push.
func TestAppDeploy_ALaterRunLeavesANewReadyMadePartAlone(t *testing.T) {
	g := setupGit(t)
	project, tag, _ := g.twoBuiltAndADatabase(t)
	first := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range first["deploymentIds"].([]uuid.UUID) {
		g.wait(t, id)
	}
	g.service(t, g.env, "cache")
	before := len(startedNames(g.h, proto.JobStart))
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); d.Status != deploys.StatusSucceeded {
			t.Fatalf("deployment %s = %s (%s)", id, d.Status, d.Reason)
		}
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; slices.Contains(names, "cache") {
		t.Fatalf("started %v, want the new cache left alone", names)
	}
}

// A part that builds on the server and has no repository yet cannot be
// deployed by the workflow, so the first batch leaves it out and succeeds.
func TestAppDeploy_FirstDeployLeavesOutAPartThatBuildsOnTheServer(t *testing.T) {
	g := setupGit(t)
	project, tag, _ := g.twoBuiltAndADatabase(t)
	extra := g.service(t, g.env, "extra")
	if _, err := g.pool.Exec(context.Background(), `update services set source = '{"active":"git","git":{}}' where id = $1`, extra); err != nil {
		t.Fatal(err)
	}
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); d.Status != deploys.StatusSucceeded {
			t.Fatalf("deployment %s = %s (%s)", id, d.Status, d.Reason)
		}
	}
	if names := startedNames(g.h, proto.JobStart); slices.Contains(names, "extra") || !slices.Contains(names, "web-db") {
		t.Fatalf("started %v, want web-db and no extra", names)
	}
}

// The deployment that holds only the database is not "built on GitHub" and
// has no run; the call is answered with a built part's deployment.
func TestAppDeploy_TheDatabaseDeploymentIsNotBuiltOnGitHubAndIsNotTheAnswer(t *testing.T) {
	g := setupGit(t)
	project, tag, database := g.twoBuiltAndADatabase(t)
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	var dbDeployments int
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		g.wait(t, id)
		d := g.get(t, id)
		on, run := g.builtOnAndRun(t, id)
		if slices.Contains(d.ServiceIDs, database) {
			dbDeployments++
			if on != "" || run != "" {
				t.Fatalf("the database's deployment says built on %q, run %q", on, run)
			}
			continue
		}
		if on != deploys.BuiltOnGitHub || run == "" {
			t.Fatalf("a built part's deployment says built on %q, run %q", on, run)
		}
	}
	if dbDeployments != 1 {
		t.Fatalf("%d deployments hold the database, want 1", dbDeployments)
	}
	answer := g.get(t, out["deploymentId"].(uuid.UUID))
	if slices.Contains(answer.ServiceIDs, database) || g.builtOn(t, answer.ID) != deploys.BuiltOnGitHub {
		t.Fatalf("the answer is the deployment of %v, want a built part's", answer.ServiceIDs)
	}
}

// A database that fails to start on the first deploy stops the built parts
// before they start against it, and says so.
func TestAppDeploy_ADatabaseThatFailsToStartStopsTheBuiltParts(t *testing.T) {
	g := setupGit(t)
	project, tag, _ := g.twoBuiltAndADatabase(t)
	g.h.failFor["web-db/start"] = "the database could not start"
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for i, id := range out["deploymentIds"].([]uuid.UUID) {
		d := g.wait(t, id)
		if d.Status != deploys.StatusFailed {
			t.Fatalf("deployment %d = %s, want failed", i, d.Status)
		}
	}
	if names := startedNames(g.h, proto.JobStart); slices.Contains(names, "web") || slices.Contains(names, "worker") {
		t.Fatalf("started %v, want no built part started against a database that failed", names)
	}
	if n := g.count0(); n != 0 {
		t.Fatalf("release ran %d times", n)
	}
}

func (g *gitFixture) count0() int { return g.h.count(proto.JobRelease) }

// builtOnAndRun reads what a deployment was recorded as built on, and its run.
func (g *gitFixture) builtOnAndRun(t *testing.T, id uuid.UUID) (builtOn, run string) {
	t.Helper()
	if err := g.pool.QueryRow(context.Background(), `select coalesce(built_on, ''), coalesce(ci_run, '') from deployments where id = $1`, id).Scan(&builtOn, &run); err != nil {
		t.Fatal(err)
	}
	return builtOn, run
}

func (g *gitFixture) builtOn(t *testing.T, id uuid.UUID) string {
	on, _ := g.builtOnAndRun(t, id)
	return on
}

// firstRunFailedAtRelease makes the 1.14.0 shape: the app's first run from
// GitHub failed at the release step and its database was never started. It
// runs the first deploy with the release step failing, then puts the
// database back to "never started" (as a 1.14.0 first run left it) and
// returns the failed deployment of the built parts.
func (g *gitFixture) firstRunFailedAtRelease(t *testing.T, project uuid.UUID, tag string, database uuid.UUID, dropDatabaseDeployment bool) uuid.UUID {
	t.Helper()
	g.h.failFor["web/release"] = "the migration could not run"
	g.h.failFor["worker/release"] = "the migration could not run"
	g.h.failFor["cache/release"] = "the migration could not run"
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		g.wait(t, id)
	}
	failed := out["deploymentId"].(uuid.UUID)
	if d := g.get(t, failed); d.Status != deploys.StatusFailed || d.FailedStep != "release" {
		t.Fatalf("the first run = %s at %q, want failed at release", d.Status, d.FailedStep)
	}
	if _, err := g.pool.Exec(context.Background(), `update services set live_settings = null, live_image = null, live_tag = null where id = $1`, database); err != nil {
		t.Fatal(err)
	}
	// A 1.14.0 first run made no deployment for the database at all.
	if dropDatabaseDeployment {
		if _, err := g.pool.Exec(context.Background(), `delete from deployments where service_ids = array[$1::uuid]`, database); err != nil {
			t.Fatal(err)
		}
	}
	delete(g.h.failFor, "web/release")
	delete(g.h.failFor, "worker/release")
	delete(g.h.failFor, "cache/release")
	return failed
}

// #1845: Retry from the release step takes the app's never-started database
// along, as the first deploy does, so the release step has a database.
func TestAppDeploy_RetryFromTheReleaseStepStartsTheNeverStartedDatabase(t *testing.T) {
	g := setupGit(t)
	project, tag, database := g.twoBuiltAndADatabase(t)
	failed := g.firstRunFailedAtRelease(t, project, tag, database, true)
	startsBefore, jobsBefore := len(startedNames(g.h, proto.JobStart)), len(order(g.h))
	releasesBefore := g.h.count(proto.JobRelease)

	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": failed})
	if d := g.wait(t, failed); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if names := startedNames(g.h, proto.JobStart)[startsBefore:]; !slices.Contains(names, "web-db") {
		t.Fatalf("the retry started %v, want the database too", names)
	}
	got := order(g.h)[jobsBefore:]
	dbStart := slices.Index(got, "start:web-db")
	rel := slices.IndexFunc(got, func(s string) bool { return s == "release:web" || s == "release:worker" })
	if dbStart < 0 || rel < 0 || dbStart > rel || slices.Index(got, "health:web-db") < 0 || slices.Index(got, "health:web-db") > rel {
		t.Fatalf("order = %v, want the database started and healthy before the release step", got)
	}
	if g.h.count(proto.JobRelease) == releasesBefore {
		t.Fatal("the release step did not run again")
	}
	if a := g.activity(t); len(a) == 0 || !strings.HasPrefix(a[0], "Retried the deploy of ") ||
		!strings.Contains(a[0], " from its release step, and started web-db first, which never ran before") || strings.HasSuffix(a[0], ".") {
		t.Fatalf("activity = %q", a)
	}
	var live bool
	if err := g.pool.QueryRow(context.Background(), `select live_settings is not null from services where id = $1`, database).Scan(&live); err != nil || !live {
		t.Fatalf("the database is live = %v, %v", live, err)
	}
}

// #1846: an app's first deploy from GitHub takes a database a part is linked
// to, as the dashboard's whole-app first deploy does, and leaves a database
// no part is linked to alone.
func TestAppDeploy_FirstDeployLeavesADatabaseNoPartIsLinkedToAlone(t *testing.T) {
	g := setupGit(t)
	project, tag, _ := g.twoBuiltAndADatabase(t)
	stray := g.service(t, g.env, "stray-db")
	if _, err := g.pool.Exec(context.Background(), `update services set kind = 'database' where id = $1`, stray); err != nil {
		t.Fatal(err)
	}
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); d.Status != deploys.StatusSucceeded {
			t.Fatalf("deployment %s = %s (%s: %s)", id, d.Status, d.FailedStep, d.Reason)
		}
	}
	names := startedNames(g.h, proto.JobStart)
	if slices.Contains(names, "stray-db") || !slices.Contains(names, "web-db") {
		t.Fatalf("started %v, want the linked web-db and not stray-db", names)
	}
}

// #1847: the Activity line says the parts start first and never ran before,
// not that they were started (they may not have been).
func TestAppDeploy_ActivitySaysTheReadyMadePartsStartFirst(t *testing.T) {
	g := setupGit(t)
	project, tag, _ := g.twoBuiltAndADatabase(t)
	g.h.failFor["web-db/start"] = "the database could not start"
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		g.wait(t, id)
	}
	a := g.activity(t)
	if len(a) == 0 || !strings.Contains(a[0], "It also starts web-db first, which never ran before.") || strings.Contains(a[0], "also started") {
		t.Fatalf("activity = %q", a)
	}
}

// #1847: the deploy list's entry takes its tag and commit from a built
// part's deployment, never the database's that goes first.
func TestAppDeploy_TheEntryCarriesABuiltPartsTagNotTheDatabases(t *testing.T) {
	g := setupGit(t)
	project, tag, database := g.twoBuiltAndADatabase(t)
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		g.wait(t, id)
	}
	built := g.get(t, out["deploymentId"].(uuid.UUID))
	if slices.Contains(built.ServiceIDs, database) {
		t.Fatal("the answer holds the database")
	}
	l := g.entries(t, deploys.EntryFilter{Limit: 10})
	if len(l.Deploys) != 1 {
		t.Fatalf("%d entries, want 1", len(l.Deploys))
	}
	e := l.Deploys[0]
	if e.Tag != built.Tag || e.Commit != built.CommitSHA || e.Source != built.Source || e.Tag == "18" {
		t.Fatalf("entry tag %q commit %q source %q, want the built part's %q %q %q", e.Tag, e.Commit, e.Source, built.Tag, built.CommitSHA, built.Source)
	}
}

// The 1.14.1 shape: the database's own deployment failed to start it, and the
// built parts' deployment was stopped before it ran (it would have started
// against a database that is not there). Retry starts the database with the
// built parts, where the database's own deployment is left as it was.
func TestAppDeploy_RetryAfterTheDatabasesOwnDeploymentFailedStartsItWithTheBuiltParts(t *testing.T) {
	g := setupGit(t)
	project, tag, database := g.twoBuiltAndADatabase(t)
	g.h.failFor["web-db/start"] = "the database could not start"
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		g.wait(t, id)
	}
	failed := out["deploymentId"].(uuid.UUID)
	if d := g.get(t, failed); d.Status != deploys.StatusFailed || d.FailedStep != "checks" {
		t.Fatalf("the built parts' deployment = %s at %q, want failed at checks", d.Status, d.FailedStep)
	}
	delete(g.h.failFor, "web-db/start")
	before := len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": failed})
	if d := g.wait(t, failed); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; !slices.Contains(names, "web-db") || !slices.Contains(names, "web") {
		t.Fatalf("the retry started %v, want the database and the built parts", names)
	}
	var live bool
	if err := g.pool.QueryRow(context.Background(), `select live_settings is not null from services where id = $1`, database).Scan(&live); err != nil || !live {
		t.Fatalf("the database is live = %v, %v", live, err)
	}
}

// The retry takes a database along only for an app's first deploy from
// GitHub. On a live app, a database linked since is left for the dashboard,
// as the CI deploy itself leaves it.
func TestAppDeploy_RetryOnALiveAppLeavesANewlyLinkedDatabaseAlone(t *testing.T) {
	g := setupGit(t)
	project, tag, _ := g.twoBuiltAndADatabase(t)
	first := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range first["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); d.Status != deploys.StatusSucceeded {
			t.Fatalf("first run: %s (%s)", d.Status, d.Reason)
		}
	}
	g.h.failFor["web/release"] = "the migration could not run"
	g.h.failFor["worker/release"] = "the migration could not run"
	second := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range second["deploymentIds"].([]uuid.UUID) {
		g.wait(t, id)
	}
	failed := second["deploymentId"].(uuid.UUID)
	if d := g.get(t, failed); d.Status != deploys.StatusFailed {
		t.Fatalf("the second run = %s, want failed", d.Status)
	}
	delete(g.h.failFor, "web/release")
	delete(g.h.failFor, "worker/release")
	g.addLinkedDB(t, "late-db")
	ids := g.get(t, failed).ServiceIDs
	before := len(startedNames(g.h, proto.JobStart))

	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": failed})
	if d := g.wait(t, failed); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; slices.Contains(names, "late-db") {
		t.Fatalf("the retry started %v, want late-db left alone", names)
	}
	if got := g.get(t, failed).ServiceIDs; !slices.Equal(got, ids) {
		t.Fatalf("the deployment covers %v after the retry, want %v", got, ids)
	}
	if a := g.activity(t); len(a) == 0 || strings.Contains(a[0], "which never ran before") {
		t.Fatalf("activity = %q, want no mention of a database that never ran before", a)
	}
}

// A group's never-run built parts and a ready-made member that already runs
// (a Redis started from the dashboard): the deploy is still the built parts'
// first, so its retry takes the never-started database along (#1845).
func TestAppDeploy_RetryTakesTheDatabaseAlongWhenAReadyMadeGroupMemberAlreadyRuns(t *testing.T) {
	g := setupGit(t)
	project, tag, database := g.twoBuiltAndADatabase(t)
	cache := g.service(t, g.env, "cache")
	if _, err := g.pool.Exec(context.Background(), `update services set group_id = (select group_id from services where id = $2),
		live_image = 'redis', live_tag = '7', live_settings = settings where id = $1`, cache, g.web); err != nil {
		t.Fatal(err)
	}
	failed := g.firstRunFailedAtRelease(t, project, tag, database, true)
	if d := g.get(t, failed); !slices.Contains(d.ServiceIDs, cache) {
		t.Fatalf("the deployment covers %v, want the cache in it", d.ServiceIDs)
	}
	before := len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": failed})
	if d := g.wait(t, failed); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; !slices.Contains(names, "web-db") {
		t.Fatalf("the retry started %v, want the database too", names)
	}
}

// A new built part added to a live app, linked to a new database: the part's
// deploy is its first, so its retry takes that database along, and the
// parts that already run are not touched.
func TestAppDeploy_RetryOfANewBuiltPartTakesItsNewDatabaseAlong(t *testing.T) {
	g := setupGit(t)
	project, tag, _ := g.twoBuiltAndADatabase(t)
	first := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range first["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); d.Status != deploys.StatusSucceeded {
			t.Fatalf("first run: %s (%s)", d.Status, d.Reason)
		}
	}
	ctx := context.Background()
	api := g.service(t, g.env, "api")
	g.fromGit(t, api, nil)
	if _, err := g.pool.Exec(ctx, `update services set image = 'ghcr.io/harbourpine/booking/api', tag = 'latest', source = jsonb_set(source, '{active}', '"registry"') where id = $1`, api); err != nil {
		t.Fatal(err)
	}
	apiDB := g.must(t, dev, "service.create", map[string]any{"environmentId": g.env, "name": "api-db", "image": "postgres", "tag": "18", "settings": map[string]any{"port": 5432}})["id"].(uuid.UUID)
	if _, err := g.pool.Exec(ctx, `update services set kind = 'database' where id = $1`, apiDB); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, apiDB, api); err != nil {
		t.Fatal(err)
	}
	apiGroup := g.must(t, dev, "group.create", map[string]any{"environmentId": g.env, "name": "api", "imageRepo": "ghcr.io/harbourpine/booking/api"})["id"].(uuid.UUID)
	g.must(t, dev, "group.set_release", map[string]any{"groupId": apiGroup, "command": []string{"npx", "prisma", "migrate", "deploy"}})
	g.must(t, dev, "service.set_group", map[string]any{"serviceId": api, "groupId": apiGroup})

	g.h.failFor["api/release"] = "the migration could not run"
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
		t.Fatalf("the new part's deploy = %s at %q, want failed at release", d.Status, d.FailedStep)
	}
	delete(g.h.failFor, "api/release")
	// The request now starts api-db itself (#1878); put it back to never
	// started, as a release made before that left it, so the retry has it to
	// take along.
	if _, err := g.pool.Exec(ctx, `update services set live_settings = null, live_image = null, live_tag = null where id = $1`, apiDB); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(ctx, `delete from deployments where service_ids = array[$1::uuid]`, apiDB); err != nil {
		t.Fatal(err)
	}
	before := len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": failed})
	if d := g.wait(t, failed); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	names := startedNames(g.h, proto.JobStart)[before:]
	if !slices.Contains(names, "api-db") || slices.Contains(names, "web") || slices.Contains(names, "web-db") {
		t.Fatalf("the retry started %v, want api-db and api only", names)
	}
}

// The 1.14.0 shape with no deploy group: each built part had a deployment of
// its own and the database none. The retry of one takes the database along.
func TestAppDeploy_RetryTakesTheDatabaseAlongWithoutADeployGroup(t *testing.T) {
	g := setupGit(t)
	project := g.onGitHub(t)
	worker := g.service(t, g.env, "worker")
	g.fromGit(t, worker, nil)
	if _, err := g.pool.Exec(context.Background(), `update services set image = 'ghcr.io/harbourpine/booking/worker', tag = 'latest', source = jsonb_set(source, '{active}', '"registry"') where id = $1`, worker); err != nil {
		t.Fatal(err)
	}
	database := g.addLinkedDB(t, "web-db")
	tag := commit('a')
	g.onBranch("main", tag, "identical")
	g.h.failFor["web/start"] = "web could not start"
	out := g.must(t, dev, "deploy.request", ciCall(project, tag))
	var failed uuid.UUID
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); slices.Contains(d.ServiceIDs, g.web) {
			failed = id
		}
	}
	if d := g.get(t, failed); d.Status != deploys.StatusFailed {
		t.Fatalf("web's deployment = %s, want failed", d.Status)
	}
	// What 1.14.0 left: the database never started, and no deployment of it.
	if _, err := g.pool.Exec(context.Background(), `update services set live_settings = null, live_image = null, live_tag = null where id = $1`, database); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(context.Background(), `delete from deployments where service_ids = array[$1::uuid]`, database); err != nil {
		t.Fatal(err)
	}
	delete(g.h.failFor, "web/start")
	before := len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": failed})
	if d := g.wait(t, failed); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; !slices.Contains(names, "web-db") {
		t.Fatalf("the retry started %v, want the database too", names)
	}
}

// liveApp runs the fixture's first deploy (web and worker) to the end, so
// the app is live.
func (g *gitFixture) liveApp(t *testing.T) (project uuid.UUID, tag string) {
	t.Helper()
	project, tag, _ = g.twoBuiltAndADatabase(t)
	first := g.must(t, dev, "deploy.request", ciCall(project, tag))
	for _, id := range first["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); d.Status != deploys.StatusSucceeded {
			t.Fatalf("first run: %s (%s)", d.Status, d.Reason)
		}
	}
	return project, tag
}

// newBuiltPartWithDB adds a new part built on GitHub, linked to a new
// database of its own, and returns both. Its group is the same as web's when
// withWebsGroup, else it has none.
func (g *gitFixture) newBuiltPartWithDB(t *testing.T, withWebsGroup bool) (api, apiDB uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	api = g.service(t, g.env, "api")
	g.fromGit(t, api, nil)
	if _, err := g.pool.Exec(ctx, `update services set image = 'ghcr.io/harbourpine/booking/api', tag = 'latest', source = jsonb_set(source, '{active}', '"registry"') where id = $1`, api); err != nil {
		t.Fatal(err)
	}
	apiDB = g.must(t, dev, "service.create", map[string]any{"environmentId": g.env, "name": "api-db", "image": "postgres", "tag": "18", "settings": map[string]any{"port": 5432}})["id"].(uuid.UUID)
	if _, err := g.pool.Exec(ctx, `update services set kind = 'database' where id = $1`, apiDB); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, apiDB, api); err != nil {
		t.Fatal(err)
	}
	if withWebsGroup {
		var grp uuid.UUID
		if err := g.pool.QueryRow(ctx, `select group_id from services where id = $1`, g.web).Scan(&grp); err != nil {
			t.Fatal(err)
		}
		g.must(t, dev, "service.set_group", map[string]any{"serviceId": api, "groupId": grp})
	}
	return api, apiDB
}

func ciCallWithAPI(project uuid.UUID, tag string) map[string]any {
	call := ciCall(project, tag)
	call["digests"] = map[string]string{"web": goodDigest, "worker": workerDigest, "api": workerDigest}
	return call
}

// #1878: a new part built on GitHub added to a live app, with no deploy
// group, starts its new linked database on its first deploy from GitHub.
func TestAppDeploy_ANewUngroupedBuiltPartOnALiveAppStartsItsNewDatabase(t *testing.T) {
	g := setupGit(t)
	project, tag := g.liveApp(t)
	_, apiDB := g.newBuiltPartWithDB(t, false)
	before := len(startedNames(g.h, proto.JobStart))

	out := g.must(t, dev, "deploy.request", ciCallWithAPI(project, tag))
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		if d := g.wait(t, id); d.Status != deploys.StatusSucceeded {
			t.Fatalf("deployment %s = %s (%s)", id, d.Status, d.Reason)
		}
	}
	names := startedNames(g.h, proto.JobStart)[before:]
	if i, j := slices.Index(names, "api-db"), slices.Index(names, "api"); i < 0 || j < 0 || i > j {
		t.Fatalf("started %v, want api-db and then api", names)
	}
	if slices.Contains(names, "web-db") {
		t.Fatalf("started %v, want the app's ready-made parts left alone", names)
	}
	var live bool
	if err := g.pool.QueryRow(context.Background(), `select live_settings is not null from services where id = $1`, apiDB).Scan(&live); err != nil || !live {
		t.Fatalf("api-db is live = %v, %v", live, err)
	}
	if a := g.activity(t); len(a) == 0 || !strings.Contains(a[0], " It also starts api-db first, which never ran before.") {
		t.Fatalf("activity = %q", a)
	}
}

// #1878 rule (b): the new part joins the group of the live web and worker.
// Its new database is taken along on the request; when it fails, the group
// (live parts too) is held back, and the retry of the group takes the
// database along again, so the request and the retry agree.
func TestAppDeploy_ANewBuiltPartInALiveGroupTakesItsNewDatabaseAlongOnRequestAndRetry(t *testing.T) {
	g := setupGit(t)
	project, tag := g.liveApp(t)
	api, apiDB := g.newBuiltPartWithDB(t, true)
	g.h.failFor["api-db/start"] = "the database could not start"
	before := len(startedNames(g.h, proto.JobStart))

	out := g.must(t, dev, "deploy.request", ciCallWithAPI(project, tag))
	var group uuid.UUID
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		d := g.wait(t, id)
		if d.Status != deploys.StatusFailed {
			t.Fatalf("deployment %s = %s, want failed", id, d.Status)
		}
		if slices.Contains(d.ServiceIDs, api) {
			group = id
		}
	}
	names := startedNames(g.h, proto.JobStart)[before:]
	if !slices.Contains(names, "api-db") {
		t.Fatalf("started %v, want api-db tried by the request", names)
	}
	if slices.Contains(names, "web") || slices.Contains(names, "api") {
		t.Fatalf("started %v, want the group held back by the failing database", names)
	}

	delete(g.h.failFor, "api-db/start")
	before = len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": group})
	if d := g.wait(t, group); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	names = startedNames(g.h, proto.JobStart)[before:]
	if !slices.Contains(names, "api-db") || slices.Contains(names, "web-db") {
		t.Fatalf("the retry started %v, want api-db taken along and nothing else new", names)
	}
	if !slices.Contains(g.get(t, group).ServiceIDs, apiDB) {
		t.Fatal("the retried deployment does not cover api-db")
	}
}

// #1878 rule (b): a new database linked to a new built part and also to a
// live part holds back only the new part's own deployment. The live group
// deploys as before, and its retry agrees: it takes nothing along.
func TestAppDeploy_ANewDatabaseSharedWithALivePartHoldsBackOnlyTheNewPartsGroup(t *testing.T) {
	g := setupGit(t)
	project, tag := g.liveApp(t)
	api, apiDB := g.newBuiltPartWithDB(t, false)
	if _, err := g.pool.Exec(context.Background(), `insert into database_links (database_id, service_id) values ($1, $2)`, apiDB, g.web); err != nil {
		t.Fatal(err)
	}
	g.h.failFor["api-db/start"] = "the database could not start"
	// The live group's release fails, so it can be retried: it must fail
	// there, not at the checks for the new database.
	g.h.failFor["web/release"] = "the migration could not run"
	g.h.failFor["worker/release"] = "the migration could not run"
	before := len(startedNames(g.h, proto.JobStart))

	out := g.must(t, dev, "deploy.request", ciCallWithAPI(project, tag))
	var live uuid.UUID
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		d := g.wait(t, id)
		switch {
		case slices.Contains(d.ServiceIDs, api):
			if d.Status != deploys.StatusFailed {
				t.Fatalf("the new part's deployment = %s, want failed", d.Status)
			}
		case slices.Contains(d.ServiceIDs, apiDB):
			if d.Status != deploys.StatusFailed {
				t.Fatalf("the database's deployment = %s, want failed", d.Status)
			}
		default:
			live = id
			if d.Status != deploys.StatusFailed || d.FailedStep == "checks" {
				t.Fatalf("the live group = %s at %q (%s), want it deployed as before and failed at its release", d.Status, d.FailedStep, d.Reason)
			}
		}
	}
	if live == uuid.Nil {
		t.Fatal("no deployment for the live group")
	}
	names := startedNames(g.h, proto.JobStart)[before:]
	if slices.Contains(names, "api") {
		t.Fatalf("started %v, want api held back", names)
	}

	delete(g.h.failFor, "web/release")
	delete(g.h.failFor, "worker/release")
	before = len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": live})
	if d := g.wait(t, live); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; slices.Contains(names, "api-db") {
		t.Fatalf("the retry started %v, want nothing taken along", names)
	}
	if slices.Contains(g.get(t, live).ServiceIDs, apiDB) {
		t.Fatal("the retried live deployment covers api-db")
	}
}

// The retry of a deployment that did not run on GitHub takes nothing along,
// even for a first run.
func TestAppDeploy_RetryOfADeploymentNotBuiltOnGitHubTakesNothingAlong(t *testing.T) {
	g := setupGit(t)
	project, tag, database := g.twoBuiltAndADatabase(t)
	failed := g.firstRunFailedAtRelease(t, project, tag, database, true)
	if _, err := g.pool.Exec(context.Background(), `update deployments set built_on = null where id = $1`, failed); err != nil {
		t.Fatal(err)
	}
	before := len(startedNames(g.h, proto.JobStart))
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": failed})
	if d := g.wait(t, failed); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if names := startedNames(g.h, proto.JobStart)[before:]; slices.Contains(names, "web-db") {
		t.Fatalf("the retry started %v, want nothing taken along", names)
	}
}

// #1878 B3: the retry of a retry takes a new database along once. The first
// retry writes the taken database into the deployment's parts; another new
// database linked to the unit must not bring it back a second time on the
// second retry (a duplicate id made the deployment wait for ever). The same
// steps with no other new database are the control.
func TestAppDeploy_ARetryOfARetryTakesEachNewDatabaseAlongOnce(t *testing.T) {
	for _, other := range []bool{true, false} {
		name := "control"
		if other {
			name = "another new database"
		}
		t.Run(name, func(t *testing.T) {
			g := setupGit(t)
			project, tag := g.liveApp(t)
			api, apiDB := g.newBuiltPartWithDB(t, true)
			if other {
				g.newDBFor(t, "web-db2", g.web)
			}
			g.h.failFor["api-db/start"] = "the database could not start"

			out := g.must(t, dev, "deploy.request", ciCallWithAPI(project, tag))
			var group uuid.UUID
			for _, id := range out["deploymentIds"].([]uuid.UUID) {
				if d := g.wait(t, id); slices.Contains(d.ServiceIDs, api) {
					group = id
				}
			}
			g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": group})
			if d := g.wait(t, group); d.Status != deploys.StatusFailed {
				t.Fatalf("retry 1 = %s, want failed", d.Status)
			}

			delete(g.h.failFor, "api-db/start")
			before := len(startedNames(g.h, proto.JobStart))
			g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": group})
			if d := g.wait(t, group); d.Status != deploys.StatusSucceeded {
				t.Fatalf("retry 2 = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
			}
			ids := g.get(t, group).ServiceIDs
			if n := len(slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return id != apiDB })); n != 1 {
				t.Fatalf("service_ids hold api-db %d times: %v", n, ids)
			}
			started := 0
			for _, n := range startedNames(g.h, proto.JobStart)[before:] {
				if n == "api-db" {
					started++
				}
			}
			if started != 1 {
				t.Fatalf("retry 2 started api-db %d times, want once", started)
			}
		})
	}
}
