// Turning off your own two-step sign-in (#36, design
// docs/superpowers/specs/2026-12-04-turn-off-two-step-design.md): the
// password, then a current code, then one transaction that forgets the
// secret, signs out every other session, ends personal and AI-client keys,
// writes Activity and tells the owners of each workspace the person is in.
package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// keepSessionKey carries the caller's own session token from the handler to
// the action, which keeps that one session. It never travels in the
// action's input, so no caller can name a session to keep.
type keepSessionKey struct{}

// twoStepOffKey is this action's own limiter key: a stolen session spending
// wrong answers here must not use up the sign-in code step's key
// (2fa|<user>) and lock the real owner out of signing in.
func twoStepOffKey(id uuid.UUID) string { return "2fa-off|" + id.String() }

func (s *server) disable2FA(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password, Code string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	u := userFrom(r)
	if !u.TOTPEnabled {
		WriteError(w, invalid(tenancy.ErrTOTPOff.Error()), s.Logf)
		return
	}
	if strings.TrimSpace(in.Password) == "" || strings.TrimSpace(in.Code) == "" {
		WriteError(w, invalid("Enter your password and a code from your app."), s.Logf)
		return
	}
	key := twoStepOffKey(u.ID)
	if !s.Limiter.Attempt(key) {
		WriteError(w, errRateLimited, s.Logf)
		return
	}
	// The password first: when it is wrong the code is never checked, so a
	// valid code is not used up by a wrong password.
	_, hash, err := s.Store.UserByEmail(r.Context(), u.Email)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if ok, err := auth.VerifyPassword(hash, in.Password); err != nil || !ok {
		if errors.Is(err, auth.ErrBusy) {
			WriteError(w, err, s.Logf)
			return
		}
		WriteError(w, invalid("That password is not right."), s.Logf)
		return
	}
	// Then the code, which is accepted once per step.
	ok, err := s.TOTP.Verify(r.Context(), u.ID, strings.TrimSpace(in.Code))
	if err != nil && !errors.Is(err, auth.ErrBadCode) {
		WriteError(w, err, s.Logf)
		return
	}
	if !ok {
		WriteError(w, invalid(auth.ErrBadCode.Error()), s.Logf)
		return
	}
	actor := actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: u.Email}
	ctx := context.WithValue(r.Context(), keepSessionKey{}, tokenFrom(r))
	out, err := s.Actions.Execute(ctx, "user.disable_2fa", actions.Call{Actor: actor})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.Limiter.Reset(key)
	writeJSON(w, 200, out)
}

// twoStepOffMessage is the notice an owner gets. ws is nil for the instance
// admins of a person in no workspace.
func twoStepOffMessage(email string, at time.Time, ws *uuid.UUID) notify.Message {
	todo := "If this was not them: an instance admin can reset their password and two-step sign-in in Control server, People"
	if ws != nil {
		todo += "; a workspace owner can remove them from this workspace in Settings, People."
	} else {
		todo += "."
	}
	return notify.Message{
		Subject: "Two-step sign-in turned off",
		What:    email + " turned off their own two-step sign-in at " + at.UTC().Format("15:04 UTC on 2 January 2006") + ". Their other sessions were signed out.",
		Todo:    todo,
	}
}

func registerTwoStepOffAction(reg *actions.Registry, store *tenancy.Store, tell *notify.Deps, now func() time.Time) {
	reg.Register(actions.Definition{
		Name: "user.disable_2fa", Risk: actions.RiskNeverAI, Self: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			keep, _ := ctx.Value(keepSessionKey{}).(string)
			if keep == "" {
				return actions.Result{}, actions.ErrForbidden
			}
			id := c.Actor.UserID
			email, err := store.DisableTOTP(ctx, tx, id)
			if errors.Is(err, tenancy.ErrTOTPOff) {
				return actions.Result{}, actions.Invalid(err.Error())
			}
			if err != nil {
				return actions.Result{}, err
			}
			ended, err := auth.EndAccessForUserExceptIn(ctx, tx, id, keep)
			if err != nil {
				return actions.Result{}, err
			}
			summary := "Turned off their own two-step sign-in. Their other sessions were signed out" + keysEndedWords(ended) + "."
			var told []notify.Told
			if tell != nil {
				at := now()
				if told, err = tell.TellOwners(ctx, tx, id, func(ws *uuid.UUID) notify.Message { return twoStepOffMessage(email, at, ws) }); err != nil {
					return actions.Result{}, err
				}
			}
			var noMail []string
			for _, t := range told {
				if !t.NoMail {
					continue
				}
				if t.WorkspaceID == nil {
					noMail = append(noMail, "the installation")
				} else {
					noMail = append(noMail, t.Name)
				}
			}
			if len(noMail) > 0 {
				summary += " No mail is set up for " + strings.Join(noMail, ", ") + ", so nobody there was told by email."
			}
			// Each workspace's own Activity says it too, for its owners.
			for _, t := range told {
				if t.WorkspaceID == nil {
					continue
				}
				e := actions.Followup("user.disable_2fa", c, activity.Entry{WorkspaceID: t.WorkspaceID, Summary: summary, TargetKind: "user", TargetID: email})
				if err := activity.Insert(ctx, tx, e); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{
				Output:   map[string]any{"ok": true, "tokensEnded": ended},
				Activity: activity.Entry{Summary: summary, TargetKind: "user", TargetID: email},
			}, nil
		},
	})
}

// keysEndedWords says how many personal and AI-client keys ended.
func keysEndedWords(n int64) string {
	switch n {
	case 0:
		return ""
	case 1:
		return " and 1 key ended"
	}
	return fmt.Sprintf(" and %d keys ended", n)
}
