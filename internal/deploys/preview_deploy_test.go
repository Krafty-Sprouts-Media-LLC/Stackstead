// #1306 step 4c-2b, the owner's review of #1409: a preview deploys exactly
// the commit its preview is at, built only in the preview builder and never
// pushed; an outside pull request's preview gets none of the app's
// variables or secrets; a preview runs only where the helper walls it.
package deploys_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// previewFixture is the git fixture with web's copy made pull request #7's
// preview at commit b, on a server whose helper walls and builds previews.
type previewFixture struct {
	*gitFixture
	walls, builder bool
	pushed         int
}

func setupPreview(t *testing.T) *previewFixture {
	t.Helper()
	pf := &previewFixture{walls: true, builder: true}
	pf.gitFixture = setupGit(t, func(d *deploys.EngineDeps) {
		d.PreviewWalls = func(uuid.UUID) bool { return pf.walls }
		d.PreviewBuilder = func(uuid.UUID) bool { return pf.builder }
		d.BuildPush = func(context.Context, db.Querier, uuid.UUID, string) (*proto.RegistryPush, error) {
			pf.pushed++
			return &proto.RegistryPush{Image: "registry.example/booking:web"}, nil
		}
	})
	ctx := context.Background()
	// The branch's head is another commit: a preview never builds it.
	pf.gh.set(func() { pf.gh.heads["main"] = commit('c') })
	var project uuid.UUID
	if err := pf.pool.QueryRow(ctx, `select project_id from environments where id = $1`, pf.env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	if _, err := pf.pool.Exec(ctx, `update projects set production_env_id = null where production_env_id = $1`, pf.env); err != nil {
		t.Fatal(err)
	}
	if _, err := pf.pool.Exec(ctx, `update environments set pull_request = 7 where id = $1`, pf.env); err != nil {
		t.Fatal(err)
	}
	if _, err := pf.pool.Exec(ctx, `insert into previews (id, workspace_id, project_id, installation_id, repo_id, repo, number, head_sha, state, environment_id, build_sha, copy_outside)
		values ($1, $2, $3, 42, 7, 'harbourpine/booking', 7, $4, 'making', $5, $4, false)`, uuid.Must(uuid.NewV7()), pf.ws, project, commit('b'), pf.env); err != nil {
		t.Fatal(err)
	}
	return pf
}

func (pf *previewFixture) deploy(t *testing.T, sha string) deploys.Deployment {
	t.Helper()
	id, err := pf.e.DeployPreview(context.Background(), pf.ws, pf.env, sha)
	if err != nil {
		t.Fatalf("deploy the preview at %s: %v", sha[:7], err)
	}
	return pf.wait(t, id)
}

func TestDeployPreview_BuildsExactlyItsCommitAndPushesNothing(t *testing.T) {
	pf := setupPreview(t)
	d := pf.deploy(t, commit('b'))
	if d.Status != deploys.StatusSucceeded || d.Trigger != deploys.TriggerPreview || d.CommitSHA != commit('b') {
		t.Fatalf("deployment %s, trigger %s, commit %s: %s", d.Status, d.Trigger, d.CommitSHA, d.Reason)
	}
	builds := pf.h.jobsOf(proto.JobBuild)
	if len(builds) != 1 {
		t.Fatalf("%d builds, want 1", len(builds))
	}
	b := builds[0].Build
	if b.Commit != commit('b') {
		t.Fatalf("built %s, want the preview's commit %s (the branch is at %s)", b.Commit, commit('b'), commit('c'))
	}
	if !b.Preview || b.NoCache {
		t.Fatalf("an inside preview's build: preview %v, no cache %v", b.Preview, b.NoCache)
	}
	// Owner's review of #1409, 1: never pushed, and the registry is not
	// even asked.
	if b.Push != nil || pf.pushed != 0 {
		t.Fatalf("a preview's build is pushed to %+v (asked %d times)", b.Push, pf.pushed)
	}
	// The preview's parts run as previews.
	for _, s := range pf.h.lastDesired().Services {
		if s.ID == pf.web.String() && !s.Preview {
			t.Fatal("the preview's part is not sent as a preview")
		}
	}
	// And so does every job of the deploy itself (the release step, an early
	// database start, the start of its copies): the helper walls them from
	// the first container, before any desired state names the network
	// (owner's review of #1414).
	sent := 0
	for _, k := range []proto.JobKind{proto.JobStart, proto.JobRelease} {
		for _, j := range pf.h.jobsOf(k) {
			sent++
			if s := j.Service; !s.Preview || len(s.Ports) > 0 || s.Replicas > 1 || s.Labels[proto.LabelPreview] != "true" {
				t.Fatalf("%s sends %s outside the walls: preview %v, ports %v, replicas %d, labels %v", k, s.Name, s.Preview, s.Ports, s.Replicas, s.Labels)
			}
		}
	}
	if sent == 0 {
		t.Fatal("the deploy sent no start")
	}
}

func TestDeployPreview_OnlyItsCommitOnlyThisWay(t *testing.T) {
	pf := setupPreview(t)
	ctx := context.Background()
	// Another commit than the one its preview is at: the database refuses.
	if _, err := pf.e.DeployPreview(ctx, pf.ws, pf.env, commit('c')); err == nil {
		t.Fatal("a preview deployed a commit its preview is not at")
	}
	if _, err := pf.e.DeployPreview(ctx, pf.ws, pf.env, "main"); err == nil {
		t.Fatal("a preview deployed a branch name")
	}
	// Any other deploy of a preview copy is refused.
	if _, err := pf.e.Deploy(ctx, deploys.Request{WorkspaceID: pf.ws, ServiceID: &pf.web, Trigger: deploys.TriggerDashboard, IncludeStaged: true, Actor: dev}); err == nil {
		t.Fatal("a preview was deployed from the dashboard")
	}
	if _, err := pf.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, source, commit_sha)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'git', 'queued', 'git', $5)`, uuid.Must(uuid.NewV7()), pf.ws, pf.env, pf.web, commit('b')); err == nil {
		t.Fatal("the database took a push's deploy of a preview")
	}
	// And a copy that is not a preview never deploys as one.
	other := pf.environment(t, "staging", "main")
	if _, err := pf.e.DeployPreview(ctx, pf.ws, other, commit('b')); err == nil {
		t.Fatal("a copy that is not a preview deployed as one")
	}
	if _, err := pf.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_ids, trigger, status, source, commit_sha)
		values ($1, $2, $3, '{}', 'preview', 'queued', 'git', $4)`, uuid.Must(uuid.NewV7()), pf.ws, other, commit('b')); err == nil {
		t.Fatal("the database took a preview deploy of a copy that is not a preview")
	}
}

