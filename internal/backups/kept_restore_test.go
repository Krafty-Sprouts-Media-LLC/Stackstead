package backups_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// #1558 review: a part kept stopped for its backups after it became a
// managed database never has data put back into it in place: the deploy
// that ends a restore would start it under its old name. Both ways in are
// refused before anything changes.
func TestRestoreIntoAKeptConvertedPartIsRefused(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	id := a.ready(t, []string{"volumes"})
	if _, err := a.pool.Exec(ctx, `update services set settings = settings || '{"paused": true}', live_settings = live_settings || '{"paused": true}' where id = $1`, a.notes); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(ctx, `insert into mysql_conversions (id, workspace_id, part_id, kind, part_name, state, detail)
		values ($1, $2, $3, 'convert', 'notes', 'passed', '{"newName": "notes-mariadb"}')`, uuid.Must(uuid.NewV7()), a.ws, a.notes); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id}); err == nil ||
		!strings.Contains(err.Error(), "became the managed database notes-mariadb") {
		t.Fatalf("apply into the kept part = %v", err)
	}
	in := map[string]any{"serviceId": a.notes, "storageId": a.st, "at": a.now, "parts": []string{"volumes"}, "confirmName": "notes"}
	if _, err := a.exec(t, admin, "backup.restore.replace", in); err == nil || !strings.Contains(err.Error(), "kept stopped for its backups") {
		t.Fatalf("replace of the kept part = %v", err)
	}
	if s := a.restore(t, id).State; s != "ready" {
		t.Fatalf("the restore moved on to %q", s)
	}
}
