package notify

import (
	"time"

	"github.com/google/uuid"
)

// TwoStepResetMessage is the notice owners get when someone else reset a
// person's two-step sign-in: from Control server, People, or by the command
// on the control server. by says who. ws is nil for the instance admins of a
// person in no workspace.
func TwoStepResetMessage(email, by string, at time.Time, ws *uuid.UUID) Message {
	todo := "If nobody meant to: an instance admin can reset their password in Control server, People"
	if ws != nil {
		todo += "; a workspace owner can remove them from this workspace in Settings, People."
	} else {
		todo += "."
	}
	return Message{
		Subject: "Two-step sign-in reset",
		What:    "Two-step sign-in of " + email + " was reset by " + by + " at " + at.UTC().Format("15:04 UTC on 2 January 2006") + ". They were signed out everywhere, and sign in with their password alone until they turn it on again.",
		Todo:    todo,
	}
}
