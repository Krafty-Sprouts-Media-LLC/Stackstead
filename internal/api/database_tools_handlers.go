// A database's tools (Phase 9 database tools): where a PostgreSQL
// database's time goes over the last 24 hours, and turning that on for a
// database made before it was on by default. Reading needs any member who
// sees the project; turning it on is database.statements.on (admins and
// owners), which restarts the database once.
package api

import (
	"cmp"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func (s *server) mountDatabaseTools(h func(string, http.HandlerFunc)) {
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/services/{id}/statements", s.requireAuth(s.requireWorkspace(s.databaseStatements)))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/statements", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.statements.on", 200, map[string]string{"id": "databaseId"})
	}))
	// Updates within the major version (#710).
	h("GET /api/v1/workspaces/{ws}/databases/{id}/version", s.requireAuth(s.requireWorkspace(s.databaseVersion)))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/update", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.update", 200, map[string]string{"id": "databaseId"})
	}))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/update/dismiss", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.update.dismiss", 200, map[string]string{"id": "databaseId"})
	}))
	// pgvector on a database without it (#1453): one-way, admins and owners.
	h("POST /api/v1/workspaces/{ws}/databases/{id}/pgvector", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.pgvector.on", 200, map[string]string{"id": "databaseId"})
	}))
	// A database's Memory & CPU, Stop and Start, and Protect from deletion (#1034).
	h("PUT /api/v1/workspaces/{ws}/databases/{id}/size", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.size", 200, map[string]string{"id": "databaseId"})
	}))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/stop", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.stop", 200, map[string]string{"id": "databaseId"})
	}))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/start", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.start", 200, map[string]string{"id": "databaseId"})
	}))
	h("PUT /api/v1/workspaces/{ws}/databases/{id}/protect", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.protect", 200, map[string]string{"id": "databaseId"})
	}))
	// A ClickHouse's own heavy logs: whether they are off, what they take, and
	// turning them off (#2509).
	h("GET /api/v1/workspaces/{ws}/databases/{id}/own-logs", s.requireAuth(s.requireWorkspace(s.clickHouseLogs)))
	h("POST /api/v1/workspaces/{ws}/databases/{id}/own-logs/off", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.clickhouse.logs_off", 200, map[string]string{"id": "databaseId"})
	}))
	// A Redis's settings changed after it was made (#116).
	h("PUT /api/v1/workspaces/{ws}/databases/{id}/redis", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.redis.settings", 200, map[string]string{"id": "databaseId"})
	}))
}

// databaseVersion says which version a database runs exactly, the newest
// of its major Stackstead found, and whether to suggest updating: only when
// it is newer than what runs and not put off with Not now.
func (s *server) databaseVersion(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	if x.Kind != services.KindDatabase {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	var running, newest, dismissed string
	var checked *time.Time
	err := s.Pool.QueryRow(r.Context(), `select running, newest, dismissed, checked_at from database_versions where service_id = $1`, x.ID).
		Scan(&running, &newest, &dismissed, &checked)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, err, s.Logf)
		return
	}
	suggest := running != "" && newest != "" && databases.NewerVersion(newest, running) && newest != dismissed
	var engine string
	if d, err := databases.Of(x); err == nil {
		engine = databases.EngineName(cmp.Or(d.Engine, databases.Postgres))
	}
	writeJSON(w, 200, map[string]any{"running": running, "newest": newest, "checkedAt": checked, "suggest": suggest, "engine": engine})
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

// clickHouseLogs says whether a ClickHouse's heavy logs are off and what
// their tables take on the disk (#2509).
func (s *server) clickHouseLogs(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	if s.Engine == nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	out, err := s.Engine.ClickHouseLogsOf(r.Context(), x)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, out)
}
