// Tests for a deploy that takes along the databases its parts are linked to
// (#902): a database that was added but never deployed starts first and is
// waited for until healthy, before the part that uses it starts.
package deploys_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// addLinkedDB adds a database part to the environment, linked to the web part.
func (f *fixture) addLinkedDB(t *testing.T, name string) uuid.UUID {
	t.Helper()
	id := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": name, "image": "postgres", "tag": "18", "settings": map[string]any{"port": 5432}})["id"].(uuid.UUID)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set kind = 'database' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, id, f.web); err != nil {
		t.Fatal(err)
	}
	return id
}

// startedNames lists the parts the helper was told to start or check, in order.
func startedNames(h *fakeHelper, kind proto.JobKind) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, j := range h.jobs {
		if j.Kind == kind {
			out = append(out, j.Service.Name)
		}
	}
	return out
}

func TestDeploy_TakesAlongTheStagedDatabasesItIsLinkedTo(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	db := f.addLinkedDB(t, "web-db")
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("status = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if !slices.Contains(d.ServiceIDs, db) || !slices.Contains(d.ServiceIDs, f.web) {
		t.Fatalf("the deploy covers %v, want web and its database", d.ServiceIDs)
	}
	if got, want := startedNames(h, proto.JobStart), []string{"web-db", "web"}; !slices.Equal(got, want) {
		t.Fatalf("start order = %v, want %v", got, want)
	}
	s, err := services.Get(context.Background(), f.pool, dev, f.ws, db)
	if err != nil || s.LiveSettings == nil || s.Status != "running" {
		t.Fatalf("database after the deploy: %+v, %v", s, err)
	}
}

func TestDeploy_DatabaseIsHealthyBeforeThePartStarts(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.addLinkedDB(t, "web-db")
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	var order []string
	h.mu.Lock()
	for _, j := range h.jobs {
		if j.Kind == proto.JobStart || j.Kind == proto.JobHealth {
			order = append(order, string(j.Kind)+":"+j.Service.Name)
		}
	}
	h.mu.Unlock()
	want := []string{"start:web-db", "health:web-db", "start:web", "health:web"}
	if !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestDeploy_PartNeverStartsWhenItsDatabaseIsNotHealthy(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.addLinkedDB(t, "web-db")
	h.fail[proto.JobHealth] = "web-db did not answer"
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed {
		t.Fatalf("status = %s", d.Status)
	}
	if got := startedNames(h, proto.JobStart); slices.Contains(got, "web") {
		t.Fatalf("web started although its database was not healthy: %v", got)
	}
}

func TestDeploy_CIDoesNotTakeAlongDatabases(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	f.addLinkedDB(t, "web-db")
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerCI})
	if got := startedNames(h, proto.JobStart); slices.Contains(got, "web-db") {
		t.Fatalf("a CI deploy started a database: %v", got)
	}
}

func TestStaged_AFailedFirstDeployIsNotJustAdded(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	h.fail[proto.JobHealth] = "web did not answer"
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed {
		t.Fatalf("status = %s", d.Status)
	}
	rows, err := deploys.Pending(context.Background(), f.pool, f.box, f.ws, f.env)
	if err != nil || len(rows) != 1 || rows[0].Kind != deploys.KindService || !rows[0].Tried {
		t.Fatalf("staged = %+v, %v; want web as a service whose deploy was tried", rows, err)
	}
}

func TestAlong_NamesTheDatabasesADeployTakesAlong(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	f.addLinkedDB(t, "web-db")
	got, err := e.Along(context.Background(), deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &f.web, IncludeStaged: true})
	if err != nil || !slices.Equal(got, []string{"web-db"}) {
		t.Fatalf("along = %v, %v", got, err)
	}
}

func TestDeployStart_RefusesWhileTheSamePartsDeploy(t *testing.T) {
	f := setup(t)
	_, h := newEngine(t, f)
	h.gate[proto.JobStart] = make(chan struct{})
	ctx := context.Background()
	f.must(t, dev, "deploy.start", map[string]any{"serviceId": f.web, "tag": "v1"})
	waitUntil(t, func() bool { return slices.Contains(h.kinds(), "start") })
	raw, _ := json.Marshal(map[string]any{"serviceId": f.web, "tag": "v2"})
	_, err := f.reg.Execute(ctx, "deploy.start", actions.Call{Actor: dev, WorkspaceID: f.ws, Input: raw})
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(inv.Message, "already running") {
		t.Fatalf("a second deploy of web while the first runs = %v, want it refused", err)
	}
	close(h.gate[proto.JobStart])
	waitUntil(t, func() bool {
		ds, _ := deploys.ForService(ctx, f.pool, f.ws, f.web, 10)
		return len(ds) == 1 && ds[0].Status == deploys.StatusSucceeded
	})
	// Once it has ended, a deploy starts as usual.
	f.must(t, dev, "deploy.start", map[string]any{"serviceId": f.web, "tag": "v2"})
}

// Several people (or tabs, or the assistant) starting a deploy at the same
// moment must not all get through: the check and the insert are locked
// together (#926).
func TestDeployStart_AtTheSameMomentOnlyOneStarts(t *testing.T) {
	f := setup(t)
	_, h := newEngine(t, f)
	h.gate[proto.JobStart] = make(chan struct{})
	defer close(h.gate[proto.JobStart])
	const n = 16
	raw, _ := json.Marshal(map[string]any{"serviceId": f.web, "tag": "v2"})
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = f.reg.Execute(context.Background(), "deploy.start", actions.Call{Actor: dev, WorkspaceID: f.ws, Input: raw})
		}()
	}
	close(start)
	wg.Wait()
	started := 0
	for _, err := range errs {
		var inv *actions.InvalidError
		switch {
		case err == nil:
			started++
		case errors.As(err, &inv) && strings.Contains(inv.Message, "already running"):
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if started != 1 {
		t.Fatalf("%d of %d simultaneous deploys started, want exactly 1", started, n)
	}
}
