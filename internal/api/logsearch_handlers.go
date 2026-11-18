// Searching a service's kept output: the search runs on the server that ran
// the service (its helper keeps the output), and every line is masked here
// before it is answered. Developers and above only, as for live output.
package api

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// logJobTimeout is how long the control server waits for a search: the
// helper's own limit (10 s) and time to send the page.
const logJobTimeout = 20 * time.Second

var (
	errNoLogRange  = invalid("Choose a time range to search, with its start before its end.")
	errBadLogLevel = invalid("Choose a level: error or warn, or none for every line.")
	errLogsOffline = &Error{Status: 503, Code: "unavailable", Message: "The server running this app is not connected, so its kept output cannot be searched right now."}
)

// logService checks the role and finds the service and its server.
func (s *server) logService(w http.ResponseWriter, r *http.Request) (services.Service, uuid.UUID, bool) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, errViewerLogs, s.Logf)
		return services.Service{}, uuid.Nil, false
	}
	x, ok := s.pathService(w, r)
	if !ok {
		return services.Service{}, uuid.Nil, false
	}
	var server uuid.UUID
	if err := s.Pool.QueryRow(r.Context(), `select server_id from environments where id = $1`, x.EnvironmentID).Scan(&server); err != nil {
		WriteError(w, err, s.Logf)
		return services.Service{}, uuid.Nil, false
	}
	return x, server, true
}

// runLogJob sends a log job and answers with its page, masked.
func (s *server) runLogJob(w http.ResponseWriter, r *http.Request, x services.Service, server uuid.UUID, kind proto.JobKind, q proto.LogQuery) {
	mask, err := variables.MaskerFor(r.Context(), s.Pool, s.Box, x.WorkspaceID, x.ID, variables.Live)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logJobTimeout)
	defer cancel()
	res, err := s.LogJobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: kind, Timeout: logJobTimeout, Logs: &q}, nil)
	if err != nil {
		WriteError(w, errLogsOffline, s.Logf)
		return
	}
	if !res.OK || res.Logs == nil {
		WriteError(w, invalid(res.Message), s.Logf)
		return
	}
	page := *res.Logs
	if page.Lines == nil {
		page.Lines = []proto.LogLine{}
	}
	for i := range page.Lines {
		page.Lines[i].Text = mask(page.Lines[i].Text)
	}
	writeJSON(w, 200, page)
}

func (s *server) searchLogs(w http.ResponseWriter, r *http.Request) {
	x, server, ok := s.logService(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, v.Get("from"))
	to, err2 := time.Parse(time.RFC3339, v.Get("to"))
	if err1 != nil || err2 != nil || !from.Before(to) {
		WriteError(w, errNoLogRange, s.Logf)
		return
	}
	level := v.Get("level")
	if level != "" && level != "error" && level != "warn" {
		WriteError(w, errBadLogLevel, s.Logf)
		return
	}
	s.runLogJob(w, r, x, server, proto.JobLogSearch, proto.LogQuery{ServiceID: x.ID.String(), From: from, To: to,
		Text: v.Get("q"), Level: level, Cursor: v.Get("cursor")})
}

func (s *server) logsAround(w http.ResponseWriter, r *http.Request) {
	x, server, ok := s.logService(w, r)
	if !ok {
		return
	}
	s.runLogJob(w, r, x, server, proto.JobLogAround, proto.LogQuery{ServiceID: x.ID.String(), Around: r.URL.Query().Get("cursor")})
}

func (s *server) logCounts(w http.ResponseWriter, r *http.Request) {
	x, _, ok := s.logService(w, r)
	if !ok {
		return
	}
	rng, err := metrics.ParseRange(r.URL.Query().Get("range"))
	if err != nil {
		WriteError(w, invalid("Choose a time range: 1h, 6h, 24h, 7d or 30d."), s.Logf)
		return
	}
	c, err := metrics.CountLogs(r.Context(), s.Pool, x.ID, rng, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"range": rng.Name, "stepSeconds": int(rng.Step.Seconds()), "times": c.Times, "errors": c.Errors, "warns": c.Warns})
}
