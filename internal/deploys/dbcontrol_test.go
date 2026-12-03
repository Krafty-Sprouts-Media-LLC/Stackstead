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
	if _, err := f.call(admin, "database.stop", map[string]any{"databaseId": db}); err != nil {
		t.Fatal(err)
	}
	set, live := f.settingsOf(t, db)
	if set["paused"] != true || live["paused"] != true {
		t.Fatalf("paused = %v / %v, want held stopped in both, so a deploy keeps it stopped", set["paused"], live["paused"])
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
