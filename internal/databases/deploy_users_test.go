// #2086: every engine whose linked apps get a user of their own from the
// start has that user made by a deploy (MakeForApp) and by the minute's loop
// (Tick), and an app's own address is looked for under the variable that
// engine fills. ClickHouse was in neither query in 2.4.0.
package databases_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

var ownUserEngines = map[string][2]string{ // engine -> version, the variable its user is in
	"mariadb": {"12.3", "MYSQL_USER"}, "mysql": {"8.4", "MYSQL_USER"}, "clickhouse": {"26.8", "CLICKHOUSE_USER"},
}

// linked is a database of engine linked to web, whose address was read once,
// as a deploy's plan reads it: the user it names.
func (w *usersWorld) linked(t *testing.T, engine string) (db uuid.UUID, user string) {
	t.Helper()
	ctx := context.Background()
	db = w.fixture.db(t, engine+"-db", engine, ownUserEngines[engine][0], nil)
	_, _ = w.pool.Exec(ctx, `update services set status = 'running' where id = $1`, db)
	w.must(t, admin, "database.link", map[string]any{"databaseId": db, "serviceIds": []uuid.UUID{w.web}})
	web, _ := services.Get(ctx, w.pool, admin, w.ws, w.web)
	auto, err := databases.Automatic(w.box)(ctx, w.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	if user = auto[ownUserEngines[engine][1]].Value; user == "" {
		t.Fatalf("%s: the address names no user: %v", engine, auto)
	}
	return db, user
}

func TestOwnUsersAreMadeByADeployAndByTheLoop(t *testing.T) {
	for engine := range ownUserEngines {
		if !databases.OwnDatabaseEach(engine) {
			t.Fatalf("%s is not an engine with a database for each app", engine)
		}
		t.Run(engine+"/deploy", func(t *testing.T) {
			w := newUsersWorld(t)
			_, user := w.linked(t, engine)
			if _, err := w.u.MakeForApp(context.Background(), w.ws, w.web); err != nil {
				t.Fatal(err)
			}
			if got := w.h.ops(); got != "make "+user {
				t.Fatalf("the deploy's jobs = %q, want make %s", got, user)
			}
		})
		t.Run(engine+"/loop", func(t *testing.T) {
			w := newUsersWorld(t)
			_, user := w.linked(t, engine)
			w.tick(t)
			if got := w.h.ops(); got != "make "+user+", prove "+user {
				t.Fatalf("the loop's jobs = %q, want %s made and proved", got, user)
			}
		})
	}
}

// An app that sets its own DATABASE_URL still gets its ClickHouse user; one
// that sets its own CLICKHOUSE_URL is left alone.
func TestClickHouse_OwnAddressIsItsOwnVariable(t *testing.T) {
	for name, want := range map[string]bool{"DATABASE_URL": true, "CLICKHOUSE_URL": false} {
		w := newUsersWorld(t)
		ctx := context.Background()
		_, user := w.linked(t, "clickhouse")
		var env uuid.UUID
		_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.web).Scan(&env)
		if err := variables.Insert(ctx, w.pool, w.box, w.ws, env, &w.web, name, "http://elsewhere", variables.Meta{Version: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.u.MakeForApp(ctx, w.ws, w.web); err != nil {
			t.Fatal(err)
		}
		if made := strings.Contains(w.h.ops(), "make "+user); made != want {
			t.Errorf("with its own %s: made = %v, want %v (%s)", name, made, want, w.h.ops())
		}
	}
}

// Parts of one program can be given one ClickHouse database, as MariaDB's.
func TestClickHouse_LinkShare(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	db, user := w.linked(t, "clickhouse")
	var env uuid.UUID
	_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.web).Scan(&env)
	jobs := w.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "jobs", "image": "nginx", "tag": "1"})["id"].(uuid.UUID)
	w.must(t, admin, "database.link", map[string]any{"databaseId": db, "serviceIds": []uuid.UUID{jobs}})
	w.must(t, admin, "database.link.share", map[string]any{"databaseId": db, "serviceId": jobs, "from": w.web})
	var dbs []string
	_ = w.pool.QueryRow(ctx, `select databases from database_links where database_id = $1 and service_id = $2`, db, jobs).Scan(&dbs)
	if len(dbs) != 1 || dbs[0] != user {
		t.Fatalf("jobs' database = %v, want web's %s", dbs, user)
	}
}
