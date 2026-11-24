// Middleware: who is calling (session), in which workspace (membership), and
// whether they are an instance admin.
package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"

	"github.com/google/uuid"
)

type ctxKey int

const (
	keyToken ctxKey = iota
	keyUser
	keyActor
	keyWorkspace
	keyAPIToken
)

func userFrom(r *http.Request) tenancy.User   { return r.Context().Value(keyUser).(tenancy.User) }
func tokenFrom(r *http.Request) string        { return r.Context().Value(keyToken).(string) }
func actorFrom(r *http.Request) actions.Actor { return r.Context().Value(keyActor).(actions.Actor) }
func workspaceFrom(r *http.Request) uuid.UUID { return r.Context().Value(keyWorkspace).(uuid.UUID) }

// optionalUser returns the fully signed-in person (2FA done), or nil, for routes
// that work both signed in and signed out.
func (s *server) optionalUser(r *http.Request) *tenancy.User {
	c, err := r.Cookie(auth.CookieName)
	if err != nil || c.Value == "" {
		return nil
	}
	sess, err := s.Sessions.Lookup(r.Context(), c.Value)
	if err != nil || !sess.MFAPassed {
		return nil
	}
	u, err := s.Store.UserByID(r.Context(), sess.UserID)
	if err != nil {
		return nil
	}
	return &u
}

// requireSession loads the signed-in person. allowPendingMFA lets a session
// that still owes its 2FA code reach the routes that finish or end sign-in.
func (s *server) requireSession(allowPendingMFA bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(auth.CookieName)
		if err != nil || c.Value == "" {
			WriteError(w, errUnauthenticated, s.Logf)
			return
		}
		sess, err := s.Sessions.Lookup(r.Context(), c.Value)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		if !sess.MFAPassed && !allowPendingMFA {
			WriteError(w, errMFAPending, s.Logf)
			return
		}
		u, err := s.Store.UserByID(r.Context(), sess.UserID)
		if err != nil {
			WriteError(w, errUnauthenticated, s.Logf)
			return
		}
		ctx := context.WithValue(r.Context(), keyToken, c.Value)
		ctx = context.WithValue(ctx, keyUser, u)
		next(w, r.WithContext(ctx))
	}
}

var errBadToken = &Error{Status: 401, Code: "unauthenticated", Message: "This API token is not valid. It may have been revoked or have expired. Create a new one in Settings, API tokens."}

// requireAuth lets a request in with a session, or with a personal API token
// (Authorization: Bearer ss_p_...), which acts as the person who made it.
// Deploy tokens only work on the deploy endpoint: anywhere else they find
// nothing. Routes that need a person at a browser (signing in, two-step
// sign-in, managing tokens) use requireSession, which reads only the cookie.
func (s *server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			s.requireSession(false, next)(w, r)
			return
		}
		t, err := tokens.Lookup(r.Context(), s.Pool, strings.TrimSpace(raw))
		if err != nil {
			WriteError(w, errBadToken, s.Logf)
			return
		}
		if t.Scope != tokens.ScopePersonal {
			WriteError(w, errNotFound, s.Logf)
			return
		}
		u, err := s.Store.UserByID(r.Context(), t.UserID)
		if err != nil {
			WriteError(w, errBadToken, s.Logf)
			return
		}
		ctx := context.WithValue(r.Context(), keyToken, "")
		ctx = context.WithValue(ctx, keyUser, u)
		ctx = context.WithValue(ctx, keyAPIToken, t)
		next(w, r.WithContext(ctx))
	}
}

// requireWorkspace checks membership of the {ws} path workspace. Non-members
// get "not found", so the response never reveals that the workspace exists.
func (s *server) requireWorkspace(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The workspace by its id, or by its short name as the dashboard's
		// addresses carry it (issue 453). Either way, a person who is not a
		// member gets the same "not found" as for one that does not exist.
		wsID, err := uuid.Parse(r.PathValue("ws"))
		if err != nil {
			if err := s.Pool.QueryRow(r.Context(), `select id from workspaces where slug = $1`, r.PathValue("ws")).Scan(&wsID); err != nil {
				WriteError(w, errNotFound, s.Logf)
				return
			}
		}
		u := userFrom(r)
		t, viaToken := r.Context().Value(keyAPIToken).(tokens.Token)
		if viaToken && t.WorkspaceID != wsID {
			WriteError(w, errNotFound, s.Logf) // a token works in its own workspace only
			return
		}
		m, err := s.Store.Membership(r.Context(), wsID, u.ID)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		a := actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: u.Email, Role: m.Role, InstanceAdmin: u.InstanceAdmin}
		if viaToken {
			a.Label = "Token " + t.Name + " (" + u.Email + ")"
			a.InstanceAdmin = false // instance-wide powers need a session
		}
		ctx := context.WithValue(r.Context(), keyActor, a)
		ctx = context.WithValue(ctx, keyWorkspace, wsID)
		next(w, r.WithContext(ctx))
	}
}

// requireInstanceAdmin allows only instance admins and sets an instance-level actor.
func (s *server) requireInstanceAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r)
		if !u.InstanceAdmin {
			WriteError(w, errForbidden, s.Logf)
			return
		}
		a := actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: u.Email, InstanceAdmin: true}
		next(w, r.WithContext(context.WithValue(r.Context(), keyActor, a)))
	}
}
