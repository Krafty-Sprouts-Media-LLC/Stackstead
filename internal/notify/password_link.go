// "Forgot your password?" by email: the link goes only through the
// installation's mail service, never a workspace's (a workspace's mail
// server is run by whoever runs that workspace, and a reset link is a way
// into the person's whole account).
package notify

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// passwordSendTimeout bounds one send.
const passwordSendTimeout = 20 * time.Second

// SendPasswordLink emails a password link through the installation's mail
// service. sent is false with a nil error when it has none.
func (d *Deps) SendPasswordLink(ctx context.Context, q db.Querier, to, link string) (sent bool, err error) {
	s := d.Senders[KindEmail]
	if s == nil {
		return false, nil
	}
	ms, err := GetMail(ctx, q, nil)
	if err != nil || ms == nil {
		return false, err
	}
	secret := ""
	if len(ms.sealed) > 0 {
		b, err := d.Box.Open(ms.sealed, ms.aad())
		if err != nil {
			return false, errors.New("the installation's mail service password could not be opened")
		}
		secret = string(b)
	}
	ch := Channel{Kind: KindEmail, Name: "Password link", Config: ms.config(strings.TrimSpace(to))}
	ctx, cancel := context.WithTimeout(ctx, passwordSendTimeout)
	defer cancel()
	if err := s.Send(ctx, ch, secret, Message{
		Subject: "Set a new password for Stackstead",
		What:    "Someone asked for a link to set a new password for this Stackstead account.",
		Todo:    "Open the link to set a new password. It works once, for 30 minutes. If you did not ask for it, ignore this email.",
		Link:    link,
	}); err != nil {
		return false, err
	}
	return true, nil
}
