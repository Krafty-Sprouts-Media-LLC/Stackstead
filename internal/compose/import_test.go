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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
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
	variables.RegisterActions(f.reg, box)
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
	// Renamed since, it is still the file's group (#1337), also after a second rename.
	for _, name := range []string{"shop", "store"} {
		var id string
		_ = f.pool.QueryRow(ctx, `select id::text from deploy_groups where environment_id = $1`, f.env).Scan(&id)
		f.must(t, dev, "group.update", map[string]any{"groupId": id, "name": name})
		f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": file})
		var now string
		if err := f.pool.QueryRow(ctx, `select count(*), min(name) from deploy_groups where environment_id = $1`, f.env).Scan(&groups, &now); err != nil || groups != 1 || now != name {
			t.Fatalf("after renaming to %s: %d groups, %q (%v)", name, groups, now, err)
		}
	}
}

// #128: an import again with an unchanged file says nothing about a secret; a
// secret that really changed in the file is still named (never its value).
func TestReimport_UnchangedSecretSaysNothing(t *testing.T) {
	f := setupDB(t)
	file := "services:\n  db:\n    image: mariadb:11\n    environment:\n      MARIADB_ROOT_PASSWORD: s3cret-one\n"
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": file})
	out := f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": file})
	if notes, _ := out["notes"].([]string); len(notes) != 0 {
		t.Fatalf("unchanged file, notes = %v", notes)
	}
	changed := strings.Replace(file, "s3cret-one", "s3cret-two", 1)
	out = f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": changed})
	notes, _ := out["notes"].([]string)
	if len(notes) != 1 || !strings.Contains(notes[0], "MARIADB_ROOT_PASSWORD differs") || strings.Contains(notes[0], "s3cret") {
		t.Fatalf("changed secret, notes = %v", notes)
	}
}

// #2479: an import before 2.0.9 saved ${NAME:-} as a part's own empty value,
// which keeps the part from the value set for every part. An import again
// names them, and changes nothing by itself.
func TestReimport_OffersTheSharedValueWhereAnOldImportSavedAnEmptyOne(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	file := "services:\n  web:\n    image: nginx:1.29\n    environment:\n      S3_ACCESS_KEY_ID: ${S3_ACCESS_KEY_ID:-}\n      PLAIN: \"\"\n"
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": file})
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, f.env)
	own := f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": svcs[0].ID, "name": "S3_ACCESS_KEY_ID", "value": "", "secret": true, "expand": false})["id"].(uuid.UUID)
	ids := func() []uuid.UUID {
		out := f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": file})
		got, _ := out["unused"].([]uuid.UUID)
		return got
	}
	if got := ids(); len(got) != 0 {
		t.Fatalf("offered %v with nothing set for every part", got)
	}
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "S3_ACCESS_KEY_ID", "value": "a-real-key-id", "secret": true})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "PLAIN", "value": "x"})
	for range 2 { // twice: the first changed nothing
		if got := ids(); !slices.Equal(got, []uuid.UUID{own}) {
			t.Fatalf("offered %v, want only %v: PLAIN is empty in the file itself", got, own)
		}
	}
}

// #127: an import again changes only what the file says: a port and a health
// check set in Stackstead stay when the file has none.
func TestReimport_KeepsSettingsTheFileDoesNotMention(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	file := "services:\n  wordpress:\n    image: wordpress:6.8\n"
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": file})
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, f.env)
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": svcs[0].ID,
		"settings": map[string]any{"port": 80, "health": map[string]any{"kind": "tcp", "port": 80}}})
	f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": file})
	svcs, _ = services.InEnvironment(ctx, f.pool, f.ws, f.env)
	if s := svcs[0].Settings; s.Port != 80 || s.Health.Kind != "tcp" {
		t.Fatalf("settings after import again = port %d, health %s; want 80 and tcp", s.Port, s.Health.Kind)
	}
}

// #108: an import stores an app only if service.create would: settings the
// plan only warned about are refused, naming the service.
func TestImport_RefusesSettingsServiceCreateRefuses(t *testing.T) {
	f := setupDB(t)
	file := "services:\n  web:\n    image: nginx:1.29\n    deploy:\n      resources:\n        limits:\n          cpus: \"300\"\n"
	raw, _ := json.Marshal(map[string]any{"environmentId": f.env, "file": file})
	_, err := f.reg.Execute(context.Background(), "compose.import", actions.Call{Actor: dev, WorkspaceID: f.ws, Input: raw})
	if err == nil || !strings.Contains(err.Error(), "web: ") || !strings.Contains(err.Error(), "CPU limit") {
		t.Fatalf("import = %v, want a refusal naming web and the CPU limit", err)
	}
	if svcs, _ := services.InEnvironment(context.Background(), f.pool, f.ws, f.env); len(svcs) != 0 {
		t.Fatalf("%d services were stored", len(svcs))
	}
}

