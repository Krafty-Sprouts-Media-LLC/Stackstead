// A deploy call from an app's GitHub workflow (#1800, Build on GitHub). The
// workflow keeps no secret: it asks GitHub for a sign-in token for its run
// and sends that as the bearer. Stackstead checks the token itself (the
// github package) and then that the run is this app's own workflow, running
// from the branch the app deploys from, for a push (or a run started by hand) of the commit it names.
// Only then is the deploy asked for, with the checks of the deploys package.
package api

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// looksLikeJWT says whether a bearer is a signed token rather than one of
// Stackstead's own (ss_...).
func looksLikeJWT(raw string) bool {
	return !strings.HasPrefix(raw, "ss_") && strings.Count(raw, ".") == 2
}

// workflowRef is "owner/repo/.github/workflows/stackstead-<app>.yml@refs/heads/<branch>".
var workflowRef = regexp.MustCompile(`^([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/\.github/workflows/stackstead-([a-z0-9-]+)\.yml@(refs/(?:heads|tags)/.+)$`)

// controlOrigin is the control server's address without a path: the audience
// the workflow asks GitHub's token for.
func (s *server) controlOrigin() string {
	u, err := url.Parse(strings.TrimRight(s.publicURL(), "/"))
	if err != nil || u.Host == "" {
		return strings.TrimRight(s.publicURL(), "/")
	}
	return u.Scheme + "://" + u.Host
}

func refused(msg string) *Error {
	return &Error{Status: http.StatusForbidden, Code: "forbidden", Message: msg}
}

// oidcDeploy answers POST /api/v1/deploy for a workflow run's GitHub token.
func (s *server) oidcDeploy(w http.ResponseWriter, r *http.Request, raw string) {
	ctx := r.Context()
	var body struct {
		Tag     string
		Run     string
		Digests map[string]string
	}
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	claims, err := s.OIDC.Verify(ctx, raw, s.controlOrigin())
	if err != nil {
		WriteError(w, &Error{Status: 401, Code: "unauthenticated", Message: "GitHub's sign-in for this run was not accepted: " + err.Error() + "."}, s.Logf)
		return
	}
	m := workflowRef.FindStringSubmatch(claims.JobWorkflowRef)
	if m == nil || !strings.EqualFold(m[1], claims.Repository) {
		WriteError(w, refused("This run is not one of Stackstead's workflows (.github/workflows/stackstead-<app>.yml), so it cannot deploy."), s.Logf)
		return
	}
	slug, workflowBranch := m[2], m[3]
	// The app: built on GitHub, named by the workflow's file, and set up for
	// this repository's id (a project without one never matches, and the
	// repository's name is never enough). One of its parts must be built from
	// that repository through an installation of the app's own workspace that
	// has not been removed.
	repoID, perr := strconv.ParseInt(claims.RepositoryID, 10, 64)
	if perr != nil {
		WriteError(w, refused("The sign-in names no repository id."), s.Logf)
		return
	}
	rows, err := s.Pool.Query(ctx, `select p.workspace_id, p.id from projects p
		where p.build_where = 'github' and coalesce(p.build_slug, p.slug) = $1 and p.build_repo_id = $2
		and exists (select 1 from services sv
			join environments e on e.id = sv.environment_id
			join github_installations gi on gi.installation_id = (sv.source->'git'->>'installationId')::bigint
			where e.project_id = p.id and gi.workspace_id = p.workspace_id and gi.removed_at is null
			and (sv.source->'git'->>'repoId')::bigint = p.build_repo_id)`, slug, repoID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	type app struct{ ws, id uuid.UUID }
	apps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (app, error) {
		var a app
		return a, r.Scan(&a.ws, &a.id)
	})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	switch len(apps) {
	case 0:
		WriteError(w, refused("Set Build on GitHub up from the dashboard first. No app is set up to build on GitHub from this repository with this workflow."), s.Logf)
		return
	case 1:
	default:
		WriteError(w, &Error{Status: http.StatusConflict, Code: "ambiguous", Message: "More than one app matches this workflow. Ask an admin to check which apps build on GitHub from this repository."}, s.Logf)
		return
	}
	a := apps[0]
	sys := actions.Actor{Kind: actions.ActorSystem, Label: "GitHub Actions (" + claims.Repository + ")", Role: tenancy.RoleDeveloper}
	envID, err := projects.ProductionEnvironment(ctx, s.Pool, a.ws, a.id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	env, err := projects.GetEnvironment(ctx, s.Pool, sys, a.ws, envID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	want := "refs/heads/" + env.GitBranch
	version, isTag := strings.CutPrefix(claims.Ref, "refs/tags/")
	isTag = isTag && claims.RefType == "tag"
	switch {
	case isTag && env.DeployTags != "":
		// Deployed by tags that match (#1843). The run is the tag's own, of the
		// workflow as it is at that tag; that the commit is on the deploy
		// branch, and not older than what runs, is checked with GitHub before
		// anything is deployed (deploy.request).
		if !deploys.MatchesTag(env.DeployTags, version) || workflowBranch != claims.Ref {
			WriteError(w, refused("Only a tag that matches "+env.DeployTags+" deploys this app. This run is on "+claims.Ref+"."), s.Logf)
			return
		}
		if claims.EventName != "push" {
			WriteError(w, refused("Only a run started by pushing the tag can deploy this app, not a "+claims.EventName+"."), s.Logf)
			return
		}
	case env.DeployTags != "" && claims.EventName == "push":
		WriteError(w, refused("This app deploys when a tag that matches "+env.DeployTags+" is pushed, not on a push to a branch. Set Build on GitHub up again from the dashboard, so the workflow follows."), s.Logf)
		return
	case claims.RefType != "branch" || claims.Ref != want || workflowBranch != want:
		WriteError(w, refused("Only a run on the branch "+env.GitBranch+" can deploy this app. This run is on "+claims.Ref+"."), s.Logf)
		return
	case claims.EventName != "push" && claims.EventName != "workflow_dispatch":
		WriteError(w, refused("Only a run started by a push, or by running the workflow on GitHub, can deploy this app, not a "+claims.EventName+"."), s.Logf)
		return
	}
	if body.Tag == "" || body.Tag != claims.SHA {
		WriteError(w, refused("The deploy names a commit other than the one this run is for, so it was not deployed."), s.Logf)
		return
	}
	run, err := runLink(body.Run, "")
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	in := map[string]any{"projectId": a.id, "tag": body.Tag, "source": run, "run": run, "digests": body.Digests}
	s.runDeploy(w, r, a.ws, sys, in, nil, r.URL.Query().Get("wait") != "false")
}
