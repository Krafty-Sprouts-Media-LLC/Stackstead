// Handlers for deploys from the dashboard: start one, roll back, read a
// deployment with its log, and run the pre-deploy checks before confirming.
package api

import (
	"net/http"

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
}

func (s *server) getDeployment(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, 200, map[string]any{"id": d.ID, "groupId": d.GroupID, "serviceId": d.ServiceID, "serviceIds": d.ServiceIDs, "trigger": d.Trigger,
		"tag": d.Tag, "status": d.Status, "failedStep": d.FailedStep, "reason": d.Reason, "log": d.Log, "startedBy": d.StartedBy,
		"createdAt": d.CreatedAt, "startedAt": d.StartedAt, "finishedAt": d.FinishedAt, "source": d.Source, "commit": d.CommitSHA, "label": d.Label})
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
	writeJSON(w, 200, map[string]any{"problems": probs})
}
