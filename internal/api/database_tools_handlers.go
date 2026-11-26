// A database's tools (Phase 9 database tools): where a PostgreSQL
// database's time goes over the last 24 hours, and turning that on for a
// database made before it was on by default. Reading needs any member who
// sees the project; turning it on is database.statements.on (admins and
// owners), which restarts the database once.
package api

import (
	"net/http"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func (s *server) mountDatabaseTools(h func(string, http.HandlerFunc)) {
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/services/{id}/statements", s.requireAuth(s.requireWorkspace(s.databaseStatements)))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/statements", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.statements.on", 200, map[string]string{"id": "databaseId"})
	}))
}

// topStatementsShown is how many statements the part panel lists.
const topStatementsShown = 3

func (s *server) databaseStatements(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	d, err := databases.Of(x)
	if x.Kind != services.KindDatabase || err != nil || d.Engine != databases.Postgres {
		WriteError(w, invalid(x.Name+" is not a PostgreSQL database."), s.Logf)
		return
	}
	on := databases.StatementsOn(x)
	list := []databases.Statement{}
	if on {
		now := s.Now()
		if list, err = databases.TopStatements(r.Context(), s.Pool, x.ID, now.Add(-24*time.Hour), now, topStatementsShown); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"on": on, "statements": list})
}
