// Tests for importing a Compose file into an environment, and importing it
// again after it changed.
package compose_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type fixture struct {
	pool    *pgxpool.Pool
	box     *secrets.Box
	reg     *actions.Registry
	ws, env uuid.UUID
}

var dev = actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleAdmin}

func setupDB(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	srv := uuid.Must(uuid.NewV7())
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, srv, ws.ID)
	f := &fixture{pool: pool, box: box, reg: actions.NewRegistry(pool), ws: ws.ID}
	projects.RegisterActions(f.reg)
	services.RegisterActions(f.reg)
	compose.RegisterActions(f.reg, box)
	owner := dev
	owner.Role = tenancy.RoleOwner
	p := f.must(t, owner, "project.create", map[string]any{"name": "Blog"})
	f.env = f.must(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": srv})["id"].(uuid.UUID)
	return f
}

func (f *fixture) must(t *testing.T, a actions.Actor, name string, in any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	m, _ := out.(map[string]any)
	return m
}

func TestImport_CreatesStagedServicesAndLinks(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	out := f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": string(load(t, "wordpress.yaml")), "choices": map[string]string{"cache": "managed"}})
	if n := len(out["created"].([]string)); n != 4 {
		t.Fatalf("created = %v", out["created"])
	}
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, f.env)
	kinds := map[string]string{}
	for _, s := range svcs {
		kinds[s.Name] = s.Kind
		if s.LiveSettings != nil {
			t.Fatalf("%s is live before any deploy", s.Name)
		}
	}
	if kinds["cache"] != services.KindDatabase || kinds["wordpress"] != services.KindApp || kinds["db"] != services.KindApp {
		t.Fatalf("kinds = %v", kinds)
	}
	var wp services.Service
	for _, s := range svcs {
		if s.Name == "wordpress" {
			wp = s
		}
	}
	auto, _ := databases.Automatic(f.box)(ctx, f.pool, wp)
	if !strings.HasPrefix(auto["REDIS_URL"].Value, "redis://") {
		t.Fatalf("wordpress is not linked to the managed cache: %v", auto)
	}
	pending, _ := deploys.Pending(ctx, f.pool, f.box, f.ws, f.env)
	if len(pending) == 0 {
		t.Fatal("the import is not staged")
	}
}

func TestReimport_OnlyDifferencesStaged(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": string(load(t, "wordpress.yaml"))})
	// Pretend the first import was deployed.
	_, _ = f.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where environment_id = $1`, f.env)
	_, _ = f.pool.Exec(ctx, `update variables set live = next, live_value_sealed = next_value_sealed where environment_id = $1`, f.env)
	changed := strings.Replace(string(load(t, "wordpress.yaml")), "wordpress:6.8-php8.3\n    ports", "wordpress:6.9-php8.3\n    ports", 1)
	out := f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": changed})
	if out["changed"].(int) != 1 || out["added"].(int) != 0 {
		t.Fatalf("reimport = %v", out)
	}
	pending, _ := deploys.Pending(ctx, f.pool, f.box, f.ws, f.env)
	if len(pending) != 1 || pending[0].ServiceName != "wordpress" || pending[0].After != "6.9-php8.3" {
		t.Fatalf("pending = %+v", pending)
	}
}

// #746: the import makes a required secret once, at environment level, and an
// import again never makes it over again.
func TestImport_MakesRequiredSecretsOnce(t *testing.T) {
	f := setupDB(t)
	file := "services:\n  web:\n    image: nginx:1.29\n    environment:\n      APP_KEY: ${APP_KEY:?set it}\n"
	out := f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": file})
	if made, _ := out["made"].([]string); !slices.Equal(made, []string{"APP_KEY"}) {
		t.Fatalf("made = %v, want APP_KEY", out["made"])
	}
	again := f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": file})
	if made, _ := again["made"].([]string); len(made) != 0 {
		t.Fatalf("reimport made %v again; an existing value must stay", made)
	}
}

// #747: a block's deploy group is made in the environment with its release
// step, and its services are put in it; an import again keeps the group.
func TestImport_MakesDeployGroupsFromTheBlock(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	file := "services:\n  web:\n    image: teme/web:1.0\n    x-stackstead:\n      one-copy-at-a-time: true\n      deploy-group: teme\n      release-step: php artisan teme:deploy\n  worker:\n    image: teme/web:1.0\n    x-stackstead:\n      deploy-group: teme\n      release-step: php artisan teme:deploy\n"
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": file})
	var release []string
	var n int
	if err := f.pool.QueryRow(ctx, `select release_command, (select count(*) from services s where s.group_id = g.id) from deploy_groups g where environment_id = $1 and name = 'teme'`, f.env).Scan(&release, &n); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(release, []string{"php", "artisan", "teme:deploy"}) || n != 2 {
		t.Fatalf("group teme = release %v, %d services; want the release step and both services", release, n)
	}
	f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": file})
	var groups int
	_ = f.pool.QueryRow(ctx, `select count(*) from deploy_groups where environment_id = $1`, f.env).Scan(&groups)
	if groups != 1 {
		t.Fatalf("reimport made %d groups, want 1", groups)
	}
}
