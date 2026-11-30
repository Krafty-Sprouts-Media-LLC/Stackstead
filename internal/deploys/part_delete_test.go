package deploys_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// #1028 review: a part that keeps data (a database, or a part with volumes)
// is never deleted on its own. Deleting the service row cascades its backup
// plan and runs, so its backups could no longer be listed or restored. It
// goes only with its app. A part with no data still deletes alone.
func TestPartThatKeepsDataIsNotDeletedAlone(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := dev
	admin.Role = tenancy.RoleAdmin

	refused := func(id uuid.UUID, what string) {
		t.Helper()
		_, err := f.call(admin, "service.delete", map[string]any{"serviceId": id})
		if err == nil || !strings.Contains(err.Error(), "with its app") {
			t.Fatalf("deleting %s alone = %v, want it refused", what, err)
		}
		var n int
		_ = f.pool.QueryRow(ctx, `select count(*) from services where id = $1`, id).Scan(&n)
		if n != 1 {
			t.Fatalf("%s was deleted", what)
		}
	}

	files := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "files", "image": "ghcr.io/org/files", "tag": "v1",
		"settings": map[string]any{"port": 9000, "volumes": []map[string]any{{"name": "data", "path": "/data"}}}})["id"].(uuid.UUID)
	refused(files, "a part with a volume")

	db := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "pg", "image": "ghcr.io/org/pg", "tag": "v1",
		"settings": map[string]any{"port": 5432}})["id"].(uuid.UUID)
	if _, err := f.pool.Exec(ctx, `update services set kind = 'database' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	refused(db, "a database")

	f.must(t, admin, "service.delete", map[string]any{"serviceId": f.web})
}

// #1030 review: a part whose volumes were removed but whose data has restore
// points still goes only with its app.
func TestPartWithRestorePointsIsNotDeletedAlone(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := dev
	admin.Role = tenancy.RoleAdmin
	var storage uuid.UUID
	if err := f.pool.QueryRow(ctx, `insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed)
		values ($1, $2, 'r2', 'r2.example.com', 'b', 'k', '\x00') returning id`, uuid.New(), f.ws).Scan(&storage); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, part, status, queued_at)
		values ($1, $2, $3, $4, 'volumes', 'succeeded', now())`, uuid.New(), f.ws, f.web, storage); err != nil {
		t.Fatal(err)
	}
	_, err := f.call(admin, "service.delete", map[string]any{"serviceId": f.web})
	if err == nil || !strings.Contains(err.Error(), "with its app") {
		t.Fatalf("deleting a part with restore points alone = %v, want it refused", err)
	}
}
