// #546: "Give them to the data role", owners only, sends the give job for
// the app's own user, and is refused during a move.
package databases_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestGiveToTheDataRole(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	in := map[string]any{"databaseId": w.db, "serviceId": w.web}
	if _, err := w.exec(admin, "database.user.give", in); err == nil {
		t.Fatal("an admin gave a user's objects away")
	}
	owner := admin
	owner.Role = tenancy.RoleOwner
	if _, err := w.exec(owner, "database.user.give", in); err != nil {
		t.Fatal(err)
	}
	// The Activity is written before the helper has done anything, so it
	// must not say the give happened (#1395 item 4).
	var summary string
	if err := w.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'database.user.give' order by at desc limit 1`, w.ws).Scan(&summary); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(summary, "Started giving ") || strings.HasPrefix(summary, "Gave ") {
		t.Fatalf("Activity = %q", summary)
	}
	w.h.reset()
	if err := w.u.Give(ctx, w.ws, w.db, w.web); err != nil {
		t.Fatal(err)
	}
	if got := w.h.ops(); got != "give shop_web" {
		t.Fatalf("jobs = %q", got)
	}
	w.openMove(t)
	if _, err := w.exec(owner, "database.user.give", in); err == nil {
		t.Fatal("given during a move")
	}
}
