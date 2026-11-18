// Tests for a database created with chosen credentials, as the Dokploy
// importer makes them: its own user, database name and password, used by
// its health check and by the address linked services get.
package databases_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// createWith makes a database with chosen credentials in the fixture's
// environment and links it to web.
func (f *fixture) createWith(t *testing.T, name string, d databases.Settings, password string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	env, err := projects.GetEnvironment(ctx, f.pool, admin, f.ws, f.env)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := databases.CreateWith(ctx, tx, f.box, f.ws, env, name, d, password)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	f.must(t, admin, "database.link", map[string]any{"databaseId": id, "serviceIds": []uuid.UUID{f.web}})
	return id
}

func TestCreateWithChosenCredentials(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.createWith(t, "shop-db", databases.Settings{Engine: "postgres", Version: "16", User: "shop", DBName: "shop"}, "p@ss:w/rd")
	db, _ := services.Get(ctx, f.pool, admin, f.ws, id)
	if got := strings.Join(db.Settings.Health.Command, " "); got != "pg_isready -U shop -d shop" {
		t.Fatalf("health check = %q", got)
	}
	res, _ := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
	if res.Env["POSTGRES_USER"] != "shop" || res.Env["POSTGRES_DB"] != "shop" || string(res.Files[0].Content) != "p@ss:w/rd" {
		t.Fatalf("variables = %v, password %q", res.Env, res.Files[0].Content)
	}
	web, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	auto, err := databases.Automatic(f.box)(ctx, f.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	if u := auto["DATABASE_URL"].Value; u != "postgresql://shop:p%40ss%3Aw%2Frd@shop-db:5432/shop" {
		t.Fatalf("DATABASE_URL = %q", u)
	}
}

func TestDefaultStaysApp(t *testing.T) {
	var d databases.Settings
	if databases.PostgresUser(d) != "app" || databases.PostgresDB(d) != "app" {
		t.Fatalf("defaults = %q %q", databases.PostgresUser(d), databases.PostgresDB(d))
	}
	f := setup(t)
	id := f.db(t, "orders-db", "postgres", "17", nil)
	db, _ := services.Get(context.Background(), f.pool, admin, f.ws, id)
	if got := strings.Join(db.Settings.Health.Command, " "); got != "pg_isready -U app -d app" {
		t.Fatalf("health check = %q", got)
	}
}

func TestRedisChosenPassword(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.createWith(t, "cache", databases.Settings{Engine: "redis", Version: "8"}, "kept-from-dokploy")
	res, _ := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
	if len(res.Files) != 1 || !strings.Contains(string(res.Files[0].Content), "requirepass kept-from-dokploy\n") {
		t.Fatalf("redis config = %+v", res.Files)
	}
	web, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	auto, _ := databases.Automatic(f.box)(ctx, f.pool, web)
	if u := auto["REDIS_URL"].Value; u != "redis://:kept-from-dokploy@cache:6379/0" {
		t.Fatalf("REDIS_URL = %q", u)
	}
}

func TestChosenCredentialsRefused(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	env, _ := projects.GetEnvironment(ctx, f.pool, admin, f.ws, f.env)
	for _, c := range []struct {
		d  databases.Settings
		pw string
	}{
		{databases.Settings{Engine: "postgres", Version: "16", User: "bad user"}, "x"},
		{databases.Settings{Engine: "postgres", Version: "16", DBName: "a;drop"}, "x"},
		{databases.Settings{Engine: "postgres", Version: "16"}, ""},
		{databases.Settings{Engine: "postgres", Version: "16"}, "line\nbreak"},
		{databases.Settings{Engine: "redis", Version: "8"}, "has space"},
	} {
		tx, _ := f.pool.Begin(ctx)
		if _, err := databases.CreateWith(ctx, tx, f.box, f.ws, env, "x", c.d, c.pw); err == nil {
			t.Errorf("accepted %+v with password %q", c.d, c.pw)
		}
		_ = tx.Rollback(ctx)
	}
}
