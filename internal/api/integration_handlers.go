// Handlers for a workspace's connections to outside services (registry
// logins). Secrets are never returned.
package api

import (
	"net/http"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
)

func (s *server) mountIntegrations(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) }
	}
	h("GET /api/v1/workspaces/{ws}/integrations", ws(s.listIntegrations))
	// Adding a secret needs a person at a browser, not a token.
	h("POST /api/v1/workspaces/{ws}/integrations/registries", sess(act("integration.registry.add", 200, nil)))
	h("DELETE /api/v1/workspaces/{ws}/integrations/{id}", sess(act("integration.delete", 200, map[string]string{"id": "id"})))
	h("PUT /api/v1/workspaces/{ws}/groups/{id}/watch", ws(act("group.set_watch", 200, map[string]string{"id": "groupId"})))
}

func (s *server) listIntegrations(w http.ResponseWriter, r *http.Request) {
	list, err := integrations.List(r.Context(), s.Pool, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if list == nil {
		list = []integrations.Integration{}
	}
	writeJSON(w, 200, map[string]any{"integrations": list})
}
