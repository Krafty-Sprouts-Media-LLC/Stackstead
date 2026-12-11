// A service's source: where the image of its next deploy comes from. A
// service keeps both of its sources side by side (an image from a registry,
// and a repository to build) and one of them is active. Switching changes
// only which one the next deploy uses; nothing that runs is touched, and the
// source that is not active stops deploying on its own.
package services

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Sources a service can deploy from.
const (
	SourceRegistry = "registry"
	SourceGit      = "git"
)

// Limits on what a Git source may hold.
const (
	maxSourcePath  = 255
	maxWatchPaths  = 50
	maxBuildArgs   = 50
	maxBuildArgLen = 4096
)

// sourceCheckTimeout bounds the questions a switch to Git asks GitHub. They
// are asked inside the action's transaction, so they must not hang.
const sourceCheckTimeout = 10 * time.Second

// Source is a service's two sources, side by side, and which one is active.
type Source struct {
	// Active is SourceRegistry or SourceGit.
	Active string `json:"active"`
	// Registry is a view of the service's image and tag; it is not stored
	// in the source column.
	Registry RegistrySource `json:"-"`
	Git      GitSource      `json:"git"`
	// BeforeGitHub is the image and tag the part had before its app moved to
	// building on GitHub (#1800), so moving back restores them. Nil while the
	// part has never moved.
	BeforeGitHub *RegistrySource `json:"beforeGitHub,omitempty"`
}

// RegistrySource is an image from a registry.
type RegistrySource struct {
	Image string
	Tag   string
}

// GitSource is a repository to build. RepoID is 0 until one is chosen.
type GitSource struct {
	InstallationID int64 `json:"installationId,omitempty"`
	RepoID         int64 `json:"repoId,omitempty"`
	// FullName is owner/name as GitHub last told us, never as a request did.
	FullName string `json:"fullName,omitempty"`
	// Builder is how the image is built: "" with the Dockerfile, or
	// "railpack" without one (Railpack works out how from the files).
	Builder string `json:"builder,omitempty"`
	// Dockerfile and Context are paths inside the repository.
	Dockerfile string `json:"dockerfile,omitempty"`
	// Target is the Dockerfile stage this part builds (FROM ... AS name);
	// empty builds the last stage (#714).
	Target  string `json:"target,omitempty"`
	Context string `json:"context,omitempty"`
	// WatchPaths are globs; a push deploys only when it touches one. Empty
	// means every push.
	WatchPaths []string          `json:"watchPaths,omitempty"`
	BuildArgs  map[string]string `json:"buildArgs,omitempty"`
	// SecretBuildArgs names the service's secret variables handed to the
	// build as BuildKit secrets, never as build arguments.
	SecretBuildArgs []string `json:"secretBuildArgs,omitempty"`
	// WaitForChecks is nil for "wait when the repository has checks".
	WaitForChecks *bool `json:"waitForChecks,omitempty"`
}

// Repos answers what GitHub says about a repository, asked as the
// installation. An empty path asks whether the branch exists; an empty ref
// and path ask whether the repository can be read at all.
type Repos interface {
	Exists(ctx context.Context, installationID int64, repo, ref, path string) (bool, error)
}

// buildArgName is the shape of a build argument's name, the same as a variable's.
var buildArgName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// filled is a stored source with its defaults and the registry side, which
// lives in the service's image and tag.
func (s Source) filled(image, tag string) Source {
	if s.Active != SourceGit {
		s.Active = SourceRegistry
	}
	s.Registry = RegistrySource{Image: image, Tag: tag}
	return s
}

// repoRelative cleans a path inside a repository. what names it in a refusal.
func repoRelative(p, fallback, what string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return fallback, nil
	}
	bad := actions.Invalid("Give " + what + " as a path inside the repository, for example " + fallback + " or api/" + strings.TrimPrefix(fallback, "./") + ".")
	if len(p) > maxSourcePath || strings.HasPrefix(p, "/") || strings.ContainsRune(p, '\\') {
		return "", bad
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return "", bad
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", bad
		}
	}
	return path.Clean(p), nil
}

