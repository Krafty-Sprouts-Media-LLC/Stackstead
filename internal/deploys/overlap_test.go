// Tests that every way of starting a deploy respects another deploy of the
// same part already under way (#977): the ones a person asks for (dashboard
// deploy, rollback, rollback of an app's deploy, CI, Try again) are refused,
// and pushes and the registry wait their turn. Also the app deploy pieces
// #977 found: locks over the whole deploy at once, a later part whose new
// database never started, a cancel that only stops runs once it is saved,
// and the list's bounded read.
package deploys_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// running starts a dashboard deploy of web and holds it at its start step.
// release lets it finish and waits for it.
func (f *fixture) running(t *testing.T, e *deploys.Engine, h *fakeHelper, tag string) (uuid.UUID, func()) {
	t.Helper()
	gate := make(chan struct{})
	h.mu.Lock()
	h.gate[proto.JobStart] = gate
	h.mu.Unlock()
	id := f.must(t, dev, "deploy.start", map[string]any{"serviceId": f.web, "tag": tag})["deploymentId"].(uuid.UUID)
	waitFor(t, func() bool {
		d, _ := deploys.Get(context.Background(), f.pool, f.ws, id)
		return d.Status == deploys.StatusRunning
	})
	return id, func() {
		h.mu.Lock()
		delete(h.gate, proto.JobStart)
		h.mu.Unlock()
		close(gate)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := e.Wait(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
}

// active counts web's deployments that are queued, running or waiting.
func (f *fixture) active(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `select count(*) from deployments where $1 = any(service_ids)
		and status in ('queued', 'running', 'waiting')`, f.web).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOverlap_RollbackIsRefusedWhileADeployRuns(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	first := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	_, release := f.running(t, e, h, "v2")
	defer release()
	err := f.try(dev, "deploy.rollback", map[string]any{"deploymentId": first.ID})
	if !refusedWith(err, "already running") {
		t.Fatalf("rollback while a deploy runs: %v; want it refused", err)
	}
	if n := f.active(t); n != 1 {
		t.Fatalf("%d deploys of web under way, want 1", n)
	}
}

func TestOverlap_RollbackOfAnAppDeployIsRefusedWhileADeployRuns(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.worker(t)
	first, _ := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	_, release := f.running(t, e, h, "v2")
	defer release()
	err := f.try(dev, "deploy.rollback_app", map[string]any{"deployId": first})
	if !refusedWith(err, "already running") {
		t.Fatalf("rollback of the app while a deploy of web runs: %v; want it refused", err)
	}
	if n := f.active(t); n != 1 {
		t.Fatalf("%d deploys of web under way, want 1", n)
	}
}

// A deploy from CI is refused with the usual refusal (422, code invalid, in
// the API), so the CI step fails and can be run again.
func TestOverlap_CIDeployIsRefusedWhileADeployRuns(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	_, release := f.running(t, e, h, "v2")
	defer release()
	err := f.try(dev, "deploy.request", map[string]any{"serviceId": f.web, "tag": "v3", "source": "https://ci.example.com/runs/1"})
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !refusedWith(err, "already running") {
		t.Fatalf("CI deploy while one runs: %v; want it refused as invalid", err)
	}
	if n := f.active(t); n != 1 {
		t.Fatalf("%d deploys of web under way, want 1", n)
	}
}

// Try again on a deploy made after one that still runs: before #977 only a
// newer deploy stopped a retry, so this one ran beside the older one.
func TestOverlap_RetryIsRefusedWhileAnOlderDeployRuns(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	_, release := f.running(t, e, h, "v2")
	defer release()
	// A registry deploy waits its turn behind it, and is then cancelled.
	queued, err := e.Deploy(context.Background(), deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &f.web, Tag: "v3", Trigger: deploys.TriggerRegistry})
	if err != nil {
		t.Fatal(err)
	}
	f.must(t, dev, "deploy.cancel", map[string]any{"deploymentId": queued})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if d, err := e.Wait(ctx, queued); err != nil || d.Status != deploys.StatusCancelled {
		t.Fatalf("the queued deploy = %s (%v), want cancelled", d.Status, err)
	}
	err = f.try(dev, "deploy.retry", map[string]any{"deploymentId": queued})
	if !refusedWith(err, "already running") {
		t.Fatalf("retry while an older deploy runs: %v; want it refused", err)
	}
	if n := f.active(t); n != 1 {
		t.Fatalf("%d deploys of web under way, want 1", n)
	}
}

// A push while a deploy of the same part is under way is not refused: it
// waits its turn, so the new commit is never dropped (decision 0012).
func TestOverlap_PushWaitsItsTurn(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	other := uuid.Must(uuid.NewV7())
	if _, err := g.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_ids, trigger, tag, status, started_at)
		values ($1, $2, $3, $4, 'dashboard', 'v2', 'running', now())`, other, g.ws, g.env, []uuid.UUID{g.web}); err != nil {
		t.Fatal(err)
	}
	if err := g.try(dev, "deploy.start", map[string]any{"serviceId": g.web, "tag": "v3"}); !refusedWith(err, "already running") {
		t.Fatalf("a dashboard deploy beside it: %v; want it refused", err)
	}
	ids, _ := g.onPush(t, "d-overlap", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("push deployments %v, want one, waiting its turn", ids)
	}
	if _, err := g.pool.Exec(ctx, `update deployments set status = 'succeeded', finished_at = now() where id = $1`, other); err != nil {
		t.Fatal(err)
	}
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the push = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
}

// at runs fn n times at the same moment and returns each error.
func at(n int, fn func(i int) error) []error {
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

// A rollback and a deploy of the same part at the same moment: only one of
// them starts, whichever comes first.
func TestOverlap_RollbackAndDeployAtTheSameMomentOnlyOneStarts(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	first := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	for round := range 6 {
		gate := make(chan struct{})
		h.mu.Lock()
		h.gate[proto.JobStart] = gate
		h.mu.Unlock()
		errs := at(2, func(i int) error {
			if i == 0 {
				return f.try(dev, "deploy.rollback", map[string]any{"deploymentId": first.ID})
			}
			return f.try(dev, "deploy.start", map[string]any{"serviceId": f.web, "tag": "v3"})
		})
		ok := 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case !refusedWith(err, "already running"):
				t.Fatalf("round %d: %v", round, err)
			}
		}
		if ok != 1 {
			t.Fatalf("round %d: %d of the rollback and the deploy started, want 1", round, ok)
		}
		h.mu.Lock()
		delete(h.gate, proto.JobStart)
		h.mu.Unlock()
		close(gate)
		waitFor(t, func() bool { return f.active(t) == 0 })
	}
}

// A deploy from CI and Try again at the same moment: only one runs.
func TestOverlap_CIAndRetryAtTheSameMomentOnlyOneRuns(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	for round := range 6 {
		old := f.failedDeploy(t, e, h, "v1")
		gate := make(chan struct{})
		h.mu.Lock()
		h.gate[proto.JobStart] = gate
		h.mu.Unlock()
		errs := at(2, func(i int) error {
			if i == 0 {
				return f.try(dev, "deploy.retry", map[string]any{"deploymentId": old})
			}
			return f.try(dev, "deploy.request", map[string]any{"serviceId": f.web, "tag": "v2"})
		})
		ok := 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case !refusedWith(err, "already running") && !refusedWith(err, "newer deploy"):
				t.Fatalf("round %d: %v", round, err)
			}
		}
		if ok != 1 {
			t.Fatalf("round %d: %d of the retry and the CI deploy started, want 1", round, ok)
		}
		h.mu.Lock()
		delete(h.gate, proto.JobStart)
		h.mu.Unlock()
		close(gate)
		waitFor(t, func() bool { return f.active(t) == 0 })
	}
}

// Two deploys of the same parts, named in opposite orders, at the same
// moment: before #977 each locked its parts one deployment at a time, so
// they could each hold one and wait for the other (40P01, a 500). Now the
// whole deploy is locked at once, in one order: one starts, one is refused.
func TestDeployApp_SamePartsInOppositeOrderDoNotDeadlock(t *testing.T) {
	f := setup(t)
	_, h := newEngine(t, f)
	worker := f.worker(t)
	orders := [][]uuid.UUID{{f.web, worker}, {worker, f.web}}
	for round := range 8 {
		gate := make(chan struct{})
		h.mu.Lock()
		h.gate[proto.JobStart] = gate
		h.mu.Unlock()
		errs := at(2, func(i int) error {
			return f.try(dev, "deploy.start_app", map[string]any{"environmentId": f.env, "serviceIds": orders[i]})
		})
		ok := 0
		for _, err := range errs {
			var pe *pgconn.PgError
			switch {
			case err == nil:
				ok++
			case errors.As(err, &pe):
				t.Fatalf("round %d: database error %s: %v", round, pe.Code, err)
			case !refusedWith(err, "already running"):
				t.Fatalf("round %d: %v", round, err)
			}
		}
		if ok != 1 {
			t.Fatalf("round %d: %d deploys started, want 1", round, ok)
		}
		h.mu.Lock()
		delete(h.gate, proto.JobStart)
		h.mu.Unlock()
		close(gate)
		waitFor(t, func() bool {
			var n int
			_ = f.pool.QueryRow(context.Background(), `select count(*) from deployments where status in ('queued', 'running', 'waiting')`).Scan(&n)
			return n == 0
		})
	}
}

// web and worker share a new database. The first deployment (web, taking the
// database along) fails before the database ever starts: worker must not then
// start against a database that is not there (#977).
func TestDeployApp_ALaterPartWaitsForItsNewDatabase(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	db := f.addLinkedDB(t, "app-db")
	if _, err := f.pool.Exec(context.Background(), `insert into database_links (database_id, service_id) values ($1, $2)`, db, worker); err != nil {
		t.Fatal(err)
	}
	h.failFor["web/health"] = "web stopped before it was ready"
	_, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env, "serviceIds": []uuid.UUID{f.web, worker}})
	if len(deps) != 2 || !slices.Contains(deps[0].ServiceIDs, db) || deps[0].Status != deploys.StatusFailed {
		t.Fatalf("first deployment %+v", deps)
	}
	w := deps[1]
	if w.Status != deploys.StatusFailed || w.FailedStep != "checks" || !strings.Contains(w.Reason, "app-db never started") {
		t.Fatalf("worker's deployment = %s at %q: %q; want it stopped at its checks", w.Status, w.FailedStep, w.Reason)
	}
	for _, n := range startedNames(h, proto.JobStart) {
		if n == "worker" {
			t.Fatal("worker was started without its database")
		}
	}
}

// Web went live, then the deploy was cancelled before worker: the deploy
// says it was cancelled, not that it partly failed (#977), and it is still
// the deploy live now.
func TestDeployApp_CancelledAfterAPartWentLiveSaysCancelled(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	f.worker(t)
	id, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	if _, err := f.pool.Exec(context.Background(), `update deployments set status = 'cancelled', reason = 'Cancelled by dev.' where id = $1`, deps[1].ID); err != nil {
		t.Fatal(err)
	}
	en := f.entries(t, deploys.EntryFilter{}).Deploys[0]
	if en.ID != id || en.State != "cancelled" || !en.Live {
		t.Fatalf("entry %s state %s live %v; want cancelled and live", en.ID, en.State, en.Live)
	}
}

// Cancel of an app's deploy stops its runs only once the cancel is saved: one
// that fails to save stops nothing (#977).
func TestDeployApp_CancelStopsNothingWhenItIsNotSaved(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.worker(t)
	ctx := context.Background()
	// The cancel's Activity record cannot be written, so its transaction fails.
	if _, err := f.pool.Exec(ctx, `create function refuse_cancel() returns trigger language plpgsql as $$
		begin raise exception 'activity is down'; end $$;
		create trigger refuse_cancel before insert on activity for each row
		when (new.action = 'deploy.cancel_app') execute function refuse_cancel()`); err != nil {
		t.Fatal(err)
	}
	gate := make(chan struct{})
	h.mu.Lock()
	h.gate[proto.JobPull] = gate
	h.mu.Unlock()
	out := f.must(t, dev, "deploy.start_app", map[string]any{"environmentId": f.env})
	ids := out["deploymentIds"].([]uuid.UUID)
	waitFor(t, func() bool {
		d, _ := deploys.Get(ctx, f.pool, f.ws, ids[0])
		return d.Status == deploys.StatusRunning
	})
	if err := f.try(dev, "deploy.cancel_app", map[string]any{"deployId": out["deployId"]}); err == nil {
		t.Fatal("the cancel was saved; the test needs it to fail")
	}
	h.mu.Lock()
	delete(h.gate, proto.JobPull)
	h.mu.Unlock()
	close(gate)
	wctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for _, id := range ids {
		d, err := e.Wait(wctx, id)
		if err != nil || d.Status != deploys.StatusSucceeded {
			t.Fatalf("deployment %s: %s %q (%v); a cancel that was not saved must stop nothing", id, d.Status, d.Reason, err)
		}
	}
}

// The list reads the history a window at a time. 90 deploys of 10
// deployments each are more than one window: paging still lists each deploy
// once, in order, and a state filter still finds the oldest.
func TestEntries_ReadsTheHistoryAWindowAtATime(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_ids, trigger, tag, status, batch_id, created_at, finished_at)
		select gen_random_uuid(), $1, $2, $3, 'dashboard', 'v' || b, case when b = 90 then 'failed' else 'succeeded' end,
			('00000000-0000-7000-8000-' || lpad(b::text, 12, '0'))::uuid, now() - b * interval '1 minute', now() - b * interval '1 minute'
		from generate_series(1, 90) b, generate_series(1, 10) n`, f.ws, f.env, []uuid.UUID{f.web}); err != nil {
		t.Fatal(err)
	}
	seen := map[uuid.UUID]bool{}
	var last time.Time
	var before *time.Time
	for page := 0; ; page++ {
		l, err := deploys.Entries(ctx, f.pool, f.ws, f.env, deploys.EntryFilter{Limit: 10, Before: before})
		if err != nil {
			t.Fatal(err)
		}
		for _, en := range l.Deploys {
			if seen[en.ID] {
				t.Fatalf("page %d lists %s again", page, en.ID)
			}
			if !last.IsZero() && !en.CreatedAt.Before(last) {
				t.Fatalf("page %d is out of order", page)
			}
			seen[en.ID], last = true, en.CreatedAt
		}
		if l.Next == nil {
			break
		}
		before = l.Next
	}
	if len(seen) != 90 {
		t.Fatalf("listed %d deploys, want 90", len(seen))
	}
	l, err := deploys.Entries(ctx, f.pool, f.ws, f.env, deploys.EntryFilter{Limit: 10, State: "failed"})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Deploys) != 1 || l.Deploys[0].Tag != "v90" {
		t.Fatalf("failed deploys %+v, want the oldest", l.Deploys)
	}
}

