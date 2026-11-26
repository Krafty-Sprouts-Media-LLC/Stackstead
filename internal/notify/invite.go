// Invitations by email: the invite link, sent through the workspace's own
// mail service, else the installation's. With neither, nothing is sent and
// the link is passed on by hand as before.
package notify

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Invite is one invitation to send.
type Invite struct {
	To        string
	Link      string
	Inviter   string
	Workspace string
	Role      string
}

// inviteSendTimeout bounds the send: the invite is made either way, and the
// person waits on the dialog meanwhile.
const inviteSendTimeout = 20 * time.Second

// SendInvite emails an invitation through the workspace's mail service, or
// the installation's when the workspace has none. sent is false with a nil
// error when neither is set up: the link is passed on by hand. A failed send
// returns the reason; the invite stays good either way.
func (d *Deps) SendInvite(ctx context.Context, q db.Querier, ws uuid.UUID, in Invite) (sent bool, err error) {
	s := d.Senders[KindEmail]
	if s == nil {
		return false, nil
	}
	// The workspace's own mail first (Review Focus 3).
	scope := &ws
	ms, err := GetMail(ctx, q, scope)
	if err != nil {
		return false, err
	}
	if ms == nil {
		scope = nil
		if ms, err = GetMail(ctx, q, nil); err != nil || ms == nil {
			return false, err
		}
	}
	secret := ""
	if len(ms.sealed) > 0 {
		b, err := d.Box.Open(ms.sealed, ms.aad())
		if err != nil {
			return false, errors.New("the mail service's password could not be opened; enter it again in Settings, Mail")
		}
		secret = string(b)
	}
	// The channel's workspace decides whether private addresses may be
	// dialled: a workspace's mail service may not reach the control
	// server's own network; the installation's may use a local relay.
	ch := Channel{Kind: KindEmail, Name: "Invitation", WorkspaceID: scope, Config: ms.config(strings.TrimSpace(in.To))}
	ctx, cancel := context.WithTimeout(ctx, inviteSendTimeout)
	defer cancel()
	if err := s.Send(ctx, ch, secret, inviteMessage(in)); err != nil {
		return false, err
	}
	return true, nil
}

// inviteMessage is the invitation email.
func inviteMessage(in Invite) Message {
	who := strings.TrimSpace(in.Inviter)
	if who == "" {
		who = "Someone"
	}
	ws := strings.TrimSpace(in.Workspace)
	if ws == "" {
		ws = "a workspace"
	}
	role := ""
	if in.Role != "" {
		role = " as " + in.Role
	}
	return Message{
		Subject: "You are invited to " + ws + " on Stackstead",
		What:    who + " invited you to join " + ws + " on Stackstead" + role + ".",
		Todo:    "Open the link to accept. It works once and expires in 7 days. If you did not expect this, ignore this email.",
		Link:    in.Link,
	}
}
