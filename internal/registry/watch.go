// Registry logins for deploys, the pre-deploy image check, and watching: a
// deploy group can follow a fixed tag (latest: deploy when it points at a new
// image) or a version pattern (v2.*: deploy the highest newer version). Every
// check is written to the trigger log with what came of it.
package registry

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// AuthFor returns the workspace's saved login for an image's registry, or
// nil. It never reaches for GitHub: see Logins.
func AuthFor(ctx context.Context, q db.Querier, box *secrets.Box, wsID uuid.UUID, image string) (*proto.RegistryAuth, error) {
	server := ServerOf(image)
	if server == "" {
		return nil, nil
	}
	var id uuid.UUID
	var username string
	var sealed []byte
	err := q.QueryRow(ctx, `select id, meta->>'username', secret_sealed from integrations
		where workspace_id = $1 and kind = 'registry' and meta->>'server' = $2`, wsID, server).Scan(&id, &username, &sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pw, err := box.Open(sealed, "integrations:"+id.String())
	if err != nil {
		return nil, err
	}
	return &proto.RegistryAuth{Server: server, Username: username, Password: string(pw)}, nil
}

// InstallationTokens makes the GitHub App's installation tokens for pulling
// images: tokens that can read packages and do nothing else, because the
// token is sent to the server that pulls (the github package's Access does).
type InstallationTokens interface {
	PullToken(ctx context.Context, installationID int64, repos []string) (string, error)
}

// GHCR is GitHub's container registry.
const GHCR = "ghcr.io"

// Logins finds the login for an image's registry: the workspace's saved one,
// and, for ghcr.io, when none is saved, the GitHub App's installation token
// for the image's owner (#1800, Build on GitHub). The App reads packages with
// its packages: read permission, so the images its workflow pushes can be
// private and no token has to be pasted.
type Logins struct {
	Box *secrets.Box
	// GitHub is nil when GitHub is not connected: only saved logins are used.
	GitHub InstallationTokens
}

// For returns the login to pull image with, or nil for an anonymous pull. A
// GitHub that cannot make a token leaves the pull anonymous: a public image
// still pulls, and a private one fails with the registry's own refusal.
func (l Logins) For(ctx context.Context, q db.Querier, wsID uuid.UUID, image string) (*proto.RegistryAuth, error) {
	auth, err := AuthFor(ctx, q, l.Box, wsID, image)
	if err != nil || auth != nil || l.GitHub == nil || ServerOf(image) != GHCR {
		return auth, err
	}
	ref, err := name.ParseReference(image)
	if err != nil {
		return nil, nil
	}
	owner, _, ok := strings.Cut(ref.Context().RepositoryStr(), "/")
	if !ok || owner == "" {
		return nil, nil
	}
	var installation int64
	err = q.QueryRow(ctx, `select installation_id from github_installations
		where workspace_id = $1 and lower(account_login) = lower($2) and removed_at is null and suspended_at is null
		order by created_at limit 1`, wsID, owner).Scan(&installation)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Only for the repositories of apps that build on GitHub through this
	// installation: the token reads those packages and nothing else.
	rows, err := q.Query(ctx, `select distinct s.source->'git'->>'fullName' from services s
		join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where s.workspace_id = $1 and p.build_where = 'github' and (s.source->'git'->>'installationId')::bigint = $2
		and coalesce(s.source->'git'->>'fullName', '') <> ''`, wsID, installation)
	if err != nil {
		return nil, err
	}
	repos, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(repos) == 0 {
		return nil, nil
	}
	tok, err := l.GitHub.PullToken(ctx, installation, repos)
	if err != nil || tok == "" {
		return nil, nil
	}
	return &proto.RegistryAuth{Server: GHCR, Username: "x-access-token", Password: tok}, nil
}

// ImageCheck is the pre-deploy check that the image exists, can be read
// with the workspace's login, and is built for the server's processor. A
// registry that cannot be reached does not stop the deploy (the pull step
// will say so if it is really down).
func ImageCheck(c Client, box *secrets.Box, github ...InstallationTokens) deploys.Check {
	logins := Logins{Box: box}
	if len(github) > 0 {
		logins.GitHub = github[0]
	}
	return func(ctx context.Context, q db.Querier, p deploys.Plan) []deploys.Problem {
		if p.Built {
			return nil // built on the server from Git: in no registry
		}
		var arch string
		if err := q.QueryRow(ctx, `select coalesce(arch, '') from servers where id = $1`, p.ServerID).Scan(&arch); err != nil || arch == "" {
			return nil
		}
		image := p.Snapshot.Image + ":" + p.Snapshot.Tag
		auth, err := logins.For(ctx, q, p.Service.WorkspaceID, image)
		if err != nil {
			return nil
		}
		err = c.Check(ctx, image, auth, "linux/"+arch)
		var pr *Problem
		if !errors.As(err, &pr) {
			return nil
		}
		out := deploys.Problem{What: pr.Message}
		switch {
		case errors.Is(err, ErrPlatform):
			out.Matters = "It cannot run on this server's processor."
			out.ToDo = "Build the image for both (docker buildx build --platform linux/amd64,linux/arm64), or deploy to a server with the image's processor."
		case errors.Is(err, ErrAuth):
			out.Matters = "The server would not be able to download it either."
			out.ToDo = "Add or fix the login for " + ServerOf(image) + " in Settings, Integrations."
		default:
			out.Matters = "The server cannot download it, so the deploy would stop at its first step."
			out.ToDo = "Check the image name and tag (is the new version pushed yet?). For a private image, add a registry login in Settings, Integrations."
		}
		return []deploys.Problem{out}
	}
}

// Watcher checks watched deploy groups and deploys new images by itself.
type Watcher struct {
	Pool   *pgxpool.Pool
	Box    *secrets.Box
	Client Client
	Deploy func(ctx context.Context, req deploys.Request) (uuid.UUID, error)
	Now    func() time.Time
	Logf   func(string, ...any)
	// CheckTimeout is how long one registry may take to answer a check before
	// the group's check fails (default 30 seconds), and Parallel is how many
	// groups are checked at once (default 4): one registry that accepts
	// connections and never answers then delays only its own group (#94).
	CheckTimeout time.Duration
	Parallel     int

	mu   sync.Mutex
	next map[uuid.UUID]time.Time // when each group is due
	wait map[uuid.UUID]time.Duration
}

// DefaultCheckTimeout and DefaultParallel are the Watcher's defaults.
const (
	DefaultCheckTimeout = 30 * time.Second
	DefaultParallel     = 4
)

func (w *Watcher) checkTimeout() time.Duration {
	if w.CheckTimeout > 0 {
		return w.CheckTimeout
	}
	return DefaultCheckTimeout
}

func (w *Watcher) parallel() int {
	if w.Parallel > 0 {
		return w.Parallel
	}
	return DefaultParallel
}

func (w *Watcher) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// Run checks every watched group when it is due, until ctx ends.
func (w *Watcher) Run(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		rows, err := w.Pool.Query(ctx, `select id, watch_every from deploy_groups where watch_pattern is not null`)
		if err == nil {
			type due struct {
				id    uuid.UUID
				every time.Duration
			}
			var list []due
			for rows.Next() {
				var d due
				if rows.Scan(&d.id, &d.every) == nil {
					list = append(list, d)
				}
			}
			rows.Close()
			// Due groups are checked a few at a time; this pass ends when
			// the last one does, each within its own deadline.
			var wg sync.WaitGroup
			sem := make(chan struct{}, w.parallel())
			for _, d := range list {
				w.mu.Lock()
				if w.next == nil {
					w.next, w.wait = map[uuid.UUID]time.Time{}, map[uuid.UUID]time.Duration{}
				}
				ready := !w.now().Before(w.next[d.id])
				if ready {
					w.next[d.id] = w.now().Add(max(d.every, time.Minute))
				}
				w.mu.Unlock()
				if !ready {
					continue
				}
				sem <- struct{}{}
				wg.Add(1)
				go func() {
					defer func() { <-sem; wg.Done() }()
					w.CheckGroup(ctx, d.id)
				}()
			}
			wg.Wait()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// slowDownReason is the trigger log's line for a rate-limited check. Its clock is UTC and says so:
// the line is read far from the control server, whatever zone that is in (#1806).
func slowDownReason(next time.Time) string {
	return "registry asked us to slow down; next check at " + next.UTC().Format("15:04") + " UTC"
}

// slowDown backs a group off after a rate limit: twice the wait, up to an hour.
func (w *Watcher) slowDown(id uuid.UUID, every time.Duration) time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.next == nil {
		w.next, w.wait = map[uuid.UUID]time.Time{}, map[uuid.UUID]time.Duration{}
	}
	d := min(max(w.wait[id]*2, every*2, 2*time.Minute), time.Hour)
	w.wait[id] = d
	w.next[id] = w.now().Add(d)
	return w.next[id]
}

// CheckGroup checks one watched group now.
func (w *Watcher) CheckGroup(ctx context.Context, groupID uuid.UUID) {
	var ws uuid.UUID
	if w.Pool.QueryRow(ctx, `select workspace_id from deploy_groups where id = $1`, groupID).Scan(&ws) != nil {
		return
	}
	g, err := services.GetGroup(ctx, w.Pool, actions.Actor{Kind: actions.ActorSystem}, ws, groupID)
	if err != nil {
		return
	}
	if g.WatchPattern == "" || g.ImageRepo == "" {
		return
	}
	log := func(outcome, reason string, dep *uuid.UUID) {
		if err := deploys.LogTrigger(ctx, w.Pool, deploys.TriggerEvent{WorkspaceID: g.WorkspaceID, GroupID: &g.ID, Source: "registry", Outcome: outcome, Reason: reason, DeploymentID: dep}); err != nil && w.Logf != nil {
			w.Logf("registry watch: could not write the trigger log: %v", err)
		}
	}
	// A service that builds from Git deploys on push, so new images are not
	// for it; a group deploys as one, so one such service holds the group.
	members, err := services.InGroup(ctx, w.Pool, g.WorkspaceID, g.ID)
	if err != nil {
		log(deploys.OutcomeFailed, "registry check failed: could not read the group's services", nil)
		return
	}
	if git := services.GitActive(members); len(git) > 0 {
		log(deploys.OutcomeIgnored, "ignored: "+git[0]+" builds from Git, so it deploys on push and new images are not deployed", nil)
		return
	}
	// Everything that waits on the registry runs under its own deadline; the
	// trigger log and the deploy keep the caller's context.
	rctx, cancel := context.WithTimeout(ctx, w.checkTimeout())
	defer cancel()
	// Whatever the check finds, it is when the registry was last asked
	// (#947); not if the group's repository changed meanwhile, and the
	// same for what a fixed tag points at.
	defer func() {
		_, _ = w.Pool.Exec(ctx, `update deploy_groups set watch_checked_at = now() where id = $1 and image_repo = $2`, g.ID, g.ImageRepo)
	}()
	auth, err := AuthFor(rctx, w.Pool, w.Box, g.WorkspaceID, g.ImageRepo)
	if err != nil {
		log(deploys.OutcomeFailed, "registry check failed: could not read the registry login", nil)
		return
	}
	fail := func(err error) {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			log(deploys.OutcomeFailed, fmt.Sprintf("registry check failed: %s did not answer within %d seconds", ServerOf(g.ImageRepo), int(w.checkTimeout().Seconds())), nil)
			return
		}
		if errors.Is(err, ErrRateLimited) {
			at := w.slowDown(g.ID, g.WatchEvery)
			log(deploys.OutcomeFailed, slowDownReason(at), nil)
			return
		}
		var p *Problem
		msg := "Stackstead could not read " + ServerOf(g.ImageRepo) + ". The control server's log has the detail."
		if errors.As(err, &p) {
			msg = p.Message
		} else if w.Logf != nil {
			w.Logf("registry watch: %s: %v", g.ImageRepo, err)
		}
		log(deploys.OutcomeFailed, "registry check failed: "+msg, nil)
	}
	deploy := func(tag string) (*uuid.UUID, error) {
		id, err := w.Deploy(ctx, deploys.Request{WorkspaceID: g.WorkspaceID, GroupID: &g.ID, Tag: tag, Trigger: deploys.TriggerRegistry,
			Actor: actions.Actor{Kind: actions.ActorSystem, Label: "Registry watch"}})
		if id == uuid.Nil {
			return nil, err
		}
		return &id, err
	}
	if !strings.ContainsAny(g.WatchPattern, "*?[") {
		// A fixed tag: deploy when it points at a new image.
		digest, err := w.Client.Digest(rctx, g.ImageRepo+":"+g.WatchPattern, auth)
		if err != nil {
			fail(err)
			return
		}
		if g.WatchLast == "" {
			_, _ = w.Pool.Exec(ctx, `update deploy_groups set watch_last = $2 where id = $1 and image_repo = $3`, g.ID, digest, g.ImageRepo)
			log(deploys.OutcomeNothingNew, "now following "+g.WatchPattern+" ("+short(digest)+")", nil)
			return
		}
		if digest == g.WatchLast {
			log(deploys.OutcomeNothingNew, g.WatchPattern+" has not changed", nil)
			return
		}
		dep, err := deploy(g.WatchPattern + "@" + digest)
		if err != nil {
			log(deploys.OutcomeFailed, "could not start a deploy: "+err.Error(), nil)
			return
		}
		_, _ = w.Pool.Exec(ctx, `update deploy_groups set watch_last = $2 where id = $1 and image_repo = $3`, g.ID, digest, g.ImageRepo)
		log(deploys.OutcomeDeployed, fmt.Sprintf("deploying %s, which now points at a new image (%s)", g.WatchPattern, short(digest)), dep)
		return
	}
	tags, err := w.Client.Tags(rctx, g.ImageRepo, auth)
	if err != nil {
		fail(err)
		return
	}
	live := ""
	if svcs, err := services.InGroup(ctx, w.Pool, g.WorkspaceID, g.ID); err == nil && len(svcs) > 0 {
		live, _, _ = strings.Cut(svcs[0].LiveTag, "@")
	}
	pick, ignored := PickNewer(tags, g.WatchPattern, live)
	switch {
	case pick != "":
		dep, err := deploy(pick)
		if err != nil {
			log(deploys.OutcomeFailed, "could not start a deploy of "+pick+": "+err.Error(), nil)
			return
		}
		log(deploys.OutcomeDeployed, "deploying "+pick+", the newest version matching "+g.WatchPattern, dep)
	case ignored != "":
		log(deploys.OutcomeIgnored, "ignored: tag "+ignored+" does not match "+g.WatchPattern, nil)
	default:
		log(deploys.OutcomeNothingNew, "no version newer than "+live+" matches "+g.WatchPattern, nil)
	}
}

func short(digest string) string {
	_, h, _ := strings.Cut(digest, ":")
	if len(h) > 12 {
		h = h[:12]
	}
	return h
}
