// Tests for setting Build on GitHub up (#1800): the workflow goes to the
// repository through the GitHub App as a pull request. No token and no secret
// is made: the workflow signs in with GitHub's own token for its run. The
// repository is remembered for that sign-in; a missing permission or a
// refusal changes nothing.
package apps_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

// fakePublisher is GitHub as the action sees it.
type fakePublisher struct {
	missing   string
	err       error
	unchanged bool
	calls     []publishCall
}

type publishCall struct {
	installation int64
	repo         string
	in           github.WorkflowPull
}

func (f *fakePublisher) Missing(context.Context, int64) (string, error) { return f.missing, nil }

func (f *fakePublisher) PublishWorkflow(_ context.Context, installation int64, repo string, in github.WorkflowPull) (github.WorkflowPullResult, error) {
	f.calls = append(f.calls, publishCall{installation, repo, in})
	if f.err != nil {
		return github.WorkflowPullResult{}, f.err
	}
	if f.unchanged {
		return github.WorkflowPullResult{Unchanged: true}, nil
	}
	return github.WorkflowPullResult{URL: "https://github.com/Acme/shop/pull/12", Number: 12}, nil
}

// setupWorld is buildWorld on GitHub, with a person.
func setupWorld(t *testing.T, pub *fakePublisher) (*oworld, actions.Actor) {
	t.Helper()
	w := buildWorldWith(t, apps.BuildDeps{ControlURL: func() string { return "https://panel.example.com" }, GitHub: pub})
	user := uuid.New()
	if _, err := w.pool.Exec(context.Background(), `insert into users (id, email, password_hash) values ($1, 'dev@example.com', 'x')`, user); err != nil {
		t.Fatal(err)
	}
	person := dev
	person.UserID = user
	w.do(t, person, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	return w, person
}

func (w *oworld) repo(t *testing.T) (id *int64, pr string) {
	t.Helper()
	if err := w.pool.QueryRow(context.Background(), `select build_repo_id, coalesce(build_pr_url, '') from projects where id = $1`, w.project).Scan(&id, &pr); err != nil {
		t.Fatal(err)
	}
	return
}

func TestSetUpOpensThePullRequestAndKeepsNoSecret(t *testing.T) {
	pub := &fakePublisher{}
	w, person := setupWorld(t, pub)
	out := w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	if len(pub.calls) != 1 {
		t.Fatalf("GitHub was called %d times", len(pub.calls))
	}
	c := pub.calls[0]
	if c.installation != 7 || c.repo != "Acme/shop" || c.in.Base != "main" || c.in.Path != ".github/workflows/stackstead-telema.yml" || c.in.Head != "stackstead/build-on-github-telema" {
		t.Fatalf("call = %+v", c)
	}
	for _, want := range []string{"ghcr.io/acme/telema/web", "ghcr.io/acme/telema/worker", `target: "light"`, `file: "apps/web/Dockerfile"`,
		`SITE=https://x.example.com`, "https://panel.example.com/api/v1/deploy", "id-token: write"} {
		if !strings.Contains(c.in.Content, want) {
			t.Errorf("the workflow lacks %q:\n%s", want, c.in.Content)
		}
	}
	if strings.Contains(c.in.Content, "redis") || strings.Contains(c.in.Content, `part: "cache"`) {
		t.Error("the ready-made part is in the workflow")
	}
	if out["pullRequestUrl"] != "https://github.com/Acme/shop/pull/12" || out["pullRequestNumber"] != 12 || out["branch"] != "stackstead/build-on-github-telema" {
		t.Fatalf("out = %v", out)
	}
	if _, has := out["secretName"]; has {
		t.Fatalf("out = %v: there is no secret any more", out)
	}
	// No token is made for the repository's secrets.
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from api_tokens`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d API tokens were made", n)
	}
	// The repository is remembered: the workflow's sign-in names it.
	id, pr := w.repo(t)
	if id == nil || *id != 11 || pr != "https://github.com/Acme/shop/pull/12" {
		t.Fatalf("project keeps repository %v and pull %q", id, pr)
	}
	if c.in.Body == "" || strings.Contains(c.in.Body+c.in.Title, "—") {
		t.Fatalf("pull request text = %q / %q", c.in.Title, c.in.Body)
	}
}

func TestSettingUpAgainKeepsThePullRequestLink(t *testing.T) {
	pub := &fakePublisher{}
	w, person := setupWorld(t, pub)
	w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	pub.unchanged = true // the workflow is on the base branch now: no pull request
	w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	if id, pr := w.repo(t); id == nil || pr != "https://github.com/Acme/shop/pull/12" {
		t.Fatalf("repository %v, pull %q: the earlier link was lost", id, pr)
	}
}

func TestSetUpChangesNothingWhenGitHubRefuses(t *testing.T) {
	pub := &fakePublisher{err: errors.New("could not make the branch stackstead/build-on-github-telema: GitHub answered 403")}
	w, person := setupWorld(t, pub)
	if _, err := w.try(person, "app.build_github_setup", map[string]any{"projectId": w.project}); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v", err)
	}
	if id, pr := w.repo(t); id != nil || pr != "" {
		t.Fatalf("a refused set-up left repository %v, pull %q", id, pr)
	}
}

func TestSetUpSaysWhichPermissionTheAppLacksBeforeAnythingElse(t *testing.T) {
	pub := &fakePublisher{missing: "workflows: write"}
	w, person := setupWorld(t, pub)
	_, err := w.try(person, "app.build_github_setup", map[string]any{"projectId": w.project})
	if err == nil || !strings.Contains(err.Error(), "workflows: write") || !strings.Contains(err.Error(), "accept") {
		t.Fatalf("err = %v, want the missing permissions and that the installation must accept them", err)
	}
	if len(pub.calls) != 0 {
		t.Fatal("GitHub was written to though the app lacks permissions")
	}
}

func TestSetUpNeedsTheAppOnGitHub(t *testing.T) {
	pub := &fakePublisher{}
	w, person := setupWorld(t, pub)
	w.do(t, person, "app.set_build_where", map[string]any{"projectId": w.project, "where": "server"})
	if _, err := w.try(person, "app.build_github_setup", map[string]any{"projectId": w.project}); err == nil || !strings.Contains(err.Error(), "builds on its server") {
		t.Fatalf("set-up of an app that builds on its server = %v", err)
	}
	if len(pub.calls) != 0 {
		t.Fatal("GitHub was written to")
	}
}

func TestSetUpWhenTheBranchHasTheWorkflowAlreadyOpensNoPullRequest(t *testing.T) {
	pub := &fakePublisher{unchanged: true}
	w, person := setupWorld(t, pub)
	out := w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	if out["unchanged"] != true || out["pullRequestUrl"] != "" {
		t.Fatalf("out = %v", out)
	}
	if id, _ := w.repo(t); id == nil {
		t.Fatal("the repository was not remembered: the workflow on the branch signs in as it")
	}
}

func TestWorkflowTextCanBeShownBeforeItIsAdded(t *testing.T) {
	w := buildWorld(t)
	wf, err := apps.RenderWorkflow(context.Background(), w.pool, dev, w.ws, w.project, "https://panel.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if wf.Path != ".github/workflows/stackstead-telema.yml" || wf.Branch != "main" || wf.Repo != "Acme/shop" || len(wf.Parts) != 2 || !strings.Contains(wf.Content, "ghcr.io/acme/telema/worker") {
		t.Fatalf("workflow = %+v", wf)
	}
	if _, err := apps.RenderWorkflow(context.Background(), w.pool, dev, w.ws, uuid.New(), "https://panel.example.com"); err == nil {
		t.Fatal("a workflow for an app that does not exist")
	}
}

// Going back to the server forgets the repository and the pull request (the
// workflow in the repository can no longer deploy: Stackstead answers its
// sign-in only while the app builds on GitHub) and gives every part the image
// it had before the app moved to GitHub.
func TestSwitchingBackForgetsTheSetUpAndRestoresTheImages(t *testing.T) {
	pub := &fakePublisher{}
	w := buildWorldWith(t, apps.BuildDeps{ControlURL: func() string { return "https://panel.example.com" }, GitHub: pub})
	type img struct{ image, tag string }
	before := map[uuid.UUID]img{}
	for _, id := range []uuid.UUID{w.web, w.worker} {
		_, image, tag := w.source(t, id)
		before[id] = img{image, tag}
	}
	w.do(t, dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	w.do(t, dev, "app.build_github_setup", map[string]any{"projectId": w.project})
	if id, _ := w.repo(t); id == nil {
		t.Fatal("not set up")
	}
	if _, image, _ := w.source(t, w.web); image == before[w.web].image {
		t.Fatalf("web did not move to its GitHub image: %s", image)
	}
	// A second round must not take the GitHub image for the earlier one.
	w.do(t, dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "server"})
	w.do(t, dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	w.do(t, dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "server"})
	for id, want := range before {
		if _, image, tag := w.source(t, id); image != want.image || tag != want.tag {
			t.Fatalf("part %s runs %s:%s after going back, want %s:%s", id, image, tag, want.image, want.tag)
		}
	}
	if id, pr := w.repo(t); id != nil || pr != "" {
		t.Fatalf("build_repo_id = %v, pr = %q, want both cleared", id, pr)
	}
}
