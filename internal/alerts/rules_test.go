// Tests for the fixed rules: each fires at its point and clears at a lower
// one, waits during a deploy where it should, and waits while the control
// server is cut off.
package alerts_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// rworld is a workspace with one server and one running service.
type rworld struct {
	*world
	server, svc uuid.UUID
	mu          sync.Mutex
	actual      map[uuid.UUID]proto.Actual
	deploying   bool
	reach       bool
	r           *alerts.Rules
	g           *alerts.Gate
}

func newRWorld(t *testing.T) *rworld {
	t.Helper()
	w := &rworld{world: newWorld(t), server: uuid.New(), svc: uuid.New(), actual: map[uuid.UUID]proto.Actual{}, reach: true}
	ctx := context.Background()
	proj, env := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name, disk_total_bytes, last_seen_at) values ($1, $2, 'edge-01', 1000, $3)`, []any{w.server, w.ws, w.now}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{proj, w.ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, w.ws, proj, w.server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, live_image, status)
			values ($1, $2, $3, 'app', 'shop-web', 'nginx', '{"replicas":1,"port":80}', '{"replicas":1,"port":80}', 'nginx', 'running')`, []any{w.svc, w.ws, env}},
	} {
		if _, err := w.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	w.running(true)
	w.g = &alerts.Gate{Pool: w.pool, E: w.e, Now: func() time.Time { return w.now }, Probe: func(context.Context) bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.reach
	}}
	w.r = &alerts.Rules{E: w.e, Pool: w.pool, Gate: w.g, Now: func() time.Time { return w.now },
		Actual: func(id uuid.UUID) (proto.Actual, bool) {
			w.mu.Lock()
			defer w.mu.Unlock()
			a, ok := w.actual[id]
			return a, ok
		},
		Deploying: func(context.Context, uuid.UUID) bool {
			w.mu.Lock()
			defer w.mu.Unlock()
			return w.deploying
		}}
	return w
}

// running sets whether the service has a running copy.
func (w *rworld) running(on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	state := "running"
	if !on {
		state = "exited"
	}
	w.actual[w.server] = proto.Actual{Services: []proto.ActualService{{ID: w.svc.String(), Containers: []proto.ContainerState{{Name: "c1", ServiceID: w.svc.String(), State: state}}}}}
}

// seen marks the server as reporting now.
func (w *rworld) seen(t *testing.T) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `update servers set last_seen_at = $2 where id = $1`, w.server, w.now); err != nil {
		t.Fatal(err)
	}
}

// tick moves the clock on, keeps the server reporting, and runs the gate and the rules.
func (w *rworld) tick(t *testing.T, d time.Duration) {
	t.Helper()
	w.now = w.now.Add(d)
	w.seen(t)
	w.step(t)
}

func (w *rworld) step(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	w.g.Tick(ctx)
	if err := w.r.Tick(ctx); err != nil {
		t.Fatal(err)
	}
}

// requests stores a site sample now: n requests, bad of them 5xx, median ms.
func (w *rworld) requests(t *testing.T, n, bad int, ms float64) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `insert into site_samples (host, service_id, server_id, at, requests, r5xx, p50_ms, p95_ms)
		values ('shop.example', $1, $2, $3, $4, $5, $6, $6)`, w.svc, w.server, w.now, n, bad, ms); err != nil {
		t.Fatal(err)
	}
}

func (w *rworld) open(t *testing.T, kind string) int {
	t.Helper()
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from alerts where kind = $1 and state = 'open'`, kind).Scan(&n)
	return n
}

func (w *rworld) ever(t *testing.T, kind string) int {
	t.Helper()
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from alerts where kind = $1`, kind).Scan(&n)
	return n
}

func TestErrorsFiresAfter5Minutes(t *testing.T) {
	w := newRWorld(t)
	w.requests(t, 30, 10, 50) // 10 minutes ago: falls out of the window
	w.tick(t, 10*time.Minute)
	if w.open(t, alerts.KindErrors) != 0 {
		t.Fatal("errors older than 5 minutes counted")
	}
	for range 5 {
		w.requests(t, 10, 2, 50) // 20% server errors
		w.tick(t, time.Minute)
	}
	if w.open(t, alerts.KindErrors) != 1 {
		t.Fatal("no Errors alert after 5 minutes at 20%")
	}
}