// Owner's review of #1409, 2: a preview starts only behind walls, and is
// built only apart from the apps.
func TestDeployPreview_OnlyWhereTheHelperWallsAndBuildsIt(t *testing.T) {
	pf := setupPreview(t)
	ctx := context.Background()
	pf.walls = false
	if _, err := pf.e.DeployPreview(ctx, pf.ws, pf.env, commit('b')); !errors.Is(err, deploys.ErrPreviewServer) {
		t.Fatalf("without walls: %v", err)
	}
	pf.walls, pf.builder = true, false
	if _, err := pf.e.DeployPreview(ctx, pf.ws, pf.env, commit('b')); !errors.Is(err, deploys.ErrPreviewServer) {
		t.Fatalf("without the preview builder: %v", err)
	}
	if n := pf.h.count(proto.JobBuild); n != 0 {
		t.Fatalf("%d builds reached a server that can't run previews", n)
	}
	// A helper that has no walls is sent no preview to run.
	pf.walls = false
	if err := pf.e.PushDesired(ctx, pf.serverID(t), nil); err != nil {
		t.Fatal(err)
	}
	for _, s := range pf.h.lastDesired().Services {
		if s.ID == pf.web.String() {
			t.Fatal("a preview was sent to a helper that can't wall it")
		}
	}
}

