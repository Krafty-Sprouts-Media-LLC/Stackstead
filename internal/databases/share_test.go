package databases_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #2010: a worker linked before parts shared a database gets web's, and its
// own user is granted on it; its own database is left as it is.
func TestShareGivesAnotherPartsDatabase(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	shop := w.db
	_, _ = w.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database}', '{"engine":"mariadb","version":"11.8"}') where id = $1`, shop)
	worker := w.must(t, admin, "service.create", map[string]any{"environmentId": w.env, "name": "worker", "image": "app"})["id"].(uuid.UUID)
	_, _ = w.pool.Exec(ctx, `update services set status = 'running' where id = $1`, worker)
	w.must(t, admin, "database.link", map[string]any{"databaseId": shop, "serviceIds": []uuid.UUID{w.web, worker}})
	_ = w.url(t)
	if s, err := services.Get(ctx, w.pool, admin, w.ws, worker); err != nil {
		t.Fatal(err)
	} else if _, err := databases.Automatic(w.box)(ctx, w.pool, s); err != nil {
		t.Fatal(err)
	}
	if _, err := w.u.MakeForApp(ctx, w.ws, w.web); err != nil {
		t.Fatal(err)
	}
	if _, err := w.u.MakeForApp(ctx, w.ws, worker); err != nil {
		t.Fatal(err)
	}
	links, err := databases.Linked(ctx, w.pool, w.ws, shop)
	if err != nil || len(links) != 2 {
		t.Fatalf("links %+v, %v", links, err)
	}
	dbsOf := map[string][]string{}
	for _, l := range links {
		dbsOf[l.Name] = l.Databases
	}
	if len(dbsOf["web"]) != 1 || len(dbsOf["worker"]) != 1 || dbsOf["web"][0] == dbsOf["worker"][0] {
		t.Fatalf("before: %v", dbsOf)
	}

	dev := admin
	dev.Role = tenancy.RoleDeveloper
	// A developer may not; the same part, or one not linked, is refused.
	if _, err := w.exec(dev, "database.link.share", map[string]any{"databaseId": shop, "serviceId": worker, "from": w.web}); err == nil {
		t.Fatal("a developer shared a database")
	}
	if _, err := w.exec(admin, "database.link.share", map[string]any{"databaseId": shop, "serviceId": worker, "from": worker}); err == nil {
		t.Fatal("shared a part's own database with itself")
	}

	w.h.reset()
	raw, _ := json.Marshal(map[string]any{"databaseId": shop, "serviceId": worker, "from": w.web})
	out, err := w.reg.Execute(ctx, "database.link.share", actions.Call{Actor: admin, WorkspaceID: w.ws, Input: raw})
	if err != nil {
		t.Fatal(err)
	}
	ls := out.(databases.LinkShare)
	if ls.ServiceID != worker || !slices.Equal(ls.Databases, dbsOf["web"]) {
		t.Fatalf("share = %+v", ls)
	}
	if err := w.u.Retry(ctx, w.ws, shop, worker); err != nil {
		t.Fatal(err)
	}
	var dbs []string
	var kept bool
	_ = w.pool.QueryRow(ctx, `select databases, databases_kept from database_links where database_id = $1 and service_id = $2`, shop, worker).Scan(&dbs, &kept)
	if !slices.Equal(dbs, dbsOf["web"]) || !kept {
		t.Fatalf("worker's link = %v kept %v", dbs, kept)
	}
	// The worker's own user is granted on web's database: an ensure, keeping
	// what is there; nothing is dropped.
	ensured := false
	for _, j := range w.h.jobs {
		if j.Op == proto.DBUserDrop {
			t.Errorf("dropped %s", j.User)
		}
		if j.Op == proto.DBUserEnsure && slices.Equal(j.Databases, dbsOf["web"]) && j.KeptDatabases {
			ensured = true
		}
	}
	if !ensured {
		t.Fatalf("no ensure on web's database: %s", w.h.ops())
	}
	// Its next deploy's address names web's database.
	s, _ := services.Get(ctx, w.pool, admin, w.ws, worker)
	auto, err := databases.Automatic(w.box)(ctx, w.pool, s)
	if err != nil || !strings.HasSuffix(auto["DATABASE_URL"].Value, "/"+dbsOf["web"][0]) || auto["MYSQL_DATABASE"].Value != dbsOf["web"][0] {
		t.Fatalf("worker's address = %q / %q, %v", auto["DATABASE_URL"].Value, auto["MYSQL_DATABASE"].Value, err)
	}
	// Again: already shared.
	if _, err := w.exec(admin, "database.link.share", map[string]any{"databaseId": shop, "serviceId": worker, "from": w.web}); err == nil || !strings.Contains(err.Error(), "already uses") {
		t.Fatalf("again = %v", err)
	}
}
