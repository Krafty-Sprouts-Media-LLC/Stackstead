package alerts

import (
	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// SecurityUndelivered records a security notice that gave up (#36) as an
// alert and an Activity line, so a notice that never arrived is not lost
// silently. It is notify.Deps.SecurityUndelivered.
func (e *Engine) SecurityUndelivered(ctx context.Context, u notify.Undelivered) {
	subject := uuid.Nil
	if u.UserID != nil {
		subject = *u.UserID
	}
	link := "/"
	if u.WorkspaceID != nil {
		link = "/w/" + u.WorkspaceID.String() + "/settings/alerts"
	}
	err := e.Notice(ctx, Alert{WorkspaceID: u.WorkspaceID, Kind: KindSecurityNotice, SubjectKind: "user", SubjectID: subject,
		Name: u.Recipient, Severity: Action,
		Title:   "Not told: " + u.Recipient,
		What:    "Could not tell " + u.Recipient + " that " + lowerFirst(u.Message.Subject) + ": " + u.Reason + ".",
		Matters: "An owner was not told about a change to the security of an account. " + u.Message.What,
		Todo:    "Put the mail service right in Settings, Mail, and tell them yourself.",
		Link:    link}, e.now())
	if err != nil {
		e.logf("alerts: security notice to %s undelivered: %v", u.Recipient, err)
	}
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]|0x20) + s[1:]
}
