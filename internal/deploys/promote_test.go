// Tests for copying an environment and promoting a tested version.
package deploys_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// staging copies production (f.env) onto the same server.
func (f *fixture) staging(t *testing.T) uuid.UUID {
	t.Helper()
	var server uuid.UUID
	_ = f.pool.QueryRow(context.Background(), `select server_id from environments where id = $1`, f.env).Scan(&server)
	owner := dev
	owner.Role = "owner"
	out := f.must(t, owner, "environment.copy", map[string]any{"fromEnvironmentId": f.env, "name": "staging", "serverId": server})
	return out["id"].(uuid.UUID)
}

func TestEnvironmentCopy_SecretsNotCopied(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "APP_ENV", "value": "production"})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "STRIPE_KEY", "value": "sk_live_x", "secret": true})
	st := f.staging(t)
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, st)
	if len(svcs) != 1 || svcs[0].Name != "web" || svcs[0].Image != "ghcr.io/org/web" || svcs[0].LiveSettings != nil {
		t.Fatalf("copied services = %+v", svcs)
	}
	res, _ := variables.Resolve(ctx, f.pool, f.box, f.ws, svcs[0].ID, nil, variables.Next)
	if res.Env["APP_ENV"] != "production" {
		t.Fatalf("plain variable not copied: %v", res.Env)
	}
	if _, ok := res.Env["STRIPE_KEY"]; ok || !strings.Contains(strings.Join(svcs[0].Settings.RequiredVars, ","), "STRIPE_KEY") {
		t.Fatalf("secret copied, or not marked as needed: env %v, required %v", res.Env, svcs[0].Settings.RequiredVars)
	}
}

// #1225: a copy keeps each value's meaning: one filled in at deploy is
// filled in in the copy, from the copy's own values; the Add an app mark
// stays, so a part added to the copy reads it as in the original.
func TestEnvironmentCopy_KeepsFilledInAndTheAppMark(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "APP_ENV", "value": "production"})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "SITE", "value": "${APP_ENV}-site", "expand": true})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "RAW", "value": "${APP_ENV}", "expand": false})
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, nil, "APP_NAME", "shop", variables.Meta{Version: 1, ForApp: true, LimitedTo: []uuid.UUID{f.web}}); err != nil {
		t.Fatal(err)
	}
	// A secret that is only a link (Add an app's DATABASE_URL alias) follows
	// the copy's own values; one with secret text in it is still asked for.
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, nil, "LINKED", "${APP_ENV}", variables.Meta{Version: 1, Secret: true, Expand: true}); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, nil, "WITH_TEXT", "${APP_ENV:-hunter2}", variables.Meta{Version: 1, Secret: true, Expand: true}); err != nil {
		t.Fatal(err)
	}
	// A value limited to a part that is gone reads nowhere; the copy must not
	// make it every part's.
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, nil, "ORPHAN", "x", variables.Meta{Version: 1, LimitedTo: []uuid.UUID{uuid.New()}}); err != nil {
		t.Fatal(err)
	}
	st := f.staging(t)
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, st)
	res, err := variables.Resolve(ctx, f.pool, f.box, f.ws, svcs[0].ID, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if res.Env["LINKED"] != "production" {
		t.Errorf("copied LINKED = %q, want it to follow the copy's APP_ENV (production)", res.Env["LINKED"])
	}
	if _, ok := res.Env["WITH_TEXT"]; ok {
		t.Errorf("a secret with text in it was copied: %q", res.Env["WITH_TEXT"])
	}
	if _, ok := res.Env["ORPHAN"]; ok {
		t.Errorf("a value limited to a gone part became every part's in the copy")
	}
	var linkedSecret bool
	if err := f.pool.QueryRow(ctx, `select coalesce((next->>'secret')::boolean, false) from variables where environment_id = $1 and name = 'LINKED'`, st).Scan(&linkedSecret); err != nil {
		t.Fatal(err)
	}
	if !linkedSecret {
		t.Errorf("the copied LINKED is no longer a secret")
	}
	var limited []string
	if err := f.pool.QueryRow(ctx, `select coalesce(array(select jsonb_array_elements_text(next->'limitedTo')), '{}') from variables where environment_id = $1 and name = 'APP_NAME'`, st).Scan(&limited); err != nil {
		t.Fatal(err)
	}
	if len(limited) != 1 || limited[0] != svcs[0].ID.String() {
		t.Errorf("copied APP_NAME limited to %v, want the copy's web (%s)", limited, svcs[0].ID)
	}
	if res.Env["SITE"] != "production-site" {
		t.Errorf("copied SITE = %q, want it filled in (production-site)", res.Env["SITE"])
	}
	if res.Env["RAW"] != "${APP_ENV}" {
		t.Errorf("copied RAW = %q, want it kept as typed", res.Env["RAW"])
	}
	var forApp bool
	if err := f.pool.QueryRow(ctx, `select coalesce((next->>'forApp')::boolean, false) from variables where environment_id = $1 and name = 'APP_NAME'`, st).Scan(&forApp); err != nil {
		t.Fatal(err)
	}
	if !forApp {
		t.Errorf("the copy lost the Add an app mark on APP_NAME")
	}
}