// A registry deploy of Worker made while an app deploy of Web and Worker is
// on Web waits for the whole app deploy, then runs, so the newer image is the
// one live at the end (#988). Before, it found Worker free, ran first, and
// the app deploy's own Worker deployment then put the older version back.
func TestOverlap_AutomaticDeployWaitsForTheWholeAppDeploy(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	ctx := context.Background()
	gate := make(chan struct{})
	h.mu.Lock()
	h.gate[proto.JobStart] = gate
	h.mu.Unlock()
	out := f.must(t, dev, "deploy.start_app", map[string]any{"environmentId": f.env})
	batch := out["deploymentIds"].([]uuid.UUID)
	if len(batch) < 2 {
		t.Fatalf("the app deploy has %d deployments, want web and worker", len(batch))
	}
	waitFor(t, func() bool {
		d, _ := deploys.Get(ctx, f.pool, f.ws, batch[0])
		return d.Status == deploys.StatusRunning
	})
	later, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &worker, Tag: "v4", Trigger: deploys.TriggerRegistry})
	if err != nil {
		t.Fatalf("the registry deploy of worker: %v; want it to wait, not be refused", err)
	}
	// It must not start while the app deploy still has worker to do.
	time.Sleep(500 * time.Millisecond)
	if d, _ := deploys.Get(ctx, f.pool, f.ws, later); d.Status != deploys.StatusQueued {
		t.Fatalf("the registry deploy of worker is %s while the app deploy is on web; want queued", d.Status)
	}
	h.mu.Lock()
	delete(h.gate, proto.JobStart)
	h.mu.Unlock()
	close(gate)
	wctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var batchEnd time.Time
	for _, id := range batch {
		d, err := e.Wait(wctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if d.FinishedAt != nil && d.FinishedAt.After(batchEnd) {
			batchEnd = *d.FinishedAt
		}
	}
	d, err := e.Wait(wctx, later)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("the registry deploy of worker ended %s (%s), want succeeded", d.Status, d.Reason)
	}
	if d.StartedAt == nil || d.StartedAt.Before(batchEnd) {
		t.Fatalf("the registry deploy started %v, before the app deploy ended %v", d.StartedAt, batchEnd)
	}
	var live string
	if err := f.pool.QueryRow(ctx, `select coalesce(live_tag, '') from services where id = $1`, worker).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if live != "v4" {
		t.Fatalf("worker is live on %q at the end, want v4 (the newer image)", live)
	}
}

