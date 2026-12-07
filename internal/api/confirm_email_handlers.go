// Confirming your own address with a code sent to it (#11): for an account
// made from an invitation link that was passed on by hand. The code goes
// only through the installation's mail service.
package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (s *server) sendEmailCode(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	confirmed, err := s.Store.EmailConfirmed(r.Context(), u.ID)
	switch {
	case err != nil:
		WriteError(w, err, s.Logf)
		return
	case confirmed:
		WriteError(w, invalid("Your email address is already confirmed."), s.Logf)
		return
	case !s.forgotOffered(r.Context()):
		WriteError(w, invalid("This Stackstead has no mail service to send the code with. Ask whoever runs it to set one up in Settings, Mail."), s.Logf)
		return
	case !s.ForgotLimiter.Attempt("confirm-email|" + u.ID.String()):
		WriteError(w, invalid("Too many codes were asked for. Try again later."), s.Logf)
		return
	}
	code, err := s.Store.NewEmailCode(r.Context(), s.Pool, u.ID)
	if errors.Is(err, tenancy.ErrEmailCodesToday) {
		WriteError(w, invalid("Enough codes were sent today. Use the last one you were sent while it still works (15 minutes), or ask again tomorrow."), s.Logf)
		return
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	sent, err := s.Notify.SendEmailCode(r.Context(), s.Pool, u.Email, code)
	if err != nil || !sent {
		if err != nil {
			s.Logf("confirming an email address: the code could not be sent: %v", err)
		}
		WriteError(w, invalid("The code could not be sent. Try again in a few minutes."), s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *server) confirmEmail(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	var in struct{ Code string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	tx, err := s.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	useErr := s.Store.UseEmailCode(r.Context(), tx, u.ID, strings.TrimSpace(in.Code))
	if useErr != nil && !errors.Is(useErr, tenancy.ErrEmailCodeInvalid) {
		WriteError(w, useErr, s.Logf)
		return
	}
	if useErr == nil {
		if err := activity.Insert(r.Context(), tx, activity.Entry{
			ActorKind: string(actions.ActorPerson), ActorID: &u.ID, ActorLabel: u.Email, Action: "auth.email_confirmed",
			TargetKind: "user", TargetID: u.Email, Summary: "Confirmed their email address with a code sent to it",
		}); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
	}
	// A wrong try is saved too: it counts against the code.
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if useErr != nil {
		WriteError(w, invalid("That code is not right, or it has expired. Ask for a new one."), s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
