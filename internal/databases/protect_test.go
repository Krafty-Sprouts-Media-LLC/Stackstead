// #1034: a database starts protected from deletion; its app cannot be
// deleted until an owner turns Protect off, recorded in Activity.
package databases_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestDatabaseProtectedFromDeletion(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	db := f.db(t, "db", "postgres", "18", nil)
	var protected bool
	if err := f.pool.QueryRow(ctx, `select protected from services where id = $1`, db).Scan(&protected); err != nil || !protected {
		t.Fatalf("a new database protected = %v %v, want true", protected, err)
	}
	var project uuid.UUID
	if err := f.pool.QueryRow(ctx, `select project_id from environments where id = $1`, f.env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	owner := admin
	owner.Role = tenancy.RoleOwner
	_, err := f.exec(owner, "project.delete", map[string]any{"projectId": project, "withParts": true})
	if err == nil || !strings.Contains(err.Error(), "db is protected from deletion") {
		t.Fatalf("deleting an app with a protected database = %v", err)
	}
	// The same name in another copy says which copy.
	var srv uuid.UUID
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&srv); err != nil {
		t.Fatal(err)
	}
	staging := f.must(t, owner, "environment.create", map[string]any{"projectId": project, "name": "staging", "serverId": srv})["id"].(uuid.UUID)
	other := f.must(t, admin, "database.create", map[string]any{"environmentId": staging, "name": "db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
	_, err = f.exec(owner, "project.delete", map[string]any{"projectId": project, "withParts": true})
	if err == nil || !strings.Contains(err.Error(), "db (production), db (staging) are protected from deletion") {
		t.Fatalf("two protected databases of one name = %v", err)
	}
	f.must(t, owner, "database.protect", map[string]any{"databaseId": other, "on": false})
	if _, err := f.exec(admin, "database.protect", map[string]any{"databaseId": db, "on": false}); err == nil {
		t.Fatal("an admin turned Protect off")
	}
	if _, err := f.exec(owner, "database.protect", map[string]any{"databaseId": db, "on": true}); err == nil {
		t.Fatal("Protect turned on twice")
	}
	f.must(t, owner, "database.protect", map[string]any{"databaseId": db, "on": false})
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and summary like 'Turned off Protect from deletion for db.%'`, f.ws).Scan(&n)
	if n != 2 { // the staging one and this one
		t.Fatalf("Activity entries = %d, want 2", n)
	}
	f.must(t, owner, "project.delete", map[string]any{"projectId": project, "withParts": true})
}

// #1034: a version upgrade copies the running database: a stopped one is
// started first.
func TestStoppedDatabaseIsNotUpgraded(t *testing.T) {
	f := setup(t)
	db := f.db(t, "db", "postgres", "17", nil)
	if _, err := f.pool.Exec(context.Background(), `update services set settings = settings || '{"paused": true}', live_settings = settings || '{"paused": true}', live_tag = '17' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	owner := admin
	owner.Role = tenancy.RoleOwner
	if _, err := f.exec(owner, "database.upgrade.run", map[string]any{"databaseId": db, "version": "18"}); err == nil || !strings.Contains(err.Error(), "is stopped") {
		t.Fatalf("upgrading a stopped database = %v", err)
	}
}
