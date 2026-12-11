// Tests for "where it builds" (#1800): an app's choice between its own
// server and GitHub, the parts it moves with it, and what it refuses.
package apps_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// gitSource is the JSON of a part built from acme/shop; extra is merged in.
func gitSource(t *testing.T, repoID int64, extra map[string]any) []byte {
	t.Helper()
	g := map[string]any{"installationId": 7, "repoId": repoID, "fullName": "Acme/shop", "dockerfile": "Dockerfile", "context": "."}
	for k, v := range extra {
		g[k] = v
	}
	b, _ := json.Marshal(map[string]any{"active": "git", "git": g})
	return b
}

// buildWorld is newOWorld with web and worker built from Git (worker is a
// target of one Dockerfile) and a redis that is a ready-made image.
func buildWorld(t *testing.T) *oworld { return buildWorldWith(t, apps.BuildDeps{}) }

// buildWorldWith is buildWorld with the actions of Build on GitHub made
// with deps.
func buildWorldWith(t *testing.T, deps apps.BuildDeps) *oworld {
	t.Helper()
	w := newOWorld(t)
	ctx := context.Background()
	cache := uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`update projects set production_env_id = $2, slug = 'telema' where id = $1`, []any{w.project, w.env}},
		{`update environments set git_branch = 'main' where id = $1`, []any{w.env}},
		{`update services set image = 'stackstead/web', tag = 'latest', source = $2 where id = $1`, []any{w.web, gitSource(t, 11, map[string]any{"dockerfile": "apps/web/Dockerfile", "buildArgs": map[string]string{"SITE": "https://x.example.com"}})}},
		{`update services set image = 'stackstead/worker', tag = 'latest', source = $2 where id = $1`, []any{w.worker, gitSource(t, 11, map[string]any{"target": "light"})}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'app', 'cache', 'redis', '7', '{}')`, []any{cache, w.ws, w.env}},
	} {
		if _, err := w.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	apps.RegisterBuildActions(w.reg, deps)
	services.RegisterSourceActions(w.reg, nil)
	return w
}

func (w *oworld) source(t *testing.T, id uuid.UUID) (active, image, tag string) {
	t.Helper()
	if err := w.pool.QueryRow(context.Background(), `select source->>'active', image, tag from services where id = $1`, id).Scan(&active, &image, &tag); err != nil {
		t.Fatal(err)
	}
	return
}

func (w *oworld) buildWhere(t *testing.T) string {
	t.Helper()
	var where string
	if err := w.pool.QueryRow(context.Background(), `select build_where from projects where id = $1`, w.project).Scan(&where); err != nil {
		t.Fatal(err)
	}
	return where
}

func TestAppBuildsOnItsServerByDefault(t *testing.T) {
	w := buildWorld(t)
	if got := w.buildWhere(t); got != "server" {
		t.Fatalf("an existing app builds %q, want server", got)
	}
}

func TestSwitchingToGitHubMovesTheBuiltPartsToTheirImages(t *testing.T) {
	w := buildWorld(t)
	out := w.do(t, dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	if out["where"] != "github" {
		t.Fatalf("out = %v", out)
	}
	if got := w.buildWhere(t); got != "github" {
		t.Fatalf("where = %q", got)
	}
	// Each built part pulls its own image now; the git source is kept.
	for id, want := range map[uuid.UUID]string{w.web: "ghcr.io/acme/telema/web", w.worker: "ghcr.io/acme/telema/worker"} {
		active, image, _ := w.source(t, id)
		if active != "registry" || image != want {
			t.Fatalf("part = %s %s, want registry %s", active, image, want)
		}
	}
	// The ready-made image is left alone, and so is its source.
	var cache uuid.UUID
	_ = w.pool.QueryRow(context.Background(), `select id from services where name = 'cache'`).Scan(&cache)
	if active, image, tag := w.source(t, cache); active != "registry" || image != "redis" || tag != "7" {
		t.Fatalf("cache = %s %s:%s", active, image, tag)
	}
	var kept string
	_ = w.pool.QueryRow(context.Background(), `select source->'git'->>'target' from services where id = $1`, w.worker).Scan(&kept)
	if kept != "light" {
		t.Fatalf("the worker's git source was lost: %q", kept)
	}
	var said string
	_ = w.pool.QueryRow(context.Background(), `select summary from activity where summary like '%to build on GitHub%'`).Scan(&said)
	if !strings.Contains(said, "web") || !strings.Contains(said, "worker") {
		t.Fatalf("Activity = %q", said)
	}
}

func TestSwitchingBackBuildsOnTheServerAgain(t *testing.T) {
	w := buildWorld(t)
	w.do(t, dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	w.do(t, dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "server"})
	if got := w.buildWhere(t); got != "server" {
		t.Fatalf("where = %q", got)
	}
	for _, id := range []uuid.UUID{w.web, w.worker} {
		if active, _, _ := w.source(t, id); active != "git" {
			t.Fatalf("part = %s, want git again", active)
		}
	}
	if _, err := w.try(dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "server"}); err == nil {
		t.Fatal("switching to where it already builds was not refused")
	}
}

func TestSwitchingToGitHubRefusesWhatTheWorkflowCannotBuild(t *testing.T) {
	for name, c := range map[string]struct {
		sql, want string
	}{
		"two repositories":   {`update services set source = jsonb_set(source, '{git,repoId}', '99') where name = 'worker'`, "more than one repository"},
		"railpack":           {`update services set source = jsonb_set(source, '{git,builder}', '"railpack"') where name = 'web'`, "Railpack"},
		"a secret build arg": {`update services set source = jsonb_set(source, '{git,secretBuildArgs}', '["NPM_TOKEN"]') where name = 'web'`, "NPM_TOKEN"},
		"nothing built":      {`update services set source = '{"active":"registry"}' where name in ('web', 'worker')`, "builds nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			w := buildWorld(t)
			if _, err := w.pool.Exec(context.Background(), c.sql); err != nil {
				t.Fatal(err)
			}
			_, err := w.try(dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
			var inv *actions.InvalidError
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v (%T), want a refusal saying %q", err, err, c.want)
			}
			_ = inv
			if got := w.buildWhere(t); got != "server" {
				t.Fatalf("a refused switch changed the app to %q", got)
			}
		})
	}
}

func TestSwitchingNeedsADeveloperAndANamedPlace(t *testing.T) {
	w := buildWorld(t)
	viewer := actions.Actor{Kind: actions.ActorPerson, Label: "v@example.com", Role: tenancy.RoleViewer}
	if _, err := w.try(viewer, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"}); err == nil {
		t.Fatal("a viewer switched where an app builds")
	}
	if _, err := w.try(dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "the-moon"}); err == nil {
		t.Fatal("an unknown place was accepted")
	}
	if _, err := w.try(dev, "app.set_build_where", map[string]any{"projectId": uuid.New(), "where": "github"}); err == nil {
		t.Fatal("an app that does not exist was switched")
	}
}

// While an app builds on GitHub, one part cannot be put back on the
// server's builds by itself: the push would build it twice over.
func TestOnePartCannotBuildOnTheServerWhileTheAppBuildsOnGitHub(t *testing.T) {
	w := buildWorld(t)
	w.do(t, dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	_, err := w.try(dev, "service.switch_source", map[string]any{"serviceId": w.web, "to": "git"})
	if err == nil || !strings.Contains(err.Error(), "builds on GitHub") {
		t.Fatalf("switch to git = %v, want a refusal that says the app builds on GitHub", err)
	}
	if active, _, _ := w.source(t, w.web); active != "registry" {
		t.Fatalf("web = %s", active)
	}
}

// An app whose production mark was never stored still has a production
// environment (the one named production), and the same guard holds there.
func TestGuardFindsTheProductionEnvironmentWithoutAStoredMark(t *testing.T) {
	w := buildWorld(t)
	w.do(t, dev, "app.set_build_where", map[string]any{"projectId": w.project, "where": "github"})
	for _, q := range []string{
		`update environments set name = 'production' where id = $1`,
		`update projects set production_env_id = null where id = (select project_id from environments where id = $1)`,
	} {
		if _, err := w.pool.Exec(context.Background(), q, w.env); err != nil {
			t.Fatal(err)
		}
	}
	_, err := w.try(dev, "service.switch_source", map[string]any{"serviceId": w.web, "to": "git"})
	if err == nil || !strings.Contains(err.Error(), "builds on GitHub") {
		t.Fatalf("switch to git = %v, want a refusal that says the app builds on GitHub", err)
	}
}
