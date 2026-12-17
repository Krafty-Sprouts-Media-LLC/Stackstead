// Going back to any second (Phase 9 point-in-time, tasks 3 and 4): how far
// a PostgreSQL database can go back, measured from what its server's helper
// confirmed sent, how its sending is doing, and its named moments. Reading
// needs any member who sees the project, as for a database's other tools;
// naming a moment is database.moment.name (developers and up).
package api

import (
	"net/http"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func (s *server) mountPITR(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/workspaces/{ws}/services/{id}/pitr", s.requireAuth(s.requireWorkspace(s.databasePITR)))
	h("GET /api/v1/workspaces/{ws}/services/{id}/moments", s.requireAuth(s.requireWorkspace(s.databaseMoments)))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/moments", s.requireSession(false, s.requireWorkspace(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.moment.name", 201, map[string]string{"id": "databaseId"})
	})))
	// Turn on (admins and up): the database restarts once to keep every change.
	h("POST /api/v1/workspaces/{ws}/databases/{id}/pitr/on", s.requireSession(false, s.requireWorkspace(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.pitr.on", 200, map[string]string{"id": "databaseId"})
	})))
}

func (s *server) databaseMoments(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	if x.Kind != services.KindDatabase {
		WriteError(w, invalid(x.Name+" is not a database."), s.Logf)
		return
	}
	list, err := backups.Moments(r.Context(), s.Pool, x.WorkspaceID, x.ID, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"moments": list})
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
	// Why there is no window yet can name what held the server: only an app this person sees.
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	names, err := backups.VisibleNames(r.Context(), s.Pool, x.WorkspaceID, all, ids)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	win.WhyNone = backups.HideHolder(win.WhyNone, names)
	writeJSON(w, 200, pitrView{On: databases.ArchiveOn(x), Window: win})
}
