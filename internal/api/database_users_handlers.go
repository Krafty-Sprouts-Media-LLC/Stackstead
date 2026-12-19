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
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// DBUsers changes an app's database password in the background.
type DBUsers interface {
	ChangePassword(ctx context.Context, pc databases.PasswordChange)
	// Retry puts an app's own user back and signs in with it now (Try again).
	Retry(ctx context.Context, ws, databaseID, appID uuid.UUID) error
	// Give gives what an app's own user owns to the data role (#546).
	Give(ctx context.Context, ws, databaseID, appID uuid.UUID) error
}

func (s *server) mountDatabaseUsers(h func(string, http.HandlerFunc)) {
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/databases/{id}/users", s.requireAuth(s.requireWorkspace(s.databaseUsers)))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/users/{app}/password", sess(s.databasePassword))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/users/{app}/retry", sess(s.databaseUserRetry))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/users/{app}/give", sess(s.databaseUserGive))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/users/{app}/share", sess(s.databaseLinkShare))
}

// databaseLinkShare is "Use web's database" (#2010): the part's link takes
// another linked part's database, and its own user is granted on it now. It
// answers when the grant is done: ok, or why it failed (the link has
// changed either way; Try again grants it).
func (s *server) databaseLinkShare(w http.ResponseWriter, r *http.Request) {
	id, err1 := uuid.Parse(r.PathValue("id"))
	app, err2 := uuid.Parse(r.PathValue("app"))
	if err1 != nil || err2 != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if s.DBUsers == nil {
		WriteError(w, invalid("Sharing a database is not available on this control server."), s.Logf)
		return
	}
	var in struct {
		From uuid.UUID `json:"from"`
	}
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "database.link.share", callFor(r, mustJSON(map[string]any{"databaseId": id, "serviceId": app, "from": in.From})))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ls := out.(databases.LinkShare)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
	defer cancel()
	if err := s.DBUsers.Retry(ctx, workspaceFrom(r), ls.DatabaseID, ls.ServiceID); err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "databases": ls.Databases, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "databases": ls.Databases})
}

// databaseUserGive is "Give them to the data role" before a move (#546):
// what the app's own user owns goes to the data role. It answers when it
// is done: ok, or why it failed.
func (s *server) databaseUserGive(w http.ResponseWriter, r *http.Request) {
	id, err1 := uuid.Parse(r.PathValue("id"))
	app, err2 := uuid.Parse(r.PathValue("app"))
	if err1 != nil || err2 != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if s.DBUsers == nil {
		WriteError(w, invalid("Giving to the data role is not available on this control server."), s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "database.user.give", callFor(r, mustJSON(map[string]any{"databaseId": id, "serviceId": app})))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ug := out.(databases.UserGive)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
	defer cancel()
	call := callFor(r, nil)
	if err := s.DBUsers.Give(ctx, workspaceFrom(r), ug.DatabaseID, ug.ServiceID); err != nil {
		s.recordGive(ctx, call, ug, "Could not give what "+ug.User+" ("+ug.App+"’s user) owns in "+ug.Database+" to the data role: "+err.Error()+". Nothing is lost; you can try again.")
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.recordGive(ctx, call, ug, "Gave what "+ug.User+" ("+ug.App+"’s user) owns in "+ug.Database+" to the data role.")
	writeJSON(w, 200, map[string]any{"ok": true})
}

// recordGive writes how a give went: the action's own row only says it started.
func (s *server) recordGive(ctx context.Context, call actions.Call, ug databases.UserGive, summary string) {
	e := actions.Followup("database.user.give", call, activity.Entry{Summary: summary, TargetKind: "service", TargetID: ug.DatabaseID.String()})
	if err := activity.Insert(ctx, s.Pool, e); err != nil {
		s.Logf("database users: could not record how a give went: %v", err)
	}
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

// databaseUserRetry is Try again on an app that cannot sign in to its
// database with its own user (#909). It answers when the try is over: ok,
// or why it failed, in words for people.
func (s *server) databaseUserRetry(w http.ResponseWriter, r *http.Request) {
	id, err1 := uuid.Parse(r.PathValue("id"))
	app, err2 := uuid.Parse(r.PathValue("app"))
	if err1 != nil || err2 != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if s.DBUsers == nil {
		WriteError(w, invalid("Trying again is not available on this control server."), s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "database.user.retry", callFor(r, mustJSON(map[string]any{"databaseId": id, "serviceId": app})))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ur := out.(databases.UserRetry)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
	defer cancel()
	if err := s.DBUsers.Retry(ctx, workspaceFrom(r), ur.DatabaseID, ur.ServiceID); err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
