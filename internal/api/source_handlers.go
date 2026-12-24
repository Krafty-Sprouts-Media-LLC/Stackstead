// A service's sources and an environment's branch (Task 13), and what a
// deployment from Git offers while it runs: retry, cancel, going live
// without waiting for checks, the choice a snapshot asks for, and a
// database's snapshots with their restore.
package api

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func (s *server) mountSources(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("GET /api/v1/workspaces/{ws}/github/repositories", ws(s.githubRepositories))
	h("PUT /api/v1/workspaces/{ws}/services/{id}/source", act("service.set_source", 200, map[string]string{"id": "serviceId"}))
	h("PUT /api/v1/workspaces/{ws}/services/{id}/source/active", act("service.switch_source", 200, map[string]string{"id": "serviceId"}))
	h("PUT /api/v1/workspaces/{ws}/environments/{id}/deploy-tags", act("environment.set_tags", 200, map[string]string{"id": "environmentId"}))
	h("PUT /api/v1/workspaces/{ws}/environments/{id}/branch", act("environment.set_branch", 200, map[string]string{"id": "environmentId"}))
}

func (s *server) mountPipeline(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	dep := map[string]string{"id": "deploymentId"}
	h("POST /api/v1/workspaces/{ws}/deployments/{id}/retry", act("deploy.retry", 200, dep))
	h("POST /api/v1/workspaces/{ws}/deployments/{id}/cancel", act("deploy.cancel", 200, dep))
	h("POST /api/v1/workspaces/{ws}/deployments/{id}/skip-checks", act("deploy.skip_checks", 200, dep))
	h("POST /api/v1/workspaces/{ws}/deployments/{id}/snapshot-choice", act("deploy.snapshot_choice", 200, dep))
	h("GET /api/v1/workspaces/{ws}/databases/{id}/snapshots", ws(s.databaseSnapshots))
	h("POST /api/v1/workspaces/{ws}/snapshots/{id}/restore", act("database.restore_snapshot", 202, map[string]string{"id": "snapshotId"}))
}

// githubRepositories lists the repositories the workspace's installations
// can build from, for the source picker.
func (s *server) githubRepositories(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Pool.Query(r.Context(), `select r.installation_id, r.repo_id, r.full_name, r.default_branch, r.private
		from github_repositories r join github_installations i on i.installation_id = r.installation_id
		where i.workspace_id = $1 and i.removed_at is null and r.removed_at is null order by lower(r.full_name)`, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var inst, repo int64
		var name, branch string
		var private bool
		if err := rows.Scan(&inst, &repo, &name, &branch, &private); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		list = append(list, map[string]any{"installationId": inst, "repoId": repo, "fullName": name, "defaultBranch": branch, "private": private})
	}
	writeJSON(w, 200, map[string]any{"repositories": list})
}

// databaseSnapshots lists a database's kept snapshots, newest first.
func (s *server) databaseSnapshots(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	if _, err := services.Get(ctx, s.Pool, actorFrom(r), ws, id); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	list, err := databases.SnapshotsOf(ctx, s.Pool, ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if list == nil {
		list = []databases.Snapshot{}
	}
	writeJSON(w, 200, map[string]any{"snapshots": list})
}
