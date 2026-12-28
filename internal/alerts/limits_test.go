// Tests for the limits a person sets (Phase 8 rest, task 8): they fire after
// their minutes, clear after five back under, follow routing, name a copy that
// is not production, and go with their copy.
package alerts_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

var developer = actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleDeveloper}

// project is the id of the rworld's app and its production copy.
func (w *rworld) project(t *testing.T) (project, env uuid.UUID) {
	t.Helper()
	if err := w.pool.QueryRow(context.Background(), `select e.project_id, e.id from environments e limit 1`).Scan(&project, &env); err != nil {
		t.Fatal(err)
	}
	return
}

// addLimit makes a limit through its action and returns its id.
func (w *rworld) addLimit(t *testing.T, in map[string]any) uuid.UUID {
	t.Helper()
	id, err := w.tryLimit(t, "limit.add", in)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *rworld) tryLimit(t *testing.T, name string, in map[string]any) (uuid.UUID, error) {
	t.Helper()
	proj, _ := w.project(t)
	if _, ok := in["projectId"]; !ok {
		in["projectId"] = proj
	}
	raw, _ := json.Marshal(in)
	res, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: developer, WorkspaceID: w.ws, Input: raw})
	if err != nil {
		return uuid.Nil, err
	}
	out, _ := res.(map[string]any)
	id, _ := out["id"].(uuid.UUID)
	return id, nil
}

// requestsLimit is "requests above 400 a minute for 5 minutes, Tell me today".
func requestsLimit() map[string]any {
	return map[string]any{"measure": "requests", "direction": "above", "value": 400, "minutes": 5, "level": "today"}
}

