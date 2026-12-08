// #1455 item 4: an invitation's email is sent on a context the request does
// not cut short, so a client that goes away mid-send never leaves an emailed
// invitation recorded as a link passed on.
package api

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestInviteSendOutlivesTheRequest(t *testing.T) {
	pool := dbtest.New(t)
	store := tenancy.NewStore(pool)
	bg := context.Background()
	ws, err := store.CreateWorkspace(bg, pool, "Okafor Bakeries")
	if err != nil {
		t.Fatal(err)
	}
	tok, err := store.CreateInvite(bg, pool, ws.ID, "bea@example.com", tenancy.RoleDeveloper, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	// The request is gone by the time the email is sent.
	ctx, cancel := context.WithCancel(bg)
	cancel()
	send := func(ctx context.Context, _ db.Querier, _ uuid.UUID, _ notify.Invite) (bool, bool, error) {
		if err := ctx.Err(); err != nil {
			return false, false, err
		}
		return true, true, nil
	}
	out := map[string]any{"inviteUrl": "https://control.example.com/invite/x", "emailed": false}
	c := actions.Call{WorkspaceID: ws.ID, Actor: actions.Actor{Kind: actions.ActorPerson, Label: "admin@example.com"}}
	mailInvite(ctx, store, pool, send, "member.invite", c, ws.ID, out, tok,
		notify.Invite{To: "bea@example.com", Role: "Developer"})()
	if out["emailed"] != true || out["emailError"] != nil {
		t.Fatalf("answer = %v", out)
	}
	var emailed bool
	if err := pool.QueryRow(bg, `select emailed_at is not null from invites where workspace_id = $1`, ws.ID).Scan(&emailed); err != nil || !emailed {
		t.Fatalf("invite recorded as emailed = %v, %v", emailed, err)
	}
	var summary string
	if err := pool.QueryRow(bg, `select summary from activity where action = 'member.invite' and workspace_id = $1`, ws.ID).Scan(&summary); err != nil || summary != "Emailed the invitation to bea@example.com" {
		t.Fatalf("activity = %q, %v", summary, err)
	}
}
