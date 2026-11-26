// A database's major version (Phase 9 database tools, tasks 10 and 11): an
// owner asks for a new major version, which is tried on a copy first
// (database.upgrade with a new major version, or database.upgrade.rehearse);
// after a passed try, Upgrade now (database.upgrade.run), and for 7 days Go
// back (database.upgrade.back). Each answers at once while the work runs in
// the background; the latest run is read back from the service's upgrade
// endpoint, with differences named by table and never a row.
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
	RunUpgrade(ctx context.Context, st databases.UpgradeStart)
	RunGoBack(ctx context.Context, st databases.GoBackStart)
}

func (s *server) mountDatabaseUpgrades(h func(string, http.HandlerFunc)) {
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("POST /api/v1/workspaces/{ws}/databases/{id}/upgrade", sess(s.databaseUpgrade("database.upgrade")))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/upgrade/rehearse", sess(s.databaseUpgrade("database.upgrade.rehearse")))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/upgrade/run", sess(s.databaseUpgrade("database.upgrade.run")))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/upgrade/back", sess(s.databaseUpgrade("database.upgrade.back")))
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
		bg := context.WithoutCancel(r.Context())
		switch st := out.(type) {
		case databases.RehearsalStart:
			go s.DBUpgrades.RunRehearsal(bg, st)
			writeJSON(w, 202, map[string]any{"trying": true, "runId": st.RunID, "from": st.From, "to": st.To.Version})
		case databases.UpgradeStart:
			go s.DBUpgrades.RunUpgrade(bg, st)
			writeJSON(w, 202, map[string]any{"upgrading": true, "runId": st.RunID, "from": st.From, "to": st.To.Version, "minutes": st.Minutes})
		case databases.GoBackStart:
			go s.DBUpgrades.RunGoBack(bg, st)
			writeJSON(w, 202, map[string]any{"goingBack": true, "to": st.Detail.OldVersion})
		default:
			writeJSON(w, 200, out)
		}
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
