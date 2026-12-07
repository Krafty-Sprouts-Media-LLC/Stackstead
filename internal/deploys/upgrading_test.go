package deploys_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

// #1507 review: while a database moves to a new version, nothing deploys it
// or a part that uses it, whoever asks: a deploy would start them on the old
// data while its files are copied, and what they wrote would stay behind.
// Restoring one of its snapshots waits too. Other parts deploy as before.
func TestNoDeployOfADatabaseMovingToANewVersion(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	db := f.addLinkedDB(t, "web-db")
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `insert into database_upgrade_runs (id, workspace_id, database_id, kind, from_version, to_version, state, detail)
		values ($1, $2, $3, 'upgrade', '17', '18', 'running', '{}')`, uuid.Must(uuid.NewV7()), f.ws, db); err != nil {
		t.Fatal(err)
	}
	for name, req := range map[string]deploys.Request{
		"the database":          {ServiceID: &db, Trigger: deploys.TriggerDashboard, IncludeStaged: true},
		"a part that uses it":   {ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true},
		"a push to such a part": {ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerGit},
	} {
		req.WorkspaceID, req.Actor = f.ws, dev
		if _, err := e.Deploy(ctx, req); err == nil || !strings.Contains(err.Error(), "web-db is moving to a new version") {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	var srv uuid.UUID
	if err := f.pool.QueryRow(ctx, `select id from servers where workspace_id = $1 limit 1`, f.ws).Scan(&srv); err != nil {
		t.Fatal(err)
	}
	snap, err := databases.RecordSnapshot(ctx, f.pool, databases.Snapshot{WorkspaceID: f.ws, DatabaseID: db, ServerID: srv,
		Path: "/var/lib/stackstead/snapshots/x", Size: 1, SHA256: "x", PGVersion: "17", TakenAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.try(owner, "database.restore_snapshot", map[string]any{"snapshotId": snap, "confirm": "web-db"}); err == nil ||
		!strings.Contains(err.Error(), "web-db is moving to a new version") {
		t.Fatalf("restore: err = %v", err)
	}

	// Once the move has ended, the part deploys again.
	if _, err := f.pool.Exec(ctx, `update database_upgrade_runs set state = 'passed', ended_at = now() where database_id = $1`, db); err != nil {
		t.Fatal(err)
	}
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("after the move: %s (%s)", d.Status, d.Reason)
	}
}
