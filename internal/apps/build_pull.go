// Setting Build on GitHub up in the repository (#1800): the workflow goes in
// as a pull request through the GitHub App. No secret or token is made: the
// workflow signs in to Stackstead with GitHub's own token for its run. The
// same text can be read first, so the dashboard shows the file before
// anything is added.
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
)

// BuildPublisher puts the workflow into a repository, as the app's GitHub installation (the github package's Access does).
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
	// Tags, when set, is the pattern of the tags that start it, instead of a
	// push to Branch (#1843).
	Tags    string   `json:"tags,omitempty"`
	Parts   []string `json:"parts"`
	// Platform is the processor the images are built for ("linux/arm64"), or
	// empty for the runner's own.
	Platform string `json:"platform,omitempty"`
}

// starts is what makes the workflow run, for a pull request's words.
func (w Workflow) starts() string {
	if w.Tags != "" {
		return "tag that matches `" + w.Tags + "` on a commit of `" + w.Branch + "`"
	}
	return "push to `" + w.Branch + "`"
}

// RenderWorkflow makes the workflow for an app from what it is now.
func RenderWorkflow(ctx context.Context, q db.Querier, a actions.Actor, ws, project uuid.UUID, controlURL string) (Workflow, error) {
	plan, err := PlanBuild(ctx, q, a, ws, project)
	if err != nil {
		return Workflow{}, err
	}
	var arch string
	_ = q.QueryRow(ctx, `select coalesce(arch, '') from servers where id = $1`, plan.Environment.ServerID).Scan(&arch)
	// Not known (an older record) reads as private: the images then build
	// emulated, which works everywhere (#1975).
	var private = true
	_ = q.QueryRow(ctx, `select private from github_repositories where installation_id = $1 and repo_id = $2`,
		plan.InstallationID, plan.RepoID).Scan(&private)
	in := WorkflowInput{Public: !private, App: plan.Project.BuildSlug, Branch: plan.Environment.GitBranch, Tags: plan.Environment.DeployTags, ControlURL: controlURL}
	if arch == "arm64" {
		in.Platform = "linux/arm64"
	}
	wf := Workflow{Path: WorkflowFile(plan.Project.BuildSlug), Repo: plan.Repo, Branch: in.Branch, Tags: in.Tags, Platform: in.Platform, Parts: []string{}}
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
	// One set-up at a time for an app: a second waits for the first.
	if _, err := tx.Exec(ctx, `select 1 from projects where workspace_id = $1 and id = $2 for update`, c.WorkspaceID, in.ProjectID); err != nil {
		return actions.Result{}, err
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
	// No secret and no token: the workflow proves itself to Stackstead with
	// GitHub's own sign-in for the run. What GitHub is asked for here is the
	// branch, the file and the pull request.
	res, err := d.GitHub.PublishWorkflow(ctx, plan.InstallationID, plan.Repo, github.WorkflowPull{
		Base: wf.Branch, Path: wf.Path, Content: wf.Content, Head: github.BuildBranchFor(p.BuildSlug),
		Title:   "Build " + p.Name + " on GitHub with Stackstead",
		Message: "Build on GitHub: the workflow Stackstead writes",
		Body: "Stackstead builds " + p.Name + " here, on GitHub, instead of on its server.\n\n" +
			"This adds `" + wf.Path + "`. On each " + wf.starts() + " it builds " + strings.Join(wf.Parts, ", ") +
			" in parallel, pushes the images to GitHub's registry, then asks Stackstead once to deploy them.\n\n" +
			"The workflow signs in to Stackstead with GitHub's own token for the run, so no secret is kept in this repository. " +
			"Stackstead accepts it only for a " + wf.starts() + ", running this file from there.\n\n" +
			"Nothing builds here until you merge this pull request. If you change where " + p.Name + " builds in Stackstead, or add a part, " +
			"Stackstead can write this file again as a new pull request.",
	})
	if err != nil {
		return actions.Result{}, actions.Invalid("GitHub did not take it: " + err.Error() + ". Nothing was changed in Stackstead; the branch or pull request may be partly there, and setting up again finishes it.")
	}
	if _, err := tx.Exec(ctx, `update projects set build_slug = coalesce(build_slug, slug), build_repo_id = $3, build_pr_url = coalesce(nullif($4, ''), build_pr_url) where workspace_id = $1 and id = $2`,
		c.WorkspaceID, p.ID, plan.RepoID, res.URL); err != nil {
		return actions.Result{}, err
	}
	summary := "Set up Build on GitHub for " + p.Name + " in " + plan.Repo
	if res.Unchanged {
		summary += ": the workflow is already on " + wf.Branch + ", so no pull request was opened. Push to " + wf.Branch +
			", or run the Stackstead workflow on GitHub, and the first deploy starts."
	} else {
		summary += ": the workflow is a pull request, " + res.URL + ". Nothing builds on GitHub until it is merged."
	}
	return actions.Result{
		Output: map[string]any{"pullRequestUrl": res.URL, "pullRequestNumber": res.Number, "unchanged": res.Unchanged, "branch": github.BuildBranchFor(p.BuildSlug),
			"baseBranch": wf.Branch, "workflowPath": wf.Path, "repo": plan.Repo, "parts": wf.Parts},
		Activity: activity.Entry{Summary: summary, TargetKind: "project", TargetID: p.ID.String()},
	}, nil
}

// registerSetUp adds app.build_github_setup.
func registerSetUp(reg *actions.Registry, d BuildDeps) {
	reg.Register(actions.Definition{Name: "app.build_github_setup", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper, Run: d.setUp})
}
