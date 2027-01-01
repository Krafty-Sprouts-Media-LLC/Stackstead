package alerts

// A move that waits for an owner to keep the copy on the new server (#546,
// #1433 review): A's quiet time ended after the switch, so both servers may
// hold writes, and the app runs on neither until an owner keeps it.

import (
	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// MoveChoose reports a move waiting for an owner to keep the copy on the
// new server; words are the move's own.
func (b *Backups) MoveChoose(ctx context.Context, ws, env uuid.UUID, app, words, moveID string, to uuid.UUID, toName string) {
	link := "/w/" + ws.String() + "/apps"
	var project uuid.UUID
	if b.E.Pool.QueryRow(ctx, `select project_id from environments where id = $1 and workspace_id = $2`, env, ws).Scan(&project) == nil {
		link = "/w/" + ws.String() + "/projects/" + project.String()
	}
	b.raise(ctx, Alert{WorkspaceID: &ws, Kind: KindMoveChoose, SubjectKind: "environment", SubjectID: env, Name: app, Severity: Outage,
		Title:   "Keep the copy on " + toName + ": " + app,
		What:    words,
		Matters: app + " runs on neither server until an owner keeps the copy on " + toName + ", so its visitors get errors. Nothing is deleted, but writes made on the copy you do not keep will be missing from the app.",
		Todo: "An owner keeps the copy on " + toName + ", typing " + app + ": POST /api/v1/workspaces/" + ws.String() +
			"/moves/" + moveID + "/keep with {\"server\": \"" + to.String() + "\", \"name\": \"" + app + "\"}.",
		Link: link,
	})
}

// MoveChosen resolves it once the copy was kept.
func (b *Backups) MoveChosen(ctx context.Context, ws, env uuid.UUID) {
	b.clear(ctx, &ws, KindMoveChoose, env)
}

// MoveOldCopy tells, once, that a moved app's old copy still takes room on
// the server it left (#1434 item 1). It is no alert: nothing is wrong.
func (b *Backups) MoveOldCopy(ctx context.Context, ws, from uuid.UUID, app, fromName, words string) {
	m := b.E.message("Old copy of "+app+" on "+fromName, words, "The app does not need it. Your backups are kept apart from it.",
		"Once "+app+" works as it should, remove the old copy: open "+fromName+", Disk, Review.", "", "/w/"+ws.String()+"/servers/"+from.String())
	if err := b.E.Notify.Enqueue(ctx, b.E.Pool, &ws, m, notify.Today); err != nil {
		b.E.logf("alerts: telling about the old copy of %s: %v", app, err)
	}
}