// stageName is a Dockerfile stage name as Docker accepts it.
var stageName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,63}$`)

// BuilderRailpack builds without a Dockerfile.
const BuilderRailpack = "railpack"

// checkGit returns g as it is stored: cleaned, with its defaults, or the
// refusal a person can act on. The repository is checked by the caller.
func checkGit(g GitSource) (GitSource, error) {
	var err error
	switch g.Builder = strings.ToLower(strings.TrimSpace(g.Builder)); g.Builder {
	case "", "dockerfile":
		g.Builder = ""
	case BuilderRailpack:
	default:
		return GitSource{}, actions.Invalid("Build with the Dockerfile, or without one with Railpack.")
	}
	if g.Dockerfile, err = repoRelative(g.Dockerfile, "Dockerfile", "the Dockerfile"); err != nil {
		return GitSource{}, err
	}
	if g.Dockerfile == "." {
		return GitSource{}, actions.Invalid("Give the Dockerfile as a file inside the repository, for example Dockerfile or docker/Dockerfile.api.")
	}
	if g.Context, err = repoRelative(g.Context, ".", "the build folder"); err != nil {
		return GitSource{}, err
	}
	if g.Target = strings.TrimSpace(g.Target); g.Target != "" && !stageName.MatchString(g.Target) {
		return GitSource{}, actions.Invalid("Give the Dockerfile stage as its name after AS, for example worker.")
	}

	var watch []string
	for _, w := range g.WatchPaths {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		if _, err := path.Match(w, ""); err != nil || len(w) > maxSourcePath || strings.ContainsRune(w, '\\') {
			return GitSource{}, actions.Invalid("The watch path " + w + " is not a pattern Stackstead can read. Use paths like api/** or package.json.")
		}
		watch = append(watch, w)
	}
	if len(watch) > maxWatchPaths {
		return GitSource{}, actions.Invalid(fmt.Sprintf("Keep the watch paths to %d or fewer.", maxWatchPaths))
	}
	g.WatchPaths = watch

	if len(g.BuildArgs) > maxBuildArgs || len(g.SecretBuildArgs) > maxBuildArgs {
		return GitSource{}, actions.Invalid(fmt.Sprintf("Keep the build arguments to %d or fewer.", maxBuildArgs))
	}
	for k, v := range g.BuildArgs {
		if !buildArgName.MatchString(k) {
			return GitSource{}, actions.Invalid("The build argument name " + k + " is not valid. Use letters, digits and underscores, and do not start with a digit.")
		}
		if len(v) > maxBuildArgLen {
			return GitSource{}, actions.Invalid("The build argument " + k + " is too long.")
		}
	}
	if len(g.BuildArgs) == 0 {
		g.BuildArgs = nil
	}
	seen := map[string]bool{}
	var secret []string
	for _, k := range g.SecretBuildArgs {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		if !buildArgName.MatchString(k) {
			return GitSource{}, actions.Invalid("The secret build argument name " + k + " is not valid. Use the name of one of the service's secret variables.")
		}
		if _, both := g.BuildArgs[k]; both {
			return GitSource{}, actions.Invalid(k + " is both a build argument and a secret build argument. Keep one of them.")
		}
		seen[k] = true
		secret = append(secret, k)
	}
	g.SecretBuildArgs = secret
	return g, nil
}

// repoName returns the repository's name from our own record of what the
// workspace's installation covers. A repository of another workspace is not
// found; one the app no longer covers is refused with what to do.
func repoName(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, installationID, repoID int64) (string, error) {
	if installationID <= 0 || repoID <= 0 {
		return "", actions.Invalid("Choose a repository to build from.")
	}
	var known bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from github_installations
		where workspace_id = $1 and installation_id = $2 and removed_at is null)`, wsID, installationID).Scan(&known); err != nil {
		return "", err
	}
	if !known {
		return "", projects.ErrNotFound
	}
	var name string
	err := tx.QueryRow(ctx, `select full_name from github_repositories
		where installation_id = $1 and repo_id = $2 and removed_at is null`, installationID, repoID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", actions.Invalid("The Stackstead app on GitHub does not cover that repository. Add the repository to the app on GitHub, then choose it again.")
	}
	return name, err
}

