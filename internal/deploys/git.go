// Deploying on push (design 7): which services a push to GitHub affects,
// one deployment per environment with deploy groups kept whole, a commit
// never queued twice, and a newer push replacing an older one. The engine
// is the webhook's github.Handler.
package deploys

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// GitHub is what the engine needs to build from GitHub and report back.
type GitHub struct {
	Client *github.Client
	Tokens github.TokenSource
	// Slug gives the connected app's slug: its own checks never count when
	// waiting for a commit's checks.
	Slug func(ctx context.Context) string
	// DetailsURL is a deployment's page in the dashboard, linked from GitHub.
	DetailsURL func(wsID, depID uuid.UUID) string
	// Wait shapes the wait for checks (Grace, Max, Poll, Clock); zero values
	// take github's defaults.
	Wait github.WaitOptions
}

// readTokens is a token source that can narrow a token to reading one
// repository (the github package's Access does).
type readTokens interface {
	ReadToken(ctx context.Context, installationID int64, repo string) (string, error)
}

// cloneToken is the token a builder, or a read of a repository's history,
// uses: one that can read repo's code and nothing else, because it leaves
// this server. A source that cannot narrow gives its own token.
func (g *GitHub) cloneToken(ctx context.Context, installationID int64, repo string) (string, error) {
	if rt, ok := g.Tokens.(readTokens); ok {
		return rt.ReadToken(ctx, installationID, repo)
	}
	return g.Tokens.Token(ctx, installationID)
}

// triggerGitHub is how pushes appear in a trigger log.
const triggerGitHub = "GitHub"

// maxCompareFiles is the most files GitHub lists in a comparison; a
// comparison that long may have left some out.
const maxCompareFiles = 300

var _ github.Handler = (*Engine)(nil)

// short is a commit's first 7 characters, as people see it.
func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// accessRemoved is the reason a step gives when GitHub no longer lets the
// app read the repository.
func accessRemoved(repo string) string { return "GitHub access to " + repo + " was removed." }

// candidate is a service a push could deploy, and why it does not when it
// does not.
type candidate struct {
	svc    services.Service
	deploy bool
	why    string
}

// Affected lists the services a push deploys: services that build from the
// pushed repository, in environments that follow the pushed branch, whose
// watch paths match a file changed since the service last went live. A
// force push, a missing base or a comparison GitHub cut short counts as
// everything changed; a deleted branch or a tag affects nothing. reason
// says why nothing (or not everything) was deployed.
func (e *Engine) Affected(ctx context.Context, q db.Querier, p github.Push) ([]services.Service, string, error) {
	_, cands, reason, err := e.candidates(ctx, q, p)
	if err != nil {
		return nil, "", err
	}
	var out []services.Service
	for _, c := range cands {
		if c.deploy {
			out = append(out, c.svc)
		}
	}
	return out, reason, nil
}

