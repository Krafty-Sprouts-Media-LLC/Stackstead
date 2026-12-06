// Handlers for an app's preview rules (#1306, decision 0019). Changing them
// and reading the preview password are actions, so they are logged.
package api

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/previews"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func (s *server) mountPreviews(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("GET /api/v1/workspaces/{ws}/projects/{id}/previews", ws(s.previewRules))
	h("PUT /api/v1/workspaces/{ws}/projects/{id}/previews", act("previews.set", 200, map[string]string{"id": "projectId"}))
	h("POST /api/v1/workspaces/{ws}/projects/{id}/previews/password", act("previews.reveal_password", 200, map[string]string{"id": "projectId"}))
	// The app's previews, and an outside pull request's commit allowed or
	// declined (body {"sha": the commit looked at}).
	h("GET /api/v1/workspaces/{ws}/projects/{id}/previews/list", ws(s.previewList))
	h("POST /api/v1/workspaces/{ws}/previews/{id}/allow", act("preview.allow", 200, map[string]string{"id": "previewId"}))
	h("POST /api/v1/workspaces/{ws}/previews/{id}/decline", act("preview.decline", 200, map[string]string{"id": "previewId"}))
	// "In previews" on a secret (#1306 [R6]): body {"on": true|false}.
	h("POST /api/v1/workspaces/{ws}/variables/{id}/in-previews", act("variable.in_previews", 200, map[string]string{"id": "id"}))
}

func (s *server) previewRules(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	p, err := projects.Get(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	rules, err := previews.Get(r.Context(), s.Pool, workspaceFrom(r), p.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (s *server) previewList(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	p, err := projects.Get(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	list, err := previews.List(r.Context(), s.Pool, workspaceFrom(r), p.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if list == nil {
		list = []previews.Preview{}
	}
	for i, pv := range list {
		if pv.EnvironmentID == nil {
			continue
		}
		parts, err := services.InEnvironment(r.Context(), s.Pool, workspaceFrom(r), *pv.EnvironmentID)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		for _, x := range parts {
			if h := domains.Temporary(r.Context(), s.Pool, x); h != "" && (list[i].Address == "" || x.Name == "web") {
				list[i].Address = h
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"previews": list})
}