func saveSource(ctx context.Context, tx pgx.Tx, s Service, src Source, readable bool) error {
	b, err := json.Marshal(src)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update services set source = $3,
		source_access_lost_at = case when $4 then null else source_access_lost_at end
		where workspace_id = $1 and id = $2`, s.WorkspaceID, s.ID, b, readable)
	return err
}

// RegisterSourceActions adds the actions that change a service's source.
// repos is GitHub as an installation sees it; nil means GitHub is not set up
// on this instance, and a switch to Git says so.
func RegisterSourceActions(reg *actions.Registry, repos Repos) {
	reg.Register(actions.Definition{
		Name: "service.set_source", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID
				Git       *GitSource
				Registry  *struct{ Image, Tag string }
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if s.Kind == KindDatabase {
				return actions.Result{}, errDatabase
			}
			if in.Git == nil && in.Registry == nil {
				return actions.Result{}, actions.Invalid("Say what to change: the repository to build, or the image from a registry.")
			}
			var said []string
			if in.Registry != nil {
				image, tag, moved, err := imageVersion(in.Registry.Image, in.Registry.Tag, s.Image, s.Tag)
				if err != nil {
					return actions.Result{}, err
				}
				if _, err := tx.Exec(ctx, `update services set image = $3, tag = $4 where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, image, tag); err != nil {
					return actions.Result{}, err
				}
				said = append(said, "its registry image is "+image+":"+tag)
				if moved {
					said = append(said, "the tag in the image was moved to its version")
				}
			}
			if in.Git != nil {
				git, err := checkGit(*in.Git)
				if err != nil {
					return actions.Result{}, err
				}
				if git.FullName, err = repoName(ctx, tx, c.WorkspaceID, git.InstallationID, git.RepoID); err != nil {
					return actions.Result{}, err
				}
				src := s.Source
				src.Git = git
				// The repository is one the app covers right now, so an
				// earlier "access was removed" no longer holds.
				if err := saveSource(ctx, tx, s, src, true); err != nil {
					return actions.Result{}, err
				}
				if git.Builder == BuilderRailpack {
					said = append(said, "it builds "+git.FullName+" with Railpack, without a Dockerfile")
				} else {
					said = append(said, "it builds "+git.FullName+" with "+git.Dockerfile)
				}
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Changed the source of " + s.Name + ": " + strings.Join(said, ", and ") + ". The next deploy uses it.", TargetKind: "service", TargetID: s.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "service.switch_source", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID
				To        string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if s.Kind == KindDatabase {
				return actions.Result{}, errDatabase
			}
			to := strings.ToLower(strings.TrimSpace(in.To))
			if to != SourceRegistry && to != SourceGit {
				return actions.Result{}, actions.Invalid("Choose registry or git as the source.")
			}
			src := s.Source
			if src.Active == to {
				if to == SourceGit {
					return actions.Result{}, actions.Invalid(s.Name + " already builds from Git.")
				}
				return actions.Result{}, actions.Invalid(s.Name + " already uses an image from a registry.")
			}
			if to == SourceGit {
				if err := refuseWhileOnGitHub(ctx, tx, s); err != nil {
					return actions.Result{}, err
				}
			}
			src.Active = to
			summary := "Switched " + s.Name + " to an image from a registry (" + s.Image + ":" + s.Tag + ")."
			if to == SourceGit {
				env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, s.EnvironmentID)
				if err != nil {
					return actions.Result{}, err
				}
				if err := checkBuildable(ctx, repos, s.Name, src.Git, env.GitBranch); err != nil {
					return actions.Result{}, err
				}
				summary = "Switched " + s.Name + " to build from Git (" + src.Git.FullName + ", " + env.GitBranch + ")."
				if src.Git.Builder == BuilderRailpack {
					summary = "Switched " + s.Name + " to build from Git with Railpack, without a Dockerfile (" + src.Git.FullName + ", " + env.GitBranch + ")."
					df := path.Join(src.Git.Context, "Dockerfile")
					if ok, err := repos.Exists(ctx, src.Git.InstallationID, src.Git.FullName, env.GitBranch, df); err == nil && ok {
						summary += " The Dockerfile in " + src.Git.Context + " is ignored: Railpack works out how to build from the files."
					}
				}
			}
			// GitHub answered a switch to Git, so the repository is readable.
			if err := saveSource(ctx, tx, s, src, to == SourceGit); err != nil {
				return actions.Result{}, err
			}
			// Its deploy group takes the image's repository when it has none,
			// so registry watching can look there (#947).
			if to == SourceRegistry && s.GroupID != nil {
				g, err := GetGroup(ctx, tx, c.Actor, c.WorkspaceID, *s.GroupID)
				if err != nil {
					return actions.Result{}, err
				}
				switch {
				case g.ImageRepo == "":
					if _, err := tx.Exec(ctx, `update deploy_groups set image_repo = $3, watch_last = null, watch_checked_at = null where workspace_id = $1 and id = $2`,
						c.WorkspaceID, g.ID, s.Image); err != nil {
						return actions.Result{}, err
					}
					summary += " The deploy group " + g.Name + " now takes its images from " + s.Image + "."
				case g.ImageRepo != s.Image:
					summary += " The deploy group " + g.Name + " takes its images from " + g.ImageRepo + ", not " + s.Image +
						": change its image repository in Deploy behaviour if registry watching should look at " + s.Image + "."
				}
			}
			return actions.Result{
				Output:   map[string]any{"ok": true, "active": to},
				Activity: activity.Entry{Summary: summary + " Nothing changed yet: deploy to use it.", TargetKind: "service", TargetID: s.ID.String()},
			}, nil
		},
	})
}