func TestErrorsNeeds20Requests(t *testing.T) {
	w := newRWorld(t)
	for range 5 {
		w.requests(t, 3, 3, 50)
		w.tick(t, time.Minute)
	}
	if w.ever(t, alerts.KindErrors) != 0 {
		t.Fatal("an Errors alert from 15 requests")
	}
}

// errorRate fills the last 5 minutes at pct percent 5xx, 100 requests a minute.
func (w *rworld) errorRate(t *testing.T, pct int) {
	t.Helper()
	for range 5 {
		w.requests(t, 100, pct, 50)
		w.tick(t, time.Minute)
	}
}

func TestErrorsClearsUnder2Percent(t *testing.T) {
	w := newRWorld(t)
	w.errorRate(t, 10)
	w.errorRate(t, 1)
	if w.open(t, alerts.KindErrors) != 0 || w.ever(t, alerts.KindErrors) != 1 {
		t.Fatalf("open %d, ever %d; want one alert, resolved", w.open(t, alerts.KindErrors), w.ever(t, alerts.KindErrors))
	}
}

func TestHoveringDoesNotReopen(t *testing.T) {
	w := newRWorld(t)
	w.errorRate(t, 4)
	if w.ever(t, alerts.KindErrors) != 0 {
		t.Fatal("4% opened an alert")
	}
	w.errorRate(t, 6)
	w.errorRate(t, 4)
	w.errorRate(t, 6)
	if w.ever(t, alerts.KindErrors) != 1 || w.open(t, alerts.KindErrors) != 1 {
		t.Fatalf("ever %d, open %d; want one alert that stays open between 2%% and 5%%", w.ever(t, alerts.KindErrors), w.open(t, alerts.KindErrors))
	}
}

func TestSlowFiresAndClears(t *testing.T) {
	w := newRWorld(t)
	for range 10 {
		w.requests(t, 10, 0, 4000)
		w.tick(t, time.Minute)
	}
	if w.open(t, alerts.KindSlow) != 1 {
		t.Fatal("no Slow alert at 4 s for 10 minutes")
	}
	for range 10 {
		w.requests(t, 10, 0, 2000)
		w.tick(t, time.Minute)
	}
	if w.open(t, alerts.KindSlow) != 1 {
		t.Fatal("2 s cleared it; it clears under 1.5 s")
	}
	for range 10 {
		w.requests(t, 10, 0, 300)
		w.tick(t, time.Minute)
	}
	if w.open(t, alerts.KindSlow) != 0 {
		t.Fatal("still Slow at 300 ms")
	}
}

func (w *rworld) death(t *testing.T, code int) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `insert into service_deaths (service_id, server_id, at, exit_code, container) values ($1, $2, $3, $4, $5)`,
		w.svc, w.server, w.now, code, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
}

func TestCrashingCountsDeathsNotRestarts(t *testing.T) {
	w := newRWorld(t)
	// Each death is a fresh copy whose own restart count stays at 0.
	w.death(t, 1)
	w.tick(t, 2*time.Minute)
	w.death(t, 1)
	w.tick(t, 2*time.Minute)
	if w.open(t, alerts.KindCrashing) != 0 {
		t.Fatal("two deaths opened Crashing")
	}
	w.death(t, 1)
	w.tick(t, 2*time.Minute)
	if w.open(t, alerts.KindCrashing) != 1 {
		t.Fatal("three deaths in 15 minutes did not open Crashing")
	}
	w.tick(t, 16*time.Minute)
	if w.open(t, alerts.KindCrashing) != 0 {
		t.Fatal("still Crashing after 15 minutes without a death")
	}
}

