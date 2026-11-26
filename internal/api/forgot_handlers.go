// "Forgot your password?": a person asks for a password link by email. It is
// offered only when the installation has a mail service, and sent only
// through it. The answer is the same for every request, so it never says
// whether an address has an account.
package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// forgotAnswer is the one answer to every request.
const forgotAnswer = "If that address has an account, a link is on its way."

// forgotOffered says whether Sign in offers "Forgot your password?": the
// installation has a mail service to send the link through.
func (s *server) forgotOffered(ctx context.Context) bool {
	if s.Notify == nil {
		return false
	}
	m, err := notify.GetMail(ctx, s.Pool, nil)
	return err == nil && m != nil
}

func (s *server) forgot(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	answer := func() { writeJSON(w, 200, map[string]any{"message": forgotAnswer}) }
	email := strings.ToLower(strings.TrimSpace(in.Email))
	// Both counters count every request; past either, the same answer and
	// nothing sent.
	okAddr := s.ForgotLimiter.Attempt("forgot|" + email)
	okIP := s.ForgotLimiter.Attempt("forgot-ip|" + clientIP(r))
	if !okAddr || !okIP || !strings.Contains(email, "@") || !s.forgotOffered(r.Context()) {
		answer()
		return
	}
	tx, err := s.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	token, u, ok, err := s.Store.NewSelfLink(r.Context(), tx, email)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if !ok {
		// No account: nothing stored, nothing sent, nothing recorded.
		answer()
		return
	}
	if err := activity.Insert(r.Context(), tx, activity.Entry{
		ActorKind: string(actions.ActorPerson), ActorID: &u.ID, ActorLabel: u.Email, Action: "auth.password_link_self",
		TargetKind: "user", TargetID: u.Email, Summary: "Asked for a password link by email",
	}); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// Sent after answering, so the time taken does not tell an address with
	// an account from one without. The link is never logged.
	link, to := resetURL(s.publicURL(), token), u.Email
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if _, err := s.Notify.SendPasswordLink(ctx, s.Pool, to, link); err != nil {
			s.Logf("forgot your password: the email could not be sent: %v", err)
		}
	}()
	answer()
}
