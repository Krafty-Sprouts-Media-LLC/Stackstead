// Instance, People: every account with how many workspaces it is in (never
// which), and the instance admin's tools: reset two-step sign-in, hand out a
// single-use password link, and grant or remove instance admin. Plus the
// signed-out endpoint that spends a password link.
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

func (s *server) mountPeople(h func(string, http.HandlerFunc)) {
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireInstanceAdmin(fn)) }
	h("GET /api/v1/admin/users", admin(s.listUsers))
	h("POST /api/v1/admin/users/{id}/reset-2fa", admin(func(w http.ResponseWriter, r *http.Request) {
		s.execInput(w, r, "user.reset_2fa", map[string]any{"userId": r.PathValue("id")})
	}))
	h("POST /api/v1/admin/users/{id}/password-link", admin(func(w http.ResponseWriter, r *http.Request) {
		s.execInput(w, r, "user.password_link", map[string]any{"userId": r.PathValue("id")})
	}))
	h("PATCH /api/v1/admin/users/{id}", admin(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ InstanceAdmin *bool }
		if err := decode(r, &body); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		if body.InstanceAdmin == nil {
			WriteError(w, invalid("Say whether this person should be an instance admin: instanceAdmin true or false."), s.Logf)
			return
		}
		s.execInput(w, r, "user.set_instance_admin", map[string]any{"userId": r.PathValue("id"), "instanceAdmin": *body.InstanceAdmin})
	}))
	h("POST /api/v1/auth/reset", s.resetPassword)
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListUsers(r.Context())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, u := range list {
		items = append(items, map[string]any{
			"id": u.ID, "email": u.Email, "totpEnabled": u.TOTPEnabled, "instanceAdmin": u.InstanceAdmin,
			"workspaces": u.Workspaces, "lastLoginAt": timeOrNil(u.LastLoginAt), "createdAt": u.CreatedAt,
		})
	}
	writeJSON(w, 200, map[string]any{"users": items})
}

// resetURL is the page that spends a password link.
func resetURL(publicURL, token string) string {
	return strings.TrimRight(publicURL, "/") + "/reset/" + token
}

func parseUserID(c actions.Call) (uuid.UUID, error) {
	id, err := parseUser(c)
	if errors.Is(err, tenancy.ErrNotMember) {
		return uuid.Nil, tenancy.ErrNotFound
	}
	return id, err
}

func registerPeopleActions(reg *actions.Registry, store *tenancy.Store, publicURL func() string, tell *notify.Deps, now func() time.Time) {
	reg.Register(actions.Definition{
		Name: "user.reset_2fa", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			id, err := parseUserID(c)
			if err != nil {
				return actions.Result{}, err
			}
			email, err := store.ResetTOTP(ctx, tx, id)
			if err != nil {
				return actions.Result{}, err
			}
			// Signed-in sessions passed the old second step; end them all, and
			// the tokens that act as the person (#89).
			ended, err := auth.EndAccessForUserIn(ctx, tx, id)
			if err != nil {
				return actions.Result{}, err
			}
			if tell != nil {
				at := now()
				if _, err := tell.TellOwners(ctx, tx, id, func(ws *uuid.UUID) notify.Message {
					return notify.TwoStepResetMessage(email, c.Actor.Label, at, ws)
				}); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{
				Output: map[string]any{"ok": true, "tokensEnded": ended},
				Activity: activity.Entry{
					Summary:    "Reset two-step sign-in for " + email + ". They were signed out everywhere" + tokensEndedWords(ended) + ", and can turn it on again after signing in.",
					TargetKind: "user", TargetID: email,
				},
			}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "user.password_link", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			id, err := parseUserID(c)
			if err != nil {
				return actions.Result{}, err
			}
			token, email, err := store.CreatePasswordLink(ctx, tx, id, c.Actor.UserID)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"link": resetURL(publicURL(), token), "expiresAt": time.Now().Add(tenancy.PasswordLinkTTL)},
				Activity: activity.Entry{
					Summary:    "Created a password link for " + email + ". It works once, within one hour.",
					TargetKind: "user", TargetID: email,
				},
			}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "user.set_instance_admin", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			id, err := parseUserID(c)
			if err != nil {
				return actions.Result{}, err
			}
			var in struct{ InstanceAdmin bool }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			email, err := store.SetInstanceAdmin(ctx, tx, id, in.InstanceAdmin)
			if err != nil {
				return actions.Result{}, err
			}
			summary := "Made " + email + " an instance admin"
			if !in.InstanceAdmin {
				summary = "Removed instance admin from " + email
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: summary, TargetKind: "user", TargetID: email},
			}, nil
		},
	})
}

// resetPassword spends a password link. Like first-time setup it runs signed
// out, outside the action registry, and writes its own Activity entry.
func (s *server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Password string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if err := auth.ValidatePassword(in.Password); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// Each try hashes the new password, before anyone is signed in (#45).
	if !s.AddressLimiter.Attempt("reset-ip|" + addressKey(clientIP(r))) {
		WriteError(w, errRateLimited, s.Logf)
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	tx, err := s.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	u, err := s.Store.UsePasswordLink(r.Context(), tx, in.Token, hash)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// Whoever was signed in with the old password is signed out, and the
	// tokens that act as the person end (#89).
	ended, err := auth.EndAccessForUserIn(r.Context(), tx, u.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if err := activity.Insert(r.Context(), tx, activity.Entry{
		ActorKind: string(actions.ActorPerson), ActorID: &u.ID, ActorLabel: u.Email, Action: "auth.password_reset",
		TargetKind: "user", TargetID: u.Email,
		Summary: "Set a new password with a password link. Every earlier session was signed out" + tokensEndedWords(ended) + ".",
	}); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// tokensEndedWords says how many personal and AI-client tokens a reset ended,
// and that deploy tokens keep working (#89).
func tokensEndedWords(n int64) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "; their 1 personal or AI-client token was ended (deploy tokens keep working; revoke them in Settings, API tokens if they may be known)"
	}
	return fmt.Sprintf("; their %d personal and AI-client tokens were ended (deploy tokens keep working; revoke them in Settings, API tokens if they may be known)", n)
}
