// Handlers for staged changes, a service's settings, and what happened to it:
// deployments, the trigger log and scheduled runs.
package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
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
	// ran says which parts run a version now, so a failed deploy that left
	// one on its earlier version does not call it failed (#1199); ranAt reads
	// it as at each deploy (#1218).
	ran := map[uuid.UUID]bool{}
	if rows, err := s.Pool.Query(ctx, `select id, name, kind, coalesce(settings -> 'database' ->> 'engine', ''), coalesce(live_image, '') <> ''
		from services where workspace_id = $1`, ws); err == nil {
		for rows.Next() {
			var id uuid.UUID
			var n, kind, engine string
			var live bool
			if rows.Scan(&id, &n, &kind, &engine, &live) == nil {
				names[id], ran[id] = n, live
				switch {
				case kind != "database":
				case engine == "":
					engines[id] = "PostgreSQL"
				default:
					engines[id] = databases.EngineName(engine)
				}
			}
		}
		rows.Close()
	}
	ownFail, err := failedStarts(ctx, s.Pool, deps)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	live, err := liveBefore(ctx, s.Pool, ws, deps)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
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
			"branch": pushedBranch(d, at), "source": d.Source, "commit": d.CommitSHA, "commitMessage": d.CommitMessage, "label": d.Label,
			"partStates": failedPartStates(d, ownFail[d.ID], ranAt(d, ran, live))})
	}
	writeJSON(w, 200, map[string]any{"deployments": items})
}

// pushedBranch is the branch a push-triggered deployment came from: the
// branch its environment follows (a push only deploys an environment that
// follows the pushed branch). Empty for any other trigger.
func pushedBranch(d deploys.Deployment, at envPlace) string {
	if d.Trigger != deploys.TriggerGit {
		return ""
	}
	return at.branch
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

// failedStarts reads, for the failed deployments listed, the parts whose own
// start failed (its start step, which its health check finishes).
func failedStarts(ctx context.Context, q db.Querier, deps []deploys.Deployment) (map[uuid.UUID]map[uuid.UUID]bool, error) {
	var failed []uuid.UUID
	for _, d := range deps {
		if d.Status == deploys.StatusFailed {
			failed = append(failed, d.ID)
		}
	}
	out := map[uuid.UUID]map[uuid.UUID]bool{}
	if len(failed) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select deployment_id, split_part(key, ':', 2) from deployment_steps
		where deployment_id = any($1) and state = 'failed' and key like 'start:%'`, failed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var dep uuid.UUID
		var sid string
		if err := rows.Scan(&dep, &sid); err != nil {
			return nil, err
		}
		if id, err := uuid.Parse(sid); err == nil {
			if out[dep] == nil {
				out[dep] = map[uuid.UUID]bool{}
			}
			out[dep][id] = true
		}
	}
	return out, rows.Err()
}

// liveBefore reads, for each part of the failed deployments listed, whether
// a deployment that went live with it came before (before), and whether any
// did at all (ever), in the same environment, as the Deployments tab reads
// what a part ran (#1218).
type liveRecord struct{ before, ever bool }

func liveBefore(ctx context.Context, q db.Querier, ws uuid.UUID, deps []deploys.Deployment) (map[[2]uuid.UUID]liveRecord, error) {
	var pairDep, pairSvc []uuid.UUID
	for _, d := range deps {
		if d.Status == deploys.StatusFailed {
			for _, id := range d.ServiceIDs {
				pairDep, pairSvc = append(pairDep, d.ID), append(pairSvc, id)
			}
		}
	}
	out := map[[2]uuid.UUID]liveRecord{}
	if len(pairDep) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select x.dep, x.sid,
			exists (select 1 from deployments b where b.workspace_id = $1 and b.environment_id = d.environment_id
				and b.status = 'succeeded' and x.sid = any(b.service_ids) and b.created_at < d.created_at),
			exists (select 1 from deployments b where b.workspace_id = $1 and b.environment_id = d.environment_id
				and b.status = 'succeeded' and x.sid = any(b.service_ids))
		from unnest($2::uuid[], $3::uuid[]) as x(dep, sid)
		join deployments d on d.id = x.dep`, ws, pairDep, pairSvc)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var dep, sid uuid.UUID
		var r liveRecord
		if err := rows.Scan(&dep, &sid, &r.before, &r.ever); err != nil {
			return nil, err
		}
		out[[2]uuid.UUID{dep, sid}] = r
	}
	return out, rows.Err()
}

// ranAt says which parts ran a version when d was made: those a deployment
// before it took live. A part that runs one now with no such deployment on
// record (its history pruned, or made live another way) counts as having
// run (#1218).
func ranAt(d deploys.Deployment, ran map[uuid.UUID]bool, live map[[2]uuid.UUID]liveRecord) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, id := range d.ServiceIDs {
		r := live[[2]uuid.UUID{d.ID, id}]
		out[id] = r.before || (ran[id] && !r.ever)
	}
	return out
}

// failedPartStates says which parts of a failed deployment are in trouble
// because of it: "failed" when its own start failed, "notStarted" when it
// failed elsewhere and nothing runs for the part now. A part that runs a
// version (it kept its earlier one) is left out, so the dashboard never calls
// a part that started, or was never reached, failed (#1199). Other
// deployments have none.
func failedPartStates(d deploys.Deployment, own map[uuid.UUID]bool, ran map[uuid.UUID]bool) map[uuid.UUID]string {
	out := map[uuid.UUID]string{}
	if d.Status != deploys.StatusFailed {
		return out
	}
	for _, id := range d.ServiceIDs {
		switch {
		case own[id]:
			out[id] = "failed"
		case !ran[id]:
			out[id] = "notStarted"
		}
	}
	return out
}
