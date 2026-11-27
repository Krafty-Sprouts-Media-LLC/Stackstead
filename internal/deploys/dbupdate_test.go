// Tests for a database's update within its major version (#710): refused
// when nothing newer is known and for developers; an admin's update takes a
// snapshot first, deploys the tag pinned to the newer image with the live
// settings, and says in Activity how it ended; Not now puts it off.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestUpdateWithinTheMajor(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin

	if _, err := f.call(admin, "database.update", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("updated with nothing newer known")
	}
	if _, err := f.pool.Exec(ctx, `insert into database_versions (service_id, running, newest, newest_ref) values ($1, '18.1', '18.2', '18@sha256:aa')`, db); err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(dev, "database.update", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("a developer updated a database")
	}
	out, err := f.call(admin, "database.update", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	steps := h.kinds()
	snap, start := slices.Index(steps, "snapshot"), slices.Index(steps, "start")
	if snap < 0 || start < 0 || snap > start {
		t.Fatalf("steps = %v, want a snapshot before the start", steps)
	}
	des := h.lastDesired()
	if len(des.Services) != 1 || des.Services[0].Image != "postgres:18@sha256:aa" {
		t.Fatalf("desired = %+v", des.Services)
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
	if s.LiveTag != "18@sha256:aa" {
		t.Fatalf("live tag = %s", s.LiveTag)
	}
	// How it ended is said once the deploy is done.
	deadline := time.Now().Add(5 * time.Second)
	var summary string
	for time.Now().Before(deadline) {
		_ = f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'database.update' order by at desc limit 1`, f.ws).Scan(&summary)
		if strings.HasPrefix(summary, "Updated") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if summary != "Updated db from PostgreSQL 18.1 to 18.2." {
		t.Fatalf("activity = %q", summary)
	}
	// Not now puts the newest off.
	if _, err := f.call(admin, "database.update.dismiss", map[string]any{"databaseId": db}); err != nil {
		t.Fatal(err)
	}
	var dismissed string
	_ = f.pool.QueryRow(ctx, `select dismissed from database_versions where service_id = $1`, db).Scan(&dismissed)
	if dismissed != "18.2" {
		t.Fatalf("dismissed = %q", dismissed)
	}
}
