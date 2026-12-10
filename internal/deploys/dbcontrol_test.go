// #1034: a database's Memory & CPU, Stop and Start, by admins, each in
// Activity. A change restarts it once; while it is stopped, nothing runs
// and a change waits for its start.
package deploys_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func (f *fixture) settingsOf(t *testing.T, id uuid.UUID) (settings, live map[string]any) {
	t.Helper()
	var a, b []byte
	if err := f.pool.QueryRow(context.Background(), `select settings, live_settings from services where id = $1`, id).Scan(&a, &b); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(a, &settings)
	_ = json.Unmarshal(b, &live)
	return settings, live
}

func desiredHas(d proto.Desired, id uuid.UUID) (proto.DesiredService, bool) {
	for _, s := range d.Services {
		if s.ID == id.String() {
			return s, true
		}
	}
	return proto.DesiredService{}, false
}

func TestDatabaseMemoryAndCPU(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin
	if _, err := f.call(dev, "database.size", map[string]any{"databaseId": db, "memoryBytes": 512 << 20}); err == nil {
		t.Fatal("a developer changed a database's memory")
	}
	if _, err := f.call(admin, "database.size", map[string]any{"databaseId": db, "memoryBytes": 16 << 20}); err == nil || !strings.Contains(err.Error(), "at least") {
		t.Fatalf("16 MB = %v, want refused", err)
	}
	if _, err := f.call(admin, "database.size", map[string]any{"databaseId": db, "memoryBytes": 128 << 20}); err == nil || !strings.Contains(err.Error(), "256 MB") {
		t.Fatalf("128 MB for PostgreSQL = %v, want refused", err)
	}
	out, err := f.call(admin, "database.size", map[string]any{"databaseId": db, "memoryBytes": 512 << 20, "cpu": 1})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	if s, ok := desiredHas(h.lastDesired(), db); !ok || s.MemoryBytes != 512<<20 || s.CPU != 1 {
		t.Fatalf("the server runs it with %+v (found %v), want 512 MB and 1 CPU", s, ok)
	}
	if _, err := f.call(admin, "database.size", map[string]any{"databaseId": db, "memoryBytes": 512 << 20, "cpu": 1}); err == nil {
		t.Fatal("the same memory and CPU were saved again")
	}
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and summary like 'Changed db''s memory and CPU: 512 MB, 1 CPU.%'`, f.ws).Scan(&n)
	if n != 1 {
		t.Fatalf("Activity entries = %d, want 1", n)
	}
}

// A Redis's own memory limit (maxmemory) must fit inside its container's.
func TestRedisMemoryFitsItsLimit(t *testing.T) {
	f := setup(t)
	_, _ = newEngine(t, f)
	rd := oldDatabase(t, f, "cache", "redis")
	if _, err := f.pool.Exec(context.Background(), `update services set settings = jsonb_set(settings, '{database,redis}', '{"maxmemoryBytes": 268435456}') where id = $1`, rd); err != nil {
		t.Fatal(err)
	}
	admin := dev
	admin.Role = tenancy.RoleAdmin
	if _, err := f.call(admin, "database.size", map[string]any{"databaseId": rd, "memoryBytes": 256 << 20}); err == nil || !strings.Contains(err.Error(), "Redis memory limit") {
		t.Fatalf("256 MB for a Redis keeping up to 256 MB = %v, want refused", err)
	}
	if _, err := f.call(admin, "database.size", map[string]any{"databaseId": rd, "memoryBytes": 512 << 20}); err != nil {
		t.Fatalf("512 MB = %v", err)
	}
	// And the other way: Redis may not be told to keep more than fits.
	if _, err := f.call(admin, "database.redis.settings", map[string]any{"databaseId": rd, "maxmemoryBytes": 512 << 20}); err == nil || !strings.Contains(err.Error(), "Raise its memory") {
		t.Fatalf("a Redis limit of 512 MB in 512 MB = %v, want refused", err)
	}
}

func TestDatabaseStopAndStart(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin
	// Deployed once, so its server keeps a record of what runs.
	if d := f.deploy(t, e, deploys.Request{ServiceID: &db, Tag: "18", Trigger: deploys.TriggerDashboard}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %+v", d)
	}
	if _, err := f.call(dev, "database.stop", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("a developer stopped a database")
	}
	// A deploy that ends would run it again: no Stop while one waits or runs.
	queued, err := e.Create(ctx, f.pool, deploys.Request{WorkspaceID: f.ws, ServiceID: &db, Tag: "18", Actor: dev, Trigger: deploys.TriggerDashboard})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(admin, "database.stop", map[string]any{"databaseId": db}); err == nil || !strings.Contains(err.Error(), "being deployed") {
		t.Fatalf("Stop during a deploy = %v", err)
	}
	if _, err := f.pool.Exec(ctx, `update deployments set status = 'cancelled' where id = $1`, queued); err != nil {
		t.Fatal(err)
	}
	// A mark left by an earlier hold (an import, a switch) is not this stop (#1716).
	if _, err := f.pool.Exec(ctx, `update services set settings = settings || '{"held": true}' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(admin, "database.stop", map[string]any{"databaseId": db}); err != nil {
		t.Fatal(err)
	}
	set, live := f.settingsOf(t, db)
	if set["paused"] != true || live["paused"] != true {
		t.Fatalf("paused = %v / %v, want held stopped in both, so a deploy keeps it stopped", set["paused"], live["paused"])
	}
	if set["held"] != nil || live["held"] != nil {
		t.Fatalf("held = %v / %v: stopped by a person, not held by Stackstead", set["held"], live["held"])
	}
	if _, ok := desiredHas(h.lastDesired(), db); ok {
		t.Fatal("the server was still told to run it")
	}
	if _, err := f.call(admin, "database.stop", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("stopped twice")
	}
	// A deploy would wait for it to answer: refused while it is stopped.
	if _, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, ServiceID: &db, Tag: "18", Actor: dev}); err == nil || !strings.Contains(err.Error(), "is stopped") {
		t.Fatalf("a deploy of a stopped database = %v", err)
	}
	// While stopped, a new size waits for its start: no deploy.
	out, err := f.call(admin, "database.size", map[string]any{"databaseId": db, "memoryBytes": 1024 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if out["deploymentId"] != nil {
		t.Fatal("a stopped database was deployed")
	}
	out, err = f.call(admin, "database.start", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("start = %+v %v", d, err)
	}
	set, live = f.settingsOf(t, db)
	if set["paused"] != nil || live["paused"] != nil {
		t.Fatalf("paused after start = %v / %v", set["paused"], live["paused"])
	}
	s, ok := desiredHas(h.lastDesired(), db)
	if !ok || s.MemoryBytes != 1024<<20 {
		t.Fatalf("after start the server runs %+v (found %v), want it with 1 GB", s, ok)
	}
	if _, err := f.call(admin, "database.start", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("started a running database")
	}
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and (summary like 'Stopped db.%' or summary like 'Started db again.%')`, f.ws).Scan(&n)
	if n != 2 {
		t.Fatalf("Activity entries = %d, want 2", n)
	}
}

// #1034 review: Memory & CPU and Start deploy what runs with only the new
// limits; a change staged for the database stays staged, unseen changes do
// not go live.
func TestDatabaseLimitsLeaveStagedChanges(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin
	if d := f.deploy(t, e, deploys.Request{ServiceID: &db, Tag: "18", Trigger: deploys.TriggerDashboard}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %+v", d)
	}
	stage := func() {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `update services set settings = settings || '{"command": ["postgres", "-c", "max_connections=7"]}' where id = $1`, db); err != nil {
			t.Fatal(err)
		}
	}
	runs := func(want int64) {
		t.Helper()
		s, ok := desiredHas(h.lastDesired(), db)
		if !ok || s.MemoryBytes != want || len(s.Command) != 0 {
			t.Fatalf("the server runs %+v (found %v), want %d bytes and no staged command", s, ok, want)
		}
		set, live := f.settingsOf(t, db)
		if set["command"] == nil || live["command"] != nil || live["memoryBytes"] != float64(want) {
			t.Fatalf("staged command %v, live command %v, live memory %v: want the command still staged and the memory live", set["command"], live["command"], live["memoryBytes"])
		}
	}
	stage()
	// A new version staged too: it stays staged (#1034 re-review).
	if _, err := f.pool.Exec(ctx, `update services set tag = '17' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	stagedTag := func() {
		t.Helper()
		var tag, live string
		if err := f.pool.QueryRow(ctx, `select tag, live_tag from services where id = $1`, db).Scan(&tag, &live); err != nil {
			t.Fatal(err)
		}
		if tag != "17" || strings.HasPrefix(live, "17") {
			t.Fatalf("tag %q, live tag %q: want 17 still staged and not live", tag, live)
		}
	}
	out, err := f.call(admin, "database.size", map[string]any{"databaseId": db, "memoryBytes": 512 << 20})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	runs(512 << 20)
	stagedTag()
	// Stopped, a new size, then Start: the same.
	if _, err := f.call(admin, "database.stop", map[string]any{"databaseId": db}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(admin, "database.size", map[string]any{"databaseId": db, "memoryBytes": 1024 << 20}); err != nil {
		t.Fatal(err)
	}
	out, err = f.call(admin, "database.start", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("start = %+v %v", d, err)
	}
	runs(1024 << 20)
	stagedTag()
}

// #1034 review: Stop waits for a backup or a point-in-time base backup of
// the database, so neither is cut off half way.
func TestDatabaseStopWaitsForBackups(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin
	if d := f.deploy(t, e, deploys.Request{ServiceID: &db, Tag: "18", Trigger: deploys.TriggerDashboard}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %+v", d)
	}
	st := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values ($1, $2, 'b', 'https://s3.example.com', 'b', 'k', '\x00')`, st, f.ws); err != nil {
		t.Fatal(err)
	}
	run := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, part, status) values ($1, $2, $3, $4, 'database', 'running')`, run, f.ws, db, st); err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(admin, "database.stop", map[string]any{"databaseId": db}); err == nil || !strings.Contains(err.Error(), "being backed up") {
		t.Fatalf("Stop during a backup = %v", err)
	}
	if _, err := f.pool.Exec(ctx, `update backup_runs set status = 'succeeded' where id = $1`, run); err != nil {
		t.Fatal(err)
	}
	gen := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into pitr_generations (id, workspace_id, service_id, storage_id, timeline, prefix, start_reason, started_at) values ($1, $2, $3, $4, '1', 'p', 'on', now())`, gen, f.ws, db, st); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into pitr_base_backups (id, workspace_id, service_id, generation_id, trigger, status, queued_at) values ($1, $2, $3, $4, 'now', 'running', now())`,
		uuid.Must(uuid.NewV7()), f.ws, db, gen); err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(admin, "database.stop", map[string]any{"databaseId": db}); err == nil || !strings.Contains(err.Error(), "base backup") {
		t.Fatalf("Stop during a base backup = %v", err)
	}
	if _, err := f.pool.Exec(ctx, `update pitr_base_backups set status = 'failed'`); err != nil {
		t.Fatal(err)
	}
	done := databases.Snapshotting(db)
	if _, err := f.call(admin, "database.stop", map[string]any{"databaseId": db}); err == nil || !strings.Contains(err.Error(), "snapshot") {
		t.Fatalf("Stop during a snapshot = %v", err)
	}
	done()
	if _, err := f.call(admin, "database.stop", map[string]any{"databaseId": db}); err != nil {
		t.Fatal(err)
	}
}

