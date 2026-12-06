// #36: security notices go to owners by email with no channel, past every
// choice and mute, through the workspace's mail or else the installation's;
// one that gives up is reported, not dropped silently.
package notify_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type secBox struct {
	mu   sync.Mutex
	to   []string
	fail error
}

func (b *secBox) Send(_ context.Context, c notify.Channel, _ string, _ notify.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != nil {
		return b.fail
	}
	b.to = append(b.to, c.Config["to"])
	return nil
}

func secMsg(*uuid.UUID) notify.Message {
	return notify.Message{Subject: "Two-step sign-in turned off", What: "x turned it off."}
}

func TestTellOwners(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	store := tenancy.NewStore(pool)
	box := &secBox{}
	var gaveUp []notify.Undelivered
	d := &notify.Deps{Pool: pool, Senders: map[string]notify.Sender{notify.KindEmail: box},
		SecurityUndelivered: func(_ context.Context, u notify.Undelivered) { gaveUp = append(gaveUp, u) }}
	ws, _ := store.CreateWorkspace(ctx, pool, "W")
	owner, _ := store.CreateUser(ctx, pool, "owner@example.com", "x", false)
	dev, _ := store.CreateUser(ctx, pool, "dev@example.com", "x", false)
	admin, _ := store.CreateUser(ctx, pool, "admin@example.com", "x", true)
	_ = store.AddMember(ctx, pool, ws.ID, owner.ID, tenancy.RoleOwner)
	_ = store.AddMember(ctx, pool, ws.ID, dev.ID, tenancy.RoleDeveloper)
	// The owner muted everything: a security notice still reaches them.
	if _, err := pool.Exec(ctx, `insert into notification_choices (workspace_id, user_id, choice) values ($1, $2, 'none')`, ws.ID, owner.ID); err != nil {
		t.Fatal(err)
	}

	// No mail anywhere: nothing is queued, and it says so.
	told, err := d.TellOwners(ctx, pool, dev.ID, secMsg)
	if err != nil || len(told) != 1 || !told[0].NoMail || told[0].Queued != 0 {
		t.Fatalf("told with no mail = %+v, %v", told, err)
	}

	// The installation's mail only: the owner is told through it.
	if _, err := pool.Exec(ctx, `insert into notification_mail (id, workspace_id, host, port, tls, from_addr) values ($1, null, 'smtp.example.com', 587, 'starttls', 'a@example.com')`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	told, err = d.TellOwners(ctx, pool, dev.ID, secMsg)
	if err != nil || len(told) != 1 || told[0].NoMail || told[0].Queued != 1 {
		t.Fatalf("told = %+v, %v", told, err)
	}
	var scoped int
	if err := pool.QueryRow(ctx, `select count(*) from notification_outbox where channel_id is null and mail_scope is null and workspace_id = $1`, ws.ID).Scan(&scoped); err != nil || scoped != 1 {
		t.Fatalf("rows through the installation's mail = %d, %v", scoped, err)
	}
	if err := d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if len(box.to) != 1 || box.to[0] != "owner@example.com" {
		t.Fatalf("sent to %v, want the muted owner", box.to)
	}

	// A person in no workspace: the other instance admins are told.
	loner, _ := store.CreateUser(ctx, pool, "loner@example.com", "x", true)
	told, err = d.TellOwners(ctx, pool, loner.ID, secMsg)
	if err != nil || len(told) != 1 || told[0].WorkspaceID != nil || told[0].Queued != 1 {
		t.Fatalf("told for a person in no workspace = %+v, %v", told, err)
	}
	_ = admin
	box.to = nil
	if err := d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if len(box.to) != 1 || box.to[0] != "admin@example.com" {
		t.Fatalf("sent to %v, want the other instance admin", box.to)
	}

	// A notice that keeps failing gives up after 8 tries and is reported once.
	box.fail = errors.New("connection refused")
	if _, err := d.TellOwners(ctx, pool, dev.ID, secMsg); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if _, err := pool.Exec(ctx, `update notification_outbox set next_at = now() - interval '1 minute' where channel_id is null and sent_at is null`); err != nil {
			t.Fatal(err)
		}
		if err := d.Deliver(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(gaveUp) != 1 || gaveUp[0].Recipient != "owner@example.com" || gaveUp[0].WorkspaceID == nil || *gaveUp[0].WorkspaceID != ws.ID {
		t.Fatalf("gave up = %+v, want one for the owner", gaveUp)
	}
	var lastErr string
	var tries int
	if err := pool.QueryRow(ctx, `select attempts, last_error from notification_outbox where channel_id is null and sent_at is null`).Scan(&tries, &lastErr); err != nil || tries != 8 || lastErr != "connection refused" {
		t.Fatalf("row = %d %q, %v", tries, lastErr, err)
	}
	_ = time.Now
}
