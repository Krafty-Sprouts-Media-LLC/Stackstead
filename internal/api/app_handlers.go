package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// mountApps adds Add an app: a repository's proposal, and making the app.
func (s *server) mountApps(h func(string, http.HandlerFunc), reader apps.Reader) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/apps/proposal", ws(func(w http.ResponseWriter, r *http.Request) { s.appProposal(w, r, reader) }))
	h("POST /api/v1/workspaces/{ws}/apps", ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, "app.create", 200, nil) }))
}

// appProposal reads a shared repository and says what Stackstead would
// make of it, and which servers it fits on.
func (s *server) appProposal(w http.ResponseWriter, r *http.Request, reader apps.Reader) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleAdmin) {
		WriteError(w, actions.ErrForbidden, s.Logf)
		return
	}
	inst, err1 := strconv.ParseInt(r.URL.Query().Get("installationId"), 10, 64)
	repoID, err2 := strconv.ParseInt(r.URL.Query().Get("repoId"), 10, 64)
	if err1 != nil || err2 != nil {
		WriteError(w, actions.Invalid("Choose a repository."), s.Logf)
		return
	}
	ctx := r.Context()
	repo, err := apps.SharedRepo(ctx, s.Pool, workspaceFrom(r), inst, repoID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	p, err := apps.Read(ctx, reader, repo)
	if errors.Is(err, github.ErrAccessRemoved) || github.IsNotFound(err) {
		WriteError(w, actions.Invalid("Stackstead can no longer read "+repo.FullName+". Share it with the Stack-Stead app on GitHub, then try again."), s.Logf)
		return
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	fits, err := apps.Fits(ctx, s.Pool, workspaceFrom(r), p)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if fits == nil {
		fits = []apps.ServerFit{}
	}
	writeJSON(w, 200, map[string]any{"proposal": p, "servers": fits})
}
