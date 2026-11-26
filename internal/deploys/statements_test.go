// Tests for turning on where a database's time goes: the library is set to
// load, the database is deployed again at its version (one restart), and it
// is recorded; developers, Redis and a second Turn on are refused.
package deploys_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// oldDatabase adds a deployed database made before statements were on.
func oldDatabase(t *testing.T, f *fixture, name, engine string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(context.Background(), `insert into services (id, workspace_id, environment_id, kind, name, image, tag, status, settings, live_settings, live_image, live_tag)
		values ($1, $2, $3, 'database', $4, $5, '18', 'running', $6, $6, $5, '18')`, id, f.ws, f.env, name, engine,
		`{"replicas": 1, "oneCopyAtATime": true, "port": 5432, "database": {"engine": "`+engine+`", "version": "18"}}`); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) call(a actions.Actor, name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

func TestTurnOnRestartsOnce(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin

	if _, err := f.call(dev, "database.statements.on", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("a developer turned it on")
	}
	out, err := f.call(admin, "database.statements.on", map[string]any{"databaseId": db})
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
	des := h.lastDesired()
	if len(des.Services) != 1 || !slices.Equal(des.Services[0].Command, databases.StatementsCommand) || des.Services[0].Image != "postgres:18" {
		t.Fatalf("desired = %+v", des.Services)
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
	if !databases.StatementsOn(s) || s.LiveTag != "18" {
		t.Fatalf("after Turn on: on %v, tag %s", databases.StatementsOn(s), s.LiveTag)
	}
	var summary string
	_ = f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'database.statements.on'`, f.ws).Scan(&summary)
	if !strings.Contains(summary, "restarts once") {
		t.Fatalf("activity = %q", summary)
	}
	if _, err := f.call(admin, "database.statements.on", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("turned on twice")
	}
	redis := oldDatabase(t, f, "cache", "redis")
	if _, err := f.call(admin, "database.statements.on", map[string]any{"databaseId": redis}); err == nil {
		t.Fatal("Redis turned on")
	}
}
