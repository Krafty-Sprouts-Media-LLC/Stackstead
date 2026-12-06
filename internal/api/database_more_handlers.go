// Add a database to a PostgreSQL part (#733): database.add records it and
// says whether the part runs; if it does, its server makes it now, and if
// that fails, database.add_failed takes it back and says why.
package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func (s *server) mountDatabaseMore(h func(string, http.HandlerFunc)) {
	h("POST /api/v1/workspaces/{ws}/databases/{id}/databases", s.requireAuth(s.requireWorkspace(s.addDatabase)))
	h("GET /api/v1/workspaces/{ws}/databases/{id}/databases", s.requireAuth(s.requireWorkspace(s.listDatabases)))
	h("GET /api/v1/workspaces/{ws}/databases/{id}/links", s.requireAuth(s.requireWorkspace(s.databaseLinks)))
}

// listDatabases gives a PostgreSQL part's main database, then its others,
// each with its address variable and the parts linked to it.
// databaseLinks lists the parts a database is linked to, with the variable
// each gets and whether its last deploy gave it (#115).
func (s *server) databaseLinks(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx := r.Context()
	svc, err := services.Get(ctx, s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if _, err := databases.Of(svc); err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	list, err := databases.Linked(ctx, s.Pool, svc.WorkspaceID, svc.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"links": list})
}

func (s *server) listDatabases(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx := r.Context()
	svc, err := services.Get(ctx, s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	d, err := databases.Of(svc)
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	type part struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	}
	type entry struct {
		Name     string `json:"name"`
		Variable string `json:"variable"`
		Parts    []part `json:"parts"`
	}
	list := []entry{}
	for _, n := range d.Databases {
		rows, err := s.Pool.Query(ctx, `select s.id, s.name from database_links l join services s on s.id = l.service_id
			where l.database_id = $1 and s.workspace_id = $2 and $3 = any(l.names) order by lower(s.name)`, svc.ID, svc.WorkspaceID, n)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		parts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (part, error) {
			var p part
			return p, r.Scan(&p.ID, &p.Name)
		})
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		if parts == nil {
			parts = []part{}
		}
		list = append(list, entry{Name: n, Variable: databases.ExtraVariable(n), Parts: parts})
	}
	main := ""
	if d.Engine == databases.Postgres {
		main = databases.PostgresDB(d)
	}
	writeJSON(w, 200, map[string]any{"main": main, "databases": list, "most": databases.MaxDatabases})
}

func (s *server) addDatabase(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	var body struct{ Name string }
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "database.add", callFor(r, mustJSON(map[string]any{"databaseId": id, "name": body.Name})))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	o := out.(map[string]any)
	if o["started"] != true {
		writeJSON(w, 200, o)
		return
	}
	name := o["name"].(string)
	// The making and its taking back finish even if the person leaves the
	// page: a name recorded but never made would stay so.
	ctx := context.WithoutCancel(r.Context())
	msg := "The server is not connected, so the database could not be made now. Nothing changed; try again once it is."
	if s.LogJobs != nil {
		res, err := s.LogJobs.RunJob(ctx, o["serverId"].(uuid.UUID), proto.Job{ID: uuid.NewString(), Kind: proto.JobDBMake, Timeout: 2 * time.Minute,
			DBMake: &proto.DBMakeJob{Database: o["ref"].(proto.DBRef), Name: name}}, nil)
		switch {
		case err == nil && res.OK:
			writeJSON(w, 200, map[string]any{"started": true, "name": name})
			return
		case err == nil:
			msg = res.Message
			if msg == "" {
				msg = "The server could not make the database. Update its helper, then try again."
			}
		case !errors.Is(err, fleet.ErrNotConnected):
			// Sent, but no answer came (#733 review): it may have been made,
			// so the name stays. If it was not, the server makes it before
			// the part's next backup or move (pgEnsureAlso).
			writeJSON(w, 200, map[string]any{"started": true, "name": name,
				"waiting": "The server did not answer in time. " + name + " is kept; if it was not made yet, the server makes it before the next backup."})
			return
		}
	}
	// Taken back, as the person who asked, so the record says who.
	if _, ferr := s.Actions.Execute(ctx, "database.add_failed", callFor(r, mustJSON(map[string]any{"databaseId": id, "name": name, "reason": msg}))); ferr != nil {
		s.Logf("api: taking back database %s: %v", name, ferr)
	}
	WriteError(w, invalid(msg), s.Logf)
}
