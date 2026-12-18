// Tests for the first deploy of an app built on GitHub (#1906): a part GitHub
// has never built has no image anywhere, so it is not checked as one. The
// check says the first deploy comes from GitHub, under the part's own name.
package deploys_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

// neverBuilt makes svc a part of the fixture's app, built on GitHub, that no
// build has produced yet: its image has no tag.
func (g *gitFixture) neverBuilt(t *testing.T, svc uuid.UUID, name string) {
	t.Helper()
	g.fromGit(t, svc, nil)
	if _, err := g.pool.Exec(context.Background(), `update services set image = $2, tag = '', source = jsonb_set(source, '{active}', '"registry"') where id = $1`, svc, "ghcr.io/harbourpine/booking/"+name); err != nil {
		t.Fatal(err)
	}
}

// onGitHubApp marks the fixture's app as built on GitHub, on branch main.
func (g *gitFixture) onGitHubApp(t *testing.T) {
	t.Helper()
	for _, q := range []string{
		`update projects set build_where = 'github', build_repo_id = 7, production_env_id = $1 where id = (select project_id from environments where id = $1)`,
		`update environments set git_branch = 'main' where id = $1`,
	} {
		if _, err := g.pool.Exec(context.Background(), q, g.env); err != nil {
			t.Fatal(err)
		}
	}
}

// registryProbe is a check that fails the way the registry's did for an empty
// tag, and counts the parts it was asked about.
func registryProbe(asked *[]string) deploys.Check {
	return func(_ context.Context, _ db.Querier, p deploys.Plan) []deploys.Problem {
		*asked = append(*asked, p.Service.Name)
		return []deploys.Problem{{What: "\"" + p.Snapshot.Image + ":" + p.Snapshot.Tag + "\" is not an image name."}}
	}
}

func TestCheck_PartBuiltOnGitHubAndNeverBuiltIsNotCheckedAsAnImage(t *testing.T) {
	var asked []string
	g := setupGit(t, func(d *deploys.EngineDeps) { d.Checks = []deploys.Check{registryProbe(&asked)} })
	g.onGitHubApp(t)
	worker := g.service(t, g.env, "worker")
	g.neverBuilt(t, g.web, "web")
	g.neverBuilt(t, worker, "worker")
	g.group(t, nil, g.web, worker)

	probs, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, Actor: dev, ServiceID: &g.web, IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 0 {
		t.Fatalf("the registry check was asked about %v: a part GitHub never built is in no registry", asked)
	}
	if len(probs) != 2 {
		t.Fatalf("problems %+v, want one for each part", probs)
	}
	parts := map[string]bool{}
	for _, p := range probs {
		parts[p.Part] = true
		if p.Warning {
			t.Errorf("%s: the first deploy from the button is not a warning: %+v", p.Part, p)
		}
		all := p.What + " " + p.Matters + " " + p.ToDo
		for _, want := range []string{"GitHub", "Push to main", "Stackstead workflow"} {
			if !strings.Contains(all, want) {
				t.Errorf("%s: %q does not say %q", p.Part, all, want)
			}
		}
		if strings.Contains(all, "is not an image name") {
			t.Errorf("%s: %q", p.Part, all)
		}
		if !strings.Contains(p.What, p.Part) {
			t.Errorf("a card is about its own part: part %q, what %q", p.Part, p.What)
		}
	}
	if !parts["web"] || !parts["worker"] {
		t.Fatalf("each part has its own card, got %v", parts)
	}
}

// A part that GitHub has built and deployed before is a normal registry part.
func TestCheck_PartBuiltOnGitHubBefore_IsCheckedAsAnImage(t *testing.T) {
	var asked []string
	g := setupGit(t, func(d *deploys.EngineDeps) { d.Checks = []deploys.Check{registryProbe(&asked)} })
	g.onGitHubApp(t)
	g.neverBuilt(t, g.web, "web")
	g.runs(t, "ghcr.io/harbourpine/booking/web", "sha")
	probs, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, Actor: dev, ServiceID: &g.web, IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || len(probs) != 1 || probs[0].Part != "web" {
		t.Fatalf("asked %v, problems %+v: a part that already runs is checked in its registry", asked, probs)
	}
}

// An app that builds on the server is not told to push to GitHub.
func TestCheck_PartOfAnAppThatBuildsOnTheServerIsNotToldToPushToGitHub(t *testing.T) {
	var asked []string
	g := setupGit(t, func(d *deploys.EngineDeps) { d.Checks = []deploys.Check{registryProbe(&asked)} })
	g.neverBuilt(t, g.web, "web")
	probs, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, Actor: dev, ServiceID: &g.web, IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range probs {
		if strings.Contains(p.ToDo, "workflow") {
			t.Fatalf("%+v", p)
		}
	}
}

