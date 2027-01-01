// #1306 (decision 0019): an app's preview rules, as Copies & previews shows
// them, and who may change them.
package previews_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/previews"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type fixture struct {
	pool              *pgxpool.Pool
	reg               *actions.Registry
	box               *secrets.Box
	ws, srv, project  uuid.UUID
	prod, stg, web    uuid.UUID
	missing           string // what GitHub has not granted, for the fake
	askedInstallation int64
	pushed            []uuid.UUID // servers told what they run again
}

func as(role tenancy.Role) actions.Actor {
	return actions.Actor{Kind: actions.ActorPerson, Label: "p@example.com", Role: role}
}

// setup: app Shop with copies production (marked, first) and staging, a web
// part in each.
func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	f := &fixture{pool: pool, reg: actions.NewRegistry(pool), ws: ws.ID, srv: uuid.Must(uuid.NewV7())}
	// 8 GB of memory and 40 GB of disk, 10 GB of it used: room for previews.
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name, mem_total_bytes, disk_total_bytes) values ($1, $2, 'main-01', 8::bigint << 30, 40::bigint << 30)`, f.srv, f.ws)
	_, _ = pool.Exec(ctx, `insert into server_metrics (server_id, at, disk_used_bytes) values ($1, now(), 10::bigint << 30)`, f.srv)
	f.box = box
	projects.RegisterActions(f.reg)
	services.RegisterActions(f.reg)
	previews.RegisterActions(f.reg, box, func(_ context.Context, inst int64) (string, error) {
		f.askedInstallation = inst
		return f.missing, nil
	}, func(_ context.Context, server uuid.UUID) { f.pushed = append(f.pushed, server) })
	owner := as(tenancy.RoleOwner)
	f.project = f.must(t, owner, "project.create", map[string]any{"name": "Shop"})["id"].(uuid.UUID)
	f.prod = f.must(t, owner, "environment.create", map[string]any{"projectId": f.project, "name": "production", "serverId": f.srv})["id"].(uuid.UUID)
	f.stg = f.must(t, owner, "environment.create", map[string]any{"projectId": f.project, "name": "staging", "serverId": f.srv})["id"].(uuid.UUID)
	f.must(t, owner, "service.create", map[string]any{"environmentId": f.prod, "name": "web", "image": "app"})
	f.web = f.must(t, owner, "service.create", map[string]any{"environmentId": f.stg, "name": "web", "image": "app"})["id"].(uuid.UUID)
	return f
}

func (f *fixture) exec(a actions.Actor, name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

func (f *fixture) must(t *testing.T, a actions.Actor, name string, in any) map[string]any {
	t.Helper()
	out, err := f.exec(a, name, in)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

func (f *fixture) rules(t *testing.T) previews.Rules {
	t.Helper()
	r, err := previews.Get(context.Background(), f.pool, f.ws, f.project)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// fromGitHub makes staging's web build from a GitHub repository, as it is
// stored: its branch is the copy's own, "main" unless it is changed (#2459).
func (f *fixture) fromGitHub(t *testing.T) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `update services set source = '{"active":"git","git":{"installationId":42,"repoId":7,"fullName":"acme/shop"}}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
}

func TestRules_Defaults(t *testing.T) {
	f := setup(t)
	r := f.rules(t)
	if r.On || r.KeepDays != 0 || !r.Password || r.MaxOpen != 3 || r.Outside != previews.OutsideAsk {
		t.Fatalf("defaults = %+v", r)
	}
	// Copied from: the first copy that is not production.
	if r.From == nil || *r.From != f.stg {
		t.Fatalf("copied from %v, want staging", r.From)
	}
	// It is the mark, not the name: with staging marked, production (now an
	// ordinary copy) is the first that is not production.
	if _, err := f.pool.Exec(context.Background(), `update projects set production_env_id = $2 where id = $1`, f.project, f.stg); err != nil {
		t.Fatal(err)
	}
	if r := f.rules(t); r.From == nil || *r.From != f.prod {
		t.Fatalf("copied from %v, want the copy named production, now not marked", r.From)
	}
}

