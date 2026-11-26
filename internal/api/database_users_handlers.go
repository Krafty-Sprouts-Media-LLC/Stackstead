// A database's users (Phase 9 database tools, tasks 7 and 8): which user each
// linked app signs in as, and changing an app's password without cutting it
// off. Listing needs any member who sees the database and shows no
// password; changing is database.user.password (admins and owners), which
// answers at once while the change runs in the background, each step in
// Activity.
package api

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// DBUsers changes an app's database password in the background.
type DBUsers interface {
	ChangePassword(ctx context.Context, pc databases.PasswordChange)
}

func (s *server) mountDatabaseUsers(h func(string, http.HandlerFunc)) {
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/databases/{id}/users", s.requireAuth(s.requireWorkspace(s.databaseUsers)))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/users/{app}/password", sess(s.databasePassword))
}

func (s *server) databaseUsers(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	if x.Kind != services.KindDatabase {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	list, err := databases.LinkedUsers(r.Context(), s.Pool, x.WorkspaceID, x.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"users": list})
}

func (s *server) databasePassword(w http.ResponseWriter, r *http.Request) {
	id, err1 := uuid.Parse(r.PathValue("id"))
	app, err2 := uuid.Parse(r.PathValue("app"))
	if err1 != nil || err2 != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if s.DBUsers == nil {
		WriteError(w, invalid("Changing a database password is not available on this control server."), s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "database.user.password", callFor(r, mustJSON(map[string]any{"databaseId": id, "serviceId": app})))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	pc := out.(databases.PasswordChange)
	go s.DBUsers.ChangePassword(context.WithoutCancel(r.Context()), pc)
	writeJSON(w, 202, map[string]any{"changing": true, "user": pc.Name})
}