func TestStoppedAfter3Minutes(t *testing.T) {
	w := newRWorld(t)
	w.running(false)
	w.tick(t, 0)
	w.tick(t, 2*time.Minute)
	if w.open(t, alerts.KindStopped) != 0 {
		t.Fatal("Stopped after 2 minutes")
	}
	w.tick(t, time.Minute)
	if w.open(t, alerts.KindStopped) != 1 {
		t.Fatal("no Stopped after 3 minutes")
	}
	w.running(true)
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindStopped) != 0 {
		t.Fatal("still Stopped once it runs")
	}
}

// A part held stopped (a database stopped on purpose, #1034) has no running
// copy because it should have none: no Stopped alert.
func TestNoStoppedForAPartHeldStopped(t *testing.T) {
	w := newRWorld(t)
	w.running(false)
	w.tick(t, 0)
	w.tick(t, 3*time.Minute)
	if w.open(t, alerts.KindStopped) != 1 {
		t.Fatal("no Stopped after 3 minutes")
	}
	// Then held stopped: the open alert clears, and none opens again.
	if _, err := w.pool.Exec(context.Background(), `update services set live_settings = live_settings || '{"paused": true}' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	w.tick(t, time.Minute)
	w.tick(t, 10*time.Minute)
	if w.open(t, alerts.KindStopped) != 0 {
		t.Fatal("Stopped open for a part held stopped")
	}
}

func TestNoStoppedCrashingErrorsDuringDeploy(t *testing.T) {
	w := newRWorld(t)
	w.deploying = true
	w.running(false)
	for i := range 10 {
		w.requests(t, 100, 50, 50)
		if i < 4 {
			w.death(t, 1)
		}
		w.tick(t, time.Minute)
	}
	for _, k := range []string{alerts.KindStopped, alerts.KindCrashing, alerts.KindErrors} {
		if w.ever(t, k) != 0 {
			t.Fatalf("%s opened during a deploy", k)
		}
	}
}

func TestDeployFailedOnceThenClears(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	dep := uuid.New()
	w.r.DeployFailed(ctx, w.ws, w.svc, dep, "health", "The health check failed.")
	w.r.DeployFailed(ctx, w.ws, w.svc, dep, "health", "The health check failed.")
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Deploy failed: shop-web (Shop)" {
		t.Fatalf("sent %v", got)
	}
	w.now = w.now.Add(10 * time.Minute)
	w.r.DeploySucceeded(ctx, w.ws, w.svc)
	if w.open(t, alerts.KindDeployFailed) != 0 {
		t.Fatal("a successful deploy did not clear it")
	}
}

// A deployment that failed at a step that runs once for the app is one
// alert, named for the app, and a good deploy clears it (#1827).
func TestAppDeployFailedIsOneAlertNamedForTheApp(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	dep := uuid.New()
	w.r.AppDeployFailed(ctx, w.ws, w.svc, dep, "release", "The command exited with code 1.")
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Deploy failed: Shop" {
		t.Fatalf("sent %v", got)
	}
	w.r.DeploySucceeded(ctx, w.ws, w.svc)
	if w.open(t, alerts.KindDeployFailed) != 0 {
		t.Fatal("a successful deploy did not clear it")
	}
}

func TestServerSilentAfter5Minutes(t *testing.T) {
	w := newRWorld(t)
	w.now = w.now.Add(4 * time.Minute)
	w.step(t)
	if w.open(t, alerts.KindServerSilent) != 0 {
		t.Fatal("not reporting after 4 minutes")
	}
	w.now = w.now.Add(2 * time.Minute)
	w.step(t)
	if w.open(t, alerts.KindServerSilent) != 1 {
		t.Fatal("no alert after 6 minutes without a report")
	}
	w.tick(t, 0)
	if w.open(t, alerts.KindServerSilent) != 0 {
		t.Fatal("still open once it reports")
	}
}

// #1961: a Docker that answers it is not running, while the helper reports,
// is said after 2 minutes as Docker not answering, never as Not reporting,
// with Docker's own words, and ends when Docker answers.
func TestDockerNotAnsweringAfter2Minutes(t *testing.T) {
	w := newRWorld(t)
	set := func(e any, at any) {
		t.Helper()
		if _, err := w.pool.Exec(context.Background(), `update servers set docker_error = $2, docker_error_at = $3, last_seen_at = $4 where id = $1`, w.server, e, at, w.now); err != nil {
			t.Fatal(err)
		}
	}
	since := w.now
	set("Cannot connect to the Docker daemon. Is the docker daemon running?", since)
	w.now = w.now.Add(time.Minute)
	set("Cannot connect to the Docker daemon. Is the docker daemon running?", since)
	w.step(t)
	if w.open(t, alerts.KindDockerDown) != 0 {
		t.Fatal("Docker said down after 1 minute")
	}
	w.now = w.now.Add(2 * time.Minute)
	set("Cannot connect to the Docker daemon. Is the docker daemon running?", since)
	w.step(t)
	if w.open(t, alerts.KindDockerDown) != 1 || w.open(t, alerts.KindServerSilent) != 0 {
		t.Fatal("want Docker not answering, and not Not reporting")
	}
	var what string
	_ = w.pool.QueryRow(context.Background(), `select what from alerts where kind = 'docker-down'`).Scan(&what)
	if !strings.Contains(what, "Is the docker daemon running?") {
		t.Fatalf("what %q does not give Docker's words", what)
	}
	set(nil, nil)
	w.step(t)
	if w.open(t, alerts.KindDockerDown) != 0 {
		t.Fatal("still open once Docker answers")
	}
}

func (w *rworld) disk(t *testing.T, pct int64) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `insert into server_metrics (server_id, at, disk_used_bytes) values ($1, $2, $3)`, w.server, w.now, pct*10); err != nil {
		t.Fatal(err)
	}
}

// A disk that is not filling raises nothing at 86% (the forecast replaced
// the fixed 85%); past 95% is still Disk nearly full, whatever the pace.
func TestDiskNotFillingThenNearlyFull(t *testing.T) {
	w := newRWorld(t)
	w.disk(t, 86)
	w.tick(t, 30*time.Second)
	if w.ever(t, alerts.KindDiskFilling) != 0 {
		t.Fatal("Disk filling at 86% on a disk that is not filling")
	}
	w.disk(t, 96)
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindDiskFull) != 1 {
		t.Fatal("no Disk nearly full at 96%")
	}
}

func TestRunMissed(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	_, _ = w.pool.Exec(ctx, `update services set live_settings = '{"replicas":0,"schedule":"0 * * * *"}' where id = $1`, w.svc)
	last := w.now.Truncate(time.Hour)
	_, _ = w.pool.Exec(ctx, `insert into job_runs (id, workspace_id, service_id, started_at, finished_at, exit_code, outcome) values ($1, $2, $3, $4, $4, 0, 'succeeded')`,
		uuid.New(), w.ws, w.svc, last)
	w.now = last.Add(65 * time.Minute) // due at +60, grace 10 minutes
	w.tick(t, 0)
	if w.open(t, alerts.KindRunMissed) != 0 {
		t.Fatal("missed before the grace ended")
	}
	w.tick(t, 6*time.Minute)
	if w.open(t, alerts.KindRunMissed) != 1 {
		t.Fatal("no Scheduled run missed 11 minutes after it was due")
	}
	w.r.RunFinished(ctx, w.ws, w.svc, "succeeded", 0, w.now)
	_, _ = w.pool.Exec(ctx, `insert into job_runs (id, workspace_id, service_id, started_at, finished_at, exit_code, outcome) values ($1, $2, $3, $4, $4, 0, 'succeeded')`,
		uuid.New(), w.ws, w.svc, w.now)
	w.tick(t, time.Minute)
	if w.open(t, alerts.KindRunMissed) != 0 {
		t.Fatal("still missed after a run")
	}
	w.r.RunFinished(ctx, w.ws, w.svc, "failed", 2, w.now)
	if w.open(t, alerts.KindRunFailed) != 1 {
		t.Fatal("a failed run opened nothing")
	}
}

func TestGateHoldsDuringCut(t *testing.T) {
	w := newRWorld(t)
	w.running(false)
	w.reach = false
	for range 8 { // the server stops reporting: the control server is the one cut off
		w.now = w.now.Add(time.Minute)
		w.step(t)
	}
	for _, k := range []string{alerts.KindServerSilent, alerts.KindStopped} {
		if w.ever(t, k) != 0 {
			t.Fatalf("%s opened while the control server was cut off", k)
		}
	}
	w.reach = true
	w.now = w.now.Add(30 * time.Second)
	w.step(t) // back, but the helper has not reconnected yet
	if w.ever(t, alerts.KindServerSilent) != 0 {
		t.Fatal("Server not reporting opened before helpers had time to reconnect")
	}
}

func TestGateHoldsWhenHalfGoSilent(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	others := []uuid.UUID{uuid.New(), uuid.New()}
	for _, id := range others {
		_, _ = w.pool.Exec(ctx, `insert into servers (id, workspace_id, name, last_seen_at) values ($1, $2, $3, $4)`, id, w.ws, id.String()[:8], w.now)
	}
	_, _ = w.pool.Exec(ctx, `update servers set last_seen_at = $2 where id = $1`, others[0], w.now.Add(-6*time.Minute))
	w.now = w.now.Add(6 * time.Minute) // edge-01 and others[1] went silent in the same minute; others[0] reports
	_, _ = w.pool.Exec(ctx, `update servers set last_seen_at = $2 where id = $1`, others[0], w.now)
	w.step(t)
	if w.ever(t, alerts.KindServerSilent) != 0 {
		t.Fatal("two of three servers went silent in the same minute, and alerts opened")
	}
}

func TestControlOfflineMessageAfter10Minutes(t *testing.T) {
	w := newRWorld(t)
	w.channel(t, nil)
	cut := func(d time.Duration) {
		w.reach = false
		w.step(t)
		w.now = w.now.Add(d)
		w.step(t)
		w.reach = true
		w.now = w.now.Add(time.Minute)
		w.seen(t)
		w.step(t)
	}
	cut(5 * time.Minute)
	if w.ever(t, alerts.KindControlOffline) != 0 {
		t.Fatal("a 5-minute cut was told")
	}
	cut(12 * time.Minute)
	if w.ever(t, alerts.KindControlOffline) != 1 || w.open(t, alerts.KindControlOffline) != 0 {
		t.Fatal("a 12-minute cut was not told once")
	}
	w.deliver(t)
	got := w.rec.subjects()
	if len(got) != 1 || got[0] != "Stackstead's control server lost its connection" {
		t.Fatalf("sent %v", got)
	}
}

func TestServerSilentWaitsAfterRestart(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	_, _ = w.pool.Exec(ctx, `update servers set last_seen_at = $2 where id = $1`, w.server, w.now.Add(-30*time.Minute))
	w.r.Started = w.now // the control server was down for half an hour and just started
	w.step(t)
	w.now = w.now.Add(2 * time.Minute)
	w.step(t)
	if w.ever(t, alerts.KindServerSilent) != 0 {
		t.Fatal("Not reporting before helpers had time to reconnect after a restart")
	}
	w.now = w.now.Add(4 * time.Minute)
	w.step(t)
	if w.open(t, alerts.KindServerSilent) != 1 {
		t.Fatal("still silent 6 minutes after the restart, and no alert")
	}
}

// deployed records a deploy of the service that finished now.
func (w *rworld) deployed(t *testing.T) {
	t.Helper()
	var env uuid.UUID
	ctx := context.Background()
	_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.svc).Scan(&env)
	if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, finished_at)
		values ($1, $2, $3, $4, array[$4::uuid], 'dashboard', 'succeeded', $5)`, uuid.New(), w.ws, env, w.svc, w.now); err != nil {
		t.Fatal(err)
	}
}