// Owner's review of #1409, 2: an outside pull request's preview gets none
// of the app's variables or secrets, not even as build secrets, whatever
// its copy holds: only Stackstead's own values.
func TestDeployPreview_OutsideGetsNoVariablesOrSecrets(t *testing.T) {
	pf := setupPreview(t)
	ctx := context.Background()
	owner := dev
	owner.Role = "owner"
	pf.must(t, owner, "variable.set", map[string]any{"environmentId": pf.env, "serviceId": pf.web, "name": "API_KEY", "value": "plain-value"})
	pf.must(t, owner, "variable.set", map[string]any{"environmentId": pf.env, "serviceId": pf.web, "name": "NPM_TOKEN", "value": "npm_s3cret", "secret": true})
	pf.must(t, owner, "variable.set", map[string]any{"environmentId": pf.env, "name": "SHARED", "value": "shared-value"})
	src, _ := json.Marshal(map[string]any{"active": "git", "git": map[string]any{"installationId": 42, "repoId": 7, "fullName": "harbourpine/booking",
		"dockerfile": "Dockerfile", "context": ".", "secretBuildArgs": []string{"NPM_TOKEN"}, "buildArgs": map[string]string{"API_BASE": "https://api.example"}}})
	if _, err := pf.pool.Exec(ctx, `update services set source = $2 where id = $1`, pf.web, src); err != nil {
		t.Fatal(err)
	}

	// Inside: the copy's values go, and the build gets its build secret.
	if d := pf.deploy(t, commit('b')); d.Status != deploys.StatusSucceeded {
		t.Fatalf("inside: %s %s", d.Status, d.Reason)
	}
	web := pf.desiredWeb(t)
	if web.Env["API_KEY"] != "plain-value" || web.Env["NPM_TOKEN"] != "npm_s3cret" || web.Env["SHARED"] != "shared-value" {
		t.Fatalf("an inside preview lost its copy's values: %v", keys(web.Env))
	}
	if b := pf.h.jobsOf(proto.JobBuild); b[len(b)-1].Build.Secrets["NPM_TOKEN"] != "npm_s3cret" || b[len(b)-1].Build.Args["API_BASE"] != "https://api.example" {
		t.Fatal("an inside preview's build lost its build secret or argument")
	}

	check := func(when string) {
		t.Helper()
		web := pf.desiredWeb(t)
		for _, n := range []string{"API_KEY", "NPM_TOKEN", "SHARED"} {
			if _, ok := web.Env[n]; ok {
				t.Fatalf("%s: an outside preview got %s", when, n)
			}
		}
		if _, ok := web.Env["STACKSTEAD_VERSION"]; !ok && when == "deploy" {
			t.Fatalf("%s: Stackstead's own values are gone too: %v", when, keys(web.Env))
		}
		if len(web.Files) != 0 {
			t.Fatalf("%s: an outside preview got files", when)
		}
	}
	// A pull request that turned outside after an inside deploy: what the
	// server runs loses the values at once.
	if _, err := pf.pool.Exec(ctx, `update previews set outside = true where environment_id = $1`, pf.env); err != nil {
		t.Fatal(err)
	}
	if err := pf.e.PushDesired(ctx, pf.serverID(t), nil); err != nil {
		t.Fatal(err)
	}
	check("turned outside")
	if _, err := pf.pool.Exec(ctx, `update previews set outside = false where environment_id = $1`, pf.env); err != nil {
		t.Fatal(err)
	}

	// Outside (as made, or turned outside since): none of them, at deploy
	// and on every later push of what the server runs.
	if _, err := pf.pool.Exec(ctx, `update previews set copy_outside = true where environment_id = $1`, pf.env); err != nil {
		t.Fatal(err)
	}
	if _, err := pf.pool.Exec(ctx, `update deployments set status = 'succeeded' where environment_id = $1`, pf.env); err != nil {
		t.Fatal(err)
	}
	pf.h.mu.Lock()
	pf.h.jobs = nil
	pf.h.mu.Unlock()
	if d := pf.deploy(t, commit('b')); d.Status != deploys.StatusSucceeded {
		t.Fatalf("outside: %s %s", d.Status, d.Reason)
	}
	b := pf.h.jobsOf(proto.JobBuild)
	if len(b) == 0 {
		t.Fatal("not built")
	}
	if bj := b[len(b)-1].Build; len(bj.Secrets) != 0 || !bj.NoCache || len(bj.Args) != 1 || bj.Args["STACKSTEAD_COMMIT"] != commit('b') {
		t.Fatalf("an outside preview's build: secrets %v, args %v, no cache %v", keys(bj.Secrets), keys(bj.Args), bj.NoCache)
	}
	check("deploy")
	if err := pf.e.PushDesired(ctx, pf.serverID(t), nil); err != nil {
		t.Fatal(err)
	}
	check("heal")
}

