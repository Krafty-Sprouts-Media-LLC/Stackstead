// Tests for an app's first deploy from GitHub (#1841): its never-deployed
// ready-made parts (a database) start first, as a dashboard first deploy
// starts them, so the release step has something to reach; a later run
// leaves them alone.
package deploys_test

import (
	"context"
	"slices"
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
func (g *gitFixture) twoBuiltAndADatabase(t *testing.T) (project uuid.UUID, tag string) {
	t.Helper()
	project = g.onGitHub(t)
	worker := g.service(t, g.env, "worker")
	g.fromGit(t, worker, nil)
	if _, err := g.pool.Exec(context.Background(), `update services set image = 'ghcr.io/harbourpine/booking/worker', tag = 'latest', source = jsonb_set(source, '{active}', '"registry"') where id = $1`, worker); err != nil {
		t.Fatal(err)
	}
	g.addLinkedDB(t, "web-db")
	g.group(t, []string{"npx", "prisma", "migrate", "deploy"}, g.web, worker)
	tag = commit('a')
	g.onBranch("main", tag, "identical")
	return project, tag
}

// ciCall is the workflow's call for both built parts.
func ciCall(project uuid.UUID, tag string) map[string]any {
	return map[string]any{"projectId": project, "tag": tag, "digests": map[string]string{"web": goodDigest, "worker": workerDigest}}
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
	project, tag := g.twoBuiltAndADatabase(t)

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
