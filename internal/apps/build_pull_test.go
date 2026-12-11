// Tests for setting Build on GitHub up (#1800): the workflow and a fresh
// deploy token go to the repository through the GitHub App; the token is in
// no answer, no Activity and no stored text; an earlier token is taken back;
// a missing permission or a refusal changes nothing.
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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

// fakePublisher is GitHub as the action sees it.
type fakePublisher struct {
	missing string
	err     error
	// secretSet: the repository's secret was changed before err happened.
	secretSet bool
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
		return github.WorkflowPullResult{SecretSet: f.secretSet}, f.err
	}
	if f.unchanged {
		return github.WorkflowPullResult{Unchanged: true}, nil
	}
	return github.WorkflowPullResult{URL: "https://github.com/Acme/shop/pull/12", Number: 12}, nil
}

// setupWorld is buildWorld on GitHub with a person who can make tokens.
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

func (w *oworld) token(t *testing.T) (id *uuid.UUID, pr string) {
	t.Helper()
	if err := w.pool.QueryRow(context.Background(), `select build_token_id, coalesce(build_pr_url, '') from projects where id = $1`, w.project).Scan(&id, &pr); err != nil {
		t.Fatal(err)
	}
	return
}

func TestSetUpOpensThePullRequestWithAFreshAppToken(t *testing.T) {
	pub := &fakePublisher{}
	w, person := setupWorld(t, pub)
	out := w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	if len(pub.calls) != 1 {
		t.Fatalf("GitHub was called %d times", len(pub.calls))
	}
	c := pub.calls[0]
	if c.installation != 7 || c.repo != "Acme/shop" || c.in.Base != "main" || c.in.Path != ".github/workflows/stackstead-telema.yml" || c.in.SecretName != "STACKSTEAD_TOKEN_TELEMA" || c.in.Head != "stackstead/build-on-github-telema" {
		t.Fatalf("call = %+v", c)
	}
	for _, want := range []string{"ghcr.io/acme/telema/web", "ghcr.io/acme/telema/worker", `target: "light"`, `file: "apps/web/Dockerfile"`,
		`SITE=https://x.example.com`, "https://panel.example.com/api/v1/deploy", "STACKSTEAD_TOKEN_TELEMA"} {
		if !strings.Contains(c.in.Content, want) {
			t.Errorf("the workflow lacks %q:\n%s", want, c.in.Content)
		}
	}
	if strings.Contains(c.in.Content, "redis") || strings.Contains(c.in.Content, `part: "cache"`) {
		t.Error("the ready-made part is in the workflow")
	}
	// The secret is a deploy token for the app, and it works.
	tok, err := tokens.Lookup(context.Background(), w.pool, c.in.Secret)
	if err != nil || tok.Scope != tokens.ScopeDeploy || tok.TargetID == nil || *tok.TargetID != w.project || tok.WorkspaceID != w.ws {
		t.Fatalf("the secret is %+v, %v: want a deploy token for the app", tok, err)
	}
	if out["pullRequestUrl"] != "https://github.com/Acme/shop/pull/12" || out["pullRequestNumber"] != 12 || out["secretName"] != "STACKSTEAD_TOKEN_TELEMA" {
		t.Fatalf("out = %v", out)
	}
	// The token is nowhere else: not in the answer, Activity or the app.
	if strings.Contains(strings.Join(mapStrings(out), " "), c.in.Secret) {
		t.Fatal("the token is in the action's answer")
	}
	var said string
	_ = w.pool.QueryRow(context.Background(), `select string_agg(summary, ' ') from activity`).Scan(&said)
	if strings.Contains(said, c.in.Secret) || !strings.Contains(said, "pull request") {
		t.Fatalf("Activity = %q", said)
	}
	id, pr := w.token(t)
	if id == nil || *id != tok.ID || pr != "https://github.com/Acme/shop/pull/12" {
		t.Fatalf("project keeps token %v and pull %q", id, pr)
	}
	if c.in.Body == "" || strings.Contains(c.in.Body, c.in.Secret) || strings.Contains(c.in.Body+c.in.Title, "—") {
		t.Fatalf("pull request text = %q / %q", c.in.Title, c.in.Body)
	}
}

