// Where an app builds (#1800, Build on GitHub): on its own server, from Git,
// as every app has until now, or on GitHub, by a workflow Stackstead writes
// and the app's parts pull the images of. The choice is the app's, kept on
// its project; changing it is an action, and it moves the app's built parts
// between their two sources without losing either.
package apps

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

// BuildPlan is what building an app on GitHub would build: its production
// environment's parts built from one repository, with the names of their
// images.
type BuildPlan struct {
	Project     projects.Project
	Environment projects.Environment
	Parts       []services.Service
	// Repo is owner/name of the repository, as GitHub last said it, and
	// Owner its owner, lowercase.
	Repo           string
	Owner          string
	InstallationID int64
	// Images is each part's image without a tag, by part id.
	Images map[uuid.UUID]string
}

// PlanBuild works out what the app's production environment would build on
// GitHub, or says why the workflow cannot build it. It reads only.
func PlanBuild(ctx context.Context, q db.Querier, a actions.Actor, ws, project uuid.UUID) (BuildPlan, error) {
	p, err := projects.Get(ctx, q, a, ws, project)
	if err != nil {
		return BuildPlan{}, err
	}
	envID, err := projects.ProductionEnvironment(ctx, q, ws, project)
	if err != nil {
		return BuildPlan{}, actions.Invalid(p.Name + " has no environment yet, so there is nothing to build.")
	}
	env, err := projects.GetEnvironment(ctx, q, a, ws, envID)
	if err != nil {
		return BuildPlan{}, err
	}
	all, err := services.InEnvironment(ctx, q, ws, envID)
	if err != nil {
		return BuildPlan{}, err
	}
	plan := BuildPlan{Project: p, Environment: env, Parts: services.BuiltFromGit(all), Images: map[uuid.UUID]string{}}
	if len(plan.Parts) == 0 {
		return BuildPlan{}, actions.Invalid(p.Name + " builds nothing from a repository: every part runs a ready-made image, so there is nothing for GitHub to build. Add a part built from your repository first.")
	}
	var railpack, secret []string
	repos := map[int64]string{}
	for _, s := range plan.Parts {
		g := s.Source.Git
		repos[g.RepoID] = g.FullName
		if g.Builder == services.BuilderRailpack {
			railpack = append(railpack, s.Name)
		}
		if len(g.SecretBuildArgs) > 0 {
			secret = append(secret, s.Name+" ("+strings.Join(g.SecretBuildArgs, ", ")+")")
		}
	}
	switch {
	case len(repos) > 1:
		return BuildPlan{}, actions.Invalid(p.Name + " is built from more than one repository, and one workflow lives in one repository. Keep this app on the server's builds, or build each repository's parts as their own app.")
	case len(railpack) > 0:
		return BuildPlan{}, actions.Invalid(strings.Join(railpack, ", ") + " builds with Railpack, which a GitHub workflow cannot do yet. Give it a Dockerfile, or keep this app on the server's builds.")
	case len(secret) > 0:
		return BuildPlan{}, actions.Invalid("A workflow cannot hand the build secrets of " + strings.Join(secret, "; ") + " to the build without keeping them on GitHub, which Stackstead does not do yet. Keep this app on the server's builds, or take the secrets out of the build.")
	}
	g := plan.Parts[0].Source.Git
	plan.Repo, plan.InstallationID = g.FullName, g.InstallationID
	owner, _, ok := strings.Cut(g.FullName, "/")
	if !ok || owner == "" {
		return BuildPlan{}, actions.Invalid("The repository of " + p.Name + " has no owner Stackstead can read. Choose it again in Settings, Code & build.")
	}
	plan.Owner = strings.ToLower(owner)
	for _, s := range plan.Parts {
		img, err := ImageName(owner, p.Slug, s.Name)
		if err != nil {
			return BuildPlan{}, actions.Invalid("The image name of " + s.Name + " cannot be made: " + err.Error() + ".")
		}
		plan.Images[s.ID] = img
	}
	return plan, nil
}