func (pf *previewFixture) desiredWeb(t *testing.T) proto.DesiredService {
	t.Helper()
	for _, s := range pf.h.lastDesired().Services {
		if s.ID == pf.web.String() {
			return s
		}
	}
	t.Fatal("web is not in the desired state")
	return proto.DesiredService{}
}

// A newer commit stops the older one's deploy: a preview shows its newest.
func TestDeployPreview_NewerCommitReplacesOlder(t *testing.T) {
	pf := setupPreview(t)
	ctx := context.Background()
	gate := make(chan struct{})
	pf.h.gate[proto.JobBuild] = gate
	first, err := pf.e.DeployPreview(ctx, pf.ws, pf.env, commit('b'))
	if err != nil {
		t.Fatal(err)
	}
	again, err := pf.e.DeployPreview(ctx, pf.ws, pf.env, commit('b'))
	if err != nil || again != first {
		t.Fatalf("the same commit queued twice: %s, %s (%v)", first, again, err)
	}
	if _, err := pf.pool.Exec(ctx, `update previews set build_sha = $2, head_sha = $2 where environment_id = $1`, pf.env, commit('d')); err != nil {
		t.Fatal(err)
	}
	second, err := pf.e.DeployPreview(ctx, pf.ws, pf.env, commit('d'))
	if err != nil {
		t.Fatal(err)
	}
	close(gate)
	if d := pf.wait(t, first); d.Status == deploys.StatusSucceeded {
		t.Fatal("the older commit's deploy went live after a newer one")
	}
	if d := pf.wait(t, second); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the newer commit: %s %s", d.Status, d.Reason)
	}
	// The older commit is never run again by hand (Opus review): not by
	// Retry, and not by queueing its row again in the database.
	if err := pf.try(dev, "deploy.retry", map[string]any{"deploymentId": first}); err == nil ||
		!strings.Contains(err.Error(), "deployed again on its next push") {
		t.Fatalf("retried an older preview deploy: %v", err)
	}
	if _, err := pf.pool.Exec(ctx, `update deployments set status = 'queued', finished_at = null where id = $1`, first); err == nil ||
		!strings.Contains(err.Error(), "only the commit its preview is at") {
		t.Fatalf("the database queued an older preview deploy again: %v", err)
	}
	if _, err := pf.pool.Exec(ctx, `update deployments set commit_sha = $2 where id = $1`, second, commit('c')); err == nil {
		t.Fatal("the database let a preview deploy's commit change")
	}
}

func keys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// A preview's code is never promoted into another copy (Opus review): its
// image was built from a pull request, apart and walled.
func TestDeployPreview_NeverPromoted(t *testing.T) {
	pf := setupPreview(t)
	ctx := context.Background()
	if d := pf.deploy(t, commit('b')); d.Status != deploys.StatusSucceeded {
		t.Fatalf("%s %s", d.Status, d.Reason)
	}
	cur, _ := projects.GetEnvironment(ctx, pf.pool, owner, pf.ws, pf.env)
	prod := pf.must(t, owner, "environment.create", map[string]any{"projectId": cur.ProjectID, "name": "live", "serverId": pf.serverID(t)})["id"].(uuid.UUID)
	pf.service(t, prod, "web")
	if err := pf.try(dev, "deploy.promote", map[string]any{"fromServiceId": pf.web, "toEnvironmentId": prod}); err == nil ||
		!strings.Contains(err.Error(), "never promoted") {
		t.Fatalf("promoted a preview: %v", err)
	}
}
