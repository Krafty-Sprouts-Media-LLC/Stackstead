// Tests for a major version tried on a copy (task 10): owners only, only
// forward, only a database that has started, one at a time; the try runs in
// the background and its result, never a row, reaches Activity; what the
// comparison calls a difference.
package databases_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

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

// recentActivity is the last n summaries, oldest first.
func recentActivity(t *testing.T, f *fixture, n int) []string {
	t.Helper()
	rows, err := f.pool.Query(context.Background(), `select summary from (select id, summary from activity order by id desc limit $1) a order by id`, n)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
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
	if st.To != (databases.Target{Version: "18", Image: "pgvector/pgvector:pg18-trixie", DataPath: "/var/lib/postgresql"}) || st.From != "17" || st.Name != "orders-db" {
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
	if len(r.got) != 1 || r.got[0].Image != "pgvector/pgvector:pg18-trixie" {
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

type fakeUpgrader struct {
	res     databases.UpgradeResult
	back    []databases.UpgradeDetail
	backErr error
	removed []string
	started [][]uuid.UUID
}

func (f *fakeUpgrader) StartParts(_ context.Context, _ uuid.UUID, apps []uuid.UUID) error {
	f.started = append(f.started, apps)
	return nil
}

func (f *fakeUpgrader) UpgradeDatabase(_ context.Context, _, _ uuid.UUID, _ databases.Target, _ uuid.UUID, _ databases.UserMaker, done func(int, databases.UpgradeDetail)) databases.UpgradeResult {
	last := 4
	if f.res.State != databases.RunPassed {
		last = f.res.Step - 1
	}
	for step := 1; step <= last; step++ {
		done(step, f.res.Detail)
	}
	return f.res
}

func (f *fakeUpgrader) GoBack(_ context.Context, _, _ uuid.UUID, d databases.UpgradeDetail, _ databases.UserMaker) error {
	f.back = append(f.back, d)
	return f.backErr
}

func (f *fakeUpgrader) RemoveVolume(_ context.Context, _, _ uuid.UUID, v string) error {
	f.removed = append(f.removed, v)
	return nil
}

type noUsers struct{}

func (noUsers) RemakeUsers(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (noUsers) ProveUsers(context.Context, uuid.UUID, uuid.UUID) error  { return nil }

func (f *fixture) upgradeCall(a actions.Actor, action string, in map[string]any) (any, error) {
	raw, _ := json.Marshal(in)
	return f.reg.Execute(context.Background(), action, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
}

func TestUpgradeNowOnlyAfterAPassedTry(t *testing.T) {
	f := setup(t)
	owner := admin
	owner.Role = tenancy.RoleOwner
	id := f.db(t, "orders-db", "postgres", "17", nil)
	f.start(t, id)
	in := map[string]any{"databaseId": id, "version": "18"}
	if _, err := f.upgradeCall(owner, "database.upgrade.run", in); err == nil || !strings.Contains(err.Error(), "on a copy of orders-db first") {
		t.Fatalf("before a try = %v", err)
	}
	u := &databases.Upgrades{Pool: f.pool, Rehearse: &fakeRehearser{res: databases.Rehearsal{State: databases.RunFailed, Differences: []string{"x"}}},
		Upgrade: &fakeUpgrader{}, Users: noUsers{}}
	st, _ := f.rehearse(owner, "database.upgrade.rehearse", id, "18")
	u.RunRehearsal(context.Background(), st)
	if _, err := f.upgradeCall(owner, "database.upgrade.run", in); err == nil {
		t.Fatal("upgraded after a failed try")
	}
	u.Rehearse = &fakeRehearser{res: databases.Rehearsal{State: databases.RunPassed, RowsMatch: true, QueriesMatch: true, Tables: 3, TookMs: 4 * 60000}}
	st, _ = f.rehearse(owner, "database.upgrade.rehearse", id, "18")
	u.RunRehearsal(context.Background(), st)
	if _, err := f.upgradeCall(admin, "database.upgrade.run", in); err == nil {
		t.Fatal("an admin upgraded")
	}
	// #1507 review: not while a deploy of it is queued; it would run mid-move.
	dep := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, tag, status, started_by)
		values ($1, $2, $3, $4, $5, 'registry', 'x', 'queued', 'Registry watch')`, dep, f.ws, f.env, id, []uuid.UUID{id}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.upgradeCall(owner, "database.upgrade.run", in); err == nil || !strings.Contains(err.Error(), "A deploy of orders-db is under way") {
		t.Fatalf("with a deploy queued = %v", err)
	}
	if _, err := f.pool.Exec(context.Background(), `update deployments set status = 'succeeded' where id = $1`, dep); err != nil {
		t.Fatal(err)
	}
	// Nor while a restore is putting data back into it.
	store, rs := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(context.Background(), `insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed)
		values ($1, $2, 'b', 'https://s3.example.com', 'b', 'k', '\x00')`, store, f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(context.Background(), `insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, created_at, updated_at, test)
		values ($1, $2, $3, $4, now(), '{volumes}', 'applying', now(), now(), false)`, rs, f.ws, id, store); err != nil {
		t.Fatal(err)
	}
	if _, err := f.upgradeCall(owner, "database.upgrade.run", in); err == nil || !strings.Contains(err.Error(), "is being restored") {
		t.Fatalf("with a restore applying = %v", err)
	}
	if _, err := f.pool.Exec(context.Background(), `update restores set state = 'applied' where id = $1`, rs); err != nil {
		t.Fatal(err)
	}
	out, err := f.upgradeCall(owner, "database.upgrade.run", in)
	if err != nil {
		t.Fatal(err)
	}
	up := out.(databases.UpgradeStart)
	if up.Minutes != 8 || up.To.Version != "18" {
		t.Fatalf("start = %+v", up)
	}
	if got := lastActivity(t, f); got != "Upgrading orders-db to PostgreSQL 18: the parts that use it stop until it is done, back in about 8 minutes. The old data is kept for 7 days." {
		t.Fatalf("activity = %s", got)
	}
	if _, err := f.upgradeCall(owner, "database.upgrade.run", in); err == nil || !strings.Contains(err.Error(), "already being") {
		t.Fatalf("a second upgrade at once = %v", err)
	}
	if _, err := f.upgradeCall(owner, "database.upgrade.back", map[string]any{"databaseId": id}); err == nil {
		t.Fatal("went back while it upgrades")
	}

	det := databases.UpgradeDetail{OldVersion: "17", NewVersion: "18", OldOnServer: "vol-old", NewOnServer: "vol-new", AppNames: []string{"web"},
		Safety: "a snapshot taken at 14:02 UTC"}
	u.Upgrade = &fakeUpgrader{res: databases.UpgradeResult{State: databases.RunPassed, Tables: 3, Detail: det}}
	u.RunUpgrade(context.Background(), up)
	// Each step is in Activity, then the end.
	steps := recentActivity(t, f, 5)
	want := []string{
		"Upgrading orders-db to PostgreSQL 18: step 1 of 5 done, the snapshot, with the parts stopped: web stopped; a snapshot taken at 14:02 UTC.",
		"Upgrading orders-db to PostgreSQL 18: step 2 of 5 done, starting the new version: PostgreSQL 18 started on a new volume, out of sight.",
		"Upgrading orders-db to PostgreSQL 18: step 3 of 5 done, the move: the data moved to PostgreSQL 18.",
		"Upgrading orders-db to PostgreSQL 18: step 4 of 5 done, the checks: the same rows and answers on both.",
	}
	for i, w := range want {
		if steps[i] != w {
			t.Fatalf("step %d = %q", i+1, steps[i])
		}
	}
	if got := lastActivity(t, f); !strings.HasPrefix(got, "Upgraded orders-db to PostgreSQL 18: the same rows in all 3 tables and the same answers, and web started again") {
		t.Fatalf("activity = %s", got)
	}
	run, _ := databases.LatestUpgrade(context.Background(), f.pool, f.ws, id)
	if run.Kind != "upgrade" || run.State != databases.RunPassed || run.KeptUntil == nil || run.CanGoBack != true {
		t.Fatalf("run = %+v", run)
	}

	// Go back, within 7 days: once.
	out, err = f.upgradeCall(owner, "database.upgrade.back", map[string]any{"databaseId": id})
	if err != nil {
		t.Fatal(err)
	}
	gb := out.(databases.GoBackStart)
	if got := lastActivity(t, f); !strings.Contains(got, "Going back to PostgreSQL 17 for orders-db: anything written since the upgrade at") {
		t.Fatalf("activity = %s", got)
	}
	if _, err := f.upgradeCall(owner, "database.upgrade.back", map[string]any{"databaseId": id}); err == nil {
		t.Fatal("went back twice")
	}
	// No upgrade while it goes back (#1510 item 7).
	if _, err := f.upgradeCall(owner, "database.upgrade.run", in); err == nil || !strings.Contains(err.Error(), "is going back to its earlier version now") {
		t.Fatalf("an upgrade while it goes back = %v", err)
	}
	fu := u.Upgrade.(*fakeUpgrader)
	fu.backErr = errors.New("PostgreSQL 17 did not start")
	u.RunGoBack(context.Background(), gb)
	if got := lastActivity(t, f); got != "Could not go back to PostgreSQL 17 for orders-db: PostgreSQL 17 did not start. It stays on PostgreSQL 18." {
		t.Fatalf("activity = %s", got)
	}
	// A failed going back may be tried again.
	out, err = f.upgradeCall(owner, "database.upgrade.back", map[string]any{"databaseId": id})
	if err != nil {
		t.Fatal(err)
	}
	fu.backErr = nil
	u.RunGoBack(context.Background(), out.(databases.GoBackStart))
	if got := lastActivity(t, f); got != "Went back to PostgreSQL 17 for orders-db, on the data it had at the upgrade." {
		t.Fatalf("activity = %s", got)
	}

	// After 7 days the volume no longer used goes: the new one, since it went back.
	if err := u.Clean(context.Background(), time.Now().Add(databases.KeepOldFor+time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(fu.removed) != 1 || fu.removed[0] != "vol-new" {
		t.Fatalf("removed %v", fu.removed)
	}
	if err := u.Clean(context.Background(), time.Now().Add(databases.KeepOldFor+2*time.Hour)); err != nil || len(fu.removed) != 1 {
		t.Fatalf("cleaned twice: %v %v", fu.removed, err)
	}
}

func TestUpgradeLeftByARestartIsUndone(t *testing.T) {
	f := setup(t)
	owner := admin
	owner.Role = tenancy.RoleOwner
	id := f.db(t, "orders-db", "postgres", "17", nil)
	f.start(t, id)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `insert into database_upgrade_runs (id, workspace_id, database_id, kind, from_version, to_version, state, detail)
		values ($1, $2, $3, 'upgrade', '17', '18', 'running', '{"oldImage":"postgres:17","oldVersion":"17","newOnServer":"vol-new"}')`,
		uuid.Must(uuid.NewV7()), f.ws, id); err != nil {
		t.Fatal(err)
	}
	fu := &fakeUpgrader{}
	(&databases.Upgrades{Pool: f.pool, Upgrade: fu, Users: noUsers{}}).CleanLeftovers(ctx)
	if len(fu.back) != 1 || fu.back[0].OldImage != "postgres:17" || len(fu.removed) != 1 || fu.removed[0] != "vol-new" {
		t.Fatalf("back %v removed %v", fu.back, fu.removed)
	}
	run, _ := databases.LatestUpgrade(ctx, f.pool, f.ws, id)
	if run.State != databases.RunFailed || !strings.Contains(run.Reason, "so it was undone") {
		t.Fatalf("run = %+v", run)
	}
}

// #1507 review: an upgrade a restart left after its parts started on the
// new version is not undone (they may have written there): it stands, its
// parts start, and Go back stays open.
func TestUpgradeLeftByARestartAfterThePartsStartedStands(t *testing.T) {
	f := setup(t)
	id := f.db(t, "orders-db", "postgres", "17", nil)
	f.start(t, id)
	ctx := context.Background()
	app := uuid.Must(uuid.NewV7())
	detail := `{"oldImage":"postgres:17","oldVersion":"17","newVersion":"18","newOnServer":"vol-new","oldOnServer":"vol-old","started":true,"apps":["` +
		app.String() + `"],"appNames":["orders"]}`
	if _, err := f.pool.Exec(ctx, `insert into database_upgrade_runs (id, workspace_id, database_id, kind, from_version, to_version, state, detail)
		values ($1, $2, $3, 'upgrade', '17', '18', 'running', $4)`, uuid.Must(uuid.NewV7()), f.ws, id, detail); err != nil {
		t.Fatal(err)
	}
	fu := &fakeUpgrader{}
	(&databases.Upgrades{Pool: f.pool, Upgrade: fu, Users: noUsers{}}).CleanLeftovers(ctx)
	if len(fu.back) != 0 || len(fu.removed) != 0 {
		t.Fatalf("undone: back %v removed %v", fu.back, fu.removed)
	}
	if len(fu.started) != 1 || len(fu.started[0]) != 1 || fu.started[0][0] != app {
		t.Fatalf("started %v", fu.started)
	}
	run, _ := databases.LatestUpgrade(ctx, f.pool, f.ws, id)
	if run.State != databases.RunPassed || !strings.Contains(run.Reason, "restarted at its end") {
		t.Fatalf("run = %+v", run)
	}
	var open bool
	_ = f.pool.QueryRow(ctx, `select kept_until > now() from database_upgrade_runs where database_id = $1`, id).Scan(&open)
	if !open {
		t.Fatal("Go back is not open")
	}
}

// #1507 review: Go back is refused while an upgrade of the database runs,
// whatever page or call asks for it.
func TestGoBackIsRefusedDuringAnUpgrade(t *testing.T) {
	f := setup(t)
	owner := admin
	owner.Role = tenancy.RoleOwner
	id := f.db(t, "orders-db", "postgres", "17", nil)
	f.start(t, id)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `insert into database_upgrade_runs (id, workspace_id, database_id, kind, from_version, to_version, state, detail, ended_at, kept_until)
		values ($1, $2, $3, 'upgrade', '16', '17', 'passed', '{"oldImage":"postgres:16","oldVersion":"16"}', now(), now() + interval '6 days'),
		       ($4, $2, $3, 'upgrade', '17', '18', 'running', '{}', null, null)`,
		uuid.Must(uuid.NewV7()), f.ws, id, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}
	_, err := f.upgradeCall(owner, "database.upgrade.back", map[string]any{"databaseId": id})
	if err == nil || !strings.Contains(err.Error(), "is being upgraded now") {
		t.Fatalf("err = %v", err)
	}
}

// #96 (decision 0020 section 5): MariaDB moves up to a newer line it runs,
// tried on a copy first, then moved; never down or sideways. MySQL runs one
// line, so it has none to move to.
func TestUpgradeMariaDBToANewerLine(t *testing.T) {
	f := setup(t)
	owner := admin
	owner.Role = tenancy.RoleOwner
	id := f.db(t, "shop-db", "mariadb", "11.8", nil)
	f.start(t, id)
	for v, words := range map[string]string{
		"11.8": "already runs MariaDB 11.8",
		"11.4": "cannot move back to an older line",
		"10.6": "MariaDB 10.6 is not offered",
	} {
		if _, err := f.rehearse(owner, "database.upgrade.rehearse", id, v); err == nil || !strings.Contains(err.Error(), words) {
			t.Fatalf("to %s = %v", v, err)
		}
	}
	my := f.db(t, "orders-my", "mysql", "8.4", nil)
	f.start(t, my)
	if _, err := f.rehearse(owner, "database.upgrade.rehearse", my, "9.7"); err == nil || !strings.Contains(err.Error(), "no newer line to move to") {
		t.Fatalf("mysql = %v", err)
	}

	r := &fakeRehearser{res: databases.Rehearsal{State: databases.RunPassed, RowsMatch: true, QueriesMatch: true, Tables: 4, TookMs: 60000}}
	u := &databases.Upgrades{Pool: f.pool, Rehearse: r, Upgrade: &fakeUpgrader{}, Users: noUsers{}}
	st, err := f.rehearse(owner, "database.upgrade.rehearse", id, "12.3")
	if err != nil {
		t.Fatal(err)
	}
	want := databases.Target{Version: "12.3", Image: "mariadb:12.3", DataPath: "/var/lib/mysql", Engine: "mariadb"}
	if st.To != want {
		t.Fatalf("target = %+v", st.To)
	}
	if got := lastActivity(t, f); got != "Trying MariaDB 12.3 on a copy of shop-db: its newest backup restored on 11.8 and on 12.3, then compared. Nothing live changes." {
		t.Fatalf("activity = %s", got)
	}
	u.RunRehearsal(context.Background(), st)
	if got := lastActivity(t, f); !strings.HasPrefix(got, "MariaDB 12.3 tried on a copy of shop-db: the same rows in all 4 tables") {
		t.Fatalf("activity = %s", got)
	}
	out, err := f.upgradeCall(owner, "database.upgrade.run", map[string]any{"databaseId": id, "version": "12.3"})
	if err != nil {
		t.Fatal(err)
	}
	up := out.(databases.UpgradeStart)
	if up.To != want {
		t.Fatalf("start = %+v", up)
	}
	if got := lastActivity(t, f); got != "Upgrading shop-db to MariaDB 12.3: the parts that use it stop until it is done, back in about 2 minutes. The old data is kept for 7 days." {
		t.Fatalf("activity = %s", got)
	}
	u.Upgrade = &fakeUpgrader{res: databases.UpgradeResult{State: databases.RunPassed, Tables: 4,
		Detail: databases.UpgradeDetail{Engine: "mariadb", OldVersion: "11.8", NewVersion: "12.3", AppNames: []string{"shop"},
			Safety: "its files are copied, and the old ones kept as they were for 7 days"}}}
	u.RunUpgrade(context.Background(), up)
	steps := recentActivity(t, f, 5)
	wantSteps := []string{
		"Upgrading shop-db to MariaDB 12.3: step 1 of 5 done, stopping the parts and checking the database: shop stopped; its files are copied, and the old ones kept as they were for 7 days.",
		"Upgrading shop-db to MariaDB 12.3: step 2 of 5 done, copying its files: its files copied to a new volume, with the database stopped; the old volume is kept as it was.",
		"Upgrading shop-db to MariaDB 12.3: step 3 of 5 done, starting the new line on the copy, which upgrades it: MariaDB 12.3 started on the copy, out of sight, and upgraded it.",
		"Upgrading shop-db to MariaDB 12.3: step 4 of 5 done, the checks: the same rows and answers on both.",
	}
	for i, w := range wantSteps {
		if steps[i] != w {
			t.Fatalf("step %d = %q", i+1, steps[i])
		}
	}
	if got := lastActivity(t, f); !strings.HasPrefix(got, "Upgraded shop-db to MariaDB 12.3: the same rows in all 4 tables") {
		t.Fatalf("activity = %s", got)
	}
}

// #1494 item 7: a plain PostgreSQL database on Debian trixie keeps its
// release across a major upgrade, and one with no release named (made
// before 1.11.4) keeps the plain tag: it is never moved by a guess.
func TestTargetKeepsTheDebianRelease(t *testing.T) {
	pinned := databases.TargetFor(databases.Settings{Engine: databases.Postgres, Version: "17", Base: "trixie"}, "18")
	if pinned.Image != "postgres:18-trixie" {
		t.Fatalf("a pinned database upgrades to %s, want postgres:18-trixie", pinned.Image)
	}
	old := databases.TargetFor(databases.Settings{Engine: databases.Postgres, Version: "17"}, "18")
	if old.Image != "postgres:18" {
		t.Fatalf("a database with no release named upgrades to %s, want postgres:18", old.Image)
	}
}
