// Setting Build on GitHub up in the repository (#1800): the workflow goes in
// as a pull request through the GitHub App, and the app's deploy token goes
// into the repository's secrets. The same text can be read first, so the
// dashboard shows the file before anything is added.
package apps

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

// BuildPublisher puts the workflow into a repository and its secret beside
// it, as the app's GitHub installation (the github package's Access does).
type BuildPublisher interface {
	// Missing says what the installation has not been granted that Build on
	// GitHub needs, or "".
	Missing(ctx context.Context, installationID int64) (string, error)
	// PublishWorkflow does it all, or says why not. It is safe to repeat.
	PublishWorkflow(ctx context.Context, installationID int64, repo string, in github.WorkflowPull) (github.WorkflowPullResult, error)
}

// Workflow is the file Build on GitHub adds, and what it is made from.
type Workflow struct {
	Path    string   `json:"path"`
	Content string   `json:"content"`
	Repo    string   `json:"repo"`
	Branch  string   `json:"branch"`
	Parts   []string `json:"parts"`
	// Platform is the processor the images are built for ("linux/arm64"), or
	// empty for the runner's own.
	Platform string `json:"platform,omitempty"`
}

// RenderWorkflow makes the workflow for an app from what it is now.
func RenderWorkflow(ctx context.Context, q db.Querier, a actions.Actor, ws, project uuid.UUID, controlURL string) (Workflow, error) {
	plan, err := PlanBuild(ctx, q, a, ws, project)
	if err != nil {
		return Workflow{}, err
	}
	var arch string
	_ = q.QueryRow(ctx, `select coalesce(arch, '') from servers where id = $1`, plan.Environment.ServerID).Scan(&arch)
	in := WorkflowInput{App: plan.Project.Slug, Branch: plan.Environment.GitBranch, ControlURL: controlURL}
	if arch == "arm64" {
		in.Platform = "linux/arm64"
	}
	wf := Workflow{Path: WorkflowFile(plan.Project.Slug), Repo: plan.Repo, Branch: in.Branch, Platform: in.Platform, Parts: []string{}}
	for _, s := range plan.Parts {
		g := s.Source.Git
		in.Parts = append(in.Parts, BuildPart{Name: s.Name, Image: plan.Images[s.ID], Dockerfile: g.Dockerfile, Context: g.Context, Target: g.Target, Args: g.BuildArgs})
		wf.Parts = append(wf.Parts, s.Name)
	}
	slices.Sort(wf.Parts)
	if wf.Content, err = BuildWorkflow(in); err != nil {
		return Workflow{}, actions.Invalid("The workflow could not be written: " + err.Error() + ".")
	}
	return wf, nil
}