// candidates is every service that builds from the pushed repository (and,
// for a branch, follows that branch), each saying whether this push deploys it.
func (e *Engine) candidates(ctx context.Context, q db.Querier, p github.Push) (uuid.UUID, []candidate, string, error) {
	branch, isBranch := strings.CutPrefix(p.Ref, "refs/heads/")
	tag, isTag := strings.CutPrefix(p.Ref, "refs/tags/")
	// An app that builds on GitHub (#1800) builds nothing here: its workflow
	// builds and then calls Stackstead to deploy. Only its production
	// environment moved; its other copies still build on their server.
	rows, err := q.Query(ctx, `select s.id, s.workspace_id, s.environment_id, e.git_branch,
			exists (select 1 from projects p where p.id = e.project_id and p.build_where = 'github'
				and `+projects.ProductionEnvSQL+` is not distinct from e.id), s.name, coalesce(e.deploy_tags, '')
		from services s join environments e on e.id = s.environment_id
		where s.source->>'active' = 'git' and s.source_access_lost_at is null
		and e.pull_request is null -- a preview deploys its pull request's commit, never a push (#1306)
		and (s.source->'git'->>'installationId')::bigint = $1 and (s.source->'git'->>'repoId')::bigint = $2
		order by s.created_at`, p.InstallationID, p.RepoID)
	if err != nil {
		return uuid.Nil, nil, "", err
	}
	type found struct{ id, ws, env uuid.UUID }
	var list []found
	var onGitHub []string // parts left to their app's GitHub workflow
	// Parts a push to their branch leaves alone, as a tag deploys them, and
	// the environments this tag deploys, with the branch each follows.
	var untagged []found
	var waits string
	tagged := map[uuid.UUID]string{}
	for rows.Next() {
		var f found
		var follows, name, tags string
		var github bool
		if err := rows.Scan(&f.id, &f.ws, &f.env, &follows, &github, &name, &tags); err != nil {
			rows.Close()
			return uuid.Nil, nil, "", err
		}
		if isBranch && follows != branch {
			continue
		}
		// Deployed by tags that match (#1843), or by every push.
		taken := isTag && !p.Deleted && matchesTag(tags, tag)
		if isBranch && tags != "" && !p.Deleted {
			waits = tags
			untagged = append(untagged, f)
			continue
		}
		if taken {
			tagged[f.env] = follows
		}
		if github && !isBranch && !taken {
			continue // its workflow does not run for this tag either
		}
		if github {
			onGitHub = append(onGitHub, name)
			continue
		}
		list = append(list, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return uuid.Nil, nil, "", err
	}
	var ws uuid.UUID
	var cands []candidate
	byEnv := map[uuid.UUID][]services.Service{}
	for _, f := range list {
		ws = f.ws
		if _, ok := byEnv[f.env]; !ok {
			svcs, err := services.InEnvironment(ctx, q, f.ws, f.env)
			if err != nil {
				return uuid.Nil, nil, "", err
			}
			byEnv[f.env] = svcs
		}
		if i := slices.IndexFunc(byEnv[f.env], func(s services.Service) bool { return s.ID == f.id }); i >= 0 {
			cands = append(cands, candidate{svc: byEnv[f.env][i]})
		}
	}

	if len(untagged) > 0 {
		reason := "this copy deploys when a version is tagged (" + waits + "), not on a push, so nothing was deployed"
		if len(cands) == 0 {
			more, err := e.candidatesOf(ctx, q, untagged[0].ws, idsOf(untagged, func(f found) uuid.UUID { return f.id }))
			return untagged[0].ws, ignoreAll(more, reason), reason, err
		}
	}
	if isTag && !p.Deleted && len(tagged) > 0 {
		return e.taggedCandidates(ctx, q, p, tag, ws, cands, tagged)
	}

	switch {
	case p.Deleted:
		reason := "the branch " + branch + " was deleted, so nothing was deployed"
		if !isBranch {
			reason = p.Ref + " was deleted, so nothing was deployed"
		}
		return ws, ignoreAll(cands, reason), reason, nil
	case !isBranch:
		name := strings.TrimPrefix(p.Ref, "refs/tags/")
		reason := "a push of the tag " + name + " is not a branch, so nothing was deployed"
		if !strings.HasPrefix(p.Ref, "refs/tags/") {
			reason = p.Ref + " is not a branch, so nothing was deployed"
		}
		return ws, ignoreAll(cands, reason), reason, nil
	case len(cands) == 0 && len(onGitHub) > 0:
		return ws, nil, githubReason(onGitHub), nil
	case len(cands) == 0:
		return ws, nil, "no service builds from " + branch + " of " + p.FullName, nil
	}

	changes := map[string]changed{} // by the commit compared from
	var left []string
	for i := range cands {
		c := &cands[i]
		watch := c.svc.Source.Git.WatchPaths
		if len(watch) == 0 {
			c.deploy = true
			continue
		}
		base, err := lastBuilt(ctx, q, c.svc)
		if err != nil {
			return uuid.Nil, nil, "", err
		}
		ch, ok := changes[base]
		if !ok {
			ch, err = e.changedSince(ctx, q, p, base)
			if err != nil {
				return uuid.Nil, nil, "", err
			}
			changes[base] = ch
		}
		switch {
		case ch.gone:
			c.why = accessRemoved(p.FullName)
		case ch.all || watchedAny(watch, ch.files):
			c.deploy = true
		default:
			c.why = "none of its watch paths (" + strings.Join(watch, ", ") + ") changed in " + short(p.After)
			left = append(left, c.svc.Name+": "+c.why)
		}
	}
	reason := ""
	if len(left) > 0 {
		reason = "not deployed: " + strings.Join(left, "; ")
	}
	if len(onGitHub) > 0 {
		reason = strings.TrimSpace(reason + " " + githubReason(onGitHub))
	}
	return ws, cands, reason, nil
}

// githubReason says that parts were left to their app's GitHub workflow
// (#1800): nothing is built here for them, and their deploy comes in when
// the workflow's call does.
func githubReason(names []string) string {
	slices.Sort(names)
	return strings.Join(names, ", ") + " builds on GitHub, so nothing was built here: the app's workflow deploys it once its images are pushed"
}

func ignoreAll(cands []candidate, why string) []candidate {
	for i := range cands {
		cands[i].why = why
	}
	return cands
}

// changed is what a push changed since a commit: the files, or all when
// they cannot be known, or gone when GitHub no longer lets the app read.
type changed struct {
	files []string
	all   bool
	gone  bool
}

// stalePush reports whether p's commit is behind the branch's newest
// commit on GitHub now (an older commit, or one a force push replaced), and
// that commit. When GitHub can't be asked, the push is taken as it is.
func (e *Engine) stalePush(ctx context.Context, p github.Push) (string, bool) {
	gh := e.d.GitHub
	if gh == nil || p.Deleted || !strings.HasPrefix(p.Ref, "refs/heads/") {
		return "", false
	}
	tok, err := gh.Tokens.Token(ctx, p.InstallationID)
	if err != nil {
		return "", false
	}
	head, err := gh.Client.BranchHead(ctx, tok, p.FullName, strings.TrimPrefix(p.Ref, "refs/heads/"))
	if err != nil || head == "" || head == p.After {
		return "", false
	}
	cmp, err := gh.Client.Compare(ctx, tok, p.FullName, head, p.After)
	if err != nil {
		return "", false
	}
	return head, cmp.Status == "behind" || cmp.Status == "diverged"
}

// lastBuilt is the commit a service last went live with from Git, or "".
// A deploy that failed does not count, so its changes count again.
func lastBuilt(ctx context.Context, q db.Querier, s services.Service) (string, error) {
	var sha *string
	err := q.QueryRow(ctx, `select image_digests->$1::text->>'commit' from deployments
		where workspace_id = $2 and $3 = any(service_ids) and status = 'succeeded' and image_digests ? $1::text
		order by created_at desc limit 1`, s.ID.String(), s.WorkspaceID, s.ID).Scan(&sha)
	if errors.Is(err, pgx.ErrNoRows) || sha == nil {
		return "", nil
	}
	return *sha, err
}

// changedSince asks GitHub what changed between base and the push.
func (e *Engine) changedSince(ctx context.Context, q db.Querier, p github.Push, base string) (changed, error) {
	gh := e.d.GitHub
	if p.Forced || base == "" || gh == nil {
		return changed{all: true}, nil
	}
	tok, err := gh.Tokens.Token(ctx, p.InstallationID)
	if errors.Is(err, github.ErrAccessRemoved) {
		if err := services.SourceAccessLost(ctx, q, p.InstallationID, p.RepoID); err != nil {
			return changed{}, err
		}
		return changed{gone: true}, nil
	}
	if err != nil {
		return changed{}, err
	}
	cmp, err := gh.Client.Compare(ctx, tok, p.FullName, base, p.After)
	switch {
	case github.IsNotFound(err):
		return changed{all: true}, nil // the last deployed commit is gone (history rewritten)
	case err != nil:
		// Deploying a service whose files did not change is safer than
		// missing one whose files did.
		e.d.Logf("github: comparing %s...%s on %s: %v; deploying every service on the branch", short(base), short(p.After), p.FullName, err)
		return changed{all: true}, nil
	case cmp.Status == "diverged" || cmp.Status == "behind" || len(cmp.Files) >= maxCompareFiles:
		return changed{all: true}, nil
	}
	var files []string
	for _, f := range cmp.Files {
		files = append(files, f.Filename)
		if f.PreviousFilename != "" {
			files = append(files, f.PreviousFilename)
		}
	}
	return changed{files: files}, nil
}

// watchedAny reports whether a watch list takes any of files. Patterns are
// read in order and the last one that matches a file decides: a pattern
// starting with ! leaves the file out. A list of only ! patterns takes
// every other file.
func watchedAny(patterns, files []string) bool {
	for _, f := range files {
		if watched(patterns, f) {
			return true
		}
	}
	return false
}

func watched(patterns []string, file string) bool {
	take := !slices.ContainsFunc(patterns, func(p string) bool { return !strings.HasPrefix(p, "!") })
	for _, p := range patterns {
		pat, leaveOut := strings.CutPrefix(p, "!")
		if pathMatch(pat, file) {
			take = !leaveOut
		}
	}
	return take
}

// pathMatch matches a path in the repository against a pattern: ** stands
// for any number of folders, other parts as path.Match. A pattern naming
// a folder (api, or api/) takes everything in it.
func pathMatch(pattern, file string) bool {
	pattern = strings.Trim(strings.TrimPrefix(strings.TrimSpace(pattern), "./"), "/")
	if pattern == "" {
		return false
	}
	ps, fs := strings.Split(pattern, "/"), strings.Split(strings.Trim(file, "/"), "/")
	return matchParts(ps, fs) || matchParts(append(ps, "**"), fs)
}

func matchParts(ps, fs []string) bool {
	if len(ps) == 0 {
		return len(fs) == 0
	}
	if ps[0] == "**" {
		for i := 0; i <= len(fs); i++ {
			if matchParts(ps[1:], fs[i:]) {
				return true
			}
		}
		return false
	}
	if len(fs) == 0 {
		return false
	}
	ok, err := path.Match(ps[0], fs[0])
	return err == nil && ok && matchParts(ps[1:], fs[1:])
}

// logPushes writes to each service's trigger log (or its group's, once)
// what the push did not deploy and why.
func logPushes(ctx context.Context, q db.Querier, cands []candidate, outcome string) {
	seen := map[uuid.UUID]bool{}
	for _, c := range cands {
		if c.deploy || c.why == "" {
			continue
		}
		ev := TriggerEvent{WorkspaceID: c.svc.WorkspaceID, Source: triggerGitHub, Outcome: outcome, Reason: c.why}
		if g := c.svc.GroupID; g != nil {
			if seen[*g] {
				continue
			}
			seen[*g] = true
			ev.GroupID = g
		} else {
			id := c.svc.ID
			ev.ServiceID = &id
		}
		_ = LogTrigger(ctx, q, ev)
	}
}

// OnPush queues what a push deploys: one deployment per environment, with
// each affected service's whole deploy group. A delivery that already
// queued deployments returns them again, and a commit already queued or
// deploying is not queued twice. A newer push replaces deployments of the
// branch still queued and ends the wait for checks of running ones.
func (e *Engine) OnPush(ctx context.Context, delivery string, p github.Push) ([]uuid.UUID, string, error) {
	e.pushMu.Lock()
	defer e.pushMu.Unlock()
	if delivery != "" {
		var ids []uuid.UUID
		rows, err := e.d.Pool.Query(ctx, `select id from deployments where delivery = $1 order by created_at`, delivery)
		if err != nil {
			return nil, "", err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return nil, "", err
		}
		if len(ids) > 0 {
			return ids, "already queued: this delivery was handled before", nil
		}
	}
	// GitHub does not promise order, and a failed delivery can be sent again
	// days later: a push older than the branch's newest commit deploys
	// nothing, never old code over new (#588).
	if head, stale := e.stalePush(ctx, p); stale {
		return nil, "older than the newest commit on " + strings.TrimPrefix(p.Ref, "refs/heads/") + " (" + short(head) + "), so nothing was deployed", nil
	}
	ws, cands, reason, err := e.candidates(ctx, e.d.Pool, p)
	if err != nil {
		return nil, "", err
	}
	outcome := OutcomeNothingNew
	if p.Deleted || !strings.HasPrefix(p.Ref, "refs/heads/") {
		outcome = OutcomeIgnored
	}
	logPushes(ctx, e.d.Pool, cands, outcome)

	byEnv := map[uuid.UUID][]services.Service{}
	var envs []uuid.UUID
	for _, c := range cands {
		if !c.deploy {
			continue
		}
		if _, ok := byEnv[c.svc.EnvironmentID]; !ok {
			envs = append(envs, c.svc.EnvironmentID)
		}
		byEnv[c.svc.EnvironmentID] = append(byEnv[c.svc.EnvironmentID], c.svc)
	}
	if len(envs) == 0 {
		if reason == "" {
			reason = "nothing to deploy"
		}
		return nil, reason, nil
	}
	var ids []uuid.UUID
	queued := 0
	// An environment that may not take the deploy (#1448) is said in the
	// push's outcome and left as it is, older pushes of it too; the others
	// still deploy.
	var refused []string
	for _, env := range envs {
		if err := e.controlApps(ctx, e.d.Pool, env); err != nil {
			var inv *actions.InvalidError
			if !errors.As(err, &inv) {
				return ids, "", err
			}
			refused = append(refused, inv.Message)
			continue
		}
		// A stopped app stays stopped, whatever is pushed (#2192).
		if stopped, err := e.allStopped(ctx, ws, byEnv[env]); err != nil {
			return ids, "", err
		} else if stopped != "" {
			refused = append(refused, stopped+" is stopped.")
			continue
		}
		id, isNew, err := e.queuePush(ctx, ws, env, byEnv[env], delivery, p)
		if err != nil {
			return ids, "", err
		}
		ids = append(ids, id)
		if isNew {
			queued++
		}
	}
	not := ""
	if len(refused) > 0 {
		// Every refusal is named, once each: two environments on one machine
		// say it once (#1462 item 14).
		slices.Sort(refused)
		not = "not deployed: " + strings.Join(slices.Compact(refused), " ")
	}
	if len(ids) == 0 {
		return nil, not, nil
	}
	if not != "" {
		not = "; " + not
	}
	if queued == 0 {
		return ids, "already queued: " + short(p.After) + " is deploying" + not, nil
	}
	return ids, fmt.Sprintf("queued %d deployment%s of %s", queued, plural(queued, "", "s"), short(p.After)) + not, nil
}

// allStopped names the parts a push would deploy when every one of them, with
// their deploy groups, is stopped; "" when one is not.
func (e *Engine) allStopped(ctx context.Context, ws uuid.UUID, affected []services.Service) (string, error) {
	var off []services.Service
	for _, s := range affected {
		all := []services.Service{s}
		if s.GroupID != nil {
			var err error
			if all, err = services.InGroup(ctx, e.d.Pool, ws, *s.GroupID); err != nil {
				return "", err
			}
		}
		if slices.ContainsFunc(all, func(m services.Service) bool { return !Stopped(m) }) {
			return "", nil
		}
		off = append(off, s)
	}
	return partNames(off), nil
}

// queuePush queues the push's deployment in one environment, or returns
// the one already queued or running for that commit.
func (e *Engine) queuePush(ctx context.Context, ws, env uuid.UUID, affected []services.Service, delivery string, p github.Push) (uuid.UUID, bool, error) {
	pool := e.d.Pool
	// The services that go: each affected one with its whole deploy group.
	var ids []uuid.UUID
	groups := map[uuid.UUID]bool{}
	for _, s := range affected {
		if s.GroupID == nil {
			if !Stopped(s) {
				ids = append(ids, s.ID)
			}
			continue
		}
		if groups[*s.GroupID] {
			continue
		}
		groups[*s.GroupID] = true
		members, err := services.InGroup(ctx, pool, ws, *s.GroupID)
		if err != nil {
			return uuid.Nil, false, err
		}
		for _, m := range members {
			if !slices.Contains(ids, m.ID) && !Stopped(m) {
				ids = append(ids, m.ID)
			}
		}
	}

	var existing uuid.UUID
	err := pool.QueryRow(ctx, `select id from deployments where workspace_id = $1 and environment_id = $2 and commit_sha = $3
		and status in ('queued', 'running') and service_ids && $4 order by created_at limit 1`, ws, env, p.After, ids).Scan(&existing)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, err
	}

	// Older pushes of the branch: a queued one is replaced, one waiting for
	// a choice is stopped, a running one stops waiting for its checks.
	reason := "replaced by a newer push (" + short(p.After) + ")"
	rows, err := pool.Query(ctx, `select id, status from deployments where workspace_id = $1 and environment_id = $2 and trigger = 'git'
		and status in ('queued', 'running', 'waiting') and service_ids && $3`, ws, env, ids)
	if err != nil {
		return uuid.Nil, false, err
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
		return uuid.Nil, false, err
	}
	for _, o := range olders {
		if o.status == StatusQueued {
			tag, err := pool.Exec(ctx, `update deployments set status = 'cancelled', reason = $2, finished_at = now() where id = $1 and status = 'queued'`, o.id, reason)
			if err != nil {
				return uuid.Nil, false, err
			}
			if tag.RowsAffected() == 1 {
				e.stopRun(o.id, reason)
				continue
			}
		}
		// One waiting for a person's choice has not reached its release step:
		// it stops, so a forgotten question never holds the environment.
		if o.status == StatusWaiting && e.stopRun(o.id, reason) {
			continue
		}
		e.supersede(o.id, short(p.After))
	}

	req := Request{WorkspaceID: ws, Trigger: TriggerGit, Commit: p.After, CommitMessage: p.HeadMessage, Branch: pushedBranch(p.Ref), Delivery: delivery,
		Actor: actions.Actor{Kind: actions.ActorSystem, Label: p.Pusher}, images: map[uuid.UUID]BuiltImage{}}
	if v, ok := strings.CutPrefix(p.Ref, "refs/tags/"); ok {
		req.label = v // the version, which its commit does not say (#1843)
	}
	for _, s := range affected {
		req.images[s.ID] = BuiltImage{Commit: p.After, Repo: p.FullName, RepoID: p.RepoID, InstallationID: p.InstallationID}
	}
	req.GroupID, req.ServiceID, req.ServiceIDs = deployTargets(ctx, pool, ws, ids)
	id, err := e.Create(ctx, pool, req)
	if err != nil {
		return uuid.Nil, false, err
	}
	e.Start(id)
	return id, true, nil
}

