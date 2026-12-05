// The check before a move of an app's environment to another server
// (#546): what the More menu's "Move to" and its confirm show. Owners
// only, as moves are.
package api

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/movecheck"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (s *server) mountMoves(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/workspaces/{ws}/environments/{id}/move-check", s.requireAuth(s.requireWorkspace(s.moveCheck)))
}

func (s *server) moveCheck(w http.ResponseWriter, r *http.Request) {
	if s.Moves == nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if !actorFrom(r).Role.AtLeast(tenancy.RoleOwner) {
		WriteError(w, actions.ErrForbidden, s.Logf)
		return
	}
	env, err1 := uuid.Parse(r.PathValue("id"))
	to, err2 := uuid.Parse(r.URL.Query().Get("to"))
	if err1 != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if err2 != nil {
		WriteError(w, invalid("Choose the server to move to."), s.Logf)
		return
	}
	rep, err := s.Moves.Check(r.Context(), workspaceFrom(r), env, to)
	if errors.Is(err, movecheck.ErrNotFound) {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, rep)
}
