// The code that confirms an account's address (#11): it goes only through
// the installation's mail service, never a workspace's, whose mail server is
// its admins' to choose and read.
package notify

import (
	"context"
	"errors"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// SendEmailCode emails a confirmation code through the installation's mail
// service. sent is false with a nil error when it has none.
func (d *Deps) SendEmailCode(ctx context.Context, q db.Querier, to, code string) (sent bool, err error) {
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
	ch := Channel{Kind: KindEmail, Name: "Confirmation code", Config: ms.config(strings.TrimSpace(to))}
	ctx, cancel := context.WithTimeout(ctx, passwordSendTimeout)
	defer cancel()
	if err := s.Send(ctx, ch, secret, Message{
		Subject: "Your Stackstead code: " + code,
		What:    "Your code to confirm this email address for Stackstead is " + code + ".",
		Todo:    "Type it in Settings, Your account. It works for 15 minutes. If you did not ask for it, ignore this email.",
	}); err != nil {
		return false, err
	}
	return true, nil
}
