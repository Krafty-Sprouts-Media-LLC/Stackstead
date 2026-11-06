// Handlers for API tokens. Every one needs a signed-in session: a token can
// never create, list or rotate tokens.
package api

import (
	"net/http"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

func (s *server) mountTokens(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("GET /api/v1/workspaces/{ws}/tokens", ws(s.listTokens))
	h("POST /api/v1/workspaces/{ws}/tokens", act("token.create", 200, nil))
	h("DELETE /api/v1/workspaces/{ws}/tokens/{id}", act("token.revoke", 200, map[string]string{"id": "id"}))
	h("POST /api/v1/workspaces/{ws}/tokens/{id}/rotate", act("token.rotate", 200, map[string]string{"id": "id"}))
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
