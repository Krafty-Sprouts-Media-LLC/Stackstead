// Tests for managed databases: creating PostgreSQL and Redis with sealed
// passwords and one copy, links filling in connection addresses, Redis
// settings, and refusing major version upgrades.
package databases_test

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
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
	web     uuid.UUID
}

var admin = actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}

func setup(t *testing.T) *fixture {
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
	databases.RegisterActions(f.reg, box)
	owner := admin
	owner.Role = tenancy.RoleOwner
	p := f.must(t, owner, "project.create", map[string]any{"name": "Shop"})
	f.env = f.must(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": srv})["id"].(uuid.UUID)
	f.web = f.must(t, admin, "service.create", map[string]any{"environmentId": f.env, "name": "web", "image": "app"})["id"].(uuid.UUID)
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

func (f *fixture) db(t *testing.T, name, engine, version string, extra map[string]any) uuid.UUID {
	t.Helper()
	in := map[string]any{"environmentId": f.env, "name": name, "engine": engine, "version": version}
	for k, v := range extra {
		in[k] = v
	}
	return f.must(t, admin, "database.create", in)["id"].(uuid.UUID)
}

func TestDatabaseCreate_PasswordSealedAndOneCopy(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.db(t, "orders-db", "postgres", "18", map[string]any{"extensions": []string{"pgvector"}})
	s, err := services.Get(ctx, f.pool, admin, f.ws, id)
	if err != nil || s.Kind != services.KindDatabase || s.Image != "pgvector/pgvector" || s.Tag != "pg18-trixie" || s.Settings.Replicas != 1 || !s.Settings.OneCopyAtATime {
		t.Fatalf("database service = %+v %v", s, err)
	}
	if len(s.Settings.Volumes) != 1 || s.Settings.Volumes[0].Path != "/var/lib/postgresql" || s.Settings.Port != 5432 || s.Settings.Health.Kind != "exec" {
		t.Fatalf("settings = %+v", s.Settings)
	}
	res, _ := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
	if res.Env["POSTGRES_PASSWORD_FILE"] != "/run/secrets/postgres_password" || res.Env["POSTGRES_USER"] != "app" || len(res.Files) != 1 {
		t.Fatalf("database variables = %v files %d", res.Env, len(res.Files))
	}
	pw := string(res.Files[0].Content)
	if len(pw) != 32 {
		t.Fatalf("password is %d characters, want 32", len(pw))
	}
	if strings.Contains(strings.Join(mapValues(res.Env), " "), pw) {
		t.Fatal("the password is in the database's environment")
	}
	var raw []byte
	_ = f.pool.QueryRow(ctx, `select next_value_sealed from variables where service_id = $1 and name = 'POSTGRES_PASSWORD'`, id).Scan(&raw)
	if len(raw) == 0 || bytes.Contains(raw, []byte(pw)) {
		t.Fatal("the password is not sealed")
	}
	if _, err := f.exec(admin, "database.create", map[string]any{"environmentId": f.env, "name": "x", "engine": "postgres", "version": "15"}); err == nil {
		t.Fatal("PostgreSQL 15 was accepted")
	}
}

func mapValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func TestLink_AddsAutomaticURL(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.db(t, "orders-db", "postgres", "17", nil)
	f.must(t, admin, "database.link", map[string]any{"databaseId": id, "serviceIds": []uuid.UUID{f.web}})
	web, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	auto, err := databases.Automatic(f.box)(ctx, f.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
	pw := string(res.Files[0].Content)
	u := auto["DATABASE_URL"]
	if u.Value != "postgresql://app:"+pw+"@orders-db:5432/app" || !u.Secret {
		t.Fatalf("DATABASE_URL = %+v", u)
	}
}

func TestLink_TwoPostgresGetSuffixedNames(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	main := f.db(t, "orders-db", "postgres", "18", nil)
	analytics := f.db(t, "analytics", "postgres", "18", nil)
	f.must(t, admin, "database.link", map[string]any{"databaseId": main, "serviceIds": []uuid.UUID{f.web}})
	f.must(t, admin, "database.link", map[string]any{"databaseId": analytics, "serviceIds": []uuid.UUID{f.web}})
	web, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	auto, _ := databases.Automatic(f.box)(ctx, f.pool, web)
	if !strings.Contains(auto["DATABASE_URL"].Value, "@orders-db:") || !strings.Contains(auto["DATABASE_URL_ANALYTICS"].Value, "@analytics:") {
		t.Fatalf("automatic = %v", auto)
	}
}

func TestRedis_PolicyAndPersistenceInConfig(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.db(t, "cache", "redis", "8", map[string]any{"redis": map[string]any{"maxmemoryBytes": 268435456, "policy": "allkeys-lru", "persistence": "none"}})
	res, _ := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
	if len(res.Files) != 1 || res.Files[0].Path != "/usr/local/etc/redis/stackstead.conf" {
		t.Fatalf("files = %+v", res.Files)
	}
	conf := string(res.Files[0].Content)
	for _, want := range []string{"requirepass ", "maxmemory 268435456", "maxmemory-policy allkeys-lru", `save ""`, "appendonly no"} {
		if !strings.Contains(conf, want) {
			t.Errorf("config is missing %q:\n%s", want, conf)
		}
	}
	if len(res.Files) != 1 {
		t.Fatal("the Redis password is in its environment")
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, id)
	if strings.Join(s.Settings.Command, " ") != "redis-server /usr/local/etc/redis/stackstead.conf" {
		t.Fatalf("command = %v", s.Settings.Command)
	}
	if _, err := f.exec(admin, "database.create", map[string]any{"environmentId": f.env, "name": "c2", "engine": "redis", "version": "8", "redis": map[string]any{"policy": "random"}}); err == nil {
		t.Fatal("an unknown eviction policy was accepted")
	}
}

// Databases change only through database actions: the general settings
// action cannot turn on developer tunnels or change a database (issue #99).
func TestDatabase_GeneralSettingsActionRefused(t *testing.T) {
	f := setup(t)
	id := f.db(t, "orders-db", "postgres", "18", nil)
	dev := admin
	dev.Role = tenancy.RoleDeveloper
	_, err := f.exec(dev, "service.update_settings", map[string]any{"serviceId": id, "settings": map[string]any{"database": map[string]any{"engine": "postgres", "version": "18", "allowDeveloperTunnel": true}}})
	if err == nil || !strings.Contains(err.Error(), "database") {
		t.Fatalf("update_settings on a database = %v", err)
	}
	if _, err := f.exec(dev, "service.set_group", map[string]any{"serviceId": id}); err == nil {
		t.Fatal("set_group on a database was allowed")
	}
}

// VariableNames says, without reading a value, the names Automatic fills
// in for each linked database (#115), with PostgreSQL, MySQL and Redis
// linked in turn.
func TestVariableNames_AgreeWithAutomatic(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	main := f.db(t, "orders-db", "postgres", "18", nil)
	analytics := f.db(t, "analytics", "postgres", "18", nil)
	stats := f.db(t, "statsdb", "mysql", "8.4", nil)
	cache := f.db(t, "cache", "redis", "8", nil)
	for _, d := range []uuid.UUID{analytics, stats, cache, main} {
		f.must(t, admin, "database.link", map[string]any{"databaseId": d, "serviceIds": []uuid.UUID{f.web}})
	}
	names, err := databases.VariableNames(ctx, f.pool, f.ws, f.web)
	if err != nil {
		t.Fatal(err)
	}
	want := map[uuid.UUID]string{analytics: "DATABASE_URL", stats: "DATABASE_URL_STATSDB", cache: "REDIS_URL", main: "DATABASE_URL_ORDERS_DB"}
	if !maps.Equal(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	web, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	auto, err := databases.Automatic(f.box)(ctx, f.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if auto[n].Value == "" {
			t.Fatalf("Automatic has no %s: %v", n, slices.Collect(maps.Keys(auto)))
		}
	}
}

// #1494 item 7: a new plain PostgreSQL database names its Debian release,
// so its minor updates follow 18-trixie and never change the C library
// under its data.
func TestDatabaseCreate_PlainPostgresIsPinnedToItsRelease(t *testing.T) {
	f := setup(t)
	id := f.db(t, "plain-db", "postgres", "18", nil)
	s, err := services.Get(context.Background(), f.pool, admin, f.ws, id)
	if err != nil || s.Image != "postgres" || s.Tag != "18-trixie" {
		t.Fatalf("a new PostgreSQL database runs %s:%s (%v), want postgres:18-trixie", s.Image, s.Tag, err)
	}
}
