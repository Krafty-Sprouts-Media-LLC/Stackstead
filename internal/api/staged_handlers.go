// Handlers for staged changes, a service's settings, and what happened to it:
// deployments, the trigger log and scheduled runs.
package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func (s *server) mountStaged(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("GET /api/v1/workspaces/{ws}/environments/{id}/staged", ws(s.listStaged))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/staged/discard", act("staged.discard", 200, map[string]string{"id": "environmentId"}))
	h("PATCH /api/v1/workspaces/{ws}/services/{id}/settings", act("service.update_settings", 200, map[string]string{"id": "serviceId"}))
	h("GET /api/v1/workspaces/{ws}/services/{id}/deployments", ws(s.serviceDeployments))
	h("GET /api/v1/workspaces/{ws}/deployments", ws(s.workspaceDeployments))
	h("GET /api/v1/workspaces/{ws}/services/{id}/triggers", ws(s.serviceTriggers))
	h("GET /api/v1/workspaces/{ws}/services/{id}/runs", ws(s.serviceRuns))
}

func (s *server) listStaged(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	if _, err := projects.GetEnvironment(ctx, s.Pool, actorFrom(r), ws, id); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	list, err := deploys.Pending(ctx, s.Pool, s.Box, ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if s.Engine != nil {
		// Values that changed since a service's deploy wait for its next one (#133).
		waiting, err := s.Engine.Waiting(ctx, ws, id)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		list = append(list, waiting...)
	}
	if list == nil {
		list = []deploys.StagedChange{}
	}
	writeJSON(w, 200, map[string]any{"changes": list})
}

// pathService reads {id} as a service the person may see.
func (s *server) pathService(w http.ResponseWriter, r *http.Request) (services.Service, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return services.Service{}, false
	}
	x, err := services.Get(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return services.Service{}, false
	}
	return x, true
}

func (s *server) serviceDeployments(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	list, err := deploys.ForService(r.Context(), s.Pool, x.WorkspaceID, x.ID, 50)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, d := range list {
		items = append(items, map[string]any{"id": d.ID, "trigger": d.Trigger, "tag": d.Tag, "status": d.Status, "failedStep": d.FailedStep,
			"reason": d.Reason, "startedBy": d.StartedBy, "createdAt": d.CreatedAt, "startedAt": d.StartedAt, "finishedAt": d.FinishedAt,
			"source": d.Source, "commit": d.CommitSHA, "commitMessage": d.CommitMessage, "label": d.Label})
	}
	writeJSON(w, 200, map[string]any{"deployments": items})
}

// workspaceDeployments lists every deployment in the projects the caller is
// in, newest first: ?limit= (50, at most 200), ?before= (RFC 3339) and
// ?status= (queued, running, waiting, succeeded, failed, cancelled).
func (s *server) workspaceDeployments(w http.ResponseWriter, r *http.Request) {
	ctx, ws, q := r.Context(), workspaceFrom(r), r.URL.Query()
	limit := 50
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		limit = min(n, 200)
	}
	var before *time.Time
	if v := q.Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			WriteError(w, invalid("before must be a time, as the list gives it."), s.Logf)
			return
		}
		before = &t
	}
	status := deploys.Status(q.Get("status"))
	switch status {
	case "", deploys.StatusQueued, deploys.StatusRunning, deploys.StatusWaiting, deploys.StatusSucceeded, deploys.StatusFailed, deploys.StatusCancelled:
	default:
		WriteError(w, invalid("status must be queued, running, waiting, succeeded, failed or cancelled."), s.Logf)
		return
	}
	where, envIDs, _, err := s.visibleEnvironments(ctx, actorFrom(r), ws)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	deps, err := deploys.ForWorkspace(ctx, s.Pool, ws, envIDs, before, status, limit)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	names := map[uuid.UUID]string{}
	// engines names a database part's engine for people ("PostgreSQL"); an app part has none.
	engines := map[uuid.UUID]string{}
	if rows, err := s.Pool.Query(ctx, `select id, name, kind, coalesce(settings -> 'database' ->> 'engine', '') from services where workspace_id = $1`, ws); err == nil {
		for rows.Next() {
			var id uuid.UUID
			var n, kind, engine string
			if rows.Scan(&id, &n, &kind, &engine) == nil {
				names[id] = n
				switch {
				case kind != "database":
				case engine == databases.Redis:
					engines[id] = "Redis"
				default:
					engines[id] = "PostgreSQL"
				}
			}
		}
		rows.Close()
	}
	items := make([]map[string]any, 0, len(deps))
	for _, d := range deps {
		at := where[d.EnvironmentID]
		svcNames := make([]string, 0, len(d.ServiceIDs))
		svcEngines := make([]string, 0, len(d.ServiceIDs))
		for _, id := range d.ServiceIDs {
			svcNames = append(svcNames, names[id])
			svcEngines = append(svcEngines, engines[id])
		}
		items = append(items, map[string]any{"id": d.ID, "serviceIds": d.ServiceIDs, "serviceNames": svcNames, "serviceEngines": svcEngines,
			"projectId": at.projectID, "projectName": at.project, "environmentId": d.EnvironmentID, "environmentName": at.envNm,
			"trigger": d.Trigger, "tag": d.Tag, "status": d.Status, "failedStep": d.FailedStep, "reason": d.Reason,
			"startedBy": d.StartedBy, "createdAt": d.CreatedAt, "startedAt": d.StartedAt, "finishedAt": d.FinishedAt,
			"source": d.Source, "commit": d.CommitSHA, "commitMessage": d.CommitMessage, "label": d.Label})
	}
	writeJSON(w, 200, map[string]any{"deployments": items})
}

func (s *server) serviceTriggers(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	list, err := deploys.Triggers(r.Context(), s.Pool, x.WorkspaceID, nil, &x.ID, 200)
	if err == nil && x.GroupID != nil {
		var group []deploys.TriggerEvent
		if group, err = deploys.Triggers(r.Context(), s.Pool, x.WorkspaceID, x.GroupID, nil, 200); err == nil {
			list = append(list, group...)
		}
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if list == nil {
		list = []deploys.TriggerEvent{}
	}
	writeJSON(w, 200, map[string]any{"triggers": list})
}

func (s *server) serviceRuns(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	list, err := deploys.Runs(r.Context(), s.Pool, x.WorkspaceID, x.ID, deploys.RunsKeep)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if list == nil {
		list = []deploys.Run{}
	}
	writeJSON(w, 200, map[string]any{"runs": list})
}
