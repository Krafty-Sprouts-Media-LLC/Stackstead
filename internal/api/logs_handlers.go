// Live output: a service's output as it happens, and a deployment's log and
// progress while it runs, both as Server-Sent Events. Viewers cannot read
// output (spec section 9); every line is masked.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func (s *server) mountLogs(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/services/{id}/logs/stream", ws(s.serviceLogs))
	h("GET /api/v1/workspaces/{ws}/deployments/{id}/events", ws(s.deploymentEvents))
	h("GET /api/v1/workspaces/{ws}/services/{id}/logs/counts", ws(s.logCounts))
	h("GET /api/v1/workspaces/{ws}/projects/{id}/logs/stopped", ws(s.stoppedCopies))
	if s.LogJobs != nil {
		h("GET /api/v1/workspaces/{ws}/services/{id}/logs", ws(s.searchLogs))
		h("GET /api/v1/workspaces/{ws}/services/{id}/logs/around", ws(s.logsAround))
		h("GET /api/v1/workspaces/{ws}/projects/{id}/logs", ws(s.searchProjectLogs))
		h("GET /api/v1/workspaces/{ws}/logs", ws(s.searchWorkspaceLogs))
	}
}

var errViewerLogs = &Error{Status: 403, Code: "forbidden", Message: "Viewers cannot read an app's output. Ask an admin to make you a developer."}

// sse starts a Server-Sent Events answer.
func sse(w http.ResponseWriter) (func(event string, v any), bool) {
	fl, ok := w.(http.Flusher)
	if !ok {
		return nil, false
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	fl.Flush()
	return func(event string, v any) {
		b, _ := json.Marshal(v)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		fl.Flush()
	}, true
}

func (s *server) serviceLogs(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, errViewerLogs, s.Logf)
		return
	}
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var server uuid.UUID
	if err := s.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, x.EnvironmentID).Scan(&server); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// Without the secrets to hide, no output is shown at all (fail closed).
	mask, err := variables.MaskerFor(ctx, s.Pool, s.Box, x.WorkspaceID, x.ID, variables.Live)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	send, ok := sse(w)
	if !ok {
		return
	}
	v := s.Logs.Watch(ctx, server, x.ID.String(), mask)
	defer v.Stop()
	keep := time.NewTicker(25 * time.Second)
	defer keep.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case l := <-v.Lines:
			send("line", l)
		case <-keep.C:
			send("ping", struct{}{})
		}
	}
}

// deploymentEvents sends a deployment's new log text and status as it
// runs, ending when it finishes.
func (s *server) deploymentEvents(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	d, err := deploys.Get(ctx, s.Pool, ws, id)
	if err == nil {
		_, err = projects.GetEnvironment(ctx, s.Pool, actorFrom(r), ws, d.EnvironmentID)
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	send, ok := sse(w)
	if !ok {
		return
	}
	sent, status := 0, deploys.Status("")
	for {
		if len(d.Log) > sent {
			from := sent
			if from > len(d.Log) {
				from = 0
			}
			send("log", map[string]any{"text": d.Log[from:]})
			sent = len(d.Log)
		}
		if d.Status != status {
			status = d.Status
			send("status", map[string]any{"status": d.Status, "failedStep": d.FailedStep, "reason": d.Reason})
		}
		if status != deploys.StatusQueued && status != deploys.StatusRunning {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if d, err = deploys.Get(ctx, s.Pool, ws, id); err != nil {
			return
		}
	}
}