// partOf finds which deployment of an app deploy covers a part.
func (f *fixture) partOf(t *testing.T, batch []uuid.UUID, part uuid.UUID) uuid.UUID {
	t.Helper()
	for _, id := range batch {
		d, err := deploys.Get(context.Background(), f.pool, f.ws, id)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(d.ServiceIDs, part) {
			return id
		}
	}
	t.Fatalf("no deployment of the app deploy covers %s", part)
	return uuid.Nil
}

// Try again on a part that failed in an app deploy, while that deploy is
// still on another part, takes its own lock: it waits for the app deploy and
// never runs beside a later deploy of the part (#988, found in review).
func TestOverlap_TryAgainDuringAnAppDeployWaitsForIt(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	ctx := context.Background()
	gate := make(chan struct{})
	h.mu.Lock()
	h.failFor["web/health"] = "web stopped before it was ready"
	h.gateFor["worker/start"] = gate
	h.mu.Unlock()
	batch := f.must(t, dev, "deploy.start_app", map[string]any{"environmentId": f.env})["deploymentIds"].([]uuid.UUID)
	webDep, workerDep := f.partOf(t, batch, f.web), f.partOf(t, batch, worker)
	waitFor(t, func() bool {
		w, _ := deploys.Get(ctx, f.pool, f.ws, webDep)
		k, _ := deploys.Get(ctx, f.pool, f.ws, workerDep)
		return w.Status == deploys.StatusFailed && k.Status == deploys.StatusRunning
	})
	h.mu.Lock()
	delete(h.failFor, "web/health")
	h.mu.Unlock()
	if err := f.try(dev, "deploy.retry", map[string]any{"deploymentId": webDep}); err != nil {
		t.Fatalf("Try again on web while the app deploy is on worker: %v", err)
	}
	time.Sleep(500 * time.Millisecond)
	if d, _ := deploys.Get(ctx, f.pool, f.ws, webDep); d.Status != deploys.StatusQueued {
		t.Fatalf("the retry of web is %s while the app deploy is on worker; want queued until it ends", d.Status)
	}
	close(gate)
	wctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	k, err := e.Wait(wctx, workerDep)
	if err != nil {
		t.Fatal(err)
	}
	w, err := e.Wait(wctx, webDep)
	if err != nil {
		t.Fatal(err)
	}
	// A retry keeps its first attempt's started_at, so the order is read from
	// when it ended: run beside the app deploy, it would end before worker did.
	if w.Status != deploys.StatusSucceeded || w.FinishedAt == nil || k.FinishedAt == nil || !w.FinishedAt.After(*k.FinishedAt) {
		t.Fatalf("retry of web: %s, ended %v; the app deploy ended %v (want succeeded, after it)", w.Status, w.FinishedAt, k.FinishedAt)
	}
}

