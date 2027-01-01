// Invitations by email: the invite link, sent through the workspace's own
// mail service, else the installation's. With neither, nothing is sent and
// the link is passed on by hand as before.
package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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

// InstallationInvitesPerHour is how many invitations a workspace may send
// in an hour through the installation's own mail, so no workspace can use
// it to send mail in bulk. Its own mail service has no such limit here.
const InstallationInvitesPerHour = 20

// SendInvite emails an invitation through the workspace's mail service, or
// the installation's when the workspace has none. sent is false with a nil
// error when neither is set up: the link is passed on by hand. A failed send
// returns the reason; the invite stays good either way. own says the
// installation's mail sent it: only that proves the address to everyone on
// the installation (#11), as a workspace's mail service is its admins' to
// choose and read.
func (d *Deps) SendInvite(ctx context.Context, q db.Querier, ws uuid.UUID, in Invite) (sent, own bool, err error) {
	s := d.Senders[KindEmail]
	if s == nil {
		return false, false, nil
	}
	// The workspace's own mail first (Review Focus 3), except for an Owner's
	// invitation: whoever runs that mail service can read the link, and a
	// workspace admin must not become an owner by it (#1455 item 7). It
	// goes through the installation's mail, or the link is passed on by
	// hand.
	scope := &ws
	var ms *Mail
	if !strings.EqualFold(in.Role, "owner") {
		if ms, err = GetMail(ctx, q, scope); err != nil {
			return false, false, err
		}
	}
	if ms == nil {
		scope = nil
		if ms, err = GetMail(ctx, q, nil); err != nil || ms == nil {
			return false, false, err
		}
		// Every send counts, a new invitation or one sent again (#1455
		// item 1); counted before sending, so a failed send counts too.
		if err := countInvite(ctx, q, ws); err != nil {
			return false, false, err
		}
	}
	secret := ""
	if len(ms.sealed) > 0 {
		b, err := d.Box.Open(ms.sealed, ms.aad())
		if err != nil {
			return false, false, errors.New("the mail service's password could not be opened; enter it again in Settings, Mail")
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
		return false, false, err
	}
	return true, scope == nil, nil
}

// countInvite counts one invitation through the installation's mail, or
// refuses it past the limit. A workspace's are counted one at a time, so
// several sent at once cannot pass the limit together.
func countInvite(ctx context.Context, q db.Querier, ws uuid.UUID) error {
	b, ok := q.(interface {
		Begin(ctx context.Context) (pgx.Tx, error)
	})
	if !ok {
		return errors.New("the invitation could not be counted")
	}
	return pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('invite-sends:' || $1::text, 0))`, ws.String()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from invite_sends where sent_at < now() - interval '1 day'`); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from invite_sends where workspace_id = $1 and sent_at > now() - interval '1 hour'`, ws).Scan(&n); err != nil {
			return err
		}
		if n >= InstallationInvitesPerHour {
			return fmt.Errorf("this workspace has sent %d invitations in the last hour, the most Stackstead's own mail sends for one workspace; try again later, or set up the workspace's own mail in Settings, Mail", InstallationInvitesPerHour)
		}
		_, err := tx.Exec(ctx, `insert into invite_sends (workspace_id) values ($1)`, ws)
		return err
	})
}

// inviteText is a name people chose, made safe for one line of an email: no
// control characters or line breaks, spaces collapsed, at most max letters.
func inviteText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max])) + "…"
	}
	return s
}

// inviteMessage is the invitation email. The workspace's and the inviter's
// names are text people typed: each is kept to one short line.
func inviteMessage(in Invite) Message {
	who := inviteText(in.Inviter, 80)
	if who == "" {
		who = "Someone"
	}
	ws := inviteText(in.Workspace, 60)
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