func mapStrings(m map[string]any) []string {
	var out []string
	for _, v := range m {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func TestSettingUpAgainReplacesTheTokenAndTakesTheOldOneBack(t *testing.T) {
	pub := &fakePublisher{}
	w, person := setupWorld(t, pub)
	w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	first, second := pub.calls[0].in.Secret, pub.calls[1].in.Secret
	if first == second {
		t.Fatal("the same token was made twice")
	}
	if _, err := tokens.Lookup(context.Background(), w.pool, first); err == nil {
		t.Fatal("the earlier token still works")
	}
	if _, err := tokens.Lookup(context.Background(), w.pool, second); err != nil {
		t.Fatalf("the new token does not work: %v", err)
	}
}

func TestSetUpChangesNothingWhenGitHubRefuses(t *testing.T) {
	pub := &fakePublisher{err: errors.New("could not set the repository's secret STACKSTEAD_TOKEN: GitHub answered 403")}
	w, person := setupWorld(t, pub)
	if _, err := w.try(person, "app.build_github_setup", map[string]any{"projectId": w.project}); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v", err)
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from api_tokens`).Scan(&n)
	if id, pr := w.token(t); n != 0 || id != nil || pr != "" {
		t.Fatalf("a refused set-up left %d tokens, token %v, pull %q", n, id, pr)
	}
}

func TestSetUpSaysWhichPermissionTheAppLacksBeforeAnythingElse(t *testing.T) {
	pub := &fakePublisher{missing: "secrets: write and workflows: write"}
	w, person := setupWorld(t, pub)
	_, err := w.try(person, "app.build_github_setup", map[string]any{"projectId": w.project})
	if err == nil || !strings.Contains(err.Error(), "secrets: write and workflows: write") || !strings.Contains(err.Error(), "accept") {
		t.Fatalf("err = %v, want the missing permissions and that the installation must accept them", err)
	}
	if len(pub.calls) != 0 {
		t.Fatal("GitHub was written to though the app lacks permissions")
	}
}

func TestSetUpNeedsTheAppOnGitHubAndAPerson(t *testing.T) {
	pub := &fakePublisher{}
	w, person := setupWorld(t, pub)
	w.do(t, person, "app.set_build_where", map[string]any{"projectId": w.project, "where": "server"})
	if _, err := w.try(person, "app.build_github_setup", map[string]any{"projectId": w.project}); err == nil || !strings.Contains(err.Error(), "builds on its server") {
		t.Fatalf("set-up of an app that builds on its server = %v", err)
	}
	w.do(t, person, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	// A call with no person behind it (no token can be theirs) is refused.
	if _, err := w.try(dev, "app.build_github_setup", map[string]any{"projectId": w.project}); err == nil {
		t.Fatal("set-up without a person was accepted")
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
	if id, _ := w.token(t); id == nil {
		t.Fatal("the token for the secret was not kept: the workflow on the branch needs it")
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

// Going back to the server takes the app's deploy token back (it is the key
// of a workflow that no longer deploys) and gives every part the image it
// had before the app moved to GitHub.
func TestSwitchingBackRevokesTheTokenAndRestoresTheImages(t *testing.T) {
	pub := &fakePublisher{}
	w := buildWorldWith(t, apps.BuildDeps{ControlURL: func() string { return "https://panel.example.com" }, GitHub: pub})
	user := uuid.New()
	if _, err := w.pool.Exec(context.Background(), `insert into users (id, email, password_hash) values ($1, 'dev@example.com', 'x')`, user); err != nil {
		t.Fatal(err)
	}
	person := dev
	person.UserID = user
	type img struct{ image, tag string }
	before := map[uuid.UUID]img{}
	for _, id := range []uuid.UUID{w.web, w.worker} {
		_, image, tag := w.source(t, id)
		before[id] = img{image, tag}
	}
	w.do(t, person, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	tokenID, _ := w.token(t)
	if tokenID == nil {
		t.Fatal("no token to take back")
	}
	if _, image, _ := w.source(t, w.web); image == before[w.web].image {
		t.Fatalf("web did not move to its GitHub image: %s", image)
	}
	// A second round must not take the GitHub image for the earlier one.
	w.do(t, person, "app.set_build_where", map[string]any{"projectId": w.project, "where": "server"})
	w.do(t, person, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	w.do(t, person, "app.set_build_where", map[string]any{"projectId": w.project, "where": "server"})

	for id, want := range before {
		if _, image, tag := w.source(t, id); image != want.image || tag != want.tag {
			t.Fatalf("part %s runs %s:%s after going back, want %s:%s", id, image, tag, want.image, want.tag)
		}
	}
	if id, pr := w.token(t); id != nil || pr != "" {
		t.Fatalf("build_token_id = %v, pr = %q, want both cleared", id, pr)
	}
	var revoked bool
	if err := w.pool.QueryRow(context.Background(), `select revoked_at is not null from api_tokens where id = $1`, tokenID).Scan(&revoked); err != nil || !revoked {
		t.Fatalf("the app's deploy token was not revoked (%v, %v)", revoked, err)
	}
}

// A failure after the repository's secret was changed keeps the new token
// (the secret holds it) and takes the old one back, and says that set-up must
// run again; before that, nothing changes anywhere.
func TestSetUpFailingAfterTheSecretWasSetKeepsTheTokenTheSecretHolds(t *testing.T) {
	pub := &fakePublisher{}
	w, person := setupWorld(t, pub)
	w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	first := pub.calls[0].in.Secret
	firstID, _ := w.token(t)

	pub.err, pub.secretSet = errors.New("could not commit the workflow: GitHub answered 403"), true
	out := w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project})
	msg, _ := out["setUpError"].(string)
	if !strings.Contains(msg, "secret") || !strings.Contains(msg, "set-up again") && !strings.Contains(msg, "set-up") || !strings.Contains(msg, "403") {
		t.Fatalf("out = %v, want a message that the secret changed and set-up must run again", out)
	}
	second := pub.calls[1].in.Secret
	if _, err := tokens.Lookup(context.Background(), w.pool, second); err != nil {
		t.Fatalf("the token the secret holds does not work: %v", err)
	}
	if _, err := tokens.Lookup(context.Background(), w.pool, first); err == nil {
		t.Fatal("the token the secret no longer holds still works")
	}
	if id, _ := w.token(t); id == nil || *id == *firstID {
		t.Fatalf("build_token_id = %v, want the new token", id)
	}
	// Run again: it finishes.
	pub.err, pub.secretSet = nil, false
	if out := w.do(t, person, "app.build_github_setup", map[string]any{"projectId": w.project}); out["pullRequestUrl"] == "" {
		t.Fatalf("out = %v", out)
	}
}
