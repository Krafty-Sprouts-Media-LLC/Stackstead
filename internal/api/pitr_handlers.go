// Going back to any second (Phase 9 point-in-time, task 3): how far a
// PostgreSQL database can go back, measured from what its server's helper
// confirmed sent, and how its sending is doing. Reading needs any member who
// sees the project, as for a database's other tools.
package api

import (
	"net/http"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func (s *server) mountPITR(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/workspaces/{ws}/services/{id}/pitr", s.requireAuth(s.requireWorkspace(s.databasePITR)))
}

// pitrView is a database's window, and whether it keeps every change.
type pitrView struct {
	On bool `json:"on"`
	backups.Window
}

func (s *server) databasePITR(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	d, err := databases.Of(x)
	if x.Kind != services.KindDatabase || err != nil || d.Engine != databases.Postgres {
		WriteError(w, invalid(x.Name+" is not a PostgreSQL database."), s.Logf)
		return
	}
	win, err := backups.WindowOf(r.Context(), s.Pool, x.WorkspaceID, x.ID, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, pitrView{On: databases.ArchiveOn(x), Window: win})
}
