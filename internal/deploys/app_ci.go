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
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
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