// deployTargets names a set of services as a deploy names them: one deploy
// group when they are exactly its members, one service, or the list.
func deployTargets(ctx context.Context, q db.Querier, ws uuid.UUID, ids []uuid.UUID) (*uuid.UUID, *uuid.UUID, []uuid.UUID) {
	var group *uuid.UUID
	for _, id := range ids {
		s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, id)
		if err != nil || s.GroupID == nil || (group != nil && *group != *s.GroupID) {
			group = nil
			break
		}
		group = s.GroupID
	}
	if group != nil {
		if members, err := services.InGroup(ctx, q, ws, *group); err == nil && len(members) == len(ids) {
			return group, nil, nil
		}
	}
	if len(ids) == 1 {
		if s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, ids[0]); err == nil && s.GroupID == nil {
			id := ids[0]
			return nil, &id, nil
		}
	}
	return nil, nil, ids
}

// OnCheck wakes the deploys waiting for the commit's checks.
func (e *Engine) OnCheck(_ context.Context, _ int64, sha string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, rs := range e.runs {
		rs.wakeFor(sha)
	}
}

// OnRerequest is GitHub's Re-run on one of our checks: the service is
// deployed again at the check's commit.
func (e *Engine) OnRerequest(ctx context.Context, checkRunID int64) {
	var id, ws uuid.UUID
	err := e.d.Pool.QueryRow(ctx, `select id, workspace_id from deployments where image_digests is not null
		and exists (select 1 from jsonb_each(image_digests) x where (x.value->>'checkRunId')::bigint = $1)
		order by created_at desc limit 1`, checkRunID).Scan(&id, &ws)
	if err != nil {
		e.d.Logf("github: re-run of check %d: no deployment has it: %v", checkRunID, err)
		return
	}
	d, err := Get(ctx, e.d.Pool, ws, id)
	if err != nil {
		e.d.Logf("github: re-run of check %d: %v", checkRunID, err)
		return
	}
	for sid, b := range d.Images {
		if b.CheckRunID != checkRunID {
			continue
		}
		s, err := services.Get(ctx, e.d.Pool, actions.Actor{Kind: actions.ActorSystem}, ws, sid)
		if err != nil || s.Source.Active != services.SourceGit || s.Source.Git.RepoID != b.RepoID {
			e.d.Logf("github: re-run of check %d: the service no longer builds from %s", checkRunID, b.Repo)
			return
		}
		sid := sid
		b.Image, b.Digest, b.CheckRunID = "", "", 0
		req := Request{WorkspaceID: ws, ServiceID: &sid, Trigger: TriggerGit, Commit: b.Commit, Branch: d.Branch,
			Actor: actions.Actor{Kind: actions.ActorSystem, Label: "Re-run on GitHub"}, images: map[uuid.UUID]BuiltImage{sid: b}}
		e.pushMu.Lock()
		dep, err := e.Create(ctx, e.d.Pool, req)
		e.pushMu.Unlock()
		if err != nil {
			e.d.Logf("github: re-run of check %d: %v", checkRunID, err)
			return
		}
		e.Start(dep)
		return
	}
}

