// Issue 490: an address that is both a person's and in the email channel's
// "others" gets one email, not two; and migration 00043 takes the
// workspace's own people out of "others".
package notify_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestOwnerInOthersGetsOneEmail(t *testing.T) {
	w := newPWorld(t)
	if _, err := w.exec(t, "notify.channel.save", map[string]any{"id": w.email, "kind": "email", "name": "Email",
		"others": "Owner <OWNER@example.com>, ops@example.com"}); err != nil {
		t.Fatal(err)
	}
	if out, err := w.as(t, "owner", "notify.channel.test", map[string]any{"id": w.email}); err != nil || out["ok"] != true {
		t.Fatalf("test = %v, %v", out, err)
	}
	if got := w.mail.got(); strings.Join(got, "|") != "owner@example.com, ops@example.com" {
		t.Fatalf("the test went to %v, want the owner once and ops", got)
	}
	got := w.send(t, notify.Route{Level: notify.Wake})
	owner := 0
	for _, to := range got {
		owner += strings.Count(strings.ToLower(to), "owner@example.com")
	}
	if owner != 1 || !strings.Contains(strings.Join(got, "|"), "ops@example.com") {
		t.Fatalf("sent to %v, want the owner once and ops", got)
	}
}

func TestMembersLeaveOthers(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 42); err != nil {
		t.Fatal(err)
	}
	store := tenancy.NewStore(pool)
	ws, err := store.CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	// The user as the schema at 42 holds it: CreateUser writes columns
	// added later (email_confirmed_at, 00151).
	uid := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into users (id, email, password_hash) values ($1, 'owner@example.com', 'x')`, uid); err != nil {
		t.Fatal(err)
	}
	if err := store.AddMember(ctx, pool, ws.ID, uid, tenancy.RoleOwner); err != nil {
		t.Fatal(err)
	}
	id := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into notification_channels (id, workspace_id, kind, name, config, is_on, created_at)
		values ($1, $2, 'email', 'Email', '{"others":"Owner <Owner@Example.com>, ops@example.com, oncall@example.com"}', true, now())`,
		id, ws.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var others string
	if err := pool.QueryRow(ctx, `select config ->> 'others' from notification_channels where id = $1`, id).Scan(&others); err != nil {
		t.Fatal(err)
	}
	if others != "ops@example.com, oncall@example.com" {
		t.Fatalf("others = %q, want the members taken out", others)
	}
}