func TestDeploysOwnErrorsAndDeathsDoNotCount(t *testing.T) {
	w := newRWorld(t)
	w.deploying = true
	for i := range 4 {
		w.requests(t, 100, 50, 50) // the deploy's own 502s
		if i < 3 {
			w.death(t, 143) // old copies stopped by the deploy
		}
		w.tick(t, time.Minute)
	}
	w.deploying = false
	w.deployed(t)
	w.tick(t, 30*time.Second)
	if w.ever(t, alerts.KindErrors) != 0 || w.ever(t, alerts.KindCrashing) != 0 {
		t.Fatal("the deploy's own errors or stopped copies raised an alert after it ended")
	}
	for range 5 {
		w.requests(t, 100, 50, 50) // errors after the deploy count
		w.tick(t, time.Minute)
	}
	if w.open(t, alerts.KindErrors) != 1 {
		t.Fatal("errors after the deploy raised nothing")
	}
}

func TestMassSilenceHoldEndsAfter10Minutes(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	other := uuid.New()
	_, _ = w.pool.Exec(ctx, `insert into servers (id, workspace_id, name, last_seen_at) values ($1, $2, 'edge-02', $3)`, other, w.ws, w.now)
	third := uuid.New()
	_, _ = w.pool.Exec(ctx, `insert into servers (id, workspace_id, name, last_seen_at) values ($1, $2, 'edge-03', $3)`, third, w.ws, w.now)
	for range 7 { // edge-01 and edge-02 stop together; edge-03 reports; the control server reaches the internet
		w.now = w.now.Add(time.Minute)
		_, _ = w.pool.Exec(ctx, `update servers set last_seen_at = $2 where id = $1`, third, w.now)
		w.step(t)
	}
	if w.ever(t, alerts.KindServerSilent) != 0 {
		t.Fatal("alerts during the first minutes of a mass silence")
	}
	for range 6 {
		w.now = w.now.Add(time.Minute)
		_, _ = w.pool.Exec(ctx, `update servers set last_seen_at = $2 where id = $1`, third, w.now)
		w.step(t)
	}
	if w.open(t, alerts.KindServerSilent) != 2 {
		t.Fatalf("open = %d after 13 minutes of two servers down; want both told", w.open(t, alerts.KindServerSilent))
	}
}