// perMinute stores one site sample in each of the last len(values) finished
// minutes (oldest first) for a service, and folds them into minute rows.
func (w *rworld) perMinute(t *testing.T, svc uuid.UUID, values ...int) {
	t.Helper()
	min := w.now.Truncate(time.Minute)
	for i, v := range values {
		at := min.Add(-time.Duration(len(values)-i) * time.Minute).Add(10 * time.Second)
		if _, err := w.pool.Exec(context.Background(), `insert into site_samples (host, service_id, server_id, at, requests, r5xx, p50_ms, p95_ms)
			values ('shop.example', $1, $2, $3, $4, 0, 40, 90)`, svc, w.server, at, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := metrics.Rollup(context.Background(), w.pool, w.now); err != nil {
		t.Fatal(err)
	}
}

// openAlert is the open limit alert's words, or "" when none is open.
func (w *rworld) limitAlert(t *testing.T) (what, cause, severity string) {
	t.Helper()
	_ = w.pool.QueryRow(context.Background(), `select what, cause_text, severity from alerts where kind = 'limit' and state = 'open'`).Scan(&what, &cause, &severity)
	return
}

func TestLimitFiresAfterMinutes(t *testing.T) {
	w := newRWorld(t)
	w.addLimit(t, requestsLimit())
	w.perMinute(t, w.svc, 850, 850, 850, 850) // four minutes: not enough
	w.step(t)
	if n := w.open(t, alerts.KindLimit); n != 0 {
		t.Fatalf("limit alerts after 4 minutes = %d, want 0", n)
	}

	w6 := newRWorld(t)
	w6.addLimit(t, requestsLimit())
	w6.perMinute(t, w6.svc, 850, 850, 850, 850, 850, 850)
	w6.step(t)
	what, _, _ := w6.limitAlert(t)
	if want := "Shop's requests went above 400 a minute (850 for 6 minutes)."; what != want {
		t.Fatalf("what = %q, want %q", what, want)
	}
}

func TestLimitClearsAfterFiveUnder(t *testing.T) {
	w := newRWorld(t)
	w.addLimit(t, requestsLimit())
	w.perMinute(t, w.svc, 850, 850, 850, 850, 850)
	w.step(t)
	if w.open(t, alerts.KindLimit) != 1 {
		t.Fatal("the limit did not fire")
	}
	// Four minutes later, four of the last five minutes are under: still open.
	w.now = w.now.Add(4 * time.Minute)
	w.seen(t)
	w.perMinute(t, w.svc, 100, 100, 100, 100)
	w.step(t)
	if w.open(t, alerts.KindLimit) != 1 {
		t.Fatal("the limit cleared after 4 minutes under")
	}
	w.now = w.now.Add(time.Minute)
	w.seen(t)
	w.perMinute(t, w.svc, 100)
	w.step(t)
	if w.open(t, alerts.KindLimit) != 0 {
		t.Fatal("the limit did not clear after 5 minutes under")
	}
}

func TestLimitBelow(t *testing.T) {
	w := newRWorld(t)
	w.addLimit(t, map[string]any{"measure": "requests", "direction": "below", "value": 10, "minutes": 5, "level": "wake"})
	w.perMinute(t, w.svc, 2, 3, 1, 4, 2)
	w.step(t)
	what, _, sev := w.limitAlert(t)
	if !strings.Contains(what, "went below 10 a minute") || sev != alerts.Outage {
		t.Fatalf("below: %q (%s)", what, sev)
	}
}

func TestLimitLevelAndRouting(t *testing.T) {
	w := newRWorld(t)
	_, env := w.project(t)
	today := w.addLimit(t, requestsLimit())
	wake := w.addLimit(t, map[string]any{"measure": "requests", "direction": "above", "value": 300, "minutes": 5, "level": "wake"})
	route := func(id uuid.UUID, sev string) notify.Route {
		return w.e.RouteOf(context.Background(), w.pool, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindLimit, SubjectKind: "limit", SubjectID: id, Severity: sev})
	}
	if r := route(today, alerts.Action); r.Level != notify.Today {
		t.Fatalf("a Tell me today limit: %q, want today", r.Level)
	}
	if r := route(wake, alerts.Outage); r.Level != notify.Wake || r.ProjectID == nil {
		t.Fatalf("a Wake me limit: %+v, want wake and its app", r)
	}
	// An app that matters less turns Wake me into today.
	if _, err := w.pool.Exec(context.Background(), `update projects set matters_less = true`); err != nil {
		t.Fatal(err)
	}
	if r := route(wake, alerts.Outage); r.Level != notify.Today {
		t.Fatalf("a Wake me limit on an app that matters less: %q, want today", r.Level)
	}
	_ = env
}

func TestLimitOnNonProductionNamesCopy(t *testing.T) {
	w := newRWorld(t)
	project, _ := w.project(t)
	staging, stagingSvc := uuid.New(), uuid.New()
	for _, q := range []string{
		`insert into environments (id, workspace_id, project_id, name, server_id) select $1, workspace_id, project_id, 'staging', server_id from environments limit 1`,
	} {
		if _, err := w.pool.Exec(context.Background(), q, staging); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.pool.Exec(context.Background(), `insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, live_image, status)
		values ($1, $2, $3, 'app', 'shop-web', 'nginx', '{"replicas":1,"port":80}', '{"replicas":1,"port":80}', 'nginx', 'running')`, stagingSvc, w.ws, staging); err != nil {
		t.Fatal(err)
	}
	in := requestsLimit()
	in["environmentId"] = staging
	w.addLimit(t, in)
	w.perMinute(t, stagingSvc, 850, 850, 850, 850, 850)
	w.step(t)
	what, _, _ := w.limitAlert(t)
	if !strings.Contains(what, "Shop's requests on staging went above 400 a minute") {
		t.Fatalf("what = %q", what)
	}
	_ = project
}

func TestRequestsLimitNeedsWebPart(t *testing.T) {
	w := newRWorld(t)
	if _, err := w.pool.Exec(context.Background(), `update services set settings = settings - 'port', live_settings = live_settings - 'port'`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.tryLimit(t, "limit.add", requestsLimit()); err == nil {
		t.Fatal("a requests limit was made on an app with no web part")
	}
	// A part's CPU can still be watched.
	if _, err := w.tryLimit(t, "limit.add", map[string]any{"measure": "cpu_pct", "direction": "above", "value": 80, "minutes": 5, "level": "today", "serviceId": w.svc}); err != nil {
		t.Fatalf("a CPU limit on a part: %v", err)
	}
	if _, err := w.tryLimit(t, "limit.add", map[string]any{"measure": "cpu_pct", "direction": "above", "value": 80, "minutes": 5, "level": "today"}); err == nil {
		t.Fatal("a CPU limit without a part")
	}
}

func TestLimitRemovedWithCopy(t *testing.T) {
	w := newRWorld(t)
	_, env := w.project(t)
	w.addLimit(t, requestsLimit())
	w.perMinute(t, w.svc, 850, 850, 850, 850, 850)
	w.step(t)
	if w.open(t, alerts.KindLimit) != 1 {
		t.Fatal("the limit did not fire")
	}
	if _, err := w.pool.Exec(context.Background(), `delete from services where environment_id = $1`, env); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(context.Background(), `delete from environments where id = $1`, env); err != nil {
		t.Fatal(err)
	}
	w.step(t) // must not fail
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from limits`).Scan(&n)
	if n != 0 || w.open(t, alerts.KindLimit) != 0 {
		t.Fatalf("limits left = %d, open alerts = %d; want none", n, w.open(t, alerts.KindLimit))
	}
}

func TestLimitRemoveEndsItsAlert(t *testing.T) {
	w := newRWorld(t)
	id := w.addLimit(t, requestsLimit())
	w.perMinute(t, w.svc, 850, 850, 850, 850, 850)
	w.step(t)
	if _, err := w.tryLimit(t, "limit.remove", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	if w.open(t, alerts.KindLimit) != 0 {
		t.Fatal("the alert of a removed limit is still open")
	}
}

func TestSuggestLimit(t *testing.T) {
	steady := []float64{300, 300, 290, 310, 300, 850, 300, 300, 310}
	if v, ok := alerts.SuggestLimit(steady, alerts.MeasureRequests); !ok || v != 580 {
		t.Fatalf("spike of 850 over a median of 300 = %v, %v; want 580", v, ok)
	}
	quiet := []float64{5, 5, 6, 4, 5, 15, 5, 5}
	if v, ok := alerts.SuggestLimit(quiet, alerts.MeasureRequests); ok {
		t.Fatalf("a spike under the floor was suggested: %v", v)
	}
	if _, ok := alerts.SuggestLimit([]float64{300, 310, 320, 330}, alerts.MeasureRequests); ok {
		t.Fatal("a chart without a spike was suggested")
	}
	slow := []float64{200, 220, 210, 1200, 200}
	if v, ok := alerts.SuggestLimit(slow, alerts.MeasureResponseMs); !ok || v != 700 {
		t.Fatalf("response spike = %v, %v; want 700 (half-way 710, rounded to 50)", v, ok)
	}
}

func TestLimitCauseLine(t *testing.T) {
	w := newRWorld(t)
	user := uuid.New()
	if _, err := w.pool.Exec(context.Background(), `insert into users (id, email, password_hash) values ($1, 'maya@example.com', 'x')`, user); err != nil {
		t.Fatal(err)
	}
	proj, _ := w.project(t)
	raw, _ := json.Marshal(map[string]any{"projectId": proj, "measure": "requests", "direction": "above", "value": 400, "minutes": 5, "level": "today"})
	by := actions.Actor{Kind: actions.ActorPerson, Label: "maya@example.com", Role: tenancy.RoleDeveloper, UserID: user}
	if _, err := w.reg.Execute(context.Background(), "limit.add", actions.Call{Actor: by, WorkspaceID: w.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	w.perMinute(t, w.svc, 850, 850, 850, 850, 850)
	w.step(t)
	_, cause, _ := w.limitAlert(t)
	if !strings.Contains(cause, "requests above 400 a minute for 5 minutes") || !strings.Contains(cause, "maya@example.com") {
		t.Fatalf("cause = %q, want the limit and who set it", cause)
	}
}

func TestViewerCannotSetALimit(t *testing.T) {
	w := newRWorld(t)
	proj, _ := w.project(t)
	in := requestsLimit()
	in["projectId"] = proj
	raw, _ := json.Marshal(in)
	viewer := actions.Actor{Kind: actions.ActorPerson, Label: "v@example.com", Role: tenancy.RoleViewer}
	if _, err := w.reg.Execute(context.Background(), "limit.add", actions.Call{Actor: viewer, WorkspaceID: w.ws, Input: raw}); err == nil {
		t.Fatal("a viewer set a limit")
	}
}

// "CPU" keeps its capitals inside a sentence (#2339).
func TestLimitSummaryKeepsCPU(t *testing.T) {
	w := newRWorld(t)
	w.addLimit(t, map[string]any{"measure": "cpu_pct", "direction": "above", "value": 80, "minutes": 5, "level": "today", "serviceId": w.svc})
	var said string
	if err := w.pool.QueryRow(context.Background(), `select summary from activity where action = 'limit.add'`).Scan(&said); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(said, "Added a limit on Shop: CPU above ") {
		t.Fatalf("summary = %q", said)
	}
}
