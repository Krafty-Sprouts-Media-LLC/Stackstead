// Tests for a deploy of an app (#901): its parts' deployments run one after
// another as one deploy; the app's list shows it once with a result per part
// and a partly failed state; a rollback of it points at the deploy it
// brought back; the trigger log names the parts.
package deploys_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// worker adds a second part, worker, from the same image as web.
func (f *fixture) worker(t *testing.T) uuid.UUID {
	t.Helper()
	return f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "worker", "image": "ghcr.io/org/web", "tag": "v1", "settings": map[string]any{"port": 3001}})["id"].(uuid.UUID)
}

// deployApp starts a deploy of the app's parts and waits for every
// deployment of it to end.
func (f *fixture) deployApp(t *testing.T, e *deploys.Engine, action string, in map[string]any) (uuid.UUID, []deploys.Deployment) {
	t.Helper()
	out := f.must(t, dev, action, in)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var list []deploys.Deployment
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		d, err := e.Wait(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, d)
	}
	return out["deployId"].(uuid.UUID), list
}

func (f *fixture) entries(t *testing.T, filter deploys.EntryFilter) deploys.EntryList {
	t.Helper()
	l, err := deploys.Entries(context.Background(), f.pool, f.ws, f.env, filter)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func (f *fixture) setTag(t *testing.T, id uuid.UUID, tag string) {
	t.Helper()
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": id, "tag": tag})
}

func partOf(e deploys.Entry, id uuid.UUID) deploys.PartResult {
	for _, p := range e.Parts {
		if p.ServiceID == id {
			return p
		}
	}
	return deploys.PartResult{}
}

func TestDeployApp_PartsRunInTurnAsOneDeploy(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	id, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	if len(deps) != 2 {
		t.Fatalf("deployments = %d, want one for web and one for worker", len(deps))
	}
	for _, d := range deps {
		if d.Status != deploys.StatusSucceeded || d.BatchID == nil || *d.BatchID != id {
			t.Fatalf("deployment %+v", d)
		}
	}
	// Worker waits for web: its first job comes after web's last.
	if !deps[1].StartedAt.After(*deps[0].FinishedAt) && !deps[1].StartedAt.Equal(*deps[0].FinishedAt) {
		t.Fatalf("worker started at %v, before web finished at %v", deps[1].StartedAt, deps[0].FinishedAt)
	}
	if got := startedNames(h, proto.JobStart); !slices.Equal(got, []string{"web", "worker"}) {
		t.Fatalf("started %v, want web then worker", got)
	}
	l := f.entries(t, deploys.EntryFilter{})
	if len(l.Deploys) != 1 {
		t.Fatalf("entries = %+v, want the deploy once", l.Deploys)
	}
	en := l.Deploys[0]
	if en.ID != id || en.State != "succeeded" || !en.Live || len(en.Parts) != 2 || en.FinishedAt == nil {
		t.Fatalf("entry %+v", en)
	}
	for _, p := range en.Parts {
		if p.State != deploys.PartLive || p.Version == nil || p.Version.Tag != "v1" || p.Before != nil {
			t.Fatalf("part %+v (version %+v)", p, p.Version)
		}
	}
	if l.LiveDeployID == nil || *l.LiveDeployID != id || l.Live[worker].Version.Tag != "v1" {
		t.Fatalf("live %+v %v", l.Live, l.LiveDeployID)
	}
}

func TestDeployApp_PartlyFailedSaysWhichPartKeptWhich(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	first, _ := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	f.setTag(t, f.web, "v2")
	f.setTag(t, worker, "v2")
	h.mu.Lock()
	h.failFor["worker/health"] = "worker did not answer on port 3001"
	h.output[proto.JobHealth] = "Error: connect ECONNREFUSED 127.0.0.1:6379"
	h.mu.Unlock()
	second, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	if deps[0].Status != deploys.StatusSucceeded || deps[1].Status != deploys.StatusFailed {
		t.Fatalf("web %s, worker %s", deps[0].Status, deps[1].Status)
	}
	l := f.entries(t, deploys.EntryFilter{})
	if len(l.Deploys) != 2 || l.Deploys[0].ID != second || l.Deploys[1].ID != first {
		t.Fatalf("entries %+v", l.Deploys)
	}
	en := l.Deploys[0]
	if en.State != deploys.StatePartial || !en.Live {
		t.Fatalf("state %s live %v, want partly failed and live", en.State, en.Live)
	}
	web, wk := partOf(en, f.web), partOf(en, worker)
	if web.State != deploys.PartLive || web.Version.Tag != "v2" || web.Before == nil || web.Before.Version.Tag != "v1" || web.Before.DeployID != first {
		t.Fatalf("web %+v", web)
	}
	if wk.State != deploys.PartFailed || wk.Reason == "" || wk.Before == nil || wk.Before.DeployID != first || wk.Before.Version.Tag != "v1" {
		t.Fatalf("worker %+v", wk)
	}
	if len(wk.LastLines) == 0 || wk.LastLines[0] != "Error: connect ECONNREFUSED 127.0.0.1:6379" {
		t.Fatalf("worker's last lines %q", wk.LastLines)
	}
	// What runs now: web the new version, worker the one before.
	if l.Live[f.web].Version.Tag != "v2" || l.Live[worker].Version.Tag != "v1" || l.Live[worker].DeployID != first {
		t.Fatalf("live %+v", l.Live)
	}
	// The failed filter keeps it; a filter by part keeps both deploys.
	if got := f.entries(t, deploys.EntryFilter{State: "failed"}); len(got.Deploys) != 1 || got.Deploys[0].ID != second {
		t.Fatalf("failed filter %+v", got.Deploys)
	}
	if got := f.entries(t, deploys.EntryFilter{Part: &worker}); len(got.Deploys) != 2 {
		t.Fatalf("worker filter %+v", got.Deploys)
	}

	// The trigger log: one line for web deployed, one for worker failed,
	// each naming its part.
	lines, _, err := deploys.AppTriggers(context.Background(), f.pool, f.ws, f.env, 50)
	if err != nil {
		t.Fatal(err)
	}
	var deployed, failed *deploys.AppTrigger
	for i := range lines {
		if lines[i].DeployID == nil || *lines[i].DeployID != second {
			continue
		}
		switch lines[i].Outcome {
		case deploys.OutcomeDeployed:
			deployed = &lines[i]
		case deploys.OutcomeFailed:
			failed = &lines[i]
		}
	}
	if deployed == nil || len(deployed.Parts) != 1 || deployed.Parts[0].Name != "web" || deployed.StartedBy != dev.Label {
		t.Fatalf("deployed line %+v (all %+v)", deployed, lines)
	}
	if failed == nil || len(failed.Parts) != 1 || failed.Parts[0].Name != "worker" {
		t.Fatalf("failed line %+v", failed)
	}
}

func TestDeployApp_FailedWhenAPartHasNothingRunning(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	h.failFor["web/health"] = "web stopped before it was ready"
	_, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	if deps[0].Status != deploys.StatusFailed || deps[1].Status != deploys.StatusSucceeded {
		t.Fatalf("web %s, worker %s: worker still goes after web failed", deps[0].Status, deps[1].Status)
	}
	en := f.entries(t, deploys.EntryFilter{}).Deploys[0]
	if en.State != "failed" || en.Reason == "" {
		t.Fatalf("entry %s (%s): web has nothing running, so the deploy failed", en.State, en.Reason)
	}
	if p := partOf(en, f.web); p.State != deploys.PartFailed || p.Before != nil {
		t.Fatalf("web %+v", p)
	}
	if p := partOf(en, worker); p.State != deploys.PartLive {
		t.Fatalf("worker %+v", p)
	}
}

func TestDeployApp_KeptWhenTheDeployFailedElsewhere(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	db := f.addLinkedDB(t, "web-db")
	first, _ := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	f.setTag(t, f.web, "v2")
	h.failFor["web/health"] = "web stopped before it was ready"
	// One deployment of both, made on its own (no batch): the database
	// starts first, then web fails, and the database keeps what it ran.
	d := f.deploy(t, e, deploys.Request{ServiceIDs: []uuid.UUID{db, f.web}, Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	en := f.entries(t, deploys.EntryFilter{}).Deploys[0]
	if en.ID != d.ID || len(en.DeploymentIDs) != 1 {
		t.Fatalf("entry %+v, want the one deployment", en)
	}
	if p := partOf(en, db); p.State != deploys.PartKept || p.Before == nil || p.Before.DeployID != first {
		t.Fatalf("database %+v: it kept what it ran", p)
	}
	if en.State != "failed" {
		t.Fatalf("state %s", en.State)
	}
}

// #1199: a failed deploy raises its alert on the part whose own start
// failed, not on a part that started and kept what it ran: that alert turned
// every part of Telema's app red after the deploy that fixed it.
func TestDeployApp_FailedAlertOnlyOnThePartThatFailed(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	db := f.addLinkedDB(t, "web-db")
	f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	w := &watcher{}
	e.Watch(w)
	f.setTag(t, f.web, "v2")
	h.failFor["web/health"] = "web stopped before it was ready"
	f.deploy(t, e, deploys.Request{ServiceIDs: []uuid.UUID{db, f.web}, Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.failedFor) != 1 || w.failedFor[0] != f.web {
		t.Fatalf("failure told about %v, want only web %s (database %s)", w.failedFor, f.web, db)
	}
}

// A deploy that fails before any part starts is still told, once for the
// deployment: nothing else would say it failed.
func TestDeployApp_FailedBeforeAnyStartIsToldOnce(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	db := f.addLinkedDB(t, "web-db")
	f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	w := &watcher{}
	e.Watch(w)
	f.setTag(t, f.web, "v2")
	h.fail[proto.JobPull] = "the registry said no"
	f.deploy(t, e, deploys.Request{ServiceIDs: []uuid.UUID{db, f.web}, Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.app) != 1 || len(w.failedFor) != 0 {
		t.Fatalf("app alerts %v, part alerts %v, want one alert for the deployment (#1827)", w.app, w.failedFor)
	}
}

// A deploy that fails after every part started (its switch, say) is still
// told: no part's own start failed and every part ran, so without the
// fallback nothing would say it failed (review of #1212).
func TestDeployApp_FailedAfterEveryStartIsStillTold(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	db := f.addLinkedDB(t, "web-db")
	f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	w := &watcher{}
	e.Watch(w)
	f.setTag(t, f.web, "v2")
	h.mu.Lock()
	h.desiredErr = errors.New("the server is not connected")
	h.mu.Unlock()
	d := f.deploy(t, e, deploys.Request{ServiceIDs: []uuid.UUID{db, f.web}, Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed {
		t.Fatalf("deploy = %s, want failed", d.Status)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.failedFor) != 2 {
		t.Fatalf("failure told about %v, want both parts", w.failedFor)
	}
}

func TestDeployApp_ANewDatabaseIsTakenAlongOnce(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	worker := f.worker(t)
	db := f.addLinkedDB(t, "app-db")
	if _, err := f.pool.Exec(context.Background(), `insert into database_links (database_id, service_id) values ($1, $2)`, db, worker); err != nil {
		t.Fatal(err)
	}
	_, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	if len(deps) != 2 || !slices.Contains(deps[0].ServiceIDs, db) || slices.Contains(deps[1].ServiceIDs, db) {
		t.Fatalf("deployments cover %v and %v: the database goes with the first only", deps[0].ServiceIDs, deps[1].ServiceIDs)
	}
	for _, d := range deps {
		if d.Status != deploys.StatusSucceeded {
			t.Fatalf("%v: %s (%s)", d.ServiceIDs, d.Status, d.Reason)
		}
	}
}

func TestDeployApp_RefusedWhileOneRuns(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.worker(t)
	gate := make(chan struct{})
	h.gate[proto.JobPull] = gate
	out := f.must(t, dev, "deploy.start_app", map[string]any{"environmentId": f.env})
	if err := f.try(dev, "deploy.start_app", map[string]any{"environmentId": f.env}); err == nil {
		t.Fatal("a second deploy of the same parts started while the first runs")
	}
	// Cancel stops the running one and the one waiting its turn.
	waitFor(t, func() bool {
		d, _ := deploys.Get(context.Background(), f.pool, f.ws, out["deploymentIds"].([]uuid.UUID)[0])
		return d.Status == deploys.StatusRunning
	})
	f.must(t, dev, "deploy.cancel_app", map[string]any{"deployId": out["deployId"]})
	close(gate)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, id := range out["deploymentIds"].([]uuid.UUID) {
		d, err := e.Wait(ctx, id)
		if err != nil || d.Status != deploys.StatusCancelled {
			t.Fatalf("deployment %s: %v", d.Status, err)
		}
	}
	if en := f.entries(t, deploys.EntryFilter{}).Deploys[0]; en.State != "cancelled" {
		t.Fatalf("state %s", en.State)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 100 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out")
}

func TestRollbackApp_PointsAtTheDeployItBroughtBack(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	first, _ := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	f.setTag(t, f.web, "v2")
	f.setTag(t, worker, "v2")
	h.failFor["worker/health"] = "worker failed its health check"
	partial, _ := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	h.mu.Lock()
	delete(h.failFor, "worker/health")
	h.mu.Unlock()

	// Back to the first deploy: web and worker, as one deploy.
	back, deps := f.deployApp(t, e, "deploy.rollback_app", map[string]any{"deployId": first})
	if len(deps) != 2 {
		t.Fatalf("rollback deployments %d", len(deps))
	}
	for _, d := range deps {
		if d.Status != deploys.StatusSucceeded || d.Trigger != deploys.TriggerRollback || d.RollbackOf == nil {
			t.Fatalf("rollback deployment %+v", d)
		}
	}
	l := f.entries(t, deploys.EntryFilter{})
	en := l.Deploys[0]
	if en.ID != back || en.RollbackOf == nil || en.RollbackOf.DeployID != first || !en.Live {
		t.Fatalf("rollback entry %+v (of %+v)", en, en.RollbackOf)
	}
	if p := partOf(en, worker); p.Version.Tag != "v1" || p.Before == nil || p.Before.Version.Tag != "v1" {
		t.Fatalf("worker was already on v1: %+v", p)
	}
	// The first deploy's version is live again, so it says so.
	for _, x := range l.Deploys {
		if x.ID == first && !x.VersionLive {
			t.Fatalf("first deploy %+v does not say its version is live", x)
		}
		if x.ID == partial && x.VersionLive {
			t.Fatal("the partly failed deploy says its version is live")
		}
	}

	// Back to the partly failed one: only web, which went live in it.
	_, deps = f.deployApp(t, e, "deploy.rollback_app", map[string]any{"deployId": partial})
	if len(deps) != 1 || !slices.Equal(deps[0].ServiceIDs, []uuid.UUID{f.web}) {
		t.Fatalf("rollback to the partly failed deploy covers %v, want web only", deps[0].ServiceIDs)
	}
	if err := f.try(dev, "deploy.rollback_app", map[string]any{"deployId": uuid.Must(uuid.NewV7())}); err == nil {
		t.Fatal("a rollback to a deploy that does not exist went ahead")
	}
}

// #1794: a part's version carries its size (memory, CPU, copies), so the page can
// say what a settings deploy changed: "memory 384 MB → 512 MB".
func TestEntries_VersionsCarryTheirSizeSoAChangeCanBeSaid(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": f.web, "settings": map[string]any{"memoryBytes": 384 << 20, "cpu": 0.5}})
	f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": f.web, "settings": map[string]any{"memoryBytes": 512 << 20, "cpu": 1}})
	f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	l := f.entries(t, deploys.EntryFilter{})
	p := partOf(l.Deploys[0], f.web)
	if p.Version == nil || p.Version.MemoryBytes != 512<<20 || p.Version.CPU != 1 {
		t.Fatalf("this deploy's version %+v, want 512 MB and 1 CPU", p.Version)
	}
	if p.Before == nil || p.Before.Version == nil || p.Before.Version.MemoryBytes != 384<<20 || p.Before.Version.CPU != 0.5 {
		t.Fatalf("the version before %+v, want 384 MB and 0.5 CPU", p.Before)
	}
}

// #1794: one deployment's page reads its deploy as the list does.
func TestEntryOf_IsTheDeployOfADeployment(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	f.worker(t)
	id, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	en, err := deploys.EntryOf(context.Background(), f.pool, f.ws, deps[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if en.ID != id || len(en.Parts) != 2 || en.State != "succeeded" {
		t.Fatalf("entry %+v", en)
	}
	if _, err := deploys.EntryOf(context.Background(), f.pool, f.ws, uuid.New()); err == nil {
		t.Fatal("an unknown deployment gave an entry")
	}
}

// #1794: another workspace's deployment is not read, whatever its id.
func TestEntryOf_NeverReadsAnotherWorkspacesDeployment(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	f.worker(t)
	_, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	if _, err := deploys.EntryOf(context.Background(), f.pool, uuid.New(), deps[0].ID); err == nil {
		t.Fatal("a deployment was read through another workspace")
	}
}

// #1794: a deploy made before versions carried their size still reads, with no size.
func TestEntries_AnOlderSnapshotWithoutSettingsStillReads(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	f.worker(t)
	id, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	if _, err := f.pool.Exec(context.Background(), `update deployments set snapshot =
		(select jsonb_object_agg(k, v - 'settings') from jsonb_each(snapshot) as s(k, v)) where workspace_id = $1`, f.ws); err != nil {
		t.Fatal(err)
	}
	en, err := deploys.EntryOf(context.Background(), f.pool, f.ws, deps[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if en.ID != id || len(en.Parts) == 0 {
		t.Fatalf("entry %+v", en)
	}
	for _, p := range en.Parts {
		if p.Version != nil && (p.Version.MemoryBytes != 0 || p.Version.CPU != 0 || p.Version.Replicas != 0) {
			t.Fatalf("a snapshot without settings gave a size: %+v", p.Version)
		}
	}
}

// #1827: the release step runs once for the app, so when it fails the
// deployment is told once, not once for every part it took.
func TestDeployApp_ReleaseFailureIsToldOnce(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	g := f.group(t, []string{"migrate"}, f.web, worker)
	w := &watcher{}
	e.Watch(w)
	h.fail[proto.JobRelease] = "the command exited with code 1"
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "release" {
		t.Fatalf("deployment = %s at %s", d.Status, d.FailedStep)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.app) != 1 || len(w.failedFor) != 0 {
		t.Fatalf("app alerts %v, part alerts %v, want one alert for the app", w.app, w.failedFor)
	}
}

// #1827: a pull that fails on a first deploy of several parts is the
// deployment's failure too, told once.
func TestDeployApp_FirstDeployPullFailureIsToldOnce(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	g := f.group(t, nil, f.web, worker)
	w := &watcher{}
	e.Watch(w)
	h.fail[proto.JobPull] = "the registry said no"
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "pull" {
		t.Fatalf("deployment = %s at %s", d.Status, d.FailedStep)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.app) != 1 || len(w.failedFor) != 0 {
		t.Fatalf("app alerts %v, part alerts %v, want one alert for the app", w.app, w.failedFor)
	}
}

// #1856: the app's one alert is held by its first web part, not by whichever
// part comes first: a database put first must not hold it, or it would clear
// only when a later deploy took the database.
func TestDeployApp_TheAppAlertIsHeldByTheFirstWebPart(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	db := f.addLinkedDB(t, "web-db")
	w := &watcher{}
	e.Watch(w)
	h.fail[proto.JobPull] = "the registry said no"
	f.deploy(t, e, deploys.Request{ServiceIDs: []uuid.UUID{db, worker, f.web}, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.appFor) != 1 || w.appFor[0] != f.web {
		t.Fatalf("the app alert is held by %v, want the first web part %s (worker %s, database %s)", w.appFor, f.web, worker, db)
	}
}

// #1863: a failing before hook says it failed at its own step, not at the
// release step it runs before.
func TestDeployApp_FailingBeforeHookFailsAtItsOwnStep(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	g := f.group(t, []string{"migrate"}, f.web, worker)
	f.must(t, dev, "group.set_release", map[string]any{"groupId": g, "before": []string{"maintenance-on"}})
	h.failCommand = "maintenance-on"
	w := &watcher{}
	e.Watch(w)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "before" {
		t.Fatalf("deployment = %s at %q, want failed at the before step", d.Status, d.FailedStep)
	}
	steps, err := deploys.StepsOf(context.Background(), f.pool, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range steps {
		if st.Key == "release" && st.State == deploys.StepFailed {
			t.Errorf("the release step is marked failed, but it never ran")
		}
		if st.Key == "before" && st.State != deploys.StepFailed {
			t.Errorf("the before step is %s, want failed", st.State)
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.app) != 1 || !strings.HasPrefix(w.app[0], "before-release: ") || len(w.failedFor) != 0 {
		t.Fatalf("app alerts %v, part alerts %v, want one for the app, at the before step", w.app, w.failedFor)
	}
}

// #2274: a deploy cancelled after Before ran still runs After, or the app
// stays as Before left it (in maintenance mode).
func TestDeployApp_AfterRunsThoughTheDeployIsCancelled(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	g := f.group(t, []string{"migrate"}, f.web, f.worker(t))
	f.must(t, dev, "group.set_release", map[string]any{"groupId": g, "before": []string{"maintenance-on"}, "after": []string{"maintenance-off"}})
	gate := make(chan struct{})
	h.gate[proto.JobStart] = gate
	defer close(gate)
	id, err := e.Deploy(context.Background(), deploys.Request{WorkspaceID: f.ws, Actor: dev, GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	ran := func(cmd string) bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return slices.ContainsFunc(h.jobs, func(j proto.Job) bool {
			return j.Kind == proto.JobRelease && len(j.Service.Command) > 0 && j.Service.Command[0] == cmd
		})
	}
	eventually(t, "the start step", func() bool { return slices.Contains(h.kinds(), string(proto.JobStart)) })
	if !ran("maintenance-on") {
		t.Fatal("Before did not run")
	}
	f.must(t, dev, "deploy.cancel", map[string]any{"deploymentId": id})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d, err := e.Wait(ctx, id)
	if err != nil || d.Status != deploys.StatusCancelled {
		t.Fatalf("deployment = %s (%v)", d.Status, err)
	}
	if !ran("maintenance-off") {
		t.Fatal("After never ran: the app stays in maintenance mode")
	}
}
