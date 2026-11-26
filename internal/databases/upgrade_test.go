// Tests for a major version tried on a copy (task 10): owners only, only
// forward, only a database that has started, one at a time; the try runs in
// the background and its result, never a row, reaches Activity; what the
// comparison calls a difference.
package databases_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type fakeRehearser struct {
	got []databases.Target
	res databases.Rehearsal
}

func (f *fakeRehearser) RehearseUpgrade(_ context.Context, _, _ uuid.UUID, to databases.Target) databases.Rehearsal {
	f.got = append(f.got, to)
	return f.res
}

func (f *fixture) start(t *testing.T, id uuid.UUID) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `update services set live_image = image, live_tag = tag, live_settings = settings, status = 'running' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) rehearse(a actions.Actor, action string, id uuid.UUID, version string) (databases.RehearsalStart, error) {
	raw, _ := json.Marshal(map[string]any{"databaseId": id, "version": version})
	out, err := f.reg.Execute(context.Background(), action, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	st, _ := out.(databases.RehearsalStart)
	return st, err
}

func lastActivity(t *testing.T, f *fixture) string {
	t.Helper()
	var s string
	_ = f.pool.QueryRow(context.Background(), `select summary from activity order by id desc limit 1`).Scan(&s)
	return s
}

func TestUpgradeMajorIsTriedOnACopyFirst(t *testing.T) {
	f := setup(t)
	owner := admin
	owner.Role = tenancy.RoleOwner
	id := f.db(t, "orders-db", "postgres", "17", map[string]any{"extensions": []string{"pgvector"}})

	if _, err := f.rehearse(owner, "database.upgrade", id, "18"); err == nil || !strings.Contains(err.Error(), "has not started yet") {
		t.Fatalf("before it started = %v", err)
	}
	f.start(t, id)
	if _, err := f.rehearse(admin, "database.upgrade.rehearse", id, "18"); err == nil {
		t.Fatal("an admin tried an upgrade")
	}
	if _, err := f.rehearse(owner, "database.upgrade", id, "16"); err == nil || !strings.Contains(err.Error(), "cannot move back") {
		t.Fatalf("downgrade = %v", err)
	}
	if _, err := f.rehearse(owner, "database.upgrade", id, "17"); err == nil || !strings.Contains(err.Error(), "already runs version 17") {
		t.Fatalf("same version = %v", err)
	}

	st, err := f.rehearse(owner, "database.upgrade", id, "18")
	if err != nil {
		t.Fatal(err)
	}
	if st.To != (databases.Target{Version: "18", Image: "pgvector/pgvector:pg18", DataPath: "/var/lib/postgresql"}) || st.From != "17" || st.Name != "orders-db" {
		t.Fatalf("start = %+v", st)
	}
	if _, err := f.rehearse(owner, "database.upgrade.rehearse", id, "18"); err == nil || !strings.Contains(err.Error(), "already being tried") {
		t.Fatalf("a second try at once = %v", err)
	}
	if got := lastActivity(t, f); !strings.Contains(got, "Trying PostgreSQL 18 on a copy of orders-db") {
		t.Fatalf("activity = %s", got)
	}
	run, _ := databases.LatestUpgrade(context.Background(), f.pool, f.ws, id)
	if run == nil || run.State != databases.RunRunning || run.From != "17" || run.To != "18" {
		t.Fatalf("run = %+v", run)
	}

	// The try fails on a difference: it says what, and nothing live changed.
	r := &fakeRehearser{res: databases.Rehearsal{State: databases.RunFailed, RowsMatch: false, Tables: 2,
		Differences: []string{"table tasks has 2999 rows after the move, 3000 before"}}}
	u := &databases.Upgrades{Pool: f.pool, Rehearse: r}
	u.RunRehearsal(context.Background(), st)
	if len(r.got) != 1 || r.got[0].Image != "pgvector/pgvector:pg18" {
		t.Fatalf("rehearsed %+v", r.got)
	}
	run, _ = databases.LatestUpgrade(context.Background(), f.pool, f.ws, id)
	if run.State != databases.RunFailed || run.RowsMatch || len(run.Differences) != 1 || run.EndedAt == nil {
		t.Fatalf("run = %+v", run)
	}
	if got := lastActivity(t, f); got != "PostgreSQL 18 tried on a copy of orders-db did not match: table tasks has 2999 rows after the move, 3000 before. Nothing live changed." {
		t.Fatalf("activity = %s", got)
	}
	var version string
	_ = f.pool.QueryRow(context.Background(), `select settings->'database'->>'version' from services where id = $1`, id).Scan(&version)
	if version != "17" {
		t.Fatalf("the database's version changed to %s", version)
	}

	// Once that one ended, another may start; it passes.
	st, err = f.rehearse(owner, "database.upgrade.rehearse", id, "18")
	if err != nil {
		t.Fatal(err)
	}
	r.res = databases.Rehearsal{State: databases.RunPassed, RowsMatch: true, QueriesMatch: true, Tables: 12, TookMs: 185000}
	u.RunRehearsal(context.Background(), st)
	if got := lastActivity(t, f); got != "PostgreSQL 18 tried on a copy of orders-db: the same rows in all 12 tables and the same answers. The move took about 3 minutes. Nothing live changed." {
		t.Fatalf("activity = %s", got)
	}
	run, _ = databases.LatestUpgrade(context.Background(), f.pool, f.ws, id)
	if run.State != databases.RunPassed || !run.RowsMatch || !run.QueriesMatch || run.TookMs != 185000 || run.Tables != 12 {
		t.Fatalf("run = %+v", run)
	}
}

func TestUpgradeTryNotStartedWithoutRoom(t *testing.T) {
	f := setup(t)
	owner := admin
	owner.Role = tenancy.RoleOwner
	id := f.db(t, "orders-db", "postgres", "16", nil)
	f.start(t, id)
	st, err := f.rehearse(owner, "database.upgrade.rehearse", id, "17")
	if err != nil {
		t.Fatal(err)
	}
	u := &databases.Upgrades{Pool: f.pool, Rehearse: &fakeRehearser{res: databases.Rehearsal{State: databases.RunSkipped,
		Reason: "main-01 needs 2.4 GB free, has 1.0 GB."}}}
	u.RunRehearsal(context.Background(), st)
	if got := lastActivity(t, f); got != "Could not try PostgreSQL 17 on a copy of orders-db: main-01 needs 2.4 GB free, has 1.0 GB. Nothing live changed." {
		t.Fatalf("activity = %s", got)
	}
}

func TestUpgradeTryLeftByARestartEnds(t *testing.T) {
	f := setup(t)
	owner := admin
	owner.Role = tenancy.RoleOwner
	id := f.db(t, "orders-db", "postgres", "16", nil)
	f.start(t, id)
	if _, err := f.rehearse(owner, "database.upgrade.rehearse", id, "17"); err != nil {
		t.Fatal(err)
	}
	(&databases.Upgrades{Pool: f.pool}).CleanLeftovers(context.Background())
	run, _ := databases.LatestUpgrade(context.Background(), f.pool, f.ws, id)
	if run.State != databases.RunFailed || !strings.Contains(run.Reason, "restarted") {
		t.Fatalf("run = %+v", run)
	}
	if _, err := f.rehearse(owner, "database.upgrade.rehearse", id, "17"); err != nil {
		t.Fatalf("after the leftover ended = %v", err)
	}
}

func TestUpgradeRedisHasNoMajorVersions(t *testing.T) {
	f := setup(t)
	owner := admin
	owner.Role = tenancy.RoleOwner
	id := f.db(t, "cache", "redis", "8", nil)
	f.start(t, id)
	if _, err := f.rehearse(owner, "database.upgrade.rehearse", id, "9"); err == nil || !strings.Contains(err.Error(), "only PostgreSQL") {
		t.Fatalf("redis = %v", err)
	}
}

func n(v int64) *int64 { return &v }

func TestCompareChecks(t *testing.T) {
	before := &proto.DBCheck{
		Tables: []proto.DBCheckTable{
			{Name: "billing.prices", Columns: "sku text, amount real", Indexes: 1, Rows: 2},
			{Name: "tasks", Columns: "id integer, note text", Indexes: 2, Rows: 3000, Hash: "aa"},
			{Name: "users", Columns: "id integer", Indexes: 1, Rows: 1, Hash: "bb"},
		},
		Sequences: []proto.DBCheckSeq{{Name: "spare"}, {Name: "tasks_id_seq", Last: n(3000)}},
		Views:     1,
	}
	same := *before
	if rows, answers, diffs := databases.CompareChecks(before, &same); !rows || !answers || len(diffs) != 0 {
		t.Fatalf("same = %v %v %v", rows, answers, diffs)
	}

	after := &proto.DBCheck{
		Tables: []proto.DBCheckTable{
			{Name: "billing.prices", Columns: "sku text, amount real", Indexes: 1, Rows: 2},
			{Name: "tasks", Columns: "id integer, note text", Indexes: 1, Rows: 3000, Hash: "ab"},
			{Name: "zeta", Columns: "id integer", Rows: 0},
		},
		Sequences: []proto.DBCheckSeq{{Name: "spare", Last: n(1)}, {Name: "tasks_id_seq", Last: n(3000)}},
		Views:     0,
	}
	rows, answers, diffs := databases.CompareChecks(before, after)
	want := []string{
		"table tasks has the same 3000 rows, but their contents differ",
		"table tasks has 1 indexes after the move, 2 before",
		"table users is missing after the move (1 rows before)",
		"table zeta is only there after the move",
		"sequence spare is at 1 after the move, unused before",
		"0 views after the move, 1 before",
	}
	if rows || answers || strings.Join(diffs, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows %v answers %v diffs:\n%s", rows, answers, strings.Join(diffs, "\n"))
	}

	// Only the contents differ: the rows match, the answers do not.
	c := *before
	c.Tables = append([]proto.DBCheckTable(nil), before.Tables...)
	c.Tables[2].Hash = "cc"
	if rows, answers, _ := databases.CompareChecks(before, &c); !rows || answers {
		t.Fatalf("contents only = %v %v", rows, answers)
	}
}