// checkBuildable asks GitHub whether a deploy from g could start: the
// Dockerfile is on the branch. When it is not, it finds out why, so the
// refusal names the thing to fix. An unreachable GitHub is a refusal too:
// a source is never switched on a guess.
func checkBuildable(ctx context.Context, repos Repos, name string, g GitSource, branch string) error {
	if g.RepoID == 0 {
		return actions.Invalid("Choose a repository for " + name + " first, then switch to building from Git.")
	}
	if repos == nil {
		return actions.Invalid("GitHub is not connected yet. An instance admin connects it in Settings, GitHub.")
	}
	ctx, cancel := context.WithTimeout(ctx, sourceCheckTimeout)
	defer cancel()
	ask := func(ref, p string) (bool, error) {
		ok, err := repos.Exists(ctx, g.InstallationID, g.FullName, ref, p)
		var inv *actions.InvalidError
		switch {
		case err == nil:
			return ok, nil
		case errors.As(err, &inv):
			return false, err
		case errors.Is(err, github.ErrAccessRemoved):
			return false, actions.Invalid("GitHub access was removed, so Stackstead cannot read " + g.FullName + ". Install the Stackstead app on GitHub again, or add the repository to it, then try again.")
		default:
			return false, actions.Invalid("GitHub could not be reached to check " + g.FullName + ". Nothing was switched. Try again in a moment.")
		}
	}
	if g.Builder == BuilderRailpack {
		// Railpack needs no Dockerfile: the branch is enough.
		if ok, err := ask(branch, ""); err != nil || ok {
			return err
		}
	} else if ok, err := ask(branch, g.Dockerfile); err != nil || ok {
		return err
	}
	if ok, err := ask(branch, ""); err != nil {
		return err
	} else if ok {
		return actions.Invalid(g.Dockerfile + " was not found on " + branch + " in " + g.FullName + ".")
	}
	if ok, err := ask("", ""); err != nil {
		return err
	} else if ok {
		return actions.Invalid("The branch " + branch + " was not found in " + g.FullName + ". Push the branch, or change the branch this environment follows, then try again.")
	}
	return actions.Invalid("Stackstead cannot read " + g.FullName + " any more. Add the repository to the Stackstead app on GitHub, then try again.")
}