// #1683: a database held while Stackstead looks on the server for data an
// earlier run of the stack left is not "stopped": a deploy says it waits for
// the look, and, once the import failed, why it stays held. Telling the
// person to Start it was wrong advice: Start was not what was missing.
func TestDeployOfADatabaseHeldByItsImportSaysSo(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	if _, err := f.pool.Exec(ctx, `update services set settings = settings || '{"paused": true}' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	run := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into mysql_conversions (id, workspace_id, database_id, kind, part_name, state, detail, started_by)
		values ($1, $2, $3, 'import', 'db', 'running', '{}', 'k')`, run, f.ws, db); err != nil {
		t.Fatal(err)
	}
	_, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, ServiceID: &db, Tag: "18", Actor: dev})
	if err == nil || !strings.Contains(err.Error(), "waits while Stackstead looks on the server") || strings.Contains(err.Error(), "Start it again") {
		t.Fatalf("a deploy while its look runs = %v", err)
	}
	if _, err := f.pool.Exec(ctx, `update mysql_conversions set state = 'failed', reason = 'Two volumes held its data.' where id = $1`, run); err != nil {
		t.Fatal(err)
	}
	_, err = e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, ServiceID: &db, Tag: "18", Actor: dev})
	if err == nil || !strings.Contains(err.Error(), "its import failed. Two volumes held its data.") {
		t.Fatalf("a deploy after its import failed = %v", err)
	}
}