// OnSkipped writes to the trigger log of each service the push would have
// deployed that its commit message asked not to deploy.
func (e *Engine) OnSkipped(ctx context.Context, q db.Querier, p github.Push) error {
	_, cands, _, err := e.candidates(ctx, q, p)
	if err != nil {
		return err
	}
	for i := range cands {
		cands[i].deploy = false
		cands[i].why = "the commit message of " + short(p.After) + " asks not to deploy it"
	}
	logPushes(ctx, q, cands, OutcomeIgnored)
	return nil
}

// imageName is the tag a service's image from Git is built as (the plan's
// Global Constraints): stackstead/<service>:<environment>-<commit>-d<deployment>,
// each id cut to its last 8 hex digits (the random part of a v7 id), so
// every build is its own image and none is ever "latest".
func imageName(service, environment uuid.UUID, commit string, dep uuid.UUID) string {
	return "stackstead/" + proto.ShortID(service.String(), 8) + ":" + proto.ShortID(environment.String(), 8) + "-" + short(commit) + "-d" + proto.ShortID(dep.String(), 8)
}

// pushedBranch is the branch of a push's ref; empty for a tag or anything else.
func pushedBranch(ref string) string {
	b, _ := strings.CutPrefix(ref, "refs/heads/")
	if b == ref {
		return ""
	}
	return b
}
