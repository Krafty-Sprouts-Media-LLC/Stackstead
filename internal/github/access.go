// Access is how the rest of Stackstead asks GitHub something as an
// installation, without holding the app's key or its tokens: it loads the
// connected app once, keeps it (and so its installation tokens) between
// questions, and loads it again only when another app has been connected.
package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// Access is the connected app's access to GitHub. It is a TokenSource, and
// it answers the questions a service's Git source asks (services.Repos).
type Access struct {
	Pool db.Querier
	Box  *secrets.Box
	// Client talks to GitHub; nil uses the app's own base address.
	Client *Client

	mu  sync.Mutex
	app *App
}

// App returns the connected app, loaded once and kept while it is the one
// stored. ErrNoApp when GitHub has not been connected.
func (a *Access) App(ctx context.Context) (*App, error) {
	var id uuid.UUID
	err := a.Pool.QueryRow(ctx, `select id from github_apps`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoApp
	}
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.app != nil && a.app.ID == id {
		return a.app, nil
	}
	app, err := LoadApp(ctx, a.Pool, a.Box, a.Client)
	if err != nil {
		return nil, err
	}
	a.app = app
	return app, nil
}

// Token is an installation token for installationID, made or reused.
// ErrAccessRemoved when GitHub no longer knows the installation.
func (a *Access) Token(ctx context.Context, installationID int64) (string, error) {
	app, err := a.App(ctx)
	if err != nil {
		return "", err
	}
	tok, err := app.Token(ctx, installationID)
	if accessGone(err) {
		return "", fmt.Errorf("%w: %v", ErrAccessRemoved, err)
	}
	return tok, err
}

// ScopedToken is an installation token that can do only what scope says,
// made or reused. ErrAccessRemoved when GitHub no longer knows the
// installation.
func (a *Access) ScopedToken(ctx context.Context, installationID int64, scope Scope) (string, error) {
	app, err := a.App(ctx)
	if err != nil {
		return "", err
	}
	tok, err := app.ScopedToken(ctx, installationID, scope)
	if accessGone(err) {
		return "", fmt.Errorf("%w: %v", ErrAccessRemoved, err)
	}
	return tok, err
}

// PullToken is a token that can pull the packages of repos (owner/name) from
// GitHub's registry and do nothing else.
func (a *Access) PullToken(ctx context.Context, installationID int64, repos []string) (string, error) {
	return a.ScopedToken(ctx, installationID, PullScopeFor(repos))
}

// ReadToken is a token that can read the code of repo (owner/name) and
// nothing else: the one a builder clones with.
func (a *Access) ReadToken(ctx context.Context, installationID int64, repo string) (string, error) {
	return a.ScopedToken(ctx, installationID, ReadScope(repo))
}

// Exists reports whether path is a file at ref in repo. An empty path asks
// whether the branch ref exists; an empty ref and path ask whether the
// repository can be read at all. Something that is not there is false with
// no error; GitHub refusing the app is ErrAccessRemoved.
func (a *Access) Exists(ctx context.Context, installationID int64, repo, ref, path string) (bool, error) {
	app, err := a.App(ctx)
	if err != nil {
		return false, err
	}
	tok, err := a.Token(ctx, installationID)
	if err != nil {
		return false, err
	}
	var ok bool
	switch {
	case path != "":
		ok, err = app.Client.Contents(ctx, tok, repo, ref, path)
	case ref != "":
		ok, err = app.Client.Branch(ctx, tok, repo, ref)
	default:
		ok, err = app.Client.Readable(ctx, tok, repo)
	}
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusUnauthorized {
		app.forget(installationID)
		return false, fmt.Errorf("%w: %v", ErrAccessRemoved, err)
	}
	return ok, err
}

// Tree lists the files on ref in repo, as the installation (Add an app).
func (a *Access) Tree(ctx context.Context, installationID int64, repo, ref string) ([]string, bool, error) {
	app, tok, err := a.as(ctx, installationID)
	if err != nil {
		return nil, false, err
	}
	paths, truncated, err := app.Client.Tree(ctx, tok, repo, ref)
	return paths, truncated, a.refused(app, installationID, err)
}

// Repository reads a repository's name, default branch and visibility as
// GitHub has them now, as the installation (#1610).
func (a *Access) Repository(ctx context.Context, installationID, repoID int64) (Repo, error) {
	app, tok, err := a.as(ctx, installationID)
	if err != nil {
		return Repo{}, err
	}
	r, err := app.Client.Repository(ctx, tok, repoID)
	return r, a.refused(app, installationID, err)
}

// File reads one file of at most 64 KB at ref in repo, as the installation.
func (a *Access) File(ctx context.Context, installationID int64, repo, ref, path string) ([]byte, error) {
	app, tok, err := a.as(ctx, installationID)
	if err != nil {
		return nil, err
	}
	b, err := app.Client.File(ctx, tok, repo, ref, path, 64<<10)
	return b, a.refused(app, installationID, err)
}

func (a *Access) as(ctx context.Context, installationID int64) (*App, string, error) {
	app, err := a.App(ctx)
	if err != nil {
		return nil, "", err
	}
	tok, err := a.Token(ctx, installationID)
	return app, tok, err
}

// refused turns GitHub refusing the app into ErrAccessRemoved.
func (a *Access) refused(app *App, installationID int64, err error) error {
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusUnauthorized {
		app.forget(installationID)
		return fmt.Errorf("%w: %v", ErrAccessRemoved, err)
	}
	return err
}

// PreviewsMissing says what installation id still lacks for previews
// (#1306, MissingForPreviews), asking GitHub as the app.
func (a *Access) PreviewsMissing(ctx context.Context, id int64) (string, error) {
	app, err := a.App(ctx)
	if err != nil {
		return "", err
	}
	return app.PreviewsMissing(ctx, id)
}

// Missing says what installation id still lacks for Build on GitHub (#1800,
// MissingForBuild), asking GitHub as the app. ErrAccessRemoved when GitHub
// no longer knows the installation.
func (a *Access) Missing(ctx context.Context, id int64) (string, error) {
	app, err := a.App(ctx)
	if err != nil {
		return "", err
	}
	miss, err := app.BuildMissing(ctx, id)
	if IsNotFound(err) {
		return "", fmt.Errorf("%w: %v", ErrAccessRemoved, err)
	}
	return miss, err
}
