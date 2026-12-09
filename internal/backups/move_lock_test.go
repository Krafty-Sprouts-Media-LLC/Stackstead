// #546: while a move of an environment is open, its parts get no scheduled
// backups, base backups or restore tests, and Back up now, restores and
// Undo are refused with the move's words.
package backups_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
)

// openMove opens a move of the world's environment to a new server.
func (w *world) openMove(t *testing.T) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	to, id := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-02')`, to, w.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state)
		values ($1, $2, $3, $4, $5, 'running')`, id, w.ws, w.env, w.server, to); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *world) endMove(t *testing.T, id uuid.UUID) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `update moves set state = 'done', ended_at = now() where id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func TestMoveHoldsBackups(t *testing.T) {
	x := newSched(t)
	move := x.openMove(t)
	x.d.HoldMove(move) // its copy runs in this process: no put back
	x.tick(t, at(2, 0))
	if n := len(x.runs(t, x.app)); n != 0 {
		t.Fatalf("runs queued during a move = %d, want 0", n)
	}
	const run = "Shop is moving to apps-02. Backups wait until the move ends."
	if _, err := x.exec(t, developer, "backup.run", map[string]any{"serviceId": x.app}); err == nil || err.Error() != run {
		t.Fatalf("Back up now during a move = %v, want %q", err, run)
	}
	const restore = "Shop is moving to apps-02. Restores wait until the move ends."
	in := map[string]any{"serviceId": x.app, "storageId": x.st, "at": x.getNow(), "parts": []string{"settings"}}
	if _, err := x.exec(t, developer, "backup.restore.start", in); err == nil || err.Error() != restore {
		t.Fatalf("a restore during a move = %v, want %q", err, restore)
	}
	// A move in another state than open locks nothing.
	x.endMove(t, move)
	x.tick(t, at(2, 1))
	if n := len(x.runs(t, x.app)); n == 0 {
		t.Fatal("no backup was queued once the move ended")
	}
}

func TestMoveHoldsRestoreTests(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	db := w.database(t, "db")
	attachDB(t, w, db)
	insertOKRun(t, w, db, st, backups.PartDatabase, 100, time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC))
	move := w.openMove(t)
	parts, err := d.PartsToTest(ctx, w.ws, backups.TestsWeek, true)
	if err != nil || len(parts) != 0 {
		t.Fatalf("parts to test during a move = %+v, %v; want none", parts, err)
	}
	w.endMove(t, move)
	if parts, err := d.PartsToTest(ctx, w.ws, backups.TestsWeek, true); err != nil || len(parts) != 1 {
		t.Fatalf("parts to test after the move = %+v, %v; want 1", parts, err)
	}
}

// #1463 item 27: while a part is being converted to a managed database, a
// restore into it is refused and its queued backups wait: the conversion
// stops it, copies it and may end its sessions.
func TestConversionHoldsRestoresAndBackups(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	if _, err := x.pool.Exec(ctx, `insert into mysql_conversions (id, workspace_id, part_id, part_name, state, detail, started_by)
		values ($1, $2, $3, 'shop', 'running', '{}', 'o@example.com')`, uuid.New(), x.ws, x.app); err != nil {
		t.Fatal(err)
	}
	in := map[string]any{"serviceId": x.app, "storageId": x.st, "at": x.getNow(), "parts": []string{"settings"}}
	if _, err := x.exec(t, developer, "backup.restore.start", in); err == nil || !strings.Contains(err.Error(), "is becoming a managed database now. Restores wait until that ends.") {
		t.Fatalf("a restore during a conversion = %v", err)
	}
	x.tick(t, at(2, 0))
	for _, r := range x.runs(t, x.app) {
		if r.Status != backups.RunQueued {
			t.Fatalf("a backup ran during the conversion: %+v", r)
		}
	}
	if _, err := x.pool.Exec(ctx, `update mysql_conversions set state = 'passed' where part_id = $1`, x.app); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 1))
	started := false
	for _, r := range x.runs(t, x.app) {
		started = started || r.Status != backups.RunQueued
	}
	if !started {
		t.Fatal("the backups did not go once the conversion ended")
	}
}
