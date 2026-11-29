// Tests for turning on going back to any second: the database is set to send
// its changes and deployed again at its version (one restart, where its time
// goes included when it was off), where it sends goes beside the service in
// the desired state and never inside it, and a test copy never sends.
package deploys_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func newArchiveEngine(t *testing.T, f *fixture) (*deploys.Engine, *fakeHelper) {
	t.Helper()
	h := newHelper()
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Archive: func(_ context.Context, _ db.Querier, _ uuid.UUID, s services.Service) ([]proto.Archive, bool) {
			return []proto.Archive{{ServiceID: s.ID.String(), Prefix: "stackstead/wal/x", Wrapped: []byte("wrapped"),
				Repo: proto.Repo{SecretKey: "storage-secret"}}}, databases.ArchiveOn(s)
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	return e, h
}

func turnOnArchive(t *testing.T, f *fixture, e *deploys.Engine, h *fakeHelper, db uuid.UUID) string {
	t.Helper()
	ctx := context.Background()
	admin := dev
	admin.Role = tenancy.RoleAdmin
	out, err := f.call(admin, "database.pitr.on", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	starts := 0
	for _, k := range h.kinds() {
		if k == "start" {
			starts++
		}
	}
	if starts != 1 {
		t.Fatalf("steps = %v, want one start", h.kinds())
	}
	var summary string
	_ = f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'database.pitr.on' order by at desc limit 1`, f.ws).Scan(&summary)
	return summary
}

func TestArchiveTurnOnRestartsOnce(t *testing.T) {
	f := setup(t)
	e, h := newArchiveEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin

	if _, err := f.call(dev, "database.pitr.on", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("a developer turned it on")
	}
	summary := turnOnArchive(t, f, e, h, db)
	// Both were off: one start turns on both.
	if !strings.Contains(summary, "restarts once") || !strings.Contains(summary, "where its time goes") {
		t.Fatalf("activity = %q", summary)
	}
	des := h.lastDesired()
	s0, _ := services.Get(ctx, f.pool, admin, f.ws, db)
	_, set, _ := databases.Running(s0)
	if len(des.Services) != 1 || !proto.ValidTimeline(set.Timeline) || !slices.Equal(des.Services[0].Command, databases.ArchiveCommand(set.Timeline)) {
		t.Fatalf("desired = %+v", des.Services)
	}
	if len(des.Archives) != 1 || des.Archives[0].ServiceID != db.String() {
		t.Fatalf("archives = %+v", des.Archives)
	}
	// Nothing about where it sends, nor the storage secret, is in the service.
	raw, _ := json.Marshal(des.Services[0])
	if strings.Contains(string(raw), "storage-secret") || strings.Contains(string(raw), "wrapped") || strings.Contains(string(raw), "stackstead/wal/x") {
		t.Fatalf("service carries its archive: %s", raw)
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
	if !databases.ArchiveOn(s) || !databases.StatementsOn(s) || s.LiveTag != "18" {
		t.Fatalf("after Turn on: archive %v, statements %v, tag %s", databases.ArchiveOn(s), databases.StatementsOn(s), s.LiveTag)
	}
	if _, err := f.call(admin, "database.pitr.on", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("turned on twice")
	}
	if _, err := f.call(admin, "database.statements.on", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("statements turned on again over archiving")
	}
	redis := oldDatabase(t, f, "cache", "redis")
	if _, err := f.call(admin, "database.pitr.on", map[string]any{"databaseId": redis}); err == nil {
		t.Fatal("Redis turned on")
	}
}

func TestArchiveTurnOnWithStatementsOn(t *testing.T) {
	f := setup(t)
	e, h := newArchiveEngine(t, f)
	db := oldDatabase(t, f, "db", "postgres")
	cmd, _ := json.Marshal(databases.StatementsCommand)
	if _, err := f.pool.Exec(context.Background(), `update services set
		settings = jsonb_set(jsonb_set(settings, '{database,statements}', 'true'), '{command}', $2::jsonb),
		live_settings = jsonb_set(jsonb_set(live_settings, '{database,statements}', 'true'), '{command}', $2::jsonb) where id = $1`, db, cmd); err != nil {
		t.Fatal(err)
	}
	summary := turnOnArchive(t, f, e, h, db)
	if strings.Contains(summary, "where its time goes") {
		t.Fatalf("activity = %q", summary)
	}
}

func TestTestCopyNoKeyNoArchive(t *testing.T) {
	live := proto.DesiredService{ID: uuid.NewString(), Name: "db", Image: "postgres:18", Command: databases.ArchiveCommand("0a1"), Replicas: 1,
		Env: map[string]string{"POSTGRES_USER": "app"}}
	c := deploys.TestCopy(live, uuid.NewString(), "db-restore-x", uuid.New(), nil)
	if proto.Archives(c.Command) || !slices.Contains(c.Command, proto.ArchiveOffFlag) {
		t.Fatalf("copy command %v", c.Command)
	}
	if !proto.Archives(live.Command) {
		t.Fatal("the copy changed live's command")
	}
	for k := range c.Env {
		if strings.Contains(k, "WALG") || strings.Contains(k, "AWS") {
			t.Fatalf("copy env %s", k)
		}
	}
}

// A database held stopped (as a major upgrade holds the old one) leaves the
// server's services, but stays listed where it sends its changes, so the
// helper keeps its folder and sends what it spooled before it stopped
// instead of deleting it (#995).
func TestPausedDatabaseStaysListedWhereItSends(t *testing.T) {
	f := setup(t)
	e, h := newArchiveEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	turnOnArchive(t, f, e, h, db)
	if _, err := f.pool.Exec(ctx, `update services set live_settings = live_settings || '{"paused": true}' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	var server uuid.UUID
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	if err := e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	des := h.lastDesired()
	for _, s := range des.Services {
		if s.ID == db.String() {
			t.Fatal("a paused database is still in the services to run")
		}
	}
	if len(des.Archives) != 1 || des.Archives[0].ServiceID != db.String() {
		t.Fatalf("archives = %+v; want the paused database still listed where it sends", des.Archives)
	}
}
