// A pull request's preview deploys (#1306 step 4c-2b, decision 0019 "The
// copy" and "Builds"): only through the previews engine, only the commit
// its preview row is at (previews.build_sha), built in the server's walled
// preview builder, never pushed to a registry, and run only behind the
// server's walls for previews. An outside pull request's preview gets none
// of the app's variables or secrets: only Stackstead's own values.
package deploys

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ErrPreviewServer is why a preview can't deploy on its server: the
// helper there can't close previews off, or can't build them apart.
var ErrPreviewServer = errors.New("the server can't run previews")

// DeployPreview deploys env, a pull request's preview copy, at sha: every
// part of it, each that builds from Git at exactly that commit. sha must be
// the commit its preview row is at (the database refuses any other). An
// older deploy of the preview that has not finished is stopped: a preview
// shows its newest commit. A deploy of sha already queued or running is
// returned as it is.
func (e *Engine) DeployPreview(ctx context.Context, ws, env uuid.UUID, sha string) (uuid.UUID, error) {
	if !fullSHA.MatchString(sha) {
		return uuid.Nil, actions.Invalid("A preview deploys a commit given by its full hash.")
	}
	var (
		number int
		server uuid.UUID
	)
	err := e.d.Pool.QueryRow(ctx, `select e.pull_request, e.server_id from environments e where e.id = $1 and e.workspace_id = $2 and e.pull_request is not null`,
		env, ws).Scan(&number, &server)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, actions.Invalid("This copy is not a pull request's preview.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	// Only behind walls, and built only apart from the apps: a server
	// whose helper can't do both runs no preview (owner's review of #1409).
	if e.d.PreviewWalls == nil || !e.d.PreviewWalls(server) || e.d.PreviewBuilder == nil || !e.d.PreviewBuilder(server) {
		return uuid.Nil, ErrPreviewServer
	}
	svcs, err := services.InEnvironment(ctx, e.d.Pool, ws, env)
	if err != nil {
		return uuid.Nil, err
	}
	if len(svcs) == 0 {
		return uuid.Nil, actions.Invalid("The preview has no parts to deploy.")
	}
	ids := make([]uuid.UUID, 0, len(svcs))
	images := map[uuid.UUID]BuiltImage{}
	for _, s := range svcs {
		ids = append(ids, s.ID)
		if s.Source.Active == services.SourceGit {
			g := s.Source.Git
			images[s.ID] = BuiltImage{Commit: sha, Repo: g.FullName, RepoID: g.RepoID, InstallationID: g.InstallationID}
		}
	}
	var existing uuid.UUID
	err = e.d.Pool.QueryRow(ctx, `select id from deployments where workspace_id = $1 and environment_id = $2 and trigger = 'preview'
		and commit_sha = $3 and status in ('queued', 'running', 'waiting') order by created_at limit 1`, ws, env, sha).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}
	if err := e.stopOlderPreviews(ctx, ws, env, sha); err != nil {
		return uuid.Nil, err
	}
	req := Request{WorkspaceID: ws, Trigger: TriggerPreview, Commit: sha, IncludeStaged: true,
		Actor:  actions.Actor{Kind: actions.ActorSystem, Label: "Pull request #" + strconv.Itoa(number)},
		images: images}
	req.GroupID, req.ServiceID, req.ServiceIDs = deployTargets(ctx, e.d.Pool, ws, ids)
	id, err := e.Create(ctx, e.d.Pool, req)
	if err != nil {
		return uuid.Nil, err
	}
	e.Start(id)
	return id, nil
}

// stopOlderPreviews stops env's preview deploys of other commits: a queued
// one is cancelled, a running one stops where it is.
func (e *Engine) stopOlderPreviews(ctx context.Context, ws, env uuid.UUID, sha string) error {
	reason := "Replaced by a newer commit (" + short(sha) + ")."
	rows, err := e.d.Pool.Query(ctx, `select id, status from deployments where workspace_id = $1 and environment_id = $2 and trigger = 'preview'
		and commit_sha <> $3 and status in ('queued', 'running', 'waiting')`, ws, env, sha)
	if err != nil {
		return err
	}
	type older struct {
		id     uuid.UUID
		status Status
	}
	olders, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (older, error) {
		var o older
		return o, r.Scan(&o.id, &o.status)
	})
	if err != nil {
		return err
	}
	for _, o := range olders {
		if o.status == StatusQueued {
			if _, err := e.d.Pool.Exec(ctx, `update deployments set status = 'cancelled', reason = $2, finished_at = now() where id = $1 and status = 'queued'`, o.id, reason); err != nil {
				return err
			}
		}
		e.stopRun(o.id, reason)
	}
	return nil
}

// previewOutside says whether env is a preview whose deploy gets none of
// the app's variables: an outside pull request's, one whose pull request
// turned outside since its copy was made, or one with no preview row. An
// environment that is not found is treated as outside: fail closed.
func previewOutside(ctx context.Context, q db.Querier, env uuid.UUID) (bool, error) {
	var outside bool
	err := q.QueryRow(ctx, `select e.pull_request is not null and coalesce((select p.copy_outside or p.outside from previews p where p.environment_id = e.id), true)
		from environments e where e.id = $1`, env).Scan(&outside)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	return outside, err
}

// stackOwnOnly keeps of res only Stackstead's own values (the preview's
// databases' addresses and passwords, its own address; never the
// workspace's mail login): an outside pull
// request's preview gets no variable, secret or file of the app's, whatever
// its copy holds (owner's review of #1409, 2).
func stackOwnOnly(res variables.Resolved) variables.Resolved {
	// The workspace's mail login is Stackstead's value but not the
	// preview's: an outside pull request never gets it. Nor does it get the
	// dashboard's address, which an owner may not publish.
	not := append(notify.FilledMailNames(), variables.PanelURL)
	own := func(n string) bool { return res.Sources[n] == variables.FromAutomatic && !slices.Contains(not, n) }
	out := res
	out.Env, out.Sources, out.Secret = map[string]string{}, map[string]variables.Source{}, map[string]bool{}
	for n, v := range res.Env {
		if own(n) {
			out.Env[n] = v
			out.Sources[n] = res.Sources[n]
			if res.Secret[n] {
				out.Secret[n] = true
			}
		}
	}
	out.Files = nil
	keep := func(names []string) []string {
		return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !own(n) })
	}
	out.Unfilled, out.NoAddress, out.NoAppAddress = keep(res.Unfilled), keep(res.NoAddress), keep(res.NoAppAddress)
	out.LimitedAway, out.SoftUnfilled = keep(res.LimitedAway), keep(res.SoftUnfilled)
	return out
}
