// #546: while a move of an environment is open, its databases' users are
// left as they are (no make, ensure, proof or drop is sent), and upgrades,
// Database changes, added databases and password changes are refused with
// the move's words.
package databases_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// openMove opens a move of the fixture's environment to a new server.
func (f *fixture) openMove(t *testing.T) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	to, id := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-02')`, to, f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state)
		select $1, $2, e.id, e.server_id, $3, 'switched' from environments e where e.id = $4`, id, f.ws, to, f.env); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMoveLeavesDatabaseUsersAlone(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	move := w.openMove(t)
	// A failing proof would send an ensure, which gives the user back the
	// writes the quiet time took: nothing is sent at all.
	w.h.signInErr = "password authentication failed"
	w.h.reset()
	w.now = w.now.Add(2 * time.Hour)
	w.tick(t)
	if got := w.h.ops(); got != "" {
		t.Fatalf("jobs during a move = %s, want none", got)
	}
	const held = "Shop is moving to apps-02. Its database users are left as they are until the move ends."
	if err := w.u.Retry(ctx, w.ws, w.db, w.web); err == nil || err.Error() != held {
		t.Fatalf("Retry during a move = %v, want %q", err, held)
	}
	for name, in := range map[string]map[string]any{
		"database.user.retry":    {"databaseId": w.db, "serviceId": w.web},
		"database.user.password": {"databaseId": w.db, "serviceId": w.web},
	} {
		if _, err := w.exec(admin, name, in); err == nil || err.Error() != held {
			t.Fatalf("%s during a move = %v, want %q", name, err, held)
		}
	}
	if got := w.h.ops(); got != "" {
		t.Fatalf("jobs during a move = %s, want none", got)
	}
	if _, err := w.pool.Exec(ctx, `update moves set state = 'done', ended_at = now() where id = $1`, move); err != nil {
		t.Fatal(err)
	}
	w.tick(t)
	if got := w.h.ops(); !strings.HasPrefix(got, "prove shop_web") {
		t.Fatalf("jobs after the move = %q, want the proof again", got)
	}
}

func TestMoveRefusesDatabaseWork(t *testing.T) {
	f := setup(t)
	db := f.db(t, "orders-db", "postgres", "17", nil)
	f.openMove(t)
	owner := admin
	owner.Role = tenancy.RoleOwner
	for name, want := range map[string]string{
		"database.upgrade":          "Upgrades wait until the move ends.",
		"database.upgrade.rehearse": "Upgrades wait until the move ends.",
		"database.upgrade.run":      "Upgrades wait until the move ends.",
		"database.upgrade.back":     "Upgrades wait until the move ends.",
		"database.changes.start":    "Database changes open again when the move ends.",
		"database.add":              "Databases can be added once the move ends.",
	} {
		in := map[string]any{"databaseId": db, "version": "18", "name": "reports"}
		want = "Shop is moving to apps-02. " + want
		if _, err := f.exec(owner, name, in); err == nil || err.Error() != want {
			t.Errorf("%s during a move = %v, want %q", name, err, want)
		}
	}
}

// #1527 item 4: a changes window opened before a move started stays open,
// but nothing is run or tried in it while the move goes on: it would be
// written on the old server after the last copy and lost.
func TestChangesRunRefusedDuringAMove(t *testing.T) {
	f := setup(t)
	db := f.db(t, "db", "postgres", "18", nil)
	owner := f.person(t, "o@example.com", tenancy.RoleOwner)
	f.must(t, owner, "database.changes.start", map[string]any{"databaseId": db, "snapshotId": f.snapshot(t, db, time.Now())})
	f.openMove(t)
	for _, name := range []string{"database.changes.run", "database.changes.try"} {
		_, err := f.exec(owner, name, map[string]any{"databaseId": db, "sql": "update orders set paid = true where id = 7"})
		if err == nil || !strings.Contains(err.Error(), "Database changes open again when the move ends") {
			t.Fatalf("%s during a move = %v", name, err)
		}
	}
}