// gitMatch is the services whose Git source is repository $2 of installation
// $1, or any repository of it when $2 is 0. Whether Git is the active source
// does not matter: a saved source that cannot be read is worth showing too.
const gitMatch = `(s.source->'git'->>'installationId')::bigint = $1
	and ($2::bigint = 0 or (s.source->'git'->>'repoId')::bigint = $2)`

// SourceAccessLost marks the services whose repository GitHub no longer lets
// the app read: repoID of the installation, or all of it when repoID is 0.
// A service already marked keeps the time of the first loss.
func SourceAccessLost(ctx context.Context, q db.Querier, installationID, repoID int64) error {
	_, err := q.Exec(ctx, `update services s set source_access_lost_at = now()
		where s.source_access_lost_at is null and `+gitMatch, installationID, repoID)
	return err
}

// SourceAccessRestored clears the mark where the app can read the repository
// again: the installation is in place and not suspended, and still covers
// the service's repository.
func SourceAccessRestored(ctx context.Context, q db.Querier, installationID, repoID int64) error {
	_, err := q.Exec(ctx, `update services s set source_access_lost_at = null
		where s.source_access_lost_at is not null and `+gitMatch+`
		and exists (select 1 from github_repositories r
			join github_installations i on i.installation_id = r.installation_id
			where r.installation_id = $1 and r.repo_id = (s.source->'git'->>'repoId')::bigint and r.removed_at is null
			and i.workspace_id = s.workspace_id and i.removed_at is null and i.suspended_at is null)`, installationID, repoID)
	return err
}

// GitActive returns the names of the services among ss that build from Git,
// by name. A deploy group that holds one cannot be deployed by a tag.
func GitActive(ss []Service) []string {
	var names []string
	for _, s := range ss {
		if s.Source.Active == SourceGit {
			names = append(names, s.Name)
		}
	}
	sort.Strings(names)
	return names
}

// imageVersion is the image and version to save from what was typed: an
// empty field keeps the saved one, and a pasted name:tag or name@sha256:…
// keeps its tag as the version (#887), as Compose import does (#744).
// moved says a tag was taken off the image.
func imageVersion(inImage, inTag, image, tag string) (string, string, bool, error) {
	pasted := ""
	if strings.TrimSpace(inImage) != "" {
		var err error
		if image, err = checkImage(inImage); err != nil {
			return "", "", false, err
		}
		image, pasted = SplitPastedTag(image)
	}
	t := strings.TrimSpace(inTag)
	if t != "" && strings.ContainsAny(t, " \t\n/") {
		return "", "", false, actions.Invalid("Give the tag without spaces or slashes, for example v1.4.2 or latest.")
	}
	switch {
	case pasted != "" && t != "" && t != pasted:
		return "", "", false, actions.Invalid("The image says " + pasted + " and Version says " + t + ". Give the image without its tag, and the version you mean in Version.")
	case pasted != "":
		tag = pasted
	case t != "":
		tag = t
	}
	return image, tag, pasted != "", nil
}

// SplitPastedTag takes the tag (or digest) off an image typed with it:
// ghcr.io/org/app:v2 is ghcr.io/org/app and v2; app@sha256:… is app and
// latest@sha256:…, as Stackstead writes a pinned tag. "" when it has none.
func SplitPastedTag(ref string) (string, string) {
	ref, digest, pinned := strings.Cut(ref, "@")
	image, tag := ref, ""
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		image, tag = ref[:i], ref[i+1:]
	}
	if pinned {
		tag = cmp.Or(tag, "latest") + "@" + digest
	}
	return image, tag
}
