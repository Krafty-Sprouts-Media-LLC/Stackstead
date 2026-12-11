// Make it a managed database (#96, decision 0020 section 7): an admin looks
// at a MariaDB or MySQL app part (its databases, the apps that use it, the
// line it would run, the downtime), then confirms with each database given
// to its apps. The work runs in the background; the latest run is read
// back from the part.
package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
)

func (s *server) mountDatabaseConvert(h func(string, http.HandlerFunc)) {
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("POST /api/v1/workspaces/{ws}/services/{id}/convert/look", sess(s.convertLook))
	h("POST /api/v1/workspaces/{ws}/services/{id}/convert", sess(s.convertStart))
	h("GET /api/v1/workspaces/{ws}/services/{id}/convert", s.requireAuth(s.requireWorkspace(s.convertRun)))
	h("POST /api/v1/workspaces/{ws}/services/{id}/convert/writable", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.convert.writable_done", 200, map[string]string{"id": "partId"})
	}))
	h("POST /api/v1/workspaces/{ws}/services/{id}/convert/release", sess(s.convertRelease))
	// A Compose import's MariaDB or MySQL database: its import, and again
	// after one failed.
	h("GET /api/v1/workspaces/{ws}/services/{id}/import", s.requireAuth(s.requireWorkspace(s.importRun)))
	h("POST /api/v1/workspaces/{ws}/services/{id}/import/again", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "database.import.again", 202, map[string]string{"id": "databaseId"})
	}))
}

// ImportRun is a database's latest import.
type ImportRun struct {
	ID        uuid.UUID  `json:"id"`
	State     string     `json:"state"`
	Step      int        `json:"step"`
	StepName  string     `json:"stepName"`
	Reason    string     `json:"reason"`
	Volume    string     `json:"volume"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
}

func (s *server) importRun(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	var run ImportRun
	var det databases.ImportDetail
	err := s.Pool.QueryRow(r.Context(), `select id, state, step, reason, detail, started_at, ended_at from mysql_conversions
		where workspace_id = $1 and database_id = $2 and kind = 'import' order by started_at desc limit 1`, x.WorkspaceID, x.ID).
		Scan(&run.ID, &run.State, &run.Step, &run.Reason, &det, &run.StartedAt, &run.EndedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 200, map[string]any{"run": nil})
		return
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	run.Volume = det.Volume
	if run.Step > 0 && run.Step < len(databases.ImportSteps) {
		run.StepName = databases.ImportSteps[run.Step]
	}
	writeJSON(w, 200, map[string]any{"run": run})
}

func (s *server) convertLook(w http.ResponseWriter, r *http.Request) {
	if s.Backups == nil {
		WriteError(w, invalid("Making a database managed is not available on this control server."), s.Logf)
		return
	}
	// The action says whether the caller may, and what Stackstead's own
	// records say; the look inside the part follows.
	if _, err := s.Actions.Execute(r.Context(), "database.convert.check", callFor(r, mustJSON(map[string]any{"partId": r.PathValue("id")}))); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ws, err := uuid.Parse(r.PathValue("ws"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	look, err := s.Backups.ConvertLook(r.Context(), ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, look)
}

func (s *server) convertStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Databases map[string][]uuid.UUID `json:"databases"`
		Stop      []uuid.UUID            `json:"stop"`
	}
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if s.Backups == nil {
		WriteError(w, invalid("Making a database managed is not available on this control server."), s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "database.convert", callFor(r, mustJSON(map[string]any{
		"partId": r.PathValue("id"), "databases": in.Databases, "stop": in.Stop})))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	st, ok := out.(databases.ConvertStart)
	if !ok {
		writeJSON(w, 200, out)
		return
	}
	go s.Backups.RunConvert(context.WithoutCancel(r.Context()), st)
	writeJSON(w, 202, map[string]any{"converting": true, "runId": st.RunID, "newName": st.Detail.NewName})
}

// ConvertRun is a part's latest conversion.
type ConvertRun struct {
	ID        uuid.UUID  `json:"id"`
	State     string     `json:"state"`
	Step      int        `json:"step"`
	StepName  string     `json:"stepName"`
	Reason    string     `json:"reason"`
	NewName   string     `json:"newName"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
	KeptUntil *time.Time `json:"keptUntil"`
	// WritableLeft: an undone run whose old part is not writable again yet;
	// Stackstead keeps trying, and an owner may end it (#1541).
	WritableLeft bool `json:"writableLeft,omitempty"`
}

func (s *server) convertRun(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	var run ConvertRun
	var det databases.ConvertDetail
	err := s.Pool.QueryRow(r.Context(), `select id, state, step, reason, detail, started_at, ended_at, kept_until from mysql_conversions
		where workspace_id = $1 and part_id = $2 and kind = 'convert' order by started_at desc limit 1`, x.WorkspaceID, x.ID).
		Scan(&run.ID, &run.State, &run.Step, &run.Reason, &det, &run.StartedAt, &run.EndedAt, &run.KeptUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 200, map[string]any{"run": nil})
		return
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	run.NewName = det.NewName
	run.WritableLeft = det.WritableLeft
	if run.Step > 0 && run.Step < len(databases.ConvertSteps) {
		run.StepName = databases.ConvertSteps[run.Step]
	}
	writeJSON(w, 200, map[string]any{"run": run})
}

// convertRelease lets the helper go of a part it holds stopped with no
// conversion waiting (#1574): the action checks the owner and the part, then
// the release-only job goes to its server.
func (s *server) convertRelease(w http.ResponseWriter, r *http.Request) {
	if s.Backups == nil {
		WriteError(w, invalid("Letting a held part go is not available on this control server."), s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "database.convert.release_hold", callFor(r, mustJSON(map[string]any{"partId": r.PathValue("id")})))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	rel, ok := out.(databases.ReleaseHold)
	if !ok {
		writeJSON(w, 200, out)
		return
	}
	if msg := s.Backups.ReleaseHold(r.Context(), rel); msg != "" {
		WriteError(w, invalid(rel.PartName+" could not be let go yet: "+msg+" Nothing is lost; try again once its server's helper is connected."), s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