func TestRemovedSubjectsResolveSilently(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	w.running(false)
	w.tick(t, 0)
	w.tick(t, 4*time.Minute)
	w.deliver(t)
	if w.open(t, alerts.KindStopped) != 1 || len(w.rec.sent) != 1 {
		t.Fatal("setup: no Stopped alert")
	}
	if _, err := w.pool.Exec(ctx, `delete from services where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	w.tick(t, 30*time.Second)
	w.deliver(t)
	if w.open(t, alerts.KindStopped) != 0 || len(w.rec.sent) != 1 {
		t.Fatalf("open %d, sent %d: a deleted service's alert should end without a message", w.open(t, alerts.KindStopped), len(w.rec.sent))
	}
}

// The cause found when an alert opens is found again on later checks: when
// it began does not move on with the window (review I3).
func TestCauseKeptWhileTheProblemLasts(t *testing.T) {
	w := newRWorld(t)
	w.deployed(t)
	w.tick(t, 2*time.Minute)
	strength := func() string {
		var s *string
		_ = w.pool.QueryRow(context.Background(), `select cause_strength from alerts where kind = $1 and state = 'open'`, alerts.KindErrors).Scan(&s)
		if s == nil {
			return ""
		}
		return *s
	}
	w.errorRate(t, 50)
	if got := strength(); got != alerts.Likely {
		t.Fatalf("cause when it opened = %q, want likely (the deploy)", got)
	}
	for range 40 {
		w.requests(t, 100, 50, 50)
		w.tick(t, time.Minute)
	}
	if got := strength(); got != alerts.Likely {
		t.Fatalf("cause 40 minutes on = %q, want still likely", got)
	}
}

// #564: a gate shut for over 30 minutes says so, and the alert ends when
// the control server reaches the internet again.
func TestGateShutTooLongIsSaid(t *testing.T) {
	w := newRWorld(t)
	w.reach = false
	for range 32 {
		w.now = w.now.Add(time.Minute)
		w.step(t)
	}
	if w.open(t, alerts.KindControlUnreached) != 1 {
		t.Fatal("a gate shut for 32 minutes raised nothing")
	}
	w.reach = true
	w.now = w.now.Add(time.Minute)
	w.seen(t)
	w.step(t)
	if w.open(t, alerts.KindControlUnreached) != 0 {
		t.Fatal("the unreached alert stayed open after the control server was back")
	}
}

// A message about an app opens this alert on the app's own Alerts page, when
// it begins and when it ends; one about a server keeps its own link (#2530).
func TestMessageOpensItsAppsAlerts(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	if err := w.e.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindOOMKill, SubjectKind: "service", SubjectID: w.svc, Name: "shop-web",
		Severity: alerts.Outage, Title: "Out of memory: shop-web", What: "x", Link: "/w/x/elsewhere"}); err != nil {
		t.Fatal(err)
	}
	w.deliver(t)
	if err := w.e.Clear(ctx, &w.ws, alerts.KindOOMKill, w.svc); err != nil {
		t.Fatal(err)
	}
	if err := w.e.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindDiskFull, SubjectKind: "server", SubjectID: uuid.New(), Name: "main-01",
		Severity: alerts.Outage, Title: "Disk full: main-01", What: "x", Link: "/w/x/servers/s"}); err != nil {
		t.Fatal(err)
	}
	w.deliver(t)
	var app, id uuid.UUID
	var env string
	if err := w.pool.QueryRow(ctx, `select e.project_id, e.name, (select id from alerts where subject_id = s.id) from services s
		join environments e on e.id = s.environment_id where s.id = $1`, w.svc).Scan(&app, &env, &id); err != nil {
		t.Fatal(err)
	}
	want := "/w/" + w.ws.String() + "/projects/" + app.String() + "/alerts?alert=" + id.String() + "&env=" + env
	var ofApp, ofServer int
	for _, m := range w.rec.sent {
		if strings.HasSuffix(m.Link, want) {
			ofApp++
		}
		if strings.HasSuffix(m.Link, "/w/x/servers/s") {
			ofServer++
		}
	}
	if ofApp != 2 || ofServer != 1 {
		t.Fatalf("sent %+v, want two links to %s and the server's own", w.rec.sent, want)
	}
}

// Several apps have a part of the same name: the message's first line says
// which app, and which copy when it is not production (#2514).
func TestMessageNamesItsApp(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	raise := func(kind, name, title string) {
		t.Helper()
		if err := w.e.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: kind, SubjectKind: "service", SubjectID: w.svc, Name: name,
			Severity: alerts.Outage, Title: title, What: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	raise(alerts.KindOOMKill, "shop-web", "Out of memory: shop-web")
	raise(alerts.KindMemoryGrowing, "shop-web", "Memory keeps growing: shop-web (Shop)") // says it already
	w.deliver(t)
	if _, err := w.pool.Exec(ctx, `update projects set production_env_id = null`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `update environments set name = 'staging'`); err != nil {
		t.Fatal(err)
	}
	raise(alerts.KindErrors, "shop-web", "Errors: shop-web")
	if err := w.e.Clear(ctx, &w.ws, alerts.KindOOMKill, w.svc); err != nil {
		t.Fatal(err)
	}
	w.deliver(t)
	got := w.rec.subjects()
	want := []string{"Out of memory: shop-web (Shop)", "Memory keeps growing: shop-web (Shop)", "Errors: shop-web (Shop, staging copy)"}
	if len(got) != 4 || !slices.Equal(got[:3], want) || !strings.HasSuffix(got[3], "(Shop, staging copy)") {
		t.Fatalf("subjects = %q", got)
	}
}

// #2283: an alert the control server's last run left open ends with the
// first good look of this one.
func TestUnreachedAlertEndsAfterARestart(t *testing.T) {
	w := newRWorld(t)
	w.reach = false
	for range 32 {
		w.now = w.now.Add(time.Minute)
		w.step(t)
	}
	if w.open(t, alerts.KindControlUnreached) != 1 {
		t.Fatal("no alert to begin with")
	}
	g := &alerts.Gate{Pool: w.pool, E: w.e, Probe: func(context.Context) bool { return true }, Now: func() time.Time { return w.now }}
	g.Tick(context.Background())
	if w.open(t, alerts.KindControlUnreached) != 0 {
		t.Fatal("the alert of the run before stayed open")
	}
}
