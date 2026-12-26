// Handlers for variables and secrets. Lists never carry secret values;
// revealing one is an action, so it is logged.
package api

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func (s *server) mountVariables(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("GET /api/v1/workspaces/{ws}/environments/{id}/variables", ws(s.listVariables))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/variables", act("variable.set", 200, map[string]string{"id": "environmentId"}))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/variables/set-for", act("variable.set_for", 200, map[string]string{"id": "environmentId"}))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/variables/use-shared", act("variable.use_shared", 200, map[string]string{"id": "environmentId"}))
	h("DELETE /api/v1/workspaces/{ws}/variables/{id}", act("variable.delete", 200, map[string]string{"id": "id"}))
	h("POST /api/v1/workspaces/{ws}/services/{id}/shared-variables", act("variable.share_with", 200, map[string]string{"id": "serviceId"}))
	h("POST /api/v1/workspaces/{ws}/variables/{id}/reveal", act("variable.reveal", 200, map[string]string{"id": "id"}))
	h("GET /api/v1/workspaces/{ws}/services/{id}/variables", ws(s.serviceVariables))
}

func (s *server) listVariables(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	list, err := variables.List(r.Context(), s.Pool, s.Box, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"variables": list})
}

// serviceVariables is the final list a service gets with its next deploy,
// with where each value comes from. Secret values are left out.
func (s *server) serviceVariables(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	svc, err := services.Get(ctx, s.Pool, actorFrom(r), ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// With what Stackstead fills in (database addresses and the rest), as a
	// deploy would, so the list can say which values are set for the part.
	// Read in a transaction that is always rolled back: filling them can
	// record a database user for a link, and a look must change nothing
	// (#1463 item 4). The next deploy records it for real.
	look := func() (variables.Resolved, error) {
		tx, err := s.Pool.Begin(ctx)
		if err != nil {
			return variables.Resolved{}, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		var auto map[string]variables.Automatic
		if s.Automatic != nil {
			if auto, err = s.Automatic(ctx, tx, svc); err != nil {
				return variables.Resolved{}, err
			}
		}
		return variables.Resolve(ctx, tx, s.Box, ws, id, auto, variables.Next)
	}
	res, err := look()
	if lookClashed(err) {
		// The minute's loop or a deploy recorded the same user meanwhile,
		// and a clash ends the whole transaction (#1660 review): read again,
		// which now finds the one recorded.
		res, err = look()
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	secret := map[string]bool{}
	for _, v := range res.SecretValues() {
		secret[v] = true
	}
	items := []map[string]any{}
	for name, src := range res.Sources {
		item := map[string]any{"name": name, "source": src}
		if v, ok := res.Env[name]; ok {
			if res.Secret[name] || secret[v] {
				item["secret"] = true
			} else {
				// Masked as well, in case a value contains a secret.
				item["value"] = variables.Mask(res, v)
			}
		} else {
			item["asFile"] = true
		}
		items = append(items, item)
	}
	writeJSON(w, 200, map[string]any{"variables": items})
}

// lookClashed reports an error from a unique clash, or from a transaction a
// clash already ended: a look that met a row recorded at the same moment.
func lookClashed(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && (pe.Code == "23505" || pe.Code == "25P02")
}
