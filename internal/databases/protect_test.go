// #1034: a database starts protected from deletion; its app cannot be
// deleted until an owner turns Protect off, recorded in Activity.
package databases_test

import (
	"context"
	"strings"
	"testing"
	"time"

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
	// It says where to turn Protect off (#1425).
	if !strings.Contains(err.Error(), "Turn Protect off first: Settings → db → Stop or protect → Protect from deletion.") {
		t.Fatalf("the message does not say where Protect is: %v", err)
	}
	// Naming another part does not take its protection off (#2196).
	if _, err := f.exec(owner, "project.delete", map[string]any{"projectId": project, "withParts": true, "unprotect": []uuid.UUID{uuid.New()}}); err == nil {
		t.Fatal("the app went though its protected database was not agreed to")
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

// #1034 review 5: Protect turned on while its app is being deleted finds
// the database gone and says so, rather than "Turned on".
func TestProtectOfADatabaseDeletedMeanwhile(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	db := f.db(t, "db", "postgres", "18", nil)
	owner := admin
	owner.Role = tenancy.RoleOwner
	f.must(t, owner, "database.protect", map[string]any{"databaseId": db, "on": false})
	// The delete holds the row until it commits; Protect reads it first.
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `delete from services where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.exec(owner, "database.protect", map[string]any{"databaseId": db, "on": true})
		done <- err
	}()
	// Wait until Protect's update waits on the delete's lock.
	deadline := time.Now().Add(10 * time.Second)
	for {
		var n int
		if err := f.pool.QueryRow(ctx, `select count(*) from pg_stat_activity where wait_event_type = 'Lock' and query like '%update services set protected%'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Protect never reached its update")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "This database no longer exists.") {
		t.Fatalf("Protect of a database deleted meanwhile = %v", err)
	}
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and summary like 'Turned on Protect%'`, f.ws).Scan(&n)
	if n != 0 {
		t.Fatalf("Activity says Turned on for a database that is gone: %d", n)
	}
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

// #2196: the owner agrees to the protected databases by name in the delete
// question, and the app goes with them in one step.
func TestDeleteWithProtectedDatabasesAgreedTo(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	owner := admin
	owner.Role = tenancy.RoleOwner
	db := f.must(t, admin, "database.create", map[string]any{"environmentId": f.env, "name": "db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
	var project uuid.UUID
	if err := f.pool.QueryRow(ctx, `select project_id from environments where id = $1`, f.env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	f.must(t, owner, "project.delete", map[string]any{"projectId": project, "withParts": true, "unprotect": []uuid.UUID{db}})
	var left bool
	if err := f.pool.QueryRow(ctx, `select exists (select 1 from projects where id = $1)`, project).Scan(&left); err != nil || left {
		t.Fatalf("the app is still there = %v, %v", left, err)
	}
}