// A part that already runs, built on the server, and is then switched to
// Build on GitHub waits for GitHub's first run like a new one (#1913).
func TestCheck_LivePartSwitchedToGitHubIsNotCheckedAsAnImageUntilGitHubBuildsIt(t *testing.T) {
	var asked []string
	g := setupGit(t, func(d *deploys.EngineDeps) { d.Checks = []deploys.Check{registryProbe(&asked)} })
	g.onGitHubApp(t)
	g.neverBuilt(t, g.web, "web")
	// It ran from a server build, then its app moved to GitHub.
	if _, err := g.pool.Exec(context.Background(), `update services set live_image = 'stackstead/booking-web', live_tag = 'abc123', live_settings = settings where id = $1`, g.web); err != nil {
		t.Fatal(err)
	}
	probs, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, Actor: dev, ServiceID: &g.web, IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 0 {
		t.Fatalf("the registry check was asked about %v: GitHub has not built it yet", asked)
	}
	if len(probs) != 1 || probs[0].Part != "web" || !strings.Contains(probs[0].ToDo, "Push to main") || strings.Contains(probs[0].What+probs[0].ToDo, "is not an image name") {
		t.Fatalf("problems %+v, want the first-deploy-from-GitHub card", probs)
	}
}

// A live app's card says it keeps running (#1913).
func TestCheck_LiveAppWaitingForGitHubSaysItKeepsRunning(t *testing.T) {
	g := setupGit(t, func(d *deploys.EngineDeps) { d.Checks = []deploys.Check{registryProbe(new([]string))} })
	g.onGitHubApp(t)
	g.neverBuilt(t, g.web, "web")
	if _, err := g.pool.Exec(context.Background(), `update services set live_image = 'stackstead/booking-web', live_tag = 'abc', live_settings = settings where id = $1`, g.web); err != nil {
		t.Fatal(err)
	}
	probs, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, Actor: dev, ServiceID: &g.web, IncludeStaged: true})
	if err != nil || len(probs) != 1 {
		t.Fatalf("%+v, %v", probs, err)
	}
	all := probs[0].What + " " + probs[0].Matters + " " + probs[0].ToDo
	if !strings.Contains(all, "keeps running as it is") || strings.Contains(all, "there is no image to start until") {
		t.Fatalf("%q", all)
	}
}

// Rolled back to a server build after GitHub had deployed it: it is a
// registry part, so its image is checked (#1913 review).
func TestCheck_PartRolledBackToAServerBuildAfterGitHubBuiltItIsCheckedAsAnImage(t *testing.T) {
	var asked []string
	g := setupGit(t, func(d *deploys.EngineDeps) { d.Checks = []deploys.Check{registryProbe(&asked)} })
	g.onGitHubApp(t)
	g.neverBuilt(t, g.web, "web")
	snap, _ := json.Marshal(map[string]any{g.web.String(): map[string]any{"image": "ghcr.io/harbourpine/booking/web", "tag": "sha1", "settings": map[string]any{"port": 3000}}})
	if _, err := g.pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, source, snapshot, created_at, finished_at)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'ci', 'succeeded', 'registry', $5, now() - interval '1 hour', now() - interval '1 hour')`,
		uuid.Must(uuid.NewV7()), g.ws, g.env, g.web, snap); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(context.Background(), `update services set live_image = 'stackstead/booking-web', live_tag = 'abc', live_settings = settings where id = $1`, g.web); err != nil {
		t.Fatal(err)
	}
	if _, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, Actor: dev, ServiceID: &g.web, IncludeStaged: true}); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 {
		t.Fatalf("asked %v: GitHub built it before, so its image is checked", asked)
	}
}

// A live image from a registry that is not the GitHub one (set_source, a
// promote) is not "GitHub has not built it" (#1913 review).
func TestCheck_PartLiveOnAnotherRegistryImageIsCheckedAsAnImage(t *testing.T) {
	var asked []string
	g := setupGit(t, func(d *deploys.EngineDeps) { d.Checks = []deploys.Check{registryProbe(&asked)} })
	g.onGitHubApp(t)
	g.neverBuilt(t, g.web, "web")
	g.runs(t, "docker.io/library/other", "1")
	if _, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, Actor: dev, ServiceID: &g.web, IncludeStaged: true}); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 {
		t.Fatalf("asked %v", asked)
	}
}

// GitHub built the part and its first deploy failed (#1915): the image is in
// the registry, so the card says the deploy failed, not that GitHub has not
// built it, and points at trying that deploy again.
func TestCheck_PartWhoseFirstGitHubDeployFailedIsNotToldGitHubHasNotBuiltIt(t *testing.T) {
	g := setupGit(t, func(d *deploys.EngineDeps) { d.Checks = []deploys.Check{registryProbe(new([]string))} })
	g.onGitHubApp(t)
	g.neverBuilt(t, g.web, "web")
	snap, _ := json.Marshal(map[string]any{g.web.String(): map[string]any{"image": "ghcr.io/harbourpine/booking/web", "tag": "sha1", "settings": map[string]any{"port": 3000}}})
	if _, err := g.pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, source, snapshot, created_at, finished_at)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'ci', 'failed', 'registry', $5, now() - interval '1 hour', now() - interval '1 hour')`,
		uuid.Must(uuid.NewV7()), g.ws, g.env, g.web, snap); err != nil {
		t.Fatal(err)
	}
	probs, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, Actor: dev, ServiceID: &g.web, IncludeStaged: true})
	if err != nil || len(probs) != 1 {
		t.Fatalf("%+v, %v", probs, err)
	}
	p := probs[0]
	if p.Code != deploys.CodeFirstOnGitHub || strings.Contains(p.What, "has not built") ||
		!strings.Contains(p.What, "first deploy failed") || !strings.Contains(p.ToDo, "Try this deploy again") ||
		!strings.Contains(p.ToDo, "a retry uses the settings of the attempt that failed") {
		t.Fatalf("problem %+v: GitHub built web and its first deploy failed", p)
	}
}
