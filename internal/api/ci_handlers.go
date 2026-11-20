// Deploying from CI: one call with a deploy token (or a personal one) and an
// image tag. It waits for the result (up to 30 minutes), so a deploy that
// fails also fails the CI run. The webhook form carries the token in the
// address, for tools that cannot set headers.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

// CIWait is how long the deploy call waits before answering 202.
const CIWait = 30 * time.Minute

func (s *server) mountCI(h func(string, http.HandlerFunc)) {
	h("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.ciDeploy(w, r, strings.TrimSpace(raw), uuid.Nil)
	})
	h("POST /hooks/deploy/{target}", func(w http.ResponseWriter, r *http.Request) {
		target, err := uuid.Parse(r.PathValue("target"))
		if err != nil {
			WriteError(w, errNotFound, s.Logf)
			return
		}
		s.ciDeploy(w, r, r.URL.Query().Get("t"), target)
	})
}

func (s *server) ciDeploy(w http.ResponseWriter, r *http.Request, raw string, pathTarget uuid.UUID) {
	ctx := r.Context()
	if raw == "" {
		WriteError(w, &Error{Status: 401, Code: "unauthenticated", Message: "Send a deploy token: Authorization: Bearer ss_d_... (create one in Settings, API tokens)."}, s.Logf)
		return
	}
	t, err := tokens.Lookup(ctx, s.Pool, raw)
	if err != nil {
		WriteError(w, errBadToken, s.Logf)
		return
	}
	var body struct {
		Target *uuid.UUID
		Tag    string
	}
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	target := pathTarget
	if body.Target != nil {
		if target != uuid.Nil && *body.Target != target {
			WriteError(w, errNotFound, s.Logf)
			return
		}
		target = *body.Target
	}
	actor := actions.Actor{Kind: actions.ActorSystem, UserID: t.UserID, Label: "Token " + t.Name, Role: tenancy.RoleDeveloper}
	switch t.Scope {
	case tokens.ScopeDeploy:
		// The token deploys with its creator's access, as it is now (#95).
		m, err := s.Store.Membership(ctx, t.WorkspaceID, t.UserID)
		if err != nil || !m.Role.AtLeast(tenancy.RoleDeveloper) {
			WriteError(w, &Error{Status: 401, Code: "unauthenticated", Message: "The person who made this deploy token can no longer deploy here. Ask a developer to make a new one."}, s.Logf)
			return
		}
		if target == uuid.Nil {
			target = *t.TargetID
		}
		if target != *t.TargetID {
			WriteError(w, errNotFound, s.Logf) // a deploy token deploys its own target only
			return
		}
		// ...including the projects they may see now (#136): the token itself
		// acts as the system, which sees every project.
		creator := actions.Actor{Kind: actions.ActorPerson, UserID: t.UserID, Role: m.Role}
		if _, err := services.GetGroup(ctx, s.Pool, creator, t.WorkspaceID, target); err != nil {
			if _, err := services.Get(ctx, s.Pool, creator, t.WorkspaceID, target); err != nil {
				WriteError(w, &Error{Status: 401, Code: "unauthenticated", Message: "The person who made this deploy token can no longer deploy this project. Ask a developer who can to make a new one."}, s.Logf)
				return
			}
		}
		// A service in a deploy group deploys with the whole group. A token
		// made for the service alone never deploys more than that.
		if sv, err := services.Get(ctx, s.Pool, actor, t.WorkspaceID, target); err == nil && sv.GroupID != nil {
			name := "its deploy group"
			if g, err := services.GetGroup(ctx, s.Pool, actor, t.WorkspaceID, *sv.GroupID); err == nil {
				name = "deploy group " + g.Name
			}
			WriteError(w, invalid(sv.Name+" deploys together with the rest of "+name+", so this token, made for "+sv.Name+" alone, cannot deploy it. Make a deploy token for the group in Settings, API tokens."), s.Logf)
			return
		}
	case tokens.ScopePersonal:
		u, err := s.Store.UserByID(ctx, t.UserID)
		if err != nil {
			WriteError(w, errBadToken, s.Logf)
			return
		}
		m, err := s.Store.Membership(ctx, t.WorkspaceID, u.ID)
		if err != nil {
			WriteError(w, errNotFound, s.Logf)
			return
		}
		actor = actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: "Token " + t.Name + " (" + u.Email + ")", Role: m.Role}
		if target == uuid.Nil {
			WriteError(w, invalid("Say what to deploy: {\"target\": \"<deploy group or service id>\", \"tag\": \"v2.3.1\"}."), s.Logf)
			return
		}
	default:
		// Only deploy and personal tokens deploy; an MCP key only looks.
		WriteError(w, errBadToken, s.Logf)
		return
	}
	in := map[string]any{"tag": body.Tag, "source": r.Header.Get("X-Stackstead-CI-Run")}
	var targets []services.Service
	if _, err := services.GetGroup(ctx, s.Pool, actor, t.WorkspaceID, target); err == nil {
		in["groupId"] = target
		if targets, err = services.InGroup(ctx, s.Pool, t.WorkspaceID, target); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
	} else if svc, err := services.Get(ctx, s.Pool, actor, t.WorkspaceID, target); err == nil {
		in["serviceId"] = target
		targets = []services.Service{svc}
	} else {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	// A service that builds from Git deploys on push; a tag from CI has
	// nothing to say about it. One such service refuses its whole group.
	if git := services.GitActive(targets); len(git) > 0 {
		WriteError(w, &Error{Status: http.StatusConflict, Code: "builds_from_git", Message: git[0] + " builds from Git, so it deploys on push. Remove the Stackstead deploy step from your workflow, or switch the service back to an image from a registry."}, s.Logf)
		return
	}
	out, err := s.Actions.Execute(ctx, "deploy.request", actions.Call{Actor: actor, WorkspaceID: t.WorkspaceID, Input: mustJSON(in)})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	id := out.(map[string]any)["deploymentId"].(uuid.UUID)
	// The dashboard shows deployments on a service's page; a group's go to
	// its first service by name.
	page := target
	if g, ok := in["groupId"]; ok {
		_ = s.Pool.QueryRow(ctx, `select id from services where workspace_id = $1 and group_id = $2 order by name limit 1`, t.WorkspaceID, g).Scan(&page)
	}
	url := strings.TrimRight(s.publicURL(), "/") + "/w/" + t.WorkspaceID.String() + "/services/" + page.String() + "?tab=deployments"
	if r.URL.Query().Get("wait") == "false" {
		writeJSON(w, http.StatusAccepted, map[string]any{"deploymentId": id, "status": "queued", "url": url})
		return
	}
	wctx, cancel := context.WithTimeout(ctx, CIWait)
	defer cancel()
	d, err := s.Engine.Wait(wctx, id)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		writeJSON(w, http.StatusAccepted, map[string]any{"deploymentId": id, "status": "running", "url": url,
			"message": "The deploy is still running after 30 minutes. Follow it at the address given."})
	case errors.Is(err, projects.ErrNotFound) || err != nil:
		WriteError(w, err, s.Logf)
	case d.Status == deploys.StatusSucceeded:
		writeJSON(w, http.StatusOK, map[string]any{"deploymentId": id, "status": d.Status, "tag": d.Tag, "url": url})
	default:
		writeJSON(w, 422, map[string]any{
			"error":        map[string]any{"code": "deploy_failed", "message": d.Reason, "detail": "Failed at " + d.FailedStep + ". The current version keeps running."},
			"deploymentId": id, "status": d.Status, "url": url,
		})
	}
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// publicURL is the dashboard's address now.
func (s *server) publicURL() string {
	if s.PublicURLFunc != nil {
		return s.PublicURLFunc()
	}
	return s.PublicURL
}
