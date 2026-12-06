package alerts

// A move that waits for an owner to choose which copy to keep (#546, #1433
// review): A's quiet time ended after the switch, so both servers may hold
// writes, and the app runs on neither until an owner chooses.

import (
	"context"

	"github.com/google/uuid"
)

// MoveChoose reports a move waiting for an owner to choose a copy; words
// are the move's own.
func (b *Backups) MoveChoose(ctx context.Context, ws, env uuid.UUID, app, words, moveID string) {
	link := "/w/" + ws.String() + "/apps"
	var project uuid.UUID
	if b.E.Pool.QueryRow(ctx, `select project_id from environments where id = $1 and workspace_id = $2`, env, ws).Scan(&project) == nil {
		link = "/w/" + ws.String() + "/projects/" + project.String()
	}
	b.raise(ctx, Alert{WorkspaceID: &ws, Kind: KindMoveChoose, SubjectKind: "environment", SubjectID: env, Name: app, Severity: Outage,
		Title:   "Choose which copy to keep: " + app,
		What:    words,
		Matters: app + " runs on neither server until an owner chooses, so its visitors get errors. Nothing is deleted.",
		Todo: "An owner chooses the server whose copy to keep, typing " + app + ": POST /api/v1/workspaces/" + ws.String() +
			"/moves/" + moveID + "/keep with {\"server\": the server's id, \"name\": \"" + app + "\"}.",
		Link: link,
	})
}

// MoveChosen resolves it once a copy was chosen.
func (b *Backups) MoveChosen(ctx context.Context, ws, env uuid.UUID) {
	b.clear(ctx, &ws, KindMoveChoose, env)
}
