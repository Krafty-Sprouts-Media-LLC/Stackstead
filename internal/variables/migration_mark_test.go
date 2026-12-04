// Tests for migration 00098 (#1249 item 4): 00093 marked as Add an app's a
// value limited to exactly its parts, so one a person made by hand later, so
// limited, was marked too and a part joining the app read it without asking.
// A value is Add an app's only if its id was made when the app was.
package variables_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestMigration_OnlyValuesMadeWithTheAppKeepItsMark(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 97); err != nil {
		t.Fatal(err)
	}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	made := time.Now().Add(-48 * time.Hour).Truncate(time.Microsecond)
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	server, app, env, staging, web := id(), id(), id(), id(), id()
	exec(`insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, server, ws.ID)
	exec(`insert into projects (id, workspace_id, name, created_at) values ($1, $2, 'Shop', $3)`, app, ws.ID, made)
	exec(`insert into environments (id, workspace_id, project_id, name, server_id, created_at) values ($1, $2, $3, 'production', $4, $5), ($6, $2, $3, 'staging', $4, $7)`,
		env, ws.ID, app, server, made, staging, made.Add(24*time.Hour))
	exec(`insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary) values ($1, 'person', 'K', 'app.create', 'project', $2, 'Added the app Shop')`, ws.ID, app.String())
	exec(`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, created_at) values ($1, $2, $3, 'app', 'web', 'x', '1', '{}', $4)`, web, ws.ID, env, made)
	mark := `{"version":1,"forApp":true,"limitedTo":["` + web.String() + `"]}`
	withApp, byHand, oldID, copied := v7At(made.Add(3*time.Second)), v7At(made.Add(2*time.Hour)), uuid.New(), v7At(made.Add(24*time.Hour))
	for _, v := range []struct {
		id   uuid.UUID
		env  uuid.UUID
		name string
	}{{withApp, env, "BETTER_AUTH_URL"}, {byHand, env, "STRIPE_KEY"}, {oldID, env, "OLD"}, {copied, staging, "BETTER_AUTH_URL"}} {
		exec(`insert into variables (id, workspace_id, environment_id, name, next, live) values ($1, $2, $3, $4, $5, $5)`, v.id, ws.ID, v.env, v.name, mark)
	}

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	marked := func(vid uuid.UUID) (next, live bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, `select coalesce((next->>'forApp')::boolean, false), coalesce((live->>'forApp')::boolean, false) from variables where id = $1`, vid).Scan(&next, &live); err != nil {
			t.Fatal(err)
		}
		return
	}
	for _, c := range []struct {
		name string
		id   uuid.UUID
		want bool
	}{
		{"made with the app", withApp, true},
		{"made by hand two hours later", byHand, false},
		{"an id that says no time", oldID, false},
		{"another environment's (a copy keeps the mark)", copied, true},
	} {
		if n, l := marked(c.id); n != c.want || l != c.want {
			t.Errorf("%s: marked next %v live %v, want %v", c.name, n, l, c.want)
		}
	}
}
