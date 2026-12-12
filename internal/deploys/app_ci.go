// One deploy for a whole app built on GitHub (#1800): the workflow calls
// Stackstead once with the commit, and every part built from the repository
// is deployed with its own image, ghcr.io/<owner>/<app>/<part>:<commit>@<digest>.
// Parts that run a ready-made image (PostgreSQL, Redis) are left alone, except
// on the app's first deploy, when the ones never deployed start first (#1841).
// A new built part added to a live app takes its new databases along on its
// first deploy (#1878); if one fails to start, only that part's own group waits.
// The deploys are one batch, run one after another like any deploy of an app
// (#901), and each deploy group is one deployment, so its release step runs
// once. The call comes from the app's workflow, which signs in with GitHub's
// token for its run; a deploy token cannot target an app. The design's
// alternative of one deploy group for all built parts was not taken
// (decision 0022).
package deploys

import (
	"context"
	"errors"
	"regexp"
	"slices"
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

// OnGitHub says whether any of svcs is a part of an app's production
// environment while the app builds on GitHub, and the app's name. Such a part
// is deployed by the app's workflow only (#1800).
func OnGitHub(ctx context.Context, q db.Querier, ws uuid.UUID, svcs []services.Service) (app string, on bool, err error) {
	for _, s := range svcs {
		err = q.QueryRow(ctx, `select p.name from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
			where s.workspace_id = $1 and s.id = $2 and p.build_where = 'github' and `+projects.ProductionEnvSQL+` = e.id`, ws, s.ID).Scan(&app)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		return app, err == nil, err
	}
	return "", false, nil
}

// NotOnGitHubError says an app is not set to build on GitHub: a deploy call
// for the whole app is refused, as a push already deploys it.
type NotOnGitHubError struct{ App string }

func (e *NotOnGitHubError) Error() string {
	return e.App + " builds on its server, so it deploys on a push. Change where it builds to GitHub (Settings, Code & build), or remove the Stackstead deploy step from your workflow."
}

// requestApp is deploy.request for an app: one deployment for each deploy
// group and each part on its own, the commit as the tag of every built part.
func (e *Engine) requestApp(ctx context.Context, tx pgx.Tx, c actions.Call, project uuid.UUID, tag, source, run string, digests map[string]string) (actions.Result, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return actions.Result{}, actions.Invalid("Give the image tag to deploy: the commit the workflow built, for example ${{ github.sha }}.")
	}
	p, built, err := AppBuiltParts(ctx, tx, c.Actor, c.WorkspaceID, project)
	if err != nil {
		return actions.Result{}, err
	}
	// Nothing is created until the commit and its images have been checked.
	if err := e.checkAppBuild(ctx, tx, c.Actor, p, built, tag, digests); err != nil {
		return actions.Result{}, err
	}
	// Each part runs the exact image the run built: its tag is pinned to the
	// digest the workflow reported.
	tags := make(map[uuid.UUID]string, len(built))
	for _, s := range built {
		tags[s.ID] = tag + "@" + digests[s.Name]
	}
	// An app's first deploy from GitHub (none of its built parts was ever
	// deployed) also starts the ready-made parts nothing has started yet
	// (#1841), as a dashboard first deploy of the app does: they come first
	// in the batch, so a database is up before the release step needs it.
	// On every later run, ready-made parts are left alone, except the new
	// databases of built parts that never ran, which their first deploy takes
	// along (#1878).
	var neverRan []services.Service
	for _, b := range built {
		if b.LiveSettings == nil {
			neverRan = append(neverRan, b)
		}
	}
	fresh, err := neverDeployedReadyMade(ctx, tx, c.WorkspaceID, project, built)
	if err != nil {
		return actions.Result{}, err
	}
	for _, s := range fresh {
		tags[s.ID] = s.Tag // a ready-made part runs the image and tag it is set to
	}
	batch := uuid.Must(uuid.NewV7())
	var reqs []Request
	// answer is the first deployment that holds a built part: the one the
	// workflow is told about, never a database's.
	answer := -1
	for _, u := range unitsOf(append(slices.Clone(fresh), built...)) {
		req := Request{WorkspaceID: c.WorkspaceID, GroupID: u.group, ServiceID: u.service, Trigger: TriggerCI, Source: source,
			Actor: c.Actor, tags: tags, ownImage: true, batch: &batch}
		// Only a deployment of a built part is built on GitHub, with the run.
		if slices.ContainsFunc(built, func(b services.Service) bool {
			return u.service != nil && b.ID == *u.service || u.group != nil && b.GroupID != nil && *b.GroupID == *u.group
		}) {
			req.CIRun, req.BuiltOn = run, BuiltOnGitHub
			// Only a unit with a part that never ran waits for the new
			// database; a unit of live parts deploys as before (#1878).
			req.noTakenAlong = !slices.ContainsFunc(neverRan, func(b services.Service) bool {
				return u.service != nil && b.ID == *u.service || u.group != nil && b.GroupID != nil && *b.GroupID == *u.group
			})
			if answer < 0 {
				answer = len(reqs)
			}
		}
		reqs = append(reqs, req)
	}
	ids, err := e.createAll(ctx, tx, reqs)
	if err != nil {
		return actions.Result{}, err
	}
	var names []string
	for _, s := range built {
		names = append(names, s.Name)
	}
	alongside := ""
	if len(fresh) > 0 {
		var ready []string
		for _, s := range fresh {
			ready = append(ready, s.Name)
		}
		alongside = " It also starts " + strings.Join(ready, ", ") + " first, which never ran before."
	}
	short := tag
	if len(short) > 7 {
		short = short[:7]
	}
	return actions.Result{
		Output:      map[string]any{"deploymentId": ids[answer], "deploymentIds": ids, "deployId": batch},
		Activity:    activityEntry("Deploy of "+p.Name+" ("+strings.Join(names, ", ")+") to "+short+", built on GitHub, requested from CI."+alongside, "deployment", ids[answer]),
		AfterCommit: func() { e.startInOrder(ids) },
	}, nil
}

