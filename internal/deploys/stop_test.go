// Tests for Stop and Start of an app and of one part (#2192): everything is
// kept, nothing but Start runs it again, and Start runs what ran before.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestStopAndStartAnApp(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var routed []string // the parts the proxy was given addresses for
	h := newHelper()
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Routes: func(_ context.Context, _ db.Querier, _ uuid.UUID, svcs []proto.DesiredService) ([]proto.Route, error) {
			routed = nil
			for _, s := range svcs {
				routed = append(routed, s.Name)
			}
			return nil, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	data := oldDatabase(t, f, "db", "postgres")
	worker := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "worker", "image": "ghcr.io/org/worker", "tag": "v1"})["id"].(uuid.UUID)
	g := f.group(t, nil, f.web, worker)
	deploy := func(req deploys.Request) {
		t.Helper()
		if d := f.deploy(t, e, req); d.Status != deploys.StatusSucceeded {
			t.Fatalf("deploy = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
		}
	}
	deploy(deploys.Request{ServiceID: &data, Tag: "18", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	deploy(deploys.Request{GroupID: &g, Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	admin := dev
	admin.Role = tenancy.RoleAdmin
	parts := map[string]uuid.UUID{"web": f.web, "worker": worker, "db": data}
	runs := func(want ...string) {
		t.Helper()
		for name, id := range parts {
			if _, ok := desiredHas(h.lastDesired(), id); ok != slices.Contains(want, name) {
				t.Errorf("%s is run by the server = %v, want only %v", name, ok, want)
			}
		}
	}
	app := map[string]any{"environmentId": f.env}

	if _, err := f.call(dev, "environment.stop", app); err == nil {
		t.Fatal("a developer stopped the app")
	}
	if _, err := f.call(admin, "environment.stop", app); err != nil {
		t.Fatal(err)
	}
	runs()
	if !slices.Contains(routed, "web") || slices.Contains(routed, "db") {
		t.Fatalf("addresses given for %v: a stopped site keeps its own, to say it is not running", routed)
	}
	if _, err := f.call(admin, "environment.stop", app); err == nil {
		t.Fatal("stopped twice")
	}
	// Nothing but Start runs it: not CI, not the dashboard's Deploy, not a part's own.
	for _, req := range []deploys.Request{
		{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerCI},
		{GroupID: &g, Trigger: deploys.TriggerDashboard, IncludeStaged: true},
		{ServiceID: &f.web, Trigger: deploys.TriggerDashboard, IncludeStaged: true},
	} {
		req.WorkspaceID, req.Actor = f.ws, dev
		if _, err := e.Deploy(ctx, req); err == nil || !strings.Contains(err.Error(), "is stopped") {
			t.Fatalf("a %s deploy of a stopped app = %v", req.Trigger, err)
		}
	}
	if _, err := f.call(admin, "environment.start", app); err != nil {
		t.Fatal(err)
	}
	runs("web", "worker", "db")
	if s := f.svc(t); s.LiveTag != "v1" || s.LiveSettings.Paused || s.Settings.Paused {
		t.Fatalf("after Start web runs %s, paused %v/%v", s.LiveTag, s.LiveSettings.Paused, s.Settings.Paused)
	}
	if _, err := f.call(admin, "environment.start", app); err == nil {
		t.Fatal("started twice")
	}

	// One part stopped: the rest of its group deploys, it does not.
	if _, err := f.call(admin, "service.stop", map[string]any{"serviceId": worker}); err != nil {
		t.Fatal(err)
	}
	runs("web", "db")
	deploy(deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerCI})
	runs("web", "db")
	if s := f.svc(t); s.LiveTag != "v2" {
		t.Fatalf("web runs %s, want v2", s.LiveTag)
	}
	if _, err := f.call(admin, "service.start", map[string]any{"serviceId": worker}); err != nil {
		t.Fatal(err)
	}
	runs("web", "worker", "db")
}

// A push to a stopped app deploys nothing, and says why.
func TestAPushLeavesAStoppedAppStopped(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	g.fromGit(t, g.web, nil)
	if _, err := g.pool.Exec(ctx, `update services set settings = settings || '{"paused": true}', live_settings = settings || '{"paused": true}', live_image = 'stackstead/web', live_tag = 'x', status = 'running' where environment_id = $1`, g.env); err != nil {
		t.Fatal(err)
	}
	ids, outcome, err := g.e.OnPush(ctx, "d-1", push(strings.Repeat("c", 40)))
	if err != nil || len(ids) != 0 || !strings.Contains(outcome, "is stopped") {
		t.Fatalf("push = %v %q %v, want nothing deployed", ids, outcome, err)
	}
}
