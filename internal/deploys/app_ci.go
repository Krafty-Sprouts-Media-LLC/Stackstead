// One deploy for a whole app built on GitHub (#1800): the workflow calls
// Stackstead once with the commit, and every part built from the repository
// is deployed with its own image, ghcr.io/<owner>/<app>-<part>:<commit>.
// Parts that run a ready-made image (PostgreSQL, Redis) are left alone. The
// deploys are one batch, run one after another like any deploy of an app
// (#901), and each deploy group is one deployment, so its release step runs
// once. This is the deploy token's "app" target; the design's alternative
// of one deploy group for all built parts was not taken (decision 0022).
package deploys

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// BuiltOnGitHub is Deployment.BuiltOn for images the app's workflow built.
const BuiltOnGitHub = "github"

// AppBuiltParts is the parts a CI deploy of an app built on GitHub deploys:
// the production environment's parts built from a repository. It refuses an
// app that builds on its server, and a part that still builds there (added
// after the workflow was written), because nothing would deploy it.
func AppBuiltParts(ctx context.Context, q db.Querier, a actions.Actor, ws, project uuid.UUID) (projects.Project, []services.Service, error) {
	p, err := projects.Get(ctx, q, a, ws, project)
	if err != nil {
		return p, nil, err
	}
	if p.BuildWhere != projects.BuildGitHub {
		return p, nil, &NotOnGitHubError{App: p.Name}
	}
	env, err := projects.ProductionEnvironment(ctx, q, ws, project)
	if err != nil {
		return p, nil, err
	}
	all, err := services.InEnvironment(ctx, q, ws, env)
	if err != nil {
		return p, nil, err
	}
	built := services.BuiltFromGit(all)
	for _, s := range built {
		if s.Source.Active == services.SourceGit {
			return p, nil, actions.Invalid(s.Name + " still builds on the server, so the workflow does not build it. Set up Build on GitHub again (Settings, Code & build) to add it to the workflow.")
		}
	}
	if len(built) == 0 {
		return p, nil, actions.Invalid(p.Name + " has no part built from a repository, so there is nothing to deploy.")
	}
	return p, built, nil
}

// NotOnGitHubError says an app is not set to build on GitHub: a deploy call
// for the whole app is refused, as a push already deploys it.
type NotOnGitHubError struct{ App string }

func (e *NotOnGitHubError) Error() string {
	return e.App + " builds on its server, so it deploys on a push. Change where it builds to GitHub (Settings, Code & build), or remove the Stackstead deploy step from your workflow."
}

// requestApp is deploy.request for an app: one deployment for each deploy
// group and each part on its own, the commit as the tag of every built part.
func (e *Engine) requestApp(ctx context.Context, tx pgx.Tx, c actions.Call, project uuid.UUID, tag, source, run string) (actions.Result, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return actions.Result{}, actions.Invalid("Give the image tag to deploy: the commit the workflow built, for example ${{ github.sha }}.")
	}
	p, built, err := AppBuiltParts(ctx, tx, c.Actor, c.WorkspaceID, project)
	if err != nil {
		return actions.Result{}, err
	}
	// Nothing is created until the commit and its images have been checked.
	if err := e.checkAppBuild(ctx, tx, c.Actor, p, built, tag); err != nil {
		return actions.Result{}, err
	}
	tags := make(map[uuid.UUID]string, len(built))
	for _, s := range built {
		tags[s.ID] = tag
	}
	batch := uuid.Must(uuid.NewV7())
	var reqs []Request
	for _, u := range unitsOf(built) {
		reqs = append(reqs, Request{WorkspaceID: c.WorkspaceID, GroupID: u.group, ServiceID: u.service, Trigger: TriggerCI, Source: source,
			CIRun: run, BuiltOn: BuiltOnGitHub, Actor: c.Actor, tags: tags, ownImage: true, batch: &batch})
	}
	ids, err := e.createAll(ctx, tx, reqs)
	if err != nil {
		return actions.Result{}, err
	}
	var names []string
	for _, s := range built {
		names = append(names, s.Name)
	}
	short := tag
	if len(short) > 7 {
		short = short[:7]
	}
	return actions.Result{
		Output:      map[string]any{"deploymentId": ids[0], "deploymentIds": ids, "deployId": batch},
		Activity:    activityEntry("Deploy of "+p.Name+" ("+strings.Join(names, ", ")+") to "+short+", built on GitHub, requested from CI", "deployment", ids[0]),
		AfterCommit: func() { e.startInOrder(ids) },
	}, nil
}

var fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// checkAppBuild is what an app built on GitHub checks before a deploy call
// makes any deployment. The deploy token is a secret that any workflow of the
// repository can read, so the commit must be one the app's deploy branch
// holds, which a pull request from another branch cannot make; it must not be
// older than the one running (a slow older run would otherwise replace a newer
// one); and every image it names must be in the registry. A refusal changes
// nothing.
func (e *Engine) checkAppBuild(ctx context.Context, q db.Querier, a actions.Actor, p projects.Project, built []services.Service, tag string) error {
	if !fullCommit.MatchString(tag) {
		return actions.Invalid("The tag of an app built on GitHub is the commit's full id, 40 letters and digits (${{ github.sha }} in the workflow), not " + tag + ". Nothing was deployed.")
	}
	g := built[0].Source.Git
	envID, err := projects.ProductionEnvironment(ctx, q, p.WorkspaceID, p.ID)
	if err != nil {
		return err
	}
	env, err := projects.GetEnvironment(ctx, q, a, p.WorkspaceID, envID)
	if err != nil {
		return err
	}
	gh := e.d.GitHub
	if gh == nil {
		return actions.Invalid("GitHub is not connected on this control server, so Stackstead cannot check that " + short7(tag) + " is on the branch " + env.GitBranch + ". Nothing was deployed.")
	}
	cantTell := func(err error) error {
		if errors.Is(err, github.ErrAccessRemoved) {
			return actions.Invalid("GitHub access to " + g.FullName + " was removed, so Stackstead cannot check the commit. Install the Stackstead app on GitHub again. Nothing was deployed.")
		}
		return actions.Invalid("Stackstead could not ask GitHub about " + short7(tag) + " (" + err.Error() + "). Nothing was deployed; run the workflow again in a moment.")
	}
	tok, err := gh.cloneToken(ctx, g.InstallationID, g.FullName)
	if err != nil {
		return cantTell(err)
	}
	cmp, err := gh.Client.Compare(ctx, tok, g.FullName, env.GitBranch, tag)
	switch {
	case github.IsNotFound(err):
		return actions.Invalid("The commit " + short7(tag) + " is not on the branch " + env.GitBranch + " of " + g.FullName + ", so it was not deployed. Only a commit on the branch the app deploys from can be deployed.")
	case err != nil:
		return cantTell(err)
	case cmp.Status != "identical" && cmp.Status != "behind": // the branch is not ahead of or equal to the commit's history
		return actions.Invalid("The commit " + short7(tag) + " is not on the branch " + env.GitBranch + " of " + g.FullName + ", so it was not deployed. Only a commit on the branch the app deploys from can be deployed.")
	}
	// Older than what runs now.
	seen := map[string]bool{tag: true}
	for _, s := range built {
		if s.LiveImage != s.Image || !fullCommit.MatchString(s.LiveTag) || seen[s.LiveTag] {
			continue
		}
		seen[s.LiveTag] = true
		cmp, err := gh.Client.Compare(ctx, tok, g.FullName, s.LiveTag, tag)
		switch {
		case github.IsNotFound(err):
			continue // the running commit is gone from GitHub (history rewritten): nothing to be older than
		case err != nil:
			return cantTell(err)
		case cmp.Status == "behind":
			return actions.Invalid("The commit " + short7(tag) + " is older than " + short7(s.LiveTag) + ", which " + s.Name + " runs now, so it was not deployed. Run the workflow for the newer commit, or deploy this one from the dashboard.")
		}
	}
	if e.d.ImageExists == nil {
		return nil
	}
	for _, s := range built {
		image := s.Image + ":" + tag
		ok, err := e.d.ImageExists(ctx, p.WorkspaceID, image)
		switch {
		case err != nil:
			return actions.Invalid("Stackstead could not check that the image " + image + " is in the registry (" + err.Error() + "). Nothing was deployed; run the workflow again in a moment.")
		case !ok:
			return actions.Invalid("The image " + image + " is not in the registry, so " + s.Name + " cannot be deployed. Check that the build of " + s.Name + " finished and pushed. Nothing was deployed.")
		}
	}
	return nil
}

func short7(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// OwnsDeployment says whether a deploy token made for target may read
// deployment d: the deployment is of its deploy group or service, or of its
// app (any deployment in the app's production environment, #1800).
func OwnsDeployment(ctx context.Context, q db.Querier, ws, target uuid.UUID, d Deployment) bool {
	if d.GroupID != nil && *d.GroupID == target || d.ServiceID != nil && *d.ServiceID == target {
		return true
	}
	env, err := projects.ProductionEnvironment(ctx, q, ws, target)
	return err == nil && env == d.EnvironmentID
}