// neverDeployedReadyMade is what an app's first deploy from GitHub starts
// before the built parts, as the dashboard's whole-app first deploy does
// (deploy.start_app): the never-deployed ready-made parts that are not
// databases, and the new databases a part is linked to (databases first, so
// they are up before the release step). A database no part is linked to is
// left alone (#1846). When some built parts already run, only the new
// databases of the ones that never ran are returned. It is empty when every
// built part has run, and leaves out a part that builds on the server (a Git
// part, whose repository may not be set yet), which the workflow cannot
// deploy.
func neverDeployedReadyMade(ctx context.Context, q db.Querier, ws, project uuid.UUID, built []services.Service) ([]services.Service, error) {
	env, err := projects.ProductionEnvironment(ctx, q, ws, project)
	if err != nil {
		return nil, err
	}
	all, err := services.InEnvironment(ctx, q, ws, env)
	if err != nil {
		return nil, err
	}
	// A new built part added to a live app: its own first deploy still takes
	// its new linked databases along (#1878), as its retry does, but the
	// ready-made parts are left alone, since the app has run before.
	var neverRan []services.Service
	for _, b := range built {
		if b.LiveSettings == nil {
			neverRan = append(neverRan, b)
		}
	}
	if len(neverRan) == 0 {
		return nil, nil
	}
	if len(neverRan) < len(built) {
		return newLinkedDatabases(ctx, q, ws, neverRan)
	}
	var parts []services.Service
	for _, s := range all {
		if s.Kind != services.KindDatabase && s.LiveSettings == nil && s.Source.Active != services.SourceGit && !slices.ContainsFunc(built, func(b services.Service) bool { return b.ID == s.ID }) {
			parts = append(parts, s)
		}
	}
	// The new databases the app's parts are linked to, as a dashboard deploy
	// of the whole app takes them along.
	linked, err := newLinkedDatabases(ctx, q, ws, append(slices.Clone(built), parts...))
	if err != nil {
		return nil, err
	}
	return append(linked, parts...), nil
}

var (
	fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)
	imageHash  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// checkAppBuild is what an app built on GitHub checks before a deploy call
