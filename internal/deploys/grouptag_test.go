// Tests for which parts of a deploy group take the tag a deploy names
// (#2063): the app's own images, never a ready-made part beside them.
package deploys_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func TestDeploy_ATagLeavesTheReadyMadePartsOfItsGroup(t *testing.T) {
	const click = "clickhouse/clickhouse-server"
	for name, c := range map[string]struct {
		imageRepo, repo, jobs string
		appImage              func(string) bool
		moves                 bool // the ready-made part takes the tag too
	}{
		"the group's image repository": {imageRepo: "ghcr.io/org/web", jobs: "ghcr.io/org/jobs"},
		"the Git repository's owner":   {repo: "Org/booking", jobs: "ghcr.io/org/jobs"},
		"software Stackstead knows":    {jobs: "ghcr.io/other/jobs", appImage: func(i string) bool { return !strings.Contains(i, "clickhouse") }},
		"a repository of no part":      {repo: "someone/else", jobs: "ghcr.io/org/jobs", appImage: func(i string) bool { return i != click }},
		"nothing tells them apart":     {jobs: "ghcr.io/org/jobs", moves: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			h := newHelper()
			e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h, AppImage: c.appImage})
			if err != nil {
				t.Fatal(err)
			}
			h.eng = e
			add := func(name, image, tag string) uuid.UUID {
				return f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": name, "image": image, "tag": tag})["id"].(uuid.UUID)
			}
			jobs, clickhouse := add("jobs", c.jobs, "v1"), add("clickhouse", click, "26.8")
			g := f.group(t, nil, f.web, jobs, clickhouse)
			if _, err := f.pool.Exec(ctx, `update deploy_groups set image_repo = $2 where id = $1`, g, c.imageRepo); err != nil {
				t.Fatal(err)
			}
			if c.repo != "" {
				if _, err := f.pool.Exec(ctx, `update services set source = jsonb_set(source, '{git}', jsonb_build_object('fullName', $2::text)) where id = $1`, f.web, c.repo); err != nil {
					t.Fatal(err)
				}
			}
			f.deploy(t, e, deploys.Request{GroupID: &g, Trigger: deploys.TriggerDashboard, IncludeStaged: true})
			if d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerCI}); d.Status != deploys.StatusSucceeded {
				t.Fatalf("deploy = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
			}
			third := "26.8"
			if c.moves {
				third = "v2"
			}
			for id, want := range map[uuid.UUID]string{f.web: "v2", jobs: "v2", clickhouse: third} {
				s, err := services.Get(ctx, f.pool, dev, f.ws, id)
				if err != nil || s.LiveTag != want {
					t.Errorf("%s runs %q (%v), want %q", s.Name, s.LiveTag, err, want)
				}
			}
			tags := func(id uuid.UUID) (live, next string) {
				s, err := services.Get(ctx, f.pool, dev, f.ws, id)
				if err != nil {
					t.Fatal(err)
				}
				return s.LiveTag, s.Tag
			}
			// #2293: a tag deployed from the dashboard is no staged change of
			// the part that did not take it.
			f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v3", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
			if live, next := tags(clickhouse); live != next || !c.moves && next != "26.8" {
				t.Errorf("after a dashboard deploy of v3 clickhouse runs %s, and %s is staged", live, next)
			}
			if live, next := tags(f.web); live != "v3" || next != "v3" {
				t.Errorf("web runs %s, next %s, want v3 kept", live, next)
			}
			if c.moves {
				return
			}
			// #2294: a version staged for it is not lost to a deploy from CI.
			f.must(t, dev, "service.update_settings", map[string]any{"serviceId": clickhouse, "tag": "26.9"})
			f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v4", Trigger: deploys.TriggerCI})
			if live, next := tags(clickhouse); live != "26.8" || next != "26.9" {
				t.Errorf("after CI clickhouse runs %s, next %s, want 26.9 still staged", live, next)
			}
		})
	}
}