// A Compose import into an app whose deploy group it reuses joins the group:
// the new part reads the app's values, and is told of the others it could
// read, which it does not get without asking (#1244).
func TestImport_IntoTheAppGroupReadsTheAppValues(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": "services:\n  web:\n    image: shop/web:1.0\n    x-stackstead:\n      deploy-group: shop\n"})
	var web uuid.UUID
	if err := f.pool.QueryRow(ctx, `select id from services where environment_id = $1 and name = 'web'`, f.env).Scan(&web); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, nil, "APP_NAME", "shop", variables.Meta{Version: 1, LimitedTo: []uuid.UUID{web}, ForApp: true}); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, nil, "STRIPE_KEY", "sk_live_abcdef", variables.Meta{Version: 1, Secret: true, LimitedTo: []uuid.UUID{web}}); err != nil {
		t.Fatal(err)
	}
	out := f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": "services:\n  queue:\n    image: shop/web:1.0\n    x-stackstead:\n      deploy-group: shop\n"})
	var queue uuid.UUID
	if err := f.pool.QueryRow(ctx, `select id from services where environment_id = $1 and name = 'queue'`, f.env).Scan(&queue); err != nil {
		t.Fatal(err)
	}
	r, err := variables.Resolve(ctx, f.pool, f.box, f.ws, queue, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if r.Env["APP_NAME"] != "shop" {
		t.Errorf("the imported part in the app's group reads APP_NAME=%q, want shop", r.Env["APP_NAME"])
	}
	if _, ok := r.Env["STRIPE_KEY"]; ok {
		t.Errorf("the imported part reads STRIPE_KEY, limited by hand to web, without being asked")
	}
	could, _ := out["could"].(map[string][]string)
	if !slices.Equal(could["queue"], []string{"STRIPE_KEY"}) {
		t.Errorf("the import says queue could also read %v, want STRIPE_KEY", out["could"])
	}
}

// Review of #881: a database kept as a plain part is waited for again by the
// parts that wait for it to be healthy; a managed one is not.
func TestImport_WaitsForADatabaseKeptAsAPart(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	file := "services:\n  web:\n    image: teme/web:1.0\n    depends_on:\n      db: {condition: service_healthy}\n  db:\n    image: postgres:17\n"
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": file})
	var waits string
	if err := f.pool.QueryRow(ctx, `select coalesce(settings->>'waitFor', '') from services where environment_id = $1 and name = 'web'`, f.env).Scan(&waits); err != nil {
		t.Fatal(err)
	}
	if waits != `["db"]` {
		t.Fatalf("web waits for %s, want db", waits)
	}
}

// Opus review of #881: a reimport keeps the wait on a database kept as a
// plain part, and adds it for a database it makes as one.
func TestReimport_WaitsForADatabaseKeptAsAPart(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	file := "services:\n  web:\n    image: teme/web:1.0\n    depends_on:\n      db: {condition: service_healthy}\n  db:\n    image: postgres:17\n"
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": file})
	changed := "services:\n  web:\n    image: teme/web:1.1\n    depends_on:\n      db: {condition: service_healthy}\n      cache: {condition: service_healthy}\n  db:\n    image: postgres:17\n  cache:\n    image: redis:7\n"
	f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": changed})
	var waits []string
	var raw []byte
	if err := f.pool.QueryRow(ctx, `select coalesce(settings->'waitFor', '[]') from services where environment_id = $1 and name = 'web'`, f.env).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &waits); err != nil {
		t.Fatal(err)
	}
	slices.Sort(waits)
	if !slices.Equal(waits, []string{"cache", "db"}) {
		t.Fatalf("web waits for %v, want cache and db", waits)
	}
}

