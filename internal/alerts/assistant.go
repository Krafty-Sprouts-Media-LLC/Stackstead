package alerts

// The assistant's spending cap (Phase 7 assistant): an alert opens when a
// workspace reaches its monthly cap and ends when the month turns or the cap
// is raised. Being an alert, it reaches the bell and the workspace's
// channels once.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// Assistant raises and clears the cap alert.
type Assistant struct{ E *Engine }

// CapReached opens the cap alert (once: an open alert is not raised again).
func (a *Assistant) CapReached(ctx context.Context, ws uuid.UUID, capCents int) {
	dollars := fmt.Sprintf("$%.2f", float64(capCents)/100)
	err := a.E.Raise(ctx, Alert{WorkspaceID: &ws, Kind: KindAssistantCap, SubjectKind: "workspace", SubjectID: ws, Name: "the assistant", Severity: Action,
		Title:   "Assistant paused: spending cap reached",
		What:    "This month's AI spending reached the " + dollars + " cap.",
		Matters: "Nobody can ask the assistant until the month turns or the cap is raised.",
		Todo:    "Raise the cap in Settings, AI assistant, or wait for the next month.",
		Link:    "/w/" + ws.String() + "/settings/ai-assistant",
	})
	if err != nil {
		a.E.logf("alerts: could not raise the assistant cap alert: %v", err)
	}
}

// CapCleared ends the cap alert, if one is open.
func (a *Assistant) CapCleared(ctx context.Context, ws uuid.UUID) {
	if err := a.E.Clear(ctx, &ws, KindAssistantCap, ws); err != nil {
		a.E.logf("alerts: could not end the assistant cap alert: %v", err)
	}
}
