// Handlers for API tokens. Every one needs a signed-in session: a token can
// never create, list or rotate tokens.
package api

import (
	"net/http"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

func (s *server) mountTokens(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("GET /api/v1/workspaces/{ws}/tokens", ws(s.listTokens))
	h("GET /api/v1/whoami", s.whoami)
	h("POST /api/v1/workspaces/{ws}/tokens", ws(s.createToken))
	h("DELETE /api/v1/workspaces/{ws}/tokens/{id}", act("token.revoke", 200, map[string]string{"id": "id"}))
	h("POST /api/v1/workspaces/{ws}/tokens/{id}/rotate", act("token.rotate", 200, map[string]string{"id": "id"}))
	h("POST /api/v1/workspaces/{ws}/tokens/{id}/webhook-secret", act("token.webhook_secret", 200, map[string]string{"id": "id"}))
}

func (s *server) listTokens(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	list, err := tokens.List(r.Context(), s.Pool, workspaceFrom(r), a.UserID, a.Role.AtLeast(tenancy.RoleAdmin))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if list == nil {
		list = []tokens.Token{}
	}
	writeJSON(w, 200, map[string]any{"tokens": list})
}

// whoami tells a token's holder (the command-line tool, or an app that
// updates itself) whose token it is and which workspace it works in. An
// app's own token (#2473) is nobody's, so its email is empty; Teme asks this
// to know whether its token works (#2519).
func (s *server) whoami(w http.ResponseWriter, r *http.Request) {
	raw, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	t, err := s.deployingToken(r.Context(), strings.TrimSpace(raw))
	if err != nil || t.Scope == tokens.ScopeMCP {
		WriteError(w, errBadToken, s.Logf)
		return
	}
	email := ""
	if !t.OfApp {
		u, err := s.Store.UserByID(r.Context(), t.UserID)
		if err != nil {
			WriteError(w, errBadToken, s.Logf)
			return
		}
		email = u.Email
	}
	writeJSON(w, 200, map[string]any{"workspaceId": t.WorkspaceID, "email": email, "scope": t.Scope, "name": t.Name, "targetId": t.TargetID})
}
