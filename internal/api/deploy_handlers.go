// Handlers for deploys from the dashboard: start one, roll back, read a
// deployment with its log, and run the pre-deploy checks before confirming;
// and an app's deploys, each with a result per part, and its trigger log.
package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

func (s *server) mountDeploys(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("POST /api/v1/workspaces/{ws}/services/{id}/deploy", act("deploy.start", 200, map[string]string{"id": "serviceId"}))
	h("POST /api/v1/workspaces/{ws}/groups/{id}/deploy", act("deploy.start", 200, map[string]string{"id": "groupId"}))
	h("POST /api/v1/workspaces/{ws}/deployments/{id}/rollback", act("deploy.rollback", 200, map[string]string{"id": "deploymentId"}))
	h("GET /api/v1/workspaces/{ws}/deployments/{id}", ws(s.getDeployment))
	h("GET /api/v1/workspaces/{ws}/services/{id}/deploy-check", ws(s.deployCheck))
	h("GET /api/v1/workspaces/{ws}/groups/{id}/deploy-check", ws(s.deployCheck))
	// An app's deploys, each once with a result per part (#901).
	h("POST /api/v1/workspaces/{ws}/environments/{id}/deploy", act("deploy.start_app", 200, map[string]string{"id": "environmentId"}))
	h("GET /api/v1/workspaces/{ws}/environments/{id}/deploys", ws(s.appDeploys))
	h("GET /api/v1/workspaces/{ws}/environments/{id}/triggers", ws(s.appTriggers))
	h("POST /api/v1/workspaces/{ws}/deploys/{id}/rollback", act("deploy.rollback_app", 200, map[string]string{"id": "deployId"}))
	h("POST /api/v1/workspaces/{ws}/deploys/{id}/cancel", act("deploy.cancel_app", 200, map[string]string{"id": "deployId"}))
}

// pathEnvironment reads {id} as an environment the person may see.
func (s *server) pathEnvironment(w http.ResponseWriter, r *http.Request) (projects.Environment, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return projects.Environment{}, false
	}
	env, err := projects.GetEnvironment(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return projects.Environment{}, false
	}
	return env, true
}

// appDeploys lists an app environment's deploys, newest first: ?part= (a
// part's id: the deploys that covered it), ?state= (failed: failed or partly;
// done: replaced or live; or queued, running, waiting, succeeded, partial,
// cancelled), ?before= (the list's next) and ?limit= (30, at most 100).
func (s *server) appDeploys(w http.ResponseWriter, r *http.Request) {
	env, ok := s.pathEnvironment(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := deploys.EntryFilter{Limit: 30, State: q.Get("state")}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		f.Limit = min(n, 100)
	}
	switch f.State {
	case "", "failed", "done", "queued", "running", "waiting", "succeeded", "partial", "cancelled":
	default:
		WriteError(w, invalid("state must be failed, done, queued, running, waiting, succeeded, partial or cancelled."), s.Logf)
		return
	}
	if v := q.Get("part"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			WriteError(w, invalid("part must be a part's id."), s.Logf)
			return
		}
		f.Part = &id
	}
	if v := q.Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			WriteError(w, invalid("before must be a time, as the list gives it."), s.Logf)
			return
		}
		f.Before = &t
	}
	list, err := deploys.Entries(r.Context(), s.Pool, env.WorkspaceID, env.ID, f)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, list)
}

// appTriggers is an app environment's "What asked for a deploy" log with the
// parts of each line, and its registry watches with when each last checked.
func (s *server) appTriggers(w http.ResponseWriter, r *http.Request) {
	env, ok := s.pathEnvironment(w, r)
	if !ok {
		return
	}
	limit := 100
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = min(n, 500)
	}
	list, watches, err := deploys.AppTriggers(r.Context(), s.Pool, env.WorkspaceID, env.ID, limit)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"triggers": list, "registry": watches})
}

func (s *server) getDeployment(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	d, err := deploys.Get(ctx, s.Pool, ws, id)
	var env projects.Environment
	if err == nil {
		env, err = projects.GetEnvironment(ctx, s.Pool, actorFrom(r), ws, d.EnvironmentID)
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// What the pipeline screen's header says: the services by name, the
	// environment and server, the group, and the images built from Git.
	names := []map[string]any{}
	rows, err := s.Pool.Query(ctx, `select id, name from services where workspace_id = $1 and id = any($2) order by name`, ws, d.ServiceIDs)
	if err == nil {
		for rows.Next() {
			var sid uuid.UUID
			var name string
			if rows.Scan(&sid, &name) == nil {
				names = append(names, map[string]any{"id": sid, "name": name})
			}
		}
		rows.Close()
	}
	var serverName, groupName string
	_ = s.Pool.QueryRow(ctx, `select name from servers where id = $1`, env.ServerID).Scan(&serverName)
	if d.GroupID != nil {
		_ = s.Pool.QueryRow(ctx, `select name from deploy_groups where id = $1`, *d.GroupID).Scan(&groupName)
	}
	images := map[string]any{}
	for sid, b := range d.Images {
		images[sid.String()] = map[string]any{"image": b.Image, "digest": b.Digest, "commit": b.Commit, "repo": b.Repo}
	}
	builtOn, ciRun, _ := deploys.RanOn(ctx, s.Pool, ws, d.ID)
	// The deploy this deployment belongs to, as the app's list has it: what each
	// part ran and its size before and after, for the page's plain account (#1794).
	// Left out when it cannot be read; the rest of the page does not need it.
	var entry any
	if en, err := deploys.EntryOf(ctx, s.Pool, ws, d.ID); err == nil && en.ID != uuid.Nil {
		entry = en
	}
	writeJSON(w, 200, map[string]any{"builtOn": builtOn, "ciRun": ciRun, "entry": entry, "id": d.ID, "groupId": d.GroupID, "serviceId": d.ServiceID, "serviceIds": d.ServiceIDs, "trigger": d.Trigger,
		"tag": d.Tag, "status": d.Status, "failedStep": d.FailedStep, "reason": d.Reason, "log": d.Log, "startedBy": d.StartedBy,
		"createdAt": d.CreatedAt, "startedAt": d.StartedAt, "finishedAt": d.FinishedAt, "source": d.Source, "commit": d.CommitSHA, "commitMessage": d.CommitMessage, "label": d.Label,
		"environmentId": d.EnvironmentID, "environmentName": env.Name, "projectId": env.ProjectID, "serverName": serverName, "groupName": groupName,
		"services": names, "images": images})
}

// deployCheck lists setup mistakes a deploy would hit, without deploying.
func (s *server) deployCheck(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	req := deploys.Request{WorkspaceID: workspaceFrom(r), Actor: actorFrom(r), IncludeStaged: true, Tag: r.URL.Query().Get("tag")}
	if r.Pattern == "GET /api/v1/workspaces/{ws}/groups/{id}/deploy-check" {
		req.GroupID = &id
	} else {
		req.ServiceID = &id
	}
	probs, err := s.Engine.Check(r.Context(), req)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if probs == nil {
		probs = []deploys.Problem{}
	}
	also, err := s.Engine.Along(r.Context(), req)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"problems": probs, "also": also})
}