func serviceNames(ss []services.Service) string {
	var n []string
	for _, s := range ss {
		n = append(n, s.Name)
	}
	return strings.Join(n, ", ")
}

// BuildDeps is what the actions that set up Build on GitHub need.
type BuildDeps struct {
	// ControlURL is the control server's public address, written into the
	// workflow.
	ControlURL func() string
	// GitHub puts the workflow into the repository and its secret.
	GitHub BuildPublisher
}

// RegisterBuildActions adds the actions of Build on GitHub: where an app
// builds, and setting the workflow up in its repository.
func RegisterBuildActions(reg *actions.Registry, d BuildDeps) {
	registerSetUp(reg, d)
	reg.Register(actions.Definition{
		Name: "app.set_build_where", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ProjectID uuid.UUID
				Where     string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			in.Where = strings.ToLower(strings.TrimSpace(in.Where))
			if in.Where != projects.BuildServer && in.Where != projects.BuildGitHub {
				return actions.Result{}, actions.Invalid("Choose where the app builds: github or server.")
			}
			p, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			if p.BuildWhere == in.Where {
				return actions.Result{}, actions.Invalid(p.Name + " already builds " + map[string]string{projects.BuildGitHub: "on GitHub", projects.BuildServer: "on its server"}[in.Where] + ".")
			}
			plan, err := PlanBuild(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil && in.Where == projects.BuildGitHub {
				return actions.Result{}, err
			}
			if err != nil {
				// Back to the server never needs the workflow to be buildable:
				// the parts keep their Git sources, so they are found without it.
				all, ierr := productionParts(ctx, tx, c.WorkspaceID, in.ProjectID)
				if ierr != nil {
					return actions.Result{}, err
				}
				plan = BuildPlan{Project: p, Parts: services.BuiltFromGit(all)}
			}
			if _, err := tx.Exec(ctx, `update projects set build_where = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, p.ID, in.Where); err != nil {
				return actions.Result{}, err
			}
			var summary string
			for _, s := range plan.Parts {
				if in.Where == projects.BuildGitHub {
					err = services.UseGitHubImage(ctx, tx, s, plan.Images[s.ID])
				} else {
					err = services.UseServerBuild(ctx, tx, s)
				}
				if err != nil {
					return actions.Result{}, err
				}
			}
			if in.Where == projects.BuildServer && p.BuildTokenID != nil {
				// The workflow's key goes with the workflow's job: nothing
				// that is left in the repository can deploy any more.
				if err := tokens.Revoke(ctx, tx, c.WorkspaceID, *p.BuildTokenID); err != nil {
					return actions.Result{}, err
				}
				if _, err := tx.Exec(ctx, `update projects set build_token_id = null, build_pr_url = null where workspace_id = $1 and id = $2`, c.WorkspaceID, p.ID); err != nil {
					return actions.Result{}, err
				}
			}
			out := map[string]any{"where": in.Where, "parts": strings.Split(serviceNames(plan.Parts), ", ")}
			if in.Where == projects.BuildGitHub {
				summary = fmt.Sprintf("Changed %s to build on GitHub: %s now pull their images from ghcr.io instead of building on the server. Nothing changed yet: add the workflow to the repository, then push.", p.Name, serviceNames(plan.Parts))
				out["workflowAdded"] = p.BuildTokenID != nil
			} else {
				summary = fmt.Sprintf("Changed %s to build on its server: %s build from Git on a push again. The workflow stays in the repository: remove it there so GitHub stops building. Its deploy token was revoked, so it can no longer deploy.", p.Name, serviceNames(plan.Parts))
			}
			return actions.Result{Output: out, Activity: activity.Entry{Summary: summary, TargetKind: "project", TargetID: p.ID.String()}}, nil
		},
	})
}

// productionParts is the parts of the app's production environment.
func productionParts(ctx context.Context, tx pgx.Tx, ws, project uuid.UUID) ([]services.Service, error) {
	env, err := projects.ProductionEnvironment(ctx, tx, ws, project)
	if err != nil {
		return nil, err
	}
	return services.InEnvironment(ctx, tx, ws, env)
}
