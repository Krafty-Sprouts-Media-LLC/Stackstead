// Tests for an owner's 15 minutes of changes: owners only, a snapshot first
// (or, over the limit, the owner's word with the newest backup named), each
// statement recorded and never its result, a statement that changes every
// row of a table needs the table's name, and the time ends at 15 minutes, on
// End now, and when the owner's page goes away.
package databases_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// person is a signed-in person with a user row.
func (f *fixture) person(t *testing.T, email string, role tenancy.Role) actions.Actor {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(context.Background(), `insert into users (id, email, password_hash) values ($1, $2, 'x')`, id, email); err != nil {
		t.Fatal(err)
	}
	return actions.Actor{Kind: actions.ActorPerson, UserID: id, Label: email, Role: role}
}

// snapshot records a snapshot of db taken at.
func (f *fixture) snapshot(t *testing.T, db uuid.UUID, at time.Time) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var server uuid.UUID
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	id, err := databases.RecordSnapshot(ctx, f.pool, databases.Snapshot{WorkspaceID: f.ws, DatabaseID: db, ServerID: server,
		Path: "/var/lib/stackstead/snapshots/" + db.String() + "/changes-1.dump", Size: 3 << 20, SHA256: "abc", PGVersion: "18.1", TakenAt: at})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) activity(t *testing.T) []string {
	t.Helper()
	rows, err := f.pool.Query(context.Background(), `select summary from activity where workspace_id = $1 order by id`, f.ws)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func (f *fixture) openWindows(t *testing.T, db uuid.UUID) int {
	t.Helper()
	var n int
	_ = f.pool.QueryRow(context.Background(), `select count(*) from database_change_windows where service_id = $1 and ended_at is null`, db).Scan(&n)
	return n
}

func TestChangesOwnersOnly(t *testing.T) {
	f := setup(t)
	db := f.db(t, "db", "postgres", "18", nil)
	snap := f.snapshot(t, db, time.Now())
	for _, role := range []tenancy.Role{tenancy.RoleAdmin, tenancy.RoleDeveloper} {
		a := f.person(t, string(role)+"@example.com", role)
		if _, err := f.exec(a, "database.changes.start", map[string]any{"databaseId": db, "snapshotId": snap}); err == nil {
			t.Fatalf("%s allowed changes", role)
		}
	}
	if n := f.openWindows(t, db); n != 0 {
		t.Fatalf("%d windows open", n)
	}
	// The checks the handlers use say the same.
	tx, _ := f.pool.Begin(context.Background())
	defer func() { _ = tx.Rollback(context.Background()) }()
	c := actions.Call{Actor: f.person(t, "x@example.com", tenancy.RoleAdmin), WorkspaceID: f.ws}
	if _, err := databases.ChangesTarget(context.Background(), tx, c, db); !errors.Is(err, databases.ErrChangesOwnersOnly) {
		t.Fatalf("admin: %v", err)
	}
}

func TestChangesStartAfterSnapshot(t *testing.T) {
	f := setup(t)
	db := f.db(t, "db", "postgres", "18", nil)
	other := f.db(t, "other", "postgres", "18", nil)
	owner := f.person(t, "o@example.com", tenancy.RoleOwner)

	if _, err := f.exec(owner, "database.changes.start", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("changes started without a snapshot")
	}
	if _, err := f.exec(owner, "database.changes.start", map[string]any{"databaseId": db, "snapshotId": f.snapshot(t, other, time.Now())}); err == nil {
		t.Fatal("another database's snapshot was taken for this one")
	}
	if _, err := f.exec(owner, "database.changes.start", map[string]any{"databaseId": db, "snapshotId": f.snapshot(t, db, time.Now().Add(-2*time.Hour))}); err == nil {
		t.Fatal("an old snapshot was taken for this one")
	}
	// A database under the limit cannot skip the snapshot by saying it is large.
	if _, err := f.exec(owner, "database.changes.start", map[string]any{"databaseId": db, "tooLargeBytes": 1 << 20}); err == nil {
		t.Fatal("changes started without a snapshot on a small database")
	}

	out := f.must(t, owner, "database.changes.start", map[string]any{"databaseId": db, "snapshotId": f.snapshot(t, db, time.Now())})
	until := out["until"].(time.Time)
	if d := time.Until(until); d < 14*time.Minute || d > 15*time.Minute {
		t.Fatalf("until in %v, want 15 minutes", d)
	}
	acts := f.activity(t)
	if last := acts[len(acts)-1]; !strings.Contains(last, "Allowed changes to db for 15 minutes, after a snapshot (3 MB)") {
		t.Fatalf("activity: %q", last)
	}
	// One at a time.
	if _, err := f.exec(owner, "database.changes.start", map[string]any{"databaseId": db, "snapshotId": f.snapshot(t, db, time.Now())}); err == nil {
		t.Fatal("a second window opened")
	}
	other2 := f.person(t, "o2@example.com", tenancy.RoleOwner)
	_, err := f.exec(other2, "database.changes.start", map[string]any{"databaseId": db, "snapshotId": f.snapshot(t, db, time.Now())})
	if err == nil || !strings.Contains(err.Error(), "o@example.com is changing db") {
		t.Fatalf("another owner: %v", err)
	}
}

func TestChangesTooLargeNamesTheBackup(t *testing.T) {
	f := setup(t)
	db := f.db(t, "db", "postgres", "18", nil)
	owner := f.person(t, "o@example.com", tenancy.RoleOwner)
	f.must(t, owner, "database.changes.start", map[string]any{"databaseId": db, "tooLargeBytes": int64(12) << 30})
	acts := f.activity(t)
	last := acts[len(acts)-1]
	if !strings.Contains(last, "without a snapshot: it is 12 GB, too large for one. Going back would use nothing: it has no backup yet") {
		t.Fatalf("activity: %q", last)
	}
	at, err := databases.NewestBackupAt(context.Background(), f.pool, f.ws, db)
	if err != nil || at != nil {
		t.Fatalf("newest backup: %v %v", at, err)
	}
}

func TestChangesRun(t *testing.T) {
	f := setup(t)
	db := f.db(t, "db", "postgres", "18", nil)
	owner := f.person(t, "o@example.com", tenancy.RoleOwner)
	run := func(a actions.Actor, sql, table string) error {
		_, err := f.exec(a, "database.changes.run", map[string]any{"databaseId": db, "sql": sql, "tableName": table})
		return err
	}
	if err := run(owner, "update orders set paid = true where id = 7", ""); err == nil {
		t.Fatal("ran with no changes allowed")
	}
	f.must(t, owner, "database.changes.start", map[string]any{"databaseId": db, "snapshotId": f.snapshot(t, db, time.Now())})

	if err := run(f.person(t, "o2@example.com", tenancy.RoleOwner), "update orders set paid = true where id = 7", ""); err == nil ||
		!strings.Contains(err.Error(), "o@example.com allowed these changes") {
		t.Fatalf("another owner ran: %v", err)
	}
	if err := run(owner, "update orders set paid = true where id = 7; drop table orders", ""); err == nil {
		t.Fatal("two statements ran")
	}
	if err := run(owner, "delete from orders", ""); err == nil || !strings.Contains(err.Error(), "every row of orders") {
		t.Fatalf("no WHERE ran without the name: %v", err)
	}
	if err := run(owner, "delete from orders", "invoices"); err == nil {
		t.Fatal("no WHERE ran with the wrong name")
	}
	if err := run(owner, "delete from orders", "orders"); err != nil {
		t.Fatal(err)
	}
	out := f.must(t, owner, "database.changes.run", map[string]any{"databaseId": db, "sql": "update orders set paid = true where id = 7"})
	if out["serverId"] == nil || out["ref"] == nil {
		t.Fatalf("out: %v", out)
	}
	acts := f.activity(t)
	if last := acts[len(acts)-1]; last != "Changing db (as its owner user, tried first): update orders set paid = true where id = 7" {
		t.Fatalf("activity: %q", last)
	}
}

func TestChangesEnd(t *testing.T) {
	f := setup(t)
	db := f.db(t, "db", "postgres", "18", nil)
	owner := f.person(t, "o@example.com", tenancy.RoleOwner)
	start := func() {
		t.Helper()
		f.must(t, owner, "database.changes.start", map[string]any{"databaseId": db, "snapshotId": f.snapshot(t, db, time.Now())})
	}
	ctx := context.Background()

	// End now.
	start()
	f.must(t, owner, "database.changes.end", map[string]any{"databaseId": db})
	if n := f.openWindows(t, db); n != 0 {
		t.Fatal("still open after End now")
	}
	acts := f.activity(t)
	if last := acts[len(acts)-1]; last != "Changes to db ended: ended by o@example.com. It reads only again." {
		t.Fatalf("activity: %q", last)
	}
	if _, err := f.exec(owner, "database.changes.run", map[string]any{"databaseId": db, "sql": "delete from orders where id = 1"}); err == nil {
		t.Fatal("ran after the end")
	}

	// Still open at 14 minutes, ended at 15.
	start()
	if err := databases.EndRunOutAt(ctx, f.pool, f.reg, time.Now().Add(60*time.Second)); err != nil {
		t.Fatal(err)
	}
	if n := f.openWindows(t, db); n != 1 {
		t.Fatal("ended while open and the page there")
	}
	_, _ = f.pool.Exec(ctx, `update database_change_windows set until = now() - interval '1 second', seen_at = now() where ended_at is null`)
	if err := databases.EndRunOutAt(ctx, f.pool, f.reg, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := f.openWindows(t, db); n != 0 {
		t.Fatal("open past 15 minutes")
	}
	acts = f.activity(t)
	if last := acts[len(acts)-1]; last != "Changes to db ended: 15 minutes passed. It reads only again." {
		t.Fatalf("activity: %q", last)
	}

	// The page went away: no word for over 90 seconds.
	start()
	if err := databases.TouchChanges(ctx, f.pool, actions.Call{Actor: owner, WorkspaceID: f.ws}, db); err != nil {
		t.Fatal(err)
	}
	if err := databases.EndRunOutAt(ctx, f.pool, f.reg, time.Now().Add(80*time.Second)); err != nil {
		t.Fatal(err)
	}
	if n := f.openWindows(t, db); n != 1 {
		t.Fatal("ended while the page was there")
	}
	if err := databases.EndRunOutAt(ctx, f.pool, f.reg, time.Now().Add(100*time.Second)); err != nil {
		t.Fatal(err)
	}
	if n := f.openWindows(t, db); n != 0 {
		t.Fatal("open after the page went away")
	}
	acts = f.activity(t)
	if last := acts[len(acts)-1]; last != "Changes to db ended: the page that allowed them was closed. It reads only again." {
		t.Fatalf("activity: %q", last)
	}
	// Nothing in Activity is a result: only starts, statements and ends.
	for _, a := range acts {
		if strings.Contains(a, "rows") {
			t.Fatalf("a result in Activity: %q", a)
		}
	}
}

func TestReadChange(t *testing.T) {
	for _, c := range []struct {
		sql, table string
		bad        bool
	}{
		{sql: "update orders set paid = true where id = 7"},
		{sql: "UPDATE orders SET paid = true", table: "orders"},
		{sql: "delete from public.orders;", table: "public.orders"},
		{sql: `DELETE FROM "Order Lines"`, table: "Order Lines"},
		{sql: "truncate table orders", table: "orders"},
		{sql: "update orders set note = 'where' ", table: "orders"},
		{sql: "update orders set n = (select max(n) from x where x.id = 1)", table: "orders"},
		{sql: "update orders set n = 1 -- where id = 1\n", table: "orders"},
		{sql: "update orders set n = $$;where$$", table: "orders"},
		{sql: "insert into t (id) values (1) on conflict (id) do update set n = 2"},
		{sql: "with old as (select id from orders where paid) delete from orders where id in (select id from old)"},
		{sql: "select 1; select 2", bad: true},
		{sql: "  ;  ", bad: true},
		{sql: `\! ls`, bad: true},
		{sql: "update t set note = 'a;b' where id = 1"},
		{sql: "update t set note = E'it\\'s; fine' where id = 1"},
	} {
		ch, err := databases.ReadChange(c.sql)
		if (err != nil) != c.bad {
			t.Errorf("%q: err %v", c.sql, err)
			continue
		}
		if ch.Table != c.table {
			t.Errorf("%q: table %q, want %q", c.sql, ch.Table, c.table)
		}
	}
	ch := databases.Change{Table: "public.orders"}
	if !ch.Matches("orders") || !ch.Matches(" public.orders ") || !ch.Matches(`"orders"`) || ch.Matches("order") || ch.Matches("") {
		t.Fatal("matching the typed name")
	}
}