func TestRules_OnlyAdminsChangeThem(t *testing.T) {
	f := setup(t)
	if _, err := f.exec(as(tenancy.RoleDeveloper), "previews.set", map[string]any{"projectId": f.project, "maxOpen": 2}); err == nil {
		t.Fatal("a developer changed the preview rules")
	}
	f.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": f.project, "maxOpen": 2, "keepDays": 3, "outside": "never", "password": false})
	if r := f.rules(t); r.MaxOpen != 2 || r.KeepDays != 3 || r.Outside != previews.OutsideNever || r.Password {
		t.Fatalf("rules = %+v", r)
	}
}

func TestRules_RefusesWhatTheyCannotBe(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := as(tenancy.RoleAdmin)
	for _, in := range []map[string]any{
		{"maxOpen": 0}, {"maxOpen": 7}, {"keepDays": 2}, {"outside": "sometimes"},
		{"fromEnvironmentId": uuid.New()},
	} {
		in["projectId"] = f.project
		if _, err := f.exec(admin, "previews.set", in); err == nil {
			t.Fatalf("accepted %v", in)
		}
	}
	// A preview is never copied from another preview.
	pr := f.must(t, as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": f.project, "name": "pr-12", "serverId": f.srv})["id"].(uuid.UUID)
	if _, err := f.pool.Exec(ctx, `update environments set pull_request = 12 where id = $1`, pr); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(admin, "previews.set", map[string]any{"projectId": f.project, "fromEnvironmentId": pr}); err == nil {
		t.Fatal("previews copied from a preview")
	}
	// Nor from another app's copy.
	other := f.must(t, as(tenancy.RoleOwner), "project.create", map[string]any{"name": "Blog"})["id"].(uuid.UUID)
	otherEnv := f.must(t, as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": other, "name": "main", "serverId": f.srv})["id"].(uuid.UUID)
	if _, err := f.exec(admin, "previews.set", map[string]any{"projectId": f.project, "fromEnvironmentId": otherEnv}); err == nil {
		t.Fatal("previews copied from another app")
	}
	// A preview copy is never the default either.
	if r := f.rules(t); r.From == nil || *r.From != f.stg {
		t.Fatalf("copied from %v", r.From)
	}
}

// appDomain gives the workspace an app domain, which previews need.
func (f *fixture) appDomain(t *testing.T) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `update workspaces set app_domain = 'shop.app' where id = $1`, f.ws); err != nil {
		t.Fatal(err)
	}
}

func TestRules_SwitchOnNeedsGitHubAndItsPermissions(t *testing.T) {
	f := setup(t)
	f.appDomain(t)
	admin := as(tenancy.RoleAdmin)
	on := map[string]any{"projectId": f.project, "on": true}
	if _, err := f.exec(admin, "previews.set", on); err == nil || !strings.Contains(err.Error(), "GitHub repository") {
		t.Fatalf("on without GitHub: %v", err)
	}
	f.fromGitHub(t)
	f.missing = "pull_requests: write and the pull_request event"
	if _, err := f.exec(admin, "previews.set", on); err == nil || !strings.Contains(err.Error(), "pull_requests: write") {
		t.Fatalf("on without the permission: %v", err)
	}
	if f.askedInstallation != 42 || f.rules(t).On {
		t.Fatalf("asked %d, on %v", f.askedInstallation, f.rules(t).On)
	}
	f.missing = ""
	out := f.must(t, admin, "previews.set", on)
	if !f.rules(t).On {
		t.Fatal("not on")
	}
	// The preview password is made on the first save and shown once.
	pw, _ := out["password"].(string)
	if len(pw) < 16 || out["username"] != "preview" {
		t.Fatalf("first save = %v", out)
	}
	if again := f.must(t, admin, "previews.set", map[string]any{"projectId": f.project, "maxOpen": 4}); again["password"] != nil {
		t.Fatal("the password was shown again")
	}
	if _, err := f.exec(as(tenancy.RoleDeveloper), "previews.reveal_password", map[string]any{"projectId": f.project}); err == nil {
		t.Fatal("a developer read the preview password")
	}
	if got := f.must(t, admin, "previews.reveal_password", map[string]any{"projectId": f.project}); got["password"] != pw {
		t.Fatalf("revealed %v, want the one made", got["password"])
	}
}

