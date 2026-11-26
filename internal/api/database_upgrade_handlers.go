// A database's major version (Phase 9 database tools, task 10): an owner
// asks for a new major version, which is tried on a copy first. Asking
// (database.upgrade with a new major version, or database.upgrade.rehearse)
// answers at once while the try runs in the background; the latest try is
// read back from the service's upgrade endpoint, with differences named by
// table and never a row.
package api

import (
	"context"
	"net/http"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// DBUpgrades runs a database's version tries in the background.
type DBUpgrades interface {
	RunRehearsal(ctx context.Context, st databases.RehearsalStart)
}

func (s *server) mountDatabaseUpgrades(h func(string, http.HandlerFunc)) {
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("POST /api/v1/workspaces/{ws}/databases/{id}/upgrade", sess(s.databaseUpgrade("database.upgrade")))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/upgrade/rehearse", sess(s.databaseUpgrade("database.upgrade.rehearse")))
	h("GET /api/v1/workspaces/{ws}/services/{id}/upgrade", s.requireAuth(s.requireWorkspace(s.databaseUpgradeRun)))
}

func (s *server) databaseUpgrade(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Version string `json:"version"`
		}
		if err := decode(r, &in); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		if s.DBUpgrades == nil {
			WriteError(w, invalid("Trying a new version on a copy is not available on this control server."), s.Logf)
			return
		}
		out, err := s.Actions.Execute(r.Context(), action, callFor(r, mustJSON(map[string]any{"databaseId": r.PathValue("id"), "version": in.Version})))
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		st, ok := out.(databases.RehearsalStart)
		if !ok {
			writeJSON(w, 200, out)
			return
		}
		go s.DBUpgrades.RunRehearsal(context.WithoutCancel(r.Context()), st)
		writeJSON(w, 202, map[string]any{"trying": true, "runId": st.RunID, "from": st.From, "to": st.To.Version})
	}
}

func (s *server) databaseUpgradeRun(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	if x.Kind != services.KindDatabase {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	run, err := databases.LatestUpgrade(r.Context(), s.Pool, x.WorkspaceID, x.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"run": run})
}
