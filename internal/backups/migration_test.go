// Tests for migration 00088 (#1223): a storage's last save before 1.6.0
// says nothing about whether it moved, so the time 00087 took from it is
// dropped; a move recorded after 00087 stays.
package backups_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestMigration_OnlyARealMoveKeepsLocatedAt(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 86); err != nil {
		t.Fatal(err)
	}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	saved, moved := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, id := range []uuid.UUID{saved, moved} {
		exec(`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed)
			values ($1, $2, 'S', 'e', 'b', 'k', '\x00')`, id, ws.ID)
		// Saved (created, renamed) before 1.6.0: no move is known.
		exec(`insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary, at)
			values ($1, 'user', 'K', 'backup.storage.save', 'backup-storage', $2, 'Saved the backup storage S', now() - interval '10 days')`, ws.ID, id.String())
	}
	if err := db.MigrateTo(ctx, pool, 87); err != nil {
		t.Fatal(err)
	}
	// A real move after the upgrade, as backup.storage.save records it.
	later := time.Now().Add(time.Minute)
	exec(`update backup_storages set located_at = $2 where id = $1`, moved, later)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	get := func(id uuid.UUID) *time.Time {
		t.Helper()
		var at *time.Time
		if err := pool.QueryRow(ctx, `select located_at from backup_storages where id = $1`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	if at := get(saved); at != nil {
		t.Errorf("a storage only saved before 1.6.0 moved at %v, want never", at)
	}
	if at := get(moved); at == nil || !at.Equal(later.Truncate(time.Microsecond)) {
		t.Errorf("a storage moved after the upgrade has located_at %v, want %v", at, later)
	}
}
