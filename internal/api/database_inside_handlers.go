// Look inside a database (Phase 9 database tools, design 4.2): its tables,
// largest first, and one question in SQL that only reads. Admins and owners,
// and developers where an admin allowed reaching the data from a computer.
// The question goes to Activity through database.inside.query; the answer
// goes only to the person who asked, never into a log or a record.
package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func (s *server) mountDatabaseInside(h func(string, http.HandlerFunc)) {
	// A person at a browser only: the answers are the data itself.
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/services/{id}/inside/tables", sess(s.insideTables))
	h("POST /api/v1/workspaces/{ws}/services/{id}/inside/query", sess(s.insideQuery))
	h("GET /api/v1/workspaces/{ws}/services/{id}/inside/changes", sess(s.changesState))
	h("POST /api/v1/workspaces/{ws}/services/{id}/inside/changes", sess(s.changesStart))
	h("POST /api/v1/workspaces/{ws}/services/{id}/inside/changes/ping", sess(s.changesPing))
	h("POST /api/v1/workspaces/{ws}/services/{id}/inside/changes/try", sess(s.changesTry))
	h("POST /api/v1/workspaces/{ws}/services/{id}/inside/changes/run", sess(s.changesRun))
	h("DELETE /api/v1/workspaces/{ws}/services/{id}/inside/changes", sess(s.changesEnd))
}

// errInsideOffline is a database whose server cannot be reached.
var errInsideOffline = &Error{Status: 503, Code: "server_offline", Message: "The database's server is not connected, so it cannot be looked inside right now. Nothing was run."}

// oldHelperInside is what helpers before 3.3.0 say of a ClickHouse database.
const oldHelperInside = "Only a PostgreSQL database can be looked inside."

// insideError writes a refusal to look inside as forbidden.
func (s *server) insideError(w http.ResponseWriter, err error) {
	if errors.Is(err, databases.ErrInsideForbidden) || errors.Is(err, databases.ErrInsideAdminsOnly) || errors.Is(err, databases.ErrChangesOwnersOnly) {
		WriteError(w, &Error{Status: 403, Code: "forbidden", Message: err.Error()}, s.Logf)
		return
	}
	WriteError(w, err, s.Logf)
}

// runInside sends a look inside to the database's server and gives its answer.
func (s *server) runInside(r *http.Request, server uuid.UUID, q proto.DBQueryJob, timeout time.Duration) (*proto.DBQueryResult, error) {
	return s.insideJob(r.Context(), server, q, timeout)
}

func (s *server) insideJob(ctx context.Context, server uuid.UUID, q proto.DBQueryJob, timeout time.Duration) (*proto.DBQueryResult, error) {
	res, err := s.LogJobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBQuery, DBQuery: &q, Timeout: timeout}, nil)
	if err != nil {
		return nil, errInsideOffline
	}
	if !res.OK || res.DBQuery == nil {
		msg := res.Message
		if msg == "" || msg == oldHelperInside {
			msg = "The server could not look inside the database. Update its helper, then try again."
		}
		return nil, invalid(msg)
	}
	return res.DBQuery, nil
}

func (s *server) insideTables(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	tx, err := s.Pool.BeginTx(r.Context(), pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	in, err := databases.LookInside(r.Context(), tx, callFor(r, nil), id)
	_ = tx.Rollback(r.Context())
	if err != nil {
		s.insideError(w, err)
		return
	}
	res, err := s.runInside(r, in.ServerID, proto.DBQueryJob{Database: in.Ref, Mode: proto.DBQueryTables}, time.Minute)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"tables": res.Tables})
}

func (s *server) insideQuery(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	var body struct{ SQL string }
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "database.inside.query", callFor(r, mustJSON(map[string]any{"databaseId": id, "sql": body.SQL})))
	if err != nil {
		s.insideError(w, err)
		return
	}
	o := out.(map[string]any)
	res, err := s.runInside(r, o["serverId"].(uuid.UUID),
		proto.DBQueryJob{Database: o["ref"].(proto.DBRef), Mode: proto.DBQueryRead, SQL: body.SQL}, time.Minute)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, res)
}