// Owner's review of #1374, 1: without a workspace app domain each preview
// would need its own sslip.io certificate, from a limit shared worldwide.
func TestRules_SwitchOnNeedsAnAppDomain(t *testing.T) {
	f := setup(t)
	f.fromGitHub(t)
	if _, err := f.exec(as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": f.project, "on": true}); err == nil ||
		!strings.Contains(err.Error(), "Previews need an app domain") {
		t.Fatalf("on without an app domain: %v", err)
	}
	if f.rules(t).On {
		t.Fatal("on")
	}
}

// Owner's review of #1374, 3: a preview is named for its pull request's
// number, so an app whose parts build from two repositories can't tell
// whose #12 it is.
func TestRules_OneRepositoryOnly(t *testing.T) {
	f := setup(t)
	f.appDomain(t)
	f.fromGitHub(t)
	ctx := context.Background()
	api := f.must(t, as(tenancy.RoleOwner), "service.create", map[string]any{"environmentId": f.stg, "name": "api", "image": "app"})["id"].(uuid.UUID)
	if _, err := f.pool.Exec(ctx, `update services set source = '{"active":"git","git":{"installationId":42,"repoId":8,"fullName":"acme/api","branch":"main"}}' where id = $1`, api); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": f.project, "on": true}); err == nil ||
		!strings.Contains(err.Error(), "more than one repository") {
		t.Fatalf("on with two repositories: %v", err)
	}
}

// Owner's review of #1374, 4: changing "Copied from" while previews are on
// checks the new copy as switching on does.
func TestRules_CopiedFromIsCheckedWhileOn(t *testing.T) {
	f := setup(t)
	f.appDomain(t)
	f.fromGitHub(t)
	admin := as(tenancy.RoleAdmin)
	f.must(t, admin, "previews.set", map[string]any{"projectId": f.project, "on": true})
	// production's web is not built from GitHub.
	if _, err := f.exec(admin, "previews.set", map[string]any{"projectId": f.project, "fromEnvironmentId": f.prod}); err == nil ||
		!strings.Contains(err.Error(), "GitHub repository") {
		t.Fatalf("copied from a copy not built from GitHub while on: %v", err)
	}
	// Nor one whose installation now lacks the permission.
	f.missing = "pull_requests: write"
	if _, err := f.exec(admin, "previews.set", map[string]any{"projectId": f.project, "fromEnvironmentId": f.stg}); err != nil {
		t.Fatalf("the same copy again needs no check: %v", err)
	}
	other := f.must(t, as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": f.project, "name": "qa", "serverId": f.srv})["id"].(uuid.UUID)
	qaWeb := f.must(t, as(tenancy.RoleOwner), "service.create", map[string]any{"environmentId": other, "name": "web", "image": "app"})["id"].(uuid.UUID)
	if _, err := f.pool.Exec(context.Background(), `update services set source = '{"active":"git","git":{"installationId":43,"repoId":7,"fullName":"acme/shop","branch":"qa"}}' where id = $1`, qaWeb); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(admin, "previews.set", map[string]any{"projectId": f.project, "fromEnvironmentId": other}); err == nil ||
		!strings.Contains(err.Error(), "pull_requests: write") || f.askedInstallation != 43 {
		t.Fatalf("copied from a copy whose installation lacks the permission: %v (asked %d)", err, f.askedInstallation)
	}
	if r := f.rules(t); r.From == nil || *r.From != f.stg {
		t.Fatalf("copied from %v, want staging still", r.From)
	}
}

// Owner's review of #1374, 5: the production copy is never marked as a
// preview, whichever is set first.
func TestProductionIsNeverAPreview(t *testing.T) {
	f := setup(t)
	if _, err := f.pool.Exec(context.Background(), `update environments set pull_request = 12 where id = $1`, f.prod); err == nil {
		t.Fatal("the production copy was marked as a preview")
	}
	if _, err := f.pool.Exec(context.Background(), `update environments set pull_request = 12 where id = $1`, f.stg); err != nil {
		t.Fatalf("staging: %v", err)
	}
}
