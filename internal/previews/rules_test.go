// #1306 (decision 0014): an app's preview rules, as Copies & previews shows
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
	ws, srv, project  uuid.UUID
	prod, stg, web    uuid.UUID
	missing           string // what GitHub has not granted, for the fake
	askedInstallation int64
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
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, f.srv, f.ws)
	projects.RegisterActions(f.reg)
	services.RegisterActions(f.reg)
	previews.RegisterActions(f.reg, box, func(_ context.Context, inst int64) (string, error) {
		f.askedInstallation = inst
		return f.missing, nil
	})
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

// fromGitHub makes staging's web build from a GitHub repository.
func (f *fixture) fromGitHub(t *testing.T) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `update services set source = '{"active":"git","git":{"installationId":42,"repoId":7,"fullName":"acme/shop","branch":"main"}}' where id = $1`, f.web); err != nil {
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

func TestRules_SwitchOnNeedsGitHubAndItsPermissions(t *testing.T) {
	f := setup(t)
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