// A part of an app deploy that was cancelled while queued and then tried
// again runs once, after the app deploy, not twice at once (#988, found in
// review: a second run of one deployment could crash the control server).
func TestOverlap_TryAgainOfACancelledPartRunsOnce(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	worker := f.worker(t)
	ctx := context.Background()
	gate := make(chan struct{})
	h.mu.Lock()
	h.gateFor["web/start"] = gate
	h.mu.Unlock()
	batch := f.must(t, dev, "deploy.start_app", map[string]any{"environmentId": f.env})["deploymentIds"].([]uuid.UUID)
	webDep, workerDep := f.partOf(t, batch, f.web), f.partOf(t, batch, worker)
	waitFor(t, func() bool {
		d, _ := deploys.Get(ctx, f.pool, f.ws, webDep)
		return d.Status == deploys.StatusRunning
	})
	if err := f.try(dev, "deploy.cancel", map[string]any{"deploymentId": workerDep}); err != nil {
		t.Fatalf("cancel the queued worker: %v", err)
	}
	waitFor(t, func() bool {
		d, _ := deploys.Get(ctx, f.pool, f.ws, workerDep)
		return d.Status == deploys.StatusCancelled
	})
	// While the app deploy still has worker to pass, Try again is refused:
	// the deployment is still the app deploy's.
	if err := f.try(dev, "deploy.retry", map[string]any{"deploymentId": workerDep}); !refusedWith(err, "still running") {
		t.Fatalf("Try again on worker while the app deploy holds it: %v; want it refused", err)
	}
	close(gate)
	wctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := e.Wait(wctx, webDep); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Wait(wctx, workerDep); err != nil { // the app deploy passes the cancelled worker
		t.Fatal(err)
	}
	// Then Try again works, and worker runs once.
	if err := f.try(dev, "deploy.retry", map[string]any{"deploymentId": workerDep}); err != nil {
		t.Fatalf("Try again on worker once the app deploy ended: %v", err)
	}
	d, err := e.Wait(wctx, workerDep)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retried worker ended %s (%s), want succeeded", d.Status, d.Reason)
	}
	h.mu.Lock()
	starts := 0
	for _, j := range h.jobs {
		if j.Kind == proto.JobStart && j.Service.Name == "worker" {
			starts++
		}
	}
	h.mu.Unlock()
	if starts != 1 {
		t.Fatalf("worker was started %d times, want once", starts)
	}
}
