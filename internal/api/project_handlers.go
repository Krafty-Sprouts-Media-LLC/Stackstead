// Handlers for projects, environments, services and deploy groups. Reads show
// only projects the person may see; changes go through the actions.
package api

import (
	"encoding/json"
	"maps"
	"net/http"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func (s *server) mountProjects(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("GET /api/v1/workspaces/{ws}/projects", ws(s.listProjects))
	h("POST /api/v1/workspaces/{ws}/projects", act("project.create", 201, nil))
	h("PATCH /api/v1/workspaces/{ws}/projects/{id}", act("project.rename", 200, map[string]string{"id": "projectId"}))
	h("PUT /api/v1/workspaces/{ws}/projects/{id}/description", act("project.describe", 200, map[string]string{"id": "projectId"}))
	h("DELETE /api/v1/workspaces/{ws}/projects/{id}", act("project.delete", 200, map[string]string{"id": "projectId"}))
	h("POST /api/v1/workspaces/{ws}/projects/{id}/environments", act("environment.create", 201, map[string]string{"id": "projectId"}))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/services", act("service.create", 201, map[string]string{"id": "environmentId"}))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/groups", act("group.create", 201, map[string]string{"id": "environmentId"}))
	h("GET /api/v1/workspaces/{ws}/services/{id}", ws(s.getService))
	h("GET /api/v1/workspaces/{ws}/environments/{id}/groups", ws(s.listGroups))
	h("PATCH /api/v1/workspaces/{ws}/services/{id}", act("service.rename", 200, map[string]string{"id": "serviceId"}))
	h("DELETE /api/v1/workspaces/{ws}/services/{id}", act("service.delete", 200, map[string]string{"id": "serviceId"}))
	// 202: the parts restart one at a time in the background; Activity says how it went.
	h("POST /api/v1/workspaces/{ws}/services/{id}/restart", act("service.restart", 202, map[string]string{"id": "serviceId"}))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/restart", act("environment.restart", 202, map[string]string{"id": "environmentId"}))
	h("PUT /api/v1/workspaces/{ws}/services/{id}/group", act("service.set_group", 200, map[string]string{"id": "serviceId"}))
	h("PUT /api/v1/workspaces/{ws}/services/{id}/required-vars", act("service.set_required_vars", 200, map[string]string{"id": "serviceId"}))
	h("PUT /api/v1/workspaces/{ws}/groups/{id}/release", act("group.set_release", 200, map[string]string{"id": "groupId"}))
	h("PATCH /api/v1/workspaces/{ws}/groups/{id}", act("group.update", 200, map[string]string{"id": "groupId"}))
	h("PUT /api/v1/workspaces/{ws}/members/{id}/projects", act("member.set_projects", 200, map[string]string{"id": "userId"}))
	h("POST /api/v1/workspaces/{ws}/environments/{id}/copy", act("environment.copy", 201, map[string]string{"id": "fromEnvironmentId"}))
	h("POST /api/v1/workspaces/{ws}/services/{id}/promote", act("deploy.promote", 200, map[string]string{"id": "fromServiceId"}))
}

// runWithPath runs an action whose input is the JSON body plus ids from the
// path (path value name -> input field).
func (s *server) runWithPath(w http.ResponseWriter, r *http.Request, name string, status int, path map[string]string) {
	s.runWithPathThen(w, r, name, status, path, nil)
}

// runWithPathThen is runWithPath that lets the caller turn a saved result into
// an error answer: an action that kept part of its change (set-up that
// changed the repository's secret before a later step failed) says so in its
// output, and the person is told it failed.
func (s *server) runWithPathThen(w http.ResponseWriter, r *http.Request, name string, status int, path map[string]string, then func(out any) error) {
	in := map[string]any{}
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for pv, field := range path {
		id, err := uuid.Parse(r.PathValue(pv))
		if err != nil {
			WriteError(w, errNotFound, s.Logf)
			return
		}
		in[field] = id
	}
	raw, _ := json.Marshal(in)
	out, err := s.Actions.Execute(r.Context(), name, callFor(r, raw))
	if err == nil && then != nil {
		err = then(out)
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, status, out)
}

func serviceSummary(x services.Service) map[string]any {
	status := x.Status
	switch {
	case x.Kind == services.KindDatabase && x.Settings.Paused && !x.Settings.Held:
		status = "stopped" // stopped from its Settings (#1034)
	case x.Settings.Paused && x.Settings.Held, x.LiveSettings != nil && x.LiveSettings.Paused:
		// Held by Stackstead (an upgrade, an import, a conversion, a
		// switch), as the app's map says (#1716).
		status = "paused"
	}
	return map[string]any{"id": x.ID, "name": x.Name, "kind": x.Kind, "status": status, "image": x.Image, "tag": x.Tag, "groupId": x.GroupID}
}

