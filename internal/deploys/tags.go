// Deploying when a version is tagged (#1843): an environment with a tag
// pattern takes a pushed tag that matches it, when the tag is on a commit of
// the branch it follows and that commit is not older than what runs.
package deploys

import (
	"context"
	"errors"
	"path"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// MatchesTag is matchesTag for a deploy call from a workflow.
func MatchesTag(pattern, tag string) bool { return matchesTag(pattern, tag) }

// matchesTag says whether tag matches an environment's pattern; an empty
// pattern takes no tag.
func matchesTag(pattern, tag string) bool {
	ok, err := path.Match(pattern, tag)
	return pattern != "" && err == nil && ok
}

func idsOf[T any](list []T, id func(T) uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, len(list))
	for i, x := range list {
		out[i] = id(x)
	}
	return out
}

// candidatesOf are the services ids name, none of them to deploy.
func (e *Engine) candidatesOf(ctx context.Context, q db.Querier, ws uuid.UUID, ids []uuid.UUID) ([]candidate, error) {
	out := make([]candidate, 0, len(ids))
	for _, id := range ids {
		s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, id)
		if errors.Is(err, projects.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, candidate{svc: s})
	}
	return out, nil
}

// taggedCandidates says which of cands a pushed tag deploys. envs holds the
// environments whose pattern it matches, with the branch each follows. All of
// such an environment's parts go: a version is deployed whole.
func (e *Engine) taggedCandidates(ctx context.Context, q db.Querier, p github.Push, tag string, ws uuid.UUID, cands []candidate, envs map[uuid.UUID]string) (uuid.UUID, []candidate, string, error) {
	var mine []candidate
	for _, c := range cands {
		if _, ok := envs[c.svc.EnvironmentID]; ok {
			mine = append(mine, c)
		}
	}
	if len(mine) == 0 {
		// Only apps that build on GitHub take it: their workflow does.
		return ws, nil, "the app's workflow on GitHub builds and deploys " + tag, nil
	}
	gh := e.d.GitHub
	if gh == nil {
		reason := "GitHub is not connected, so " + tag + " could not be checked and was not deployed"
		return ws, ignoreAll(mine, reason), reason, nil
	}
	tok, err := gh.Tokens.Token(ctx, p.InstallationID)
	if err != nil {
		return uuid.Nil, nil, "", err
	}
	var last string
	onBranch := map[string]string{} // branch -> why its commit is refused, "" when it is on it
	for i := range mine {
		c := &mine[i]
		branch := envs[c.svc.EnvironmentID]
		why, asked := onBranch[branch]
		if !asked {
			if why, err = offBranch(ctx, gh, tok, p, tag, branch); err != nil {
				return uuid.Nil, nil, "", err
			}
			onBranch[branch] = why
		}
		if why == "" {
			base, err := lastBuilt(ctx, q, c.svc)
			if err != nil {
				return uuid.Nil, nil, "", err
			}
			if base != "" && base != p.After {
				cmp, err := gh.Client.Compare(ctx, tok, p.FullName, base, p.After)
				if err != nil && !github.IsNotFound(err) {
					return uuid.Nil, nil, "", err
				}
				if err == nil && cmp.Status == "behind" {
					why = tag + " is older than what runs (" + short(base) + "), so it was not deployed. Roll back from the dashboard for that."
				}
			}
		}
		c.deploy, c.why = why == "", why
		if why != "" {
			last = why
		}
	}
	return ws, mine, last, nil
}

// offBranch says why a tag's commit does not count as the branch's, or "".
func offBranch(ctx context.Context, gh *GitHub, tok string, p github.Push, tag, branch string) (string, error) {
	head, err := gh.Client.BranchHead(ctx, tok, p.FullName, branch)
	if github.IsNotFound(err) {
		return "the branch " + branch + " is not in " + p.FullName + ", so " + tag + " was not deployed", nil
	}
	if err != nil {
		return "", err
	}
	if head == p.After {
		return "", nil
	}
	cmp, err := gh.Client.Compare(ctx, tok, p.FullName, head, p.After)
	if err != nil && !github.IsNotFound(err) {
		return "", err
	}
	if err != nil || cmp.Status != "identical" && cmp.Status != "behind" {
		return tag + " is on a commit that is not on " + branch + ", so it was not deployed", nil
	}
	return "", nil
}
