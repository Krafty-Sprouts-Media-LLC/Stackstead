// Tests for what an app built on GitHub checks before a deploy call changes
// anything (#1800): the commit is on the app's deploy branch, it is not older
// than the one running, and every built part's image is in the registry.
// A refusal creates no deployment.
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

// onGitHub makes the fixture's app build on GitHub: web runs its own image.
func (g *gitFixture) onGitHub(t *testing.T) (project uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if err := g.pool.QueryRow(ctx, `select project_id from environments where id = $1`, g.env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`update projects set build_where = 'github', production_env_id = $1 where id = (select project_id from environments where id = $1)`,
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
	call := func() error { return g.try(dev, "deploy.request", map[string]any{"projectId": project, "tag": tag}) }

	// A branch that does not hold the commit (a fork's, a feature branch's):
	// compared with main, the commit is ahead of it or has diverged.
	for _, status := range []string{"ahead", "diverged"} {
		g.gh.set(func() { g.gh.compareBy["main..."+tag] = status })
		err := call()
		if err == nil || !strings.Contains(err.Error(), "not on the branch main") {
			t.Fatalf("status %s: %v, want a refusal that names the branch", status, err)
		}
	}
	// A commit GitHub does not know.
	g.gh.set(func() { delete(g.gh.compareBy, "main..."+tag) })
	if err := call(); err == nil || !strings.Contains(err.Error(), "not on the branch main") {
		t.Fatalf("unknown commit: %v", err)
	}
	// A tag that is not a commit id is not a build of the workflow.
	if err := g.try(dev, "deploy.request", map[string]any{"projectId": project, "tag": "v2"}); err == nil || !strings.Contains(err.Error(), "commit") {
		t.Fatalf("tag v2: %v", err)
	}
	if n := g.deploysCount(t); n != 0 {
		t.Fatalf("%d deployments were made by refused calls", n)
	}
	// On the branch (behind it, or at its head): deployed.
	for _, status := range []string{"behind", "identical"} {
		g.gh.set(func() { g.gh.compareBy["main..."+tag] = status })
		out := g.must(t, dev, "deploy.request", map[string]any{"projectId": project, "tag": tag})
		g.wait(t, out["deploymentId"].(uuid.UUID))
	}
}

func TestAppDeploy_AnOlderCommitThanTheRunningOneIsRefused(t *testing.T) {
	g := setupGit(t)
	project := g.onGitHub(t)
	older, running := commit('a'), commit('c')
	g.runs(t, ownImage, running)
	g.gh.set(func() {
		g.gh.compareBy["main..."+older] = "behind"
		g.gh.compareBy[running+"..."+older] = "behind" // the new commit is behind the live one
	})
	err := g.try(dev, "deploy.request", map[string]any{"projectId": project, "tag": older})
	if err == nil || !strings.Contains(err.Error(), "older") || !strings.Contains(err.Error(), "ccccccc") {
		t.Fatalf("older commit: %v, want a refusal that says it is older than the running one", err)
	}
	if n := g.deploysCount(t); n != 0 {
		t.Fatalf("%d deployments were made", n)
	}
	// A newer commit, and the running one again, go ahead.
	for _, status := range []string{"ahead", "identical"} {
		g.gh.set(func() { g.gh.compareBy[running+"..."+older] = status })
		out := g.must(t, dev, "deploy.request", map[string]any{"projectId": project, "tag": older})
		g.wait(t, out["deploymentId"].(uuid.UUID))
	}
}

func TestAppDeploy_AMissingImageRefusesTheWholeCall(t *testing.T) {
	var asked []string
	missing := map[string]bool{}
	g := setupGit(t, func(d *deploys.EngineDeps) {
		d.ImageExists = func(_ context.Context, _ uuid.UUID, image string) (bool, error) {
			asked = append(asked, image)
			return !missing[image], nil
		}
	})
	project := g.onGitHub(t)
	tag := commit('a')
	g.gh.set(func() { g.gh.compareBy["main..."+tag] = "behind" })
	missing[ownImage+":"+tag] = true
	err := g.try(dev, "deploy.request", map[string]any{"projectId": project, "tag": tag})
	if err == nil || !strings.Contains(err.Error(), ownImage+":"+tag) || !strings.Contains(err.Error(), "Nothing was deployed") {
		t.Fatalf("missing image: %v", err)
	}
	if n := g.deploysCount(t); n != 0 {
		t.Fatalf("%d deployments were made", n)
	}
	delete(missing, ownImage+":"+tag)
	g.must(t, dev, "deploy.request", map[string]any{"projectId": project, "tag": tag})
	b, _ := json.Marshal(asked)
	if len(asked) != 2 {
		t.Fatalf("the registry was asked about %s", b)
	}
}
