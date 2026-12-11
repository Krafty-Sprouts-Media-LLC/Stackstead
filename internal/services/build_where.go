// What an app's "where it builds" choice (#1800) does to its parts: the
// parts built from a repository, and the two ways they are put: pulling the
// image the app's GitHub workflow pushed, or building from Git on the
// server. A part keeps both sources side by side, so neither way loses the
// other's settings.
package services

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

// BuiltFromGit is the parts among ss that are built from a repository: an
// app part with a Git source that names one, whichever source is active. A
// ready-made image (PostgreSQL, Redis) and a database are not.
func BuiltFromGit(ss []Service) []Service {
	var out []Service
	for _, s := range ss {
		if s.Kind != KindDatabase && s.Source.Git.RepoID != 0 {
			out = append(out, s)
		}
	}
	return out
}

// UseGitHubImage makes s pull image (without a tag) from its registry, which
// is where the app's GitHub workflow pushes it. Its Git source stays.
func UseGitHubImage(ctx context.Context, tx pgx.Tx, s Service, image string) error {
	src := s.Source
	src.Active = SourceRegistry
	// What the part had is kept the first time, not overwritten by the
	// GitHub image on a second move.
	if src.BeforeGitHub == nil {
		src.BeforeGitHub = &RegistrySource{Image: s.Image, Tag: s.Tag}
	}
	if err := saveSource(ctx, tx, s, src, true); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `update services set image = $3 where workspace_id = $1 and id = $2`, s.WorkspaceID, s.ID, image)
	return err
}

// UseServerBuild makes s build from its Git source on the server again, and
// gives it back the image and tag it had before its app moved to GitHub.
func UseServerBuild(ctx context.Context, tx pgx.Tx, s Service) error {
	src := s.Source
	src.Active = SourceGit
	before := src.BeforeGitHub
	src.BeforeGitHub = nil
	if err := saveSource(ctx, tx, s, src, true); err != nil {
		return err
	}
	if before == nil || before.Image == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `update services set image = $3, tag = $4 where workspace_id = $1 and id = $2`, s.WorkspaceID, s.ID, before.Image, before.Tag)
	return err
}

// refuseWhileOnGitHub refuses to put one part on the server's Git builds
// while its app builds on GitHub: a push would then build it here and the
// workflow would build it again.
func refuseWhileOnGitHub(ctx context.Context, tx pgx.Tx, s Service) error {
	var where string
	var production bool
	if err := tx.QueryRow(ctx, `select p.build_where, `+projects.ProductionEnvSQL+` is not distinct from e.id
		from environments e join projects p on p.id = e.project_id where e.id = $1`, s.EnvironmentID).Scan(&where, &production); err != nil {
		return err
	}
	if where == "github" && production {
		return actions.Invalid(s.Name + " cannot be built on the server by itself while its app builds on GitHub. Change where the app builds first (Settings, Code & build), then switch it.")
	}
	return nil
}