// A MariaDB service imported as a database Stackstead runs (#96): the
// app's own WordPress names that named it go (the link fills them), and
// it and its apps are held until the look for an earlier run's data.
func TestImport_MariaDBManagedWaitsForTheLook(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": string(load(t, "wordpress.yaml")), "choices": map[string]string{"db": "managed"}})
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, f.env)
	by := map[string]services.Service{}
	for _, s := range svcs {
		by[s.Name] = s
	}
	db, wp, cron := by["db"], by["wordpress"], by["cron"]
	var ds databases.Settings
	_ = json.Unmarshal(db.Settings.Database, &ds)
	if db.Kind != services.KindDatabase || ds.Engine != "mariadb" || ds.Version != "11.4" {
		t.Fatalf("db = %+v", db)
	}
	if !db.Settings.Paused || !wp.Settings.Paused || cron.Settings.Paused {
		t.Fatalf("held: db %v, wordpress %v, cron %v", db.Settings.Paused, wp.Settings.Paused, cron.Settings.Paused)
	}
	for _, n := range []string{"WORDPRESS_DB_HOST", "WORDPRESS_DB_USER", "WORDPRESS_DB_PASSWORD"} {
		if _, set, _ := variables.SetFor(ctx, f.pool, f.box, f.ws, wp.ID, n); set {
			t.Fatalf("%s is still wordpress's own", n)
		}
	}
	if _, set, _ := variables.SetFor(ctx, f.pool, f.box, f.ws, wp.ID, "WORDPRESS_CONFIG_EXTRA"); !set {
		t.Fatal("WORDPRESS_CONFIG_EXTRA went")
	}
	var linked, wpNames bool
	if err := f.pool.QueryRow(ctx, `select true, wordpress_names from database_links where database_id = $1 and service_id = $2`, db.ID, wp.ID).Scan(&linked, &wpNames); err != nil || !linked {
		t.Fatal("wordpress is not linked", err)
	}
	// #1618: the link fills them again for any image.
	if !wpNames {
		t.Fatal("the link does not say wordpress named the database with WORDPRESS_DB_*")
	}
	var det databases.ImportDetail
	var state string
	if err := f.pool.QueryRow(ctx, `select state, detail from mysql_conversions where kind = 'import' and database_id = $1`, db.ID).Scan(&state, &det); err != nil {
		t.Fatal(err)
	}
	if state != "running" || det.DataVolume != "db-data" || det.Line != "11.4" || len(det.Apps) != 1 || det.Apps[0] != wp.ID || det.AppDBs[wp.ID] != "wp" || det.Project != "" {
		t.Fatalf("the import: %s %+v", state, det)
	}
}

// #2010: web and worker of one WordPress name the same database, so they
// share it; each still signs in as its own user.
func TestImport_PartsNamingOneDatabaseShareIt(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": string(load(t, "wordpress-worker.yaml")), "choices": map[string]string{"mariadb": "managed"}})
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, f.env)
	by := map[string]services.Service{}
	for _, s := range svcs {
		by[s.Name] = s
	}
	db := by["mariadb"]
	if db.Kind != services.KindDatabase {
		t.Fatalf("mariadb = %+v", db)
	}
	for _, part := range []string{"web", "worker"} {
		var dbs []string
		var kept bool
		if err := f.pool.QueryRow(ctx, `select databases, databases_kept from database_links where database_id = $1 and service_id = $2`, db.ID, by[part].ID).Scan(&dbs, &kept); err != nil {
			t.Fatalf("%s is not linked: %v", part, err)
		}
		if len(dbs) != 1 || dbs[0] != "wordpress" || !kept {
			t.Fatalf("%s's link holds %v (kept %v), want the shared wordpress", part, dbs, kept)
		}
	}
}

// #715: a ClickHouse made managed on import. Its apps' own CLICKHOUSE_*
// values go (the link fills them with each part's own user), other values
// stay, and web and jobs share the database they both named.
func TestImport_ClickHouseManagedSharesTheNamedDatabase(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": string(load(t, "countlytics.yaml")), "choices": map[string]string{"clickhouse": "managed"}})
	svcs, _ := services.InEnvironment(ctx, f.pool, f.ws, f.env)
	by := map[string]services.Service{}
	for _, s := range svcs {
		by[s.Name] = s
	}
	db := by["clickhouse"]
	var ds databases.Settings
	_ = json.Unmarshal(db.Settings.Database, &ds)
	if db.Kind != services.KindDatabase || ds.Engine != "clickhouse" || ds.Version != "26.8" {
		t.Fatalf("clickhouse = %+v", db)
	}
	for _, part := range []string{"web", "jobs"} {
		for _, n := range []string{"CLICKHOUSE_URL", "CLICKHOUSE_USER", "CLICKHOUSE_PASSWORD", "CLICKHOUSE_DATABASE"} {
			if _, set, _ := variables.SetFor(ctx, f.pool, f.box, f.ws, by[part].ID, n); set {
				t.Fatalf("%s is still %s's own", n, part)
			}
		}
		var dbs []string
		if err := f.pool.QueryRow(ctx, `select databases from database_links where database_id = $1 and service_id = $2`, db.ID, by[part].ID).Scan(&dbs); err != nil {
			t.Fatalf("%s is not linked: %v", part, err)
		}
		if len(dbs) != 1 || dbs[0] != "countlytics" {
			t.Fatalf("%s's link holds %v, want the shared countlytics", part, dbs)
		}
	}
	if _, set, _ := variables.SetFor(ctx, f.pool, f.box, f.ws, by["jobs"].ID, "NODE_ENV"); !set {
		t.Fatal("NODE_ENV went")
	}
}