// setUp is app.build_github_setup.
func (d BuildDeps) setUp(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
	var in struct{ ProjectID uuid.UUID }
	if err := c.Decode(&in); err != nil {
		return actions.Result{}, err
	}
	if c.Actor.UserID == uuid.Nil {
		return actions.Result{}, actions.Invalid("The app's deploy token belongs to a person. Sign in to set up Build on GitHub.")
	}
	p, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
	if err != nil {
		return actions.Result{}, err
	}
	if p.BuildWhere != projects.BuildGitHub {
		return actions.Result{}, actions.Invalid(p.Name + " builds on its server. Choose to build on GitHub first, then set it up.")
	}
	if d.GitHub == nil || d.ControlURL == nil {
		return actions.Result{}, actions.Invalid("GitHub is not connected yet. An instance admin connects it in Settings, GitHub.")
	}
	plan, err := PlanBuild(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
	if err != nil {
		return actions.Result{}, err
	}
	// Before anything is written: the permissions the App was made without.
	missing, err := d.GitHub.Missing(ctx, plan.InstallationID)
	switch {
	case errors.Is(err, github.ErrAccessRemoved):
		return actions.Result{}, actions.Invalid("GitHub access was removed, so Stackstead cannot reach " + plan.Repo + ". Install the Stackstead app on GitHub again, or add the repository to it, then try again.")
	case err != nil:
		return actions.Result{}, actions.Invalid("GitHub could not be reached to check the Stackstead app's permissions. Nothing was changed. Try again in a moment.")
	case missing != "":
		return actions.Result{}, actions.Invalid("The Stackstead app on GitHub was made without " + missing + ", which Build on GitHub needs. Add it on the app's page on GitHub (Permissions & events), then accept the new permissions on the installation (GitHub asks the account's owners), then try again. Nothing was changed.")
	}
	wf, err := RenderWorkflow(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID, d.ControlURL())
	if err != nil {
		return actions.Result{}, err
	}
	// A fresh token each time; the one before is taken back once the new one
	// is in the repository. All of it is in this transaction: a refusal from
	// GitHub leaves neither.
	tokenID, secret, err := tokens.IssueDeploy(ctx, tx, c.WorkspaceID, c.Actor.UserID, "Build on GitHub: "+p.Name, p.ID)
	if err != nil {
		return actions.Result{}, err
	}
	res, err := d.GitHub.PublishWorkflow(ctx, plan.InstallationID, plan.Repo, github.WorkflowPull{
		Base: wf.Branch, Path: wf.Path, Content: wf.Content, Head: github.BuildBranchFor(p.Slug), SecretName: SecretFor(p.Slug), Secret: secret,
		Title:   "Build " + p.Name + " on GitHub with Stackstead",
		Message: "Build on GitHub: the workflow Stackstead writes",
		Body: "Stackstead builds " + p.Name + " here, on GitHub, instead of on its server.\n\n" +
			"This adds `" + wf.Path + "`. On each push to `" + wf.Branch + "` it builds " + strings.Join(wf.Parts, ", ") +
			" in parallel, pushes the images to GitHub's registry, then asks Stackstead once to deploy them.\n\n" +
			"Stackstead has already set the repository secret `" + SecretFor(p.Slug) + "`, which the workflow uses to ask for the deploy. " +
			"Nothing builds here until you merge this pull request.\n\n" +
			"If you change where " + p.Name + " builds in Stackstead, or add a part, Stackstead can write this file again as a new pull request.",
	})
	if err != nil && !res.SecretSet {
		// The repository's secret is as it was: nothing changed anywhere.
		return actions.Result{}, actions.Invalid("GitHub did not take it: " + err.Error() + ". Nothing was changed; setting up again tries again.")
	}
	// From here the repository's secret holds the new token, so the new
	// token is kept and the old one taken back, even if a later step failed:
	// otherwise the workflow already in the repository would hold a token
	// that no longer exists.
	failed := ""
	if err != nil {
		failed = "GitHub set the repository secret " + SecretFor(p.Slug) + " but then did not take the workflow: " + err.Error() +
			". The secret now holds a new token, and the workflow was not added. Run set-up again to finish it."
	}
	if p.BuildTokenID != nil {
		if err := tokens.Revoke(ctx, tx, c.WorkspaceID, *p.BuildTokenID); err != nil {
			return actions.Result{}, err
		}
	}
	if _, err := tx.Exec(ctx, `update projects set build_token_id = $3, build_pr_url = nullif($4, '') where workspace_id = $1 and id = $2`,
		c.WorkspaceID, p.ID, tokenID, res.URL); err != nil {
		return actions.Result{}, err
	}
	if failed != "" {
		return actions.Result{
			Output:   map[string]any{"setUpError": failed},
			Activity: activity.Entry{Summary: "Build on GitHub for " + p.Name + " is half set up: " + failed, TargetKind: "project", TargetID: p.ID.String()},
		}, nil
	}
	summary := "Set up Build on GitHub for " + p.Name + ": the secret " + SecretFor(p.Slug) + " is set in " + plan.Repo
	if res.Unchanged {
		summary += ", and the workflow is on " + wf.Branch + " already, so no pull request was opened."
	} else {
		summary += ", and the workflow is a pull request: " + res.URL + ". Nothing builds on GitHub until it is merged."
	}
	return actions.Result{
		Output: map[string]any{"pullRequestUrl": res.URL, "pullRequestNumber": res.Number, "unchanged": res.Unchanged, "branch": github.BuildBranchFor(p.Slug),
			"baseBranch": wf.Branch, "workflowPath": wf.Path, "secretName": SecretFor(p.Slug), "parts": wf.Parts},
		Activity: activity.Entry{Summary: summary, TargetKind: "project", TargetID: p.ID.String()},
	}, nil
}

// registerSetUp adds app.build_github_setup. It makes a token, so an AI
// assistant never runs it.
func registerSetUp(reg *actions.Registry, d BuildDeps) {
	reg.Register(actions.Definition{Name: "app.build_github_setup", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleDeveloper, Run: d.setUp})
}
