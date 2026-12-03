// A part starts only once the parts it waits for are healthy (#881):
// depends_on with condition: service_healthy, or set by hand.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// jobOrder is each start and health job, as "name/kind", in order.
func jobOrder(h *fakeHelper) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, j := range h.jobs {
		if j.Kind == proto.JobStart || j.Kind == proto.JobHealth {
			out = append(out, j.Service.Name+"/"+string(j.Kind))
		}
	}
	return out
}

func (f *fixture) installer(t *testing.T) uuid.UUID {
	t.Helper()
	return f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "installer", "image": "ghcr.io/org/web", "tag": "v1", "settings": map[string]any{"command": []string{"php", "install.php"}}})["id"].(uuid.UUID)
}

func (f *fixture) waitFor(t *testing.T, id uuid.UUID, names ...string) {
	t.Helper()
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": id, "settings": map[string]any{"waitFor": names}})
}

func stepOf(t *testing.T, f *fixture, dep, part uuid.UUID) deploys.Step {
	t.Helper()
	steps, err := deploys.StepsOf(context.Background(), f.pool, dep)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range steps {
		if s.Key == "start:"+part.String() {
			return s
		}
	}
	return deploys.Step{}
}

func TestDeploy_GroupStartsAPartOnceWhatItWaitsForIsHealthy(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	installer := f.installer(t)
	f.waitFor(t, f.web, "installer")
	g := f.group(t, nil, f.web, installer)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v3", Trigger: deploys.TriggerCI})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s: %s", d.Status, d.Reason)
	}
	got := jobOrder(h)
	if i, j := slices.Index(got, "installer/health"), slices.Index(got, "web/start"); i < 0 || j < 0 || i > j {
		t.Fatalf("jobs %v: want installer healthy before web starts", got)
	}
}

func TestDeploy_APartWhoseDependencyNeverGetsHealthyFailsWithThatReason(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	installer := f.installer(t)
	f.waitFor(t, f.web, "installer")
	g := f.group(t, nil, f.web, installer)
	h.mu.Lock()
	h.failFor["installer/health"] = "installer never answered its health check."
	h.mu.Unlock()
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v3", Trigger: deploys.TriggerCI})
	if d.Status != deploys.StatusFailed || !strings.Contains(d.Reason, "never answered") || !strings.Contains(d.Reason, "web waits for installer") {
		t.Fatalf("deployment = %s: %q", d.Status, d.Reason)
	}
	if slices.Contains(startedNames(h, proto.JobStart), "web") {
		t.Fatalf("web started: %v", jobOrder(h))
	}
	if s := stepOf(t, f, d.ID, f.web); s.State != deploys.StepFailed || !strings.Contains(s.Message, "waits for installer, which did not become healthy") {
		t.Fatalf("web's step = %+v", s)
	}
}

func TestDeploy_PartsThatWaitForEachOtherAreRefused(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	installer := f.installer(t)
	f.waitFor(t, f.web, "installer")
	f.waitFor(t, installer, "web")
	g := f.group(t, nil, f.web, installer)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v3", Trigger: deploys.TriggerCI})
	if d.Status != deploys.StatusFailed || d.FailedStep != "checks" || !strings.Contains(d.Reason, "wait for each other") {
		t.Fatalf("deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
}

// Parts on their own deploy in turn: the one waited for goes first, and when
// its deploy fails, the part waiting does not start.
func TestDeployApp_WaitsAcrossDeployments(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.installer(t)
	f.waitFor(t, f.web, "installer")
	_, deps := f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	if got := startedNames(h, proto.JobStart); !slices.Equal(got, []string{"installer", "web"}) {
		t.Fatalf("started %v, want installer, then web", got)
	}
	for _, d := range deps {
		if d.Status != deploys.StatusSucceeded {
			t.Fatalf("deployment %s: %q", d.Status, d.Reason)
		}
	}
	h.mu.Lock()
	h.failFor["installer/health"] = "installer never answered its health check."
	h.jobs = nil
	h.mu.Unlock()
	_, deps = f.deployApp(t, e, "deploy.start_app", map[string]any{"environmentId": f.env})
	if len(deps) != 2 || deps[1].Status != deploys.StatusFailed || deps[1].FailedStep != "checks" || !strings.Contains(deps[1].Reason, "web waits for installer") {
		t.Fatalf("deployments %+v", deps)
	}
	if slices.Contains(startedNames(h, proto.JobStart), "web") {
		t.Fatalf("web started: %v", jobOrder(h))
	}
}

// Renaming a part keeps what waits for it waiting for it.
func TestRename_KeepsWhatWaitsForIt(t *testing.T) {
	f := setup(t)
	installer := f.installer(t)
	f.waitFor(t, f.web, "installer")
	f.must(t, owner, "service.rename", map[string]any{"serviceId": installer, "name": "setup"})
	s, err := services.Get(context.Background(), f.pool, dev, f.ws, f.web)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Settings.WaitFor, []string{"setup"}) {
		t.Fatalf("waitFor = %v, want setup", s.Settings.WaitFor)
	}
}

// A part cannot wait for itself: every deploy of it would be refused.
func TestUpdateSettings_RefusesWaitingForItself(t *testing.T) {
	f := setup(t)
	if _, err := f.exec(dev, "service.update_settings", map[string]any{"serviceId": f.web, "settings": map[string]any{"waitFor": []string{"web"}}}); err == nil || !strings.Contains(err.Error(), "cannot wait for itself") {
		t.Fatalf("err = %v", err)
	}
}