func (s *server) listProjects(w http.ResponseWriter, r *http.Request) {
	ctx, ws, actor := r.Context(), workspaceFrom(r), actorFrom(r)
	list, err := projects.List(ctx, s.Pool, actor, ws)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	serverNames := map[uuid.UUID]string{}
	rows, err := s.Pool.Query(ctx, `select id, name from servers where workspace_id = $1`, ws)
	if err == nil {
		for rows.Next() {
			var id uuid.UUID
			var n string
			if rows.Scan(&id, &n) == nil {
				serverNames[id] = n
			}
		}
		rows.Close()
	}
	items := make([]map[string]any, 0, len(list))
	for _, p := range list {
		envs, err := projects.Environments(ctx, s.Pool, ws, p.ID)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		envItems := make([]map[string]any, 0, len(envs))
		for _, e := range envs {
			svcs, err := services.InEnvironment(ctx, s.Pool, ws, e.ID)
			if err != nil {
				WriteError(w, err, s.Logf)
				return
			}
			svcItems := make([]map[string]any, 0, len(svcs))
			for _, x := range svcs {
				svcItems = append(svcItems, serviceSummary(x))
			}
			// Its deploy groups by name, so a group is named by its own name, not its parts' (#115).
			groups, err := services.Groups(ctx, s.Pool, ws, e.ID)
			if err != nil {
				WriteError(w, err, s.Logf)
				return
			}
			groupItems := make([]map[string]any, 0, len(groups))
			for _, g := range groups {
				groupItems = append(groupItems, map[string]any{"id": g.ID, "name": g.Name})
			}
			envItems = append(envItems, map[string]any{"id": e.ID, "name": e.Name, "serverId": e.ServerID, "serverName": serverNames[e.ServerID], "gitBranch": e.GitBranch, "production": e.Production, "pullRequest": e.PullRequest, "services": svcItems, "groups": groupItems})
		}
		items = append(items, map[string]any{"id": p.ID, "name": p.Name, "slug": p.Slug, "description": p.Description, "createdAt": p.CreatedAt, "environments": envItems,
			// Where its images are built, and whether Build on GitHub is set up (#1800).
			"buildWhere": p.BuildWhere, "buildWorkflowSetUp": p.BuildTokenID != nil, "buildPullRequestUrl": p.BuildPRURL})
	}
	writeJSON(w, 200, map[string]any{"projects": items})
}

func (s *server) getService(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	x, err := services.Get(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := serviceSummary(x)
	maps.Copy(out, map[string]any{"environmentId": x.EnvironmentID, "projectId": x.ProjectID, "settings": x.Settings, "liveSettings": x.LiveSettings, "protected": x.Protected, "createdAt": x.CreatedAt,
		"source": x.Source, "sourceAccessLost": x.SourceAccessLostAt != nil})
	// What one copy books of its server's memory, and why (#1619).
	b, err := booking.Of(r.Context(), s.Pool, x.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out["bookedBytes"], out["bookedWhy"] = b.Bytes, b.Why
	if b.PeakBytes != nil {
		out["bookedPeakBytes"] = *b.PeakBytes
	}
	if x.Kind == services.KindDatabase {
		// The least memory limit the server takes, for the picker (#1034).
		if d, err := databases.Of(x); err == nil {
			out["minMemoryBytes"] = databases.MinMemoryBytes(d.Engine)
		}
	}
	if x.GroupID != nil {
		g, err := services.GetGroup(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), *x.GroupID)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		out["group"] = groupJSON(g)
	}
	writeJSON(w, 200, out)
}

// groupJSON is a deploy group as the reads show it.
func groupJSON(g services.Group) map[string]any {
	every := ""
	if g.WatchEvery > 0 {
		every = g.WatchEvery.String()
	}
	return map[string]any{"id": g.ID, "name": g.Name, "imageRepo": g.ImageRepo, "releaseCommand": g.ReleaseCommand, "beforeRelease": g.BeforeRelease, "afterDeploy": g.AfterDeploy, "watchPattern": g.WatchPattern, "watchEvery": every,
		"releasePart": g.ReleasePart, "watchChecked": g.WatchChecked}
}

// listGroups lists an environment's deploy groups with the parts in each
// (#115), for a person who may see its project.
func (s *server) listGroups(w http.ResponseWriter, r *http.Request) {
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
	groups, err := services.Groups(ctx, s.Pool, ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	svcs, err := services.InEnvironment(ctx, s.Pool, ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	items := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		parts := []map[string]any{}
		for _, x := range svcs {
			if x.GroupID != nil && *x.GroupID == g.ID {
				parts = append(parts, map[string]any{"id": x.ID, "name": x.Name})
			}
		}
		item := groupJSON(g)
		item["parts"] = parts
		items = append(items, item)
	}
	writeJSON(w, 200, map[string]any{"groups": items})
}
