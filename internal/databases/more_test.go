package databases_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #733: a second database in a PostgreSQL part, its own address for the
// parts linked to it, and backed up and restored with the part (Ref).
func TestASecondDatabaseIsItsOwnAddress(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.db(t, "orders-db", "postgres", "18", nil)
	// Before its first start: made with it, by its first start.
	out := f.must(t, admin, "database.add", map[string]any{"databaseId": id, "name": "shop"})
	if out["started"] != false {
		t.Fatalf("out = %v", out)
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, id)
	ds, _ := databases.Of(s)
	if !slices.Equal(ds.Databases, []string{"shop"}) {
		t.Fatalf("databases = %v", ds.Databases)
	}
	if r := databases.Ref(id.String(), ds); !slices.Equal(r.Also, []string{"shop"}) || r.Name != "app" {
		t.Fatalf("ref = %+v; the part's backups and restores must name shop", r)
	}
	res, _ := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
	var initdb string
	for _, x := range res.Files {
		if strings.HasPrefix(x.Path, "/docker-entrypoint-initdb.d/") {
			initdb = string(x.Content)
		}
	}
	if !strings.Contains(initdb, `create database "shop" owner "app_data"`) {
		t.Fatalf("the first start does not make shop: files %+v", res.Files)
	}
	dev := admin
	dev.Role = tenancy.RoleDeveloper
	redis := f.db(t, "cache", "redis", "8", nil)
	for _, bad := range []struct {
		who  string
		in   map[string]any
		want string
	}{
		{"admin", map[string]any{"databaseId": id, "name": "shop"}, "already"},
		{"admin", map[string]any{"databaseId": id, "name": "app"}, "already"},
		{"admin", map[string]any{"databaseId": id, "name": "Shop"}, "small letters"},
		{"admin", map[string]any{"databaseId": id, "name": "postgres"}, "PostgreSQL keeps"},
		{"admin", map[string]any{"databaseId": redis, "name": "shop"}, "PostgreSQL"},
		{"developer", map[string]any{"databaseId": id, "name": "blog"}, ""},
	} {
		who := admin
		if bad.who == "developer" {
			who = dev
		}
		_, err := f.exec(who, "database.add", bad.in)
		if err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Fatalf("%v by %s = %v; want refused with %q", bad.in, bad.who, err, bad.want)
		}
	}

	// Linked to shop, web gets its own address beside the main one.
	f.must(t, dev, "database.link", map[string]any{"databaseId": id, "serviceIds": []uuid.UUID{f.web}, "database": "shop"})
	web, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	auto, err := databases.Automatic(f.box)(ctx, f.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(auto["DATABASE_URL_SHOP"].Value, "@orders-db:5432/shop") || !auto["DATABASE_URL_SHOP"].Secret ||
		!strings.HasSuffix(auto["DATABASE_URL"].Value, "@orders-db:5432/app") {
		t.Fatalf("automatic = %v", auto)
	}
	if _, err := f.exec(dev, "database.link", map[string]any{"databaseId": id, "serviceIds": []uuid.UUID{f.web}, "database": "blog"}); err == nil {
		t.Fatal("linked to a database the part does not have")
	}
	// Unlinked from shop only: the main address stays.
	f.must(t, dev, "database.link", map[string]any{"databaseId": id, "serviceIds": []uuid.UUID{f.web}, "database": "shop", "unlink": true})
	auto, _ = databases.Automatic(f.box)(ctx, f.pool, web)
	if _, ok := auto["DATABASE_URL_SHOP"]; ok || auto["DATABASE_URL"].Value == "" {
		t.Fatalf("after unlinking shop: %v", auto)
	}

	// Once started, the server makes it now: the action says where.
	if _, err := f.pool.Exec(ctx, `update services set live_settings = settings where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	out = f.must(t, admin, "database.add", map[string]any{"databaseId": id, "name": "blog"})
	ref, _ := out["ref"].(proto.DBRef)
	if out["started"] != true || out["serverId"] == nil || !slices.Equal(ref.Also, []string{"shop"}) || out["name"] != "blog" {
		t.Fatalf("out = %v", out)
	}
	s, _ = services.Get(ctx, f.pool, admin, f.ws, id)
	if live, _ := databases.Of(services.Service{Kind: s.Kind, Settings: *s.LiveSettings}); !slices.Equal(live.Databases, []string{"shop", "blog"}) {
		t.Fatalf("running databases = %v", live.Databases)
	}
	// The server could not make it: it is taken back, and Activity says so.
	f.must(t, admin, "database.add_failed", map[string]any{"databaseId": id, "name": "blog", "reason": "disk full"})
	s, _ = services.Get(ctx, f.pool, admin, f.ws, id)
	if ds, _ := databases.Of(s); !slices.Equal(ds.Databases, []string{"shop"}) {
		t.Fatalf("after the failure: %v", ds.Databases)
	}
	var said string
	_ = f.pool.QueryRow(ctx, `select summary from activity where action = 'database.add_failed'`).Scan(&said)
	if !strings.Contains(said, "blog") || !strings.Contains(said, "disk full") {
		t.Fatalf("activity = %q", said)
	}
}

// #1463 item 39: a version with words after it is its numbers.
func TestNewerVersionReadsTheNumbers(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"11.8.10", "11.8.10-MariaDB-ubu2404", false}, {"11.8.11", "11.8.10-MariaDB", true},
		{"18.10", "18.9", true}, {"18", "18.0", false},
	} {
		if got := databases.NewerVersion(c.a, c.b); got != c.want {
			t.Errorf("%s after %s = %v", c.a, c.b, got)
		}
	}
}
