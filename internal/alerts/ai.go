package alerts

// A request of an AI (#2452) is an alert while it waits: it reaches the bell
// and the workspace's channels once, and ends without a message when it is
// decided.

import (
	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// KindAIRequest is an AI waiting for a person to approve or decline a change.
const KindAIRequest = "ai-request"

// AIAsked says that who (the assistant, or a client's name) asks for title.
func AIAsked(ctx context.Context, e *Engine, ws, id uuid.UUID, who, title string) {
	err := e.Raise(ctx, Alert{WorkspaceID: &ws, Kind: KindAIRequest, SubjectKind: "ai-request", SubjectID: id, Name: title, Severity: Action,
		Title:   who + " asks for a change",
		What:    who + " asks: " + title + ".",
		Matters: "Nothing changes until someone approves it.",
		Todo:    "Look at what it changes under AI, Waiting for you. Then approve or decline it.",
		Link:    "/w/" + ws.String() + "/ai",
	})
	if err != nil {
		e.logf("alerts: could not say that an AI asks for a change: %v", err)
	}
}

// AISettled ends it: why says how, for Activity.
func AISettled(ctx context.Context, e *Engine, ws, id uuid.UUID, why string) {
	if err := e.ClearQuietWhen(ctx, &ws, KindAIRequest, id, why, func(context.Context, db.Querier) bool { return true }); err != nil {
		e.logf("alerts: could not end an AI's request: %v", err)
	}
}