// Review of #1224: a secret limited to some parts is needed only by those
// in the copy; a part that never read it is not held for it.
func TestEnvironmentCopy_LimitedSecretNeededOnlyByItsParts(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	cron := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "cron", "image": "busybox", "tag": "1"})["id"].(uuid.UUID)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "AUTH_SECRET", "value": "s3cret-value", "secret": true, "limitedTo": []uuid.UUID{f.web}})
	st := f.staging(t)
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, st)
	_ = cron
	for _, s := range svcs {
		needs := slices.Contains(s.Settings.RequiredVars, "AUTH_SECRET")
		if needs != (s.Name == "web") {
			t.Errorf("copied %s needs AUTH_SECRET: %v, want only web", s.Name, needs)
		}
	}
}

func TestPromote_UsesDigestNotTag(t *testing.T) {
	f := setup(t)
	h := newHelper()
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Digest: func(_ context.Context, _ uuid.UUID, image string) (string, error) {
			return "sha256:1111222233334444555566667777888899990000aaaabbbbccccddddeeeeffff", nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	st := f.staging(t)
	stWeb, _ := services.InEnvironment(context.Background(), f.pool, f.ws, st)
	// staging runs v2.3.1, tested; production gets exactly that image.
	f.deploy(t, e, deploys.Request{ServiceID: &stWeb[0].ID, Tag: "v2.3.1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	out := f.must(t, dev, "deploy.promote", map[string]any{"fromServiceId": stWeb[0].ID, "toEnvironmentId": f.env})
	ids := out["deploymentIds"].([]uuid.UUID)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d, err := e.Wait(ctx, ids[0])
	if err != nil || d.Status != deploys.StatusSucceeded || d.Trigger != deploys.TriggerPromote {
		t.Fatalf("promote = %+v %v", d, err)
	}
	if s := f.svc(t); s.LiveTag != "v2.3.1@sha256:1111222233334444555566667777888899990000aaaabbbbccccddddeeeeffff" {
		t.Fatalf("production live tag = %q, want the digest of staging's", s.LiveTag)
	}
}

func TestPromote_MatchesServicesByName(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	st := f.staging(t)
	worker := f.must(t, dev, "service.create", map[string]any{"environmentId": st, "name": "media-worker", "image": "ghcr.io/org/web", "tag": "v1"})["id"].(uuid.UUID)
	f.deploy(t, e, deploys.Request{ServiceID: &worker, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	_, err := f.exec(dev, "deploy.promote", map[string]any{"fromServiceId": worker, "toEnvironmentId": f.env})
	if err == nil || err.Error() != "production has no service called media-worker." {
		t.Fatalf("promote to a missing service = %v", err)
	}
}

func (f *fixture) exec(a actions.Actor, name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

// A copied environment gets its own, new databases: same engine and
// version, a new password, the same links.
func TestEnvironmentCopy_DatabasesAreNewAndEmpty(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	databases.RegisterActions(f.reg, f.box)
	owner := dev
	owner.Role = "owner"
	db := f.must(t, owner, "database.create", map[string]any{"environmentId": f.env, "name": "orders-db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
	f.must(t, dev, "database.link", map[string]any{"databaseId": db, "serviceIds": []uuid.UUID{f.web}})
	st := f.staging(t)
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, st)
	var copyDB, copyWeb services.Service
	for _, s := range svcs {
		switch s.Name {
		case "orders-db":
			copyDB = s
		case "web":
			copyWeb = s
		}
	}
	if copyDB.Kind != services.KindDatabase || copyDB.Tag != "18-trixie" { // pinned to its Debian release, like the original (#1494 item 7)
		t.Fatalf("copied database = %+v", copyDB)
	}
	oldPW, _ := variables.ValueOf(ctx, f.pool, f.box, f.ws, db, "POSTGRES_PASSWORD")
	newPW, _ := variables.ValueOf(ctx, f.pool, f.box, f.ws, copyDB.ID, "POSTGRES_PASSWORD")
	if newPW == "" || newPW == oldPW {
		t.Fatal("the copy's database does not have its own password")
	}
	auto, _ := databases.Automatic(f.box)(ctx, f.pool, copyWeb)
	if !strings.Contains(auto["DATABASE_URL"].Value, newPW) {
		t.Fatalf("the copied app is not linked to the copy's database: %v", auto)
	}
}

// #1257: a copy keeps which database each link is: the first linked keeps
// DATABASE_URL, though the copy links them all at once.
func TestEnvironmentCopy_KeepsTheOrderOfLinks(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	databases.RegisterActions(f.reg, f.box)
	owner := dev
	owner.Role = "owner"
	// notes-db is linked first, though analytics-db sorts first by name.
	notes := f.must(t, owner, "database.create", map[string]any{"environmentId": f.env, "name": "notes-db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
	analytics := f.must(t, owner, "database.create", map[string]any{"environmentId": f.env, "name": "analytics-db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
	f.must(t, dev, "database.link", map[string]any{"databaseId": notes, "serviceIds": []uuid.UUID{f.web}})
	f.must(t, dev, "database.link", map[string]any{"databaseId": analytics, "serviceIds": []uuid.UUID{f.web}})
	st := f.staging(t)
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, st)
	var copyWeb services.Service
	pw := map[string]string{}
	for _, s := range svcs {
		if s.Name == "web" {
			copyWeb = s
		}
		if s.Kind == services.KindDatabase {
			pw[s.Name], _ = variables.ValueOf(ctx, f.pool, f.box, f.ws, s.ID, "POSTGRES_PASSWORD")
		}
	}
	if pw["notes-db"] == "" || pw["analytics-db"] == "" || pw["notes-db"] == pw["analytics-db"] {
		t.Fatalf("the copy's databases have no passwords of their own: %v", pw)
	}
	auto, err := databases.Automatic(f.box)(ctx, f.pool, copyWeb)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(auto["DATABASE_URL"].Value, pw["notes-db"]) || !strings.Contains(auto["DATABASE_URL_ANALYTICS_DB"].Value, pw["analytics-db"]) {
		t.Fatalf("in the copy, DATABASE_URL = %q, DATABASE_URL_ANALYTICS_DB = %q; want notes-db first, as linked", auto["DATABASE_URL"].Value, auto["DATABASE_URL_ANALYTICS_DB"].Value)
	}
}

// #137: promoting a deploy group makes one deployment for the destination
// group (its release step runs once), and each part keeps its own image.
func TestPromote_GroupOnceEachWithItsOwnImage(t *testing.T) {
	f := setup(t)
	h := newHelper()
	digests := map[string]string{"ghcr.io/org/web:v2.3.1": "sha256:aaaa", "ghcr.io/org/api:v7": "sha256:bbbb"}
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Digest: func(_ context.Context, _ uuid.UUID, image string) (string, error) { return digests[image], nil }})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	st := f.staging(t)
	stSvcs, _ := services.InEnvironment(context.Background(), f.pool, f.ws, st)
	stWeb := stSvcs[0].ID
	stAPI := f.must(t, dev, "service.create", map[string]any{"environmentId": st, "name": "api", "image": "ghcr.io/org/api", "tag": "v1"})["id"].(uuid.UUID)
	prodAPI := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "api", "image": "ghcr.io/org/api", "tag": "v1"})["id"].(uuid.UUID)
	// Staging runs web v2.3.1 and api v7, deployed one by one, then grouped.
	f.deploy(t, e, deploys.Request{ServiceID: &stWeb, Tag: "v2.3.1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	f.deploy(t, e, deploys.Request{ServiceID: &stAPI, Tag: "v7", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	stGroup := f.must(t, dev, "group.create", map[string]any{"environmentId": st, "name": "booking", "imageRepo": "ghcr.io/org/web"})["id"].(uuid.UUID)
	for _, s := range []uuid.UUID{stWeb, stAPI} {
		f.must(t, dev, "service.set_group", map[string]any{"serviceId": s, "groupId": stGroup})
	}
	f.group(t, []string{"migrate"}, f.web, prodAPI)
	releases := h.count(proto.JobRelease)

	out := f.must(t, dev, "deploy.promote", map[string]any{"fromGroupId": stGroup, "toEnvironmentId": f.env})
	ids := out["deploymentIds"].([]uuid.UUID)
	if len(ids) != 1 {
		t.Fatalf("deployments = %d, want one for the group", len(ids))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if d, err := e.Wait(ctx, ids[0]); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("promote = %+v %v", d, err)
	}
	if n := h.count(proto.JobRelease) - releases; n != 1 {
		t.Fatalf("release steps = %d, want 1", n)
	}
	web, _ := services.Get(context.Background(), f.pool, dev, f.ws, f.web)
	api, _ := services.Get(context.Background(), f.pool, dev, f.ws, prodAPI)
	if web.LiveTag != "v2.3.1@sha256:aaaa" || api.LiveTag != "v7@sha256:bbbb" {
		t.Fatalf("live tags: web %q, api %q", web.LiveTag, api.LiveTag)
	}
}

// Review of #1276: renaming the part the release step runs in, and copying
// the environment, keep it named.
func TestReleasePartKeptOnRenameAndCopy(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	gid := f.group(t, []string{"npm", "run", "migrate"}, f.web)
	if _, err := f.pool.Exec(ctx, `update deploy_groups set release_part = 'web' where id = $1`, gid); err != nil {
		t.Fatal(err)
	}
	owner := dev
	owner.Role = "owner"
	f.must(t, owner, "service.rename", map[string]any{"serviceId": f.web, "name": "site"})
	var part string
	_ = f.pool.QueryRow(ctx, `select coalesce(release_part, '') from deploy_groups where id = $1`, gid).Scan(&part)
	if part != "site" {
		t.Fatalf("after rename: %q, want site", part)
	}
	st := f.staging(t)
	_ = f.pool.QueryRow(ctx, `select coalesce(release_part, '') from deploy_groups where environment_id = $1`, st).Scan(&part)
	if part != "site" {
		t.Fatalf("in the copy: %q, want site", part)
	}
}
