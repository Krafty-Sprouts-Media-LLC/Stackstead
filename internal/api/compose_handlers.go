// Handlers for Compose import: see the plan (nothing is written), import it,
// or import a changed file again.
package api

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (s *server) mountCompose(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, 200, path) })
	}
	h("POST /api/v1/workspaces/{ws}/environments/{id}/compose/plan", ws(s.composePlan))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/compose/import", act("compose.import", map[string]string{"id": "environmentId"}))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/compose/reimport", act("compose.reimport", map[string]string{"id": "environmentId"}))
}

// composePlan shows what an import would make. Values never appear in it.
// It needs a developer, like the import: it runs the Compose loader on what
// the caller sends, so a viewer has no business doing that (#109).
func (s *server) composePlan(w http.ResponseWriter, r *http.Request) {
	if err := requireRole(r, tenancy.RoleDeveloper); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if _, err := projects.GetEnvironment(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var body struct {
		File  string
		Files map[string]string
	}
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	files := map[string][]byte{}
	for k, v := range body.Files {
		files[k] = []byte(v)
	}
	p, err := compose.Plan(r.Context(), []byte(body.File), files)
	if err != nil {
		WriteError(w, invalid(err.Error()), s.Logf)
		return
	}
	writeJSON(w, 200, p)
}
