// Tests for what an app built on GitHub checks before a deploy call changes
// anything (#1800): the commit is on the app's deploy branch, it is not older
// than the one running, and every built part's image is in the registry with
// the digest the run built. A refusal creates no deployment.
package deploys_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

const ownImage = "ghcr.io/harbourpine/booking/web"

// goodDigest is what the fixture's run built for web.
const goodDigest = "sha256:" + "1111111111111111111111111111111111111111111111111111111111111111"

// head is the commit at the tip of the deploy branch in these tests.
var head = commit('b')

// call is a deploy call of the workflow: the commit and the built digest.
func call(project uuid.UUID, tag string) map[string]any {
	return map[string]any{"projectId": project, "tag": tag, "digests": map[string]string{"web": goodDigest}}
}

// onBranch puts the deploy branch's tip at head and says how tag stands to it.
func (g *gitFixture) onBranch(branch, tag, status string) {
	g.gh.set(func() {
		g.gh.heads[branch] = head
		g.gh.compareBy[head+"..."+tag] = status
	})
}

// onGitHub makes the fixture's app build on GitHub: web runs its own image.
func (g *gitFixture) onGitHub(t *testing.T) (project uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if err := g.pool.QueryRow(ctx, `select project_id from environments where id = $1`, g.env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`update projects set build_where = 'github', build_repo_id = 7, production_env_id = $1 where id = (select project_id from environments where id = $1)`,
		`update environments set git_branch = 'main' where id = $1`,
		`update services set image = '` + ownImage + `', tag = 'latest', source = jsonb_set(source, '{active}', '"registry"') where id = (select id from services where environment_id = $1 and name = 'web')`,
	} {
		if _, err := g.pool.Exec(ctx, q, g.env); err != nil {
			t.Fatal(err)
		}
	}
	return project
}