// makes any deployment. The commit must be on the app's deploy branch: the
// branch's head is read, and the commit must be that head or behind it. It
// must not be older than the one running (a slow older run would otherwise
// replace a newer one). Each built part needs the digest of the image the run
// built, and the registry must hold that exact image under the commit's tag.
// A refusal changes nothing.
func (e *Engine) checkAppBuild(ctx context.Context, q db.Querier, a actions.Actor, p projects.Project, built []services.Service, tag string, digests map[string]string) error {
	if !fullCommit.MatchString(tag) {
		return actions.Invalid("The tag of an app built on GitHub is the commit's full id, 40 letters and digits (${{ github.sha }} in the workflow), not " + tag + ". Nothing was deployed.")
	}
	for _, s := range built {
		d, ok := digests[s.Name]
		if !ok {
			return actions.Invalid("The call has no digest for " + s.Name + ", so Stackstead cannot tell which image the run built. Nothing was deployed.")
		}
		if !imageHash.MatchString(d) {
			return actions.Invalid("The digest given for " + s.Name + " is not a sha256 digest. Nothing was deployed.")
		}
	}
	for name := range digests {
		if !slices.ContainsFunc(built, func(s services.Service) bool { return s.Name == name }) {
			return actions.Invalid("The call gives a digest for " + name + ", which is not a part of " + p.Name + " built on GitHub. Nothing was deployed.")
		}
	}
	// Every built part must come from the repository the workflow was set up
	// for: the one whose sign-in is accepted for this app.
	for _, s := range built {
		if p.BuildRepoID == nil || s.Source.Git.RepoID != *p.BuildRepoID {
			return actions.Invalid(s.Name + " is not built from the repository " + p.Name + " was set up to build on GitHub from, so nothing was deployed. Set Build on GitHub up again from the dashboard.")
		}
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
	offBranch := actions.Invalid("The commit " + short7(tag) + " is not on the branch " + env.GitBranch + " of " + g.FullName + ", so it was not deployed. Only a commit on the branch the app deploys from can be deployed.")
	// The branch is asked for by name once, as the branch (not a tag of the
	// same name); its head is what the commit is compared with.
	head, err := gh.Client.BranchHead(ctx, tok, g.FullName, env.GitBranch)
	switch {
	case github.IsNotFound(err):
		return actions.Invalid("The branch " + env.GitBranch + " is not in " + g.FullName + ". Choose the branch this app deploys from in its settings. Nothing was deployed.")
	case err != nil:
		return cantTell(err)
	}
	cmp, err := gh.Client.Compare(ctx, tok, g.FullName, head, tag)
	switch {
	case github.IsNotFound(err):
		return offBranch
	case err != nil:
		return cantTell(err)
	case cmp.Status != "identical" && cmp.Status != "behind":
		return offBranch
	}
	// Older than what runs now.
	seen := map[string]bool{tag: true}
	for _, s := range built {
		live, _, _ := strings.Cut(s.LiveTag, "@")
		if s.LiveImage != s.Image || !fullCommit.MatchString(live) || seen[live] {
			continue
		}
		seen[live] = true
		cmp, err := gh.Client.Compare(ctx, tok, g.FullName, live, tag)
		switch {
		case github.IsNotFound(err):
			continue // the running commit is gone from GitHub (history rewritten): nothing to be older than
		case err != nil:
			return cantTell(err)
		case cmp.Status == "behind":
			return actions.Invalid("The commit " + short7(tag) + " is older than " + short7(live) + ", which " + s.Name + " runs now, so it was not deployed. Run the workflow for the newer commit, or deploy this one from the dashboard.")
		}
	}
	if e.d.ImageDigest == nil {
		return nil
	}
	for _, s := range built {
		image := s.Image + ":" + tag
		have, found, err := e.d.ImageDigest(ctx, p.WorkspaceID, image)
		switch {
		case err != nil:
			return actions.Invalid("Stackstead could not check that the image " + image + " is in the registry (" + err.Error() + "). Nothing was deployed; run the workflow again in a moment.")
		case !found:
			return actions.Invalid("The image " + image + " is not in the registry, so " + s.Name + " cannot be deployed. Check that the build of " + s.Name + " finished and pushed. Nothing was deployed.")
		case have != digests[s.Name]:
			return actions.Invalid("The registry's " + image + " is not the image this run built (it is " + have + ", the run built " + digests[s.Name] + "), so " + s.Name + " was not deployed. Something else pushed the same tag. Nothing was deployed.")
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
// deployment d: the deployment is of its deploy group or service.
func OwnsDeployment(target uuid.UUID, d Deployment) bool {
	return d.GroupID != nil && *d.GroupID == target || d.ServiceID != nil && *d.ServiceID == target
}
