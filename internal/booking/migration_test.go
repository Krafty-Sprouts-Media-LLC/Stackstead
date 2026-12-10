// Tests for migration 00179 (#1619): it adds the booking columns to a
// database that already has services, leaving them null, and goes back down.
package booking_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
)

func TestMigrationAddsBookingsAndGoesBack(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 178); err != nil {
		t.Fatal(err)
	}
	ws, server, p, env, svc := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into workspaces (id, name) values ($1, 'W')`, []any{ws}},
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'apps-01')`, []any{server, ws}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{p, ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws, p, server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, settings) values ($1, $2, $3, 'app', 'web', 'app', '{"memoryBytes": 1073741824}')`, []any{svc, ws, env}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var booked *int64
	if err := pool.QueryRow(ctx, `select booked_bytes from services where id = $1`, svc).Scan(&booked); err != nil || booked != nil {
		t.Fatalf("booked_bytes %v, %v; want null until the first refresh", booked, err)
	}
	if err := db.MigrateDownTo(ctx, pool, 178); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from information_schema.columns where table_name = 'services' and column_name like 'booked%'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d booking columns left after going down, %v", n, err)
	}
	if err := pool.QueryRow(ctx, `select count(*) from services where id = $1`, svc).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the service is gone after going down: %d, %v", n, err)
	}
}