func (g *gitFixture) deploysCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := g.pool.QueryRow(context.Background(), `select count(*) from deployments where trigger = 'ci'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (g *gitFixture) runs(t *testing.T, image, tag string) {
	t.Helper()
	if _, err := g.pool.Exec(context.Background(), `update services set live_image = $2, live_tag = $3, live_settings = settings where id = $1`, g.web, image, tag); err != nil {
		t.Fatal(err)
	}
}

func TestAppDeploy_OnlyACommitOnTheDeployBranchDeploys(t *testing.T) {
	g := setupGit(t)
	project := g.onGitHub(t)
	tag := commit('a')
	try := func() error { return g.try(dev, "deploy.request", call(project, tag)) }

	// A branch that does not hold the commit (a fork's, a feature branch's):
	// compared with main, the commit is ahead of it or has diverged.
	for _, status := range []string{"ahead", "diverged"} {
		g.onBranch("main", tag, status)
		err := try()
		if err == nil || !strings.Contains(err.Error(), "not on the branch main") {
			t.Fatalf("status %s: %v, want a refusal that names the branch", status, err)
		}
	}
	// A commit GitHub does not know.
	g.gh.set(func() { delete(g.gh.compareBy, head+"..."+tag) })
	if err := try(); err == nil || !strings.Contains(err.Error(), "not on the branch main") {
		t.Fatalf("unknown commit: %v", err)
	}
	// A tag that is not a commit id is not a build of the workflow.
	if err := g.try(dev, "deploy.request", call(project, "v2")); err == nil || !strings.Contains(err.Error(), "commit") {
		t.Fatalf("tag v2: %v", err)
	}
	if n := g.deploysCount(t); n != 0 {
		t.Fatalf("%d deployments were made by refused calls", n)
	}
	// On the branch (behind it, or at its head): deployed.
	for _, status := range []string{"behind", "identical"} {
		g.onBranch("main", tag, status)
		out := g.must(t, dev, "deploy.request", call(project, tag))
		g.wait(t, out["deploymentId"].(uuid.UUID))
	}
}

func TestAppDeploy_AnOlderCommitThanTheRunningOneIsRefused(t *testing.T) {
	g := setupGit(t)
	project := g.onGitHub(t)
	older, running := commit('a'), commit('c')
	g.runs(t, ownImage, running)
	g.onBranch("main", older, "behind")
	g.gh.set(func() { g.gh.compareBy[running+"..."+older] = "behind" }) // behind the live one
	err := g.try(dev, "deploy.request", call(project, older))
	if err == nil || !strings.Contains(err.Error(), "older") || !strings.Contains(err.Error(), "ccccccc") {
		t.Fatalf("older commit: %v, want a refusal that says it is older than the running one", err)
	}
	if n := g.deploysCount(t); n != 0 {
		t.Fatalf("%d deployments were made", n)
	}
	// A newer commit, and the running one again, go ahead.
	for _, status := range []string{"ahead", "identical"} {
		g.gh.set(func() { g.gh.compareBy[running+"..."+older] = status })
		out := g.must(t, dev, "deploy.request", call(project, older))
		g.wait(t, out["deploymentId"].(uuid.UUID))
	}
}

func TestAppDeploy_AMissingImageRefusesTheWholeCall(t *testing.T) {
	var asked []string
	missing := map[string]bool{}
	g := setupGit(t, func(d *deploys.EngineDeps) {
		d.ImageDigest = func(_ context.Context, _ uuid.UUID, image string) (string, bool, error) {
			asked = append(asked, image)
			return goodDigest, !missing[image], nil
		}
	})
	project := g.onGitHub(t)
	tag := commit('a')
	g.onBranch("main", tag, "behind")
	missing[ownImage+":"+tag] = true
	err := g.try(dev, "deploy.request", call(project, tag))
	if err == nil || !strings.Contains(err.Error(), ownImage+":"+tag) || !strings.Contains(err.Error(), "Nothing was deployed") {
		t.Fatalf("missing image: %v", err)
	}
	if n := g.deploysCount(t); n != 0 {
		t.Fatalf("%d deployments were made", n)
	}
	delete(missing, ownImage+":"+tag)
	g.must(t, dev, "deploy.request", call(project, tag))
	b, _ := json.Marshal(asked)
	if len(asked) != 2 {
		t.Fatalf("the registry was asked about %s", b)
	}
}

func TestAppDeploy_ADigestThatIsNotTheRunsRefusesTheCall(t *testing.T) {
	other := "sha256:" + strings.Repeat("2", 64)
	g := setupGit(t, func(d *deploys.EngineDeps) {
		d.ImageDigest = func(context.Context, uuid.UUID, string) (string, bool, error) { return other, true, nil }
	})
	project := g.onGitHub(t)
	tag := commit('a')
	g.onBranch("main", tag, "behind")
	// The registry's tag is not what the run built: something else pushed it.
	err := g.try(dev, "deploy.request", call(project, tag))
	if err == nil || !strings.Contains(err.Error(), "not the image this run built") {
		t.Fatalf("digest mismatch: %v", err)
	}
	if n := g.deploysCount(t); n != 0 {
		t.Fatalf("%d deployments were made", n)
	}
}

func TestAppDeploy_EveryBuiltPartNeedsItsDigest(t *testing.T) {
	g := setupGit(t)
	project := g.onGitHub(t)
	tag := commit('a')
	g.onBranch("main", tag, "behind")
	for name, digests := range map[string]map[string]string{
		"none":       {},
		"not a hash": {"web": "latest"},
		"unknown":    {"web": goodDigest, "worker": goodDigest},
	} {
		err := g.try(dev, "deploy.request", map[string]any{"projectId": project, "tag": tag, "digests": digests})
		if err == nil || !strings.Contains(err.Error(), "Nothing was deployed") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if n := g.deploysCount(t); n != 0 {
		t.Fatalf("%d deployments were made", n)
	}
}

func TestAppDeploy_TheBranchHeadIsAskedForByNameWithASlash(t *testing.T) {
	g := setupGit(t)
	project := g.onGitHub(t)
	if _, err := g.pool.Exec(context.Background(), `update environments set git_branch = 'release/x' where id = $1`, g.env); err != nil {
		t.Fatal(err)
	}
	tag := commit('a')
	g.onBranch("release/x", tag, "behind")
	out := g.must(t, dev, "deploy.request", call(project, tag))
	g.wait(t, out["deploymentId"].(uuid.UUID))
}

func TestAppDeploy_APartFromAnotherRepositoryRefusesTheCall(t *testing.T) {
	g := setupGit(t)
	project := g.onGitHub(t)
	tag := commit('a')
	g.onBranch("main", tag, "behind")
	if _, err := g.pool.Exec(context.Background(), `update projects set build_repo_id = 8 where id = $1`, project); err != nil {
		t.Fatal(err)
	}
	err := g.try(dev, "deploy.request", call(project, tag))
	if err == nil || !strings.Contains(err.Error(), "set up to build on GitHub from") {
		t.Fatalf("a part from another repository: %v", err)
	}
	if n := g.deploysCount(t); n != 0 {
		t.Fatalf("%d deployments were made", n)
	}
}
