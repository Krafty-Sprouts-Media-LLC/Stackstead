// Package projects stores projects and their environments, and decides who
// may see which project. A member can be limited to assigned projects; every
// query and action on project-owned data goes through Can, so a project the
// person may not see is "not found", exactly like one in another workspace.
package projects

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// ErrNotFound means no such project, environment or service that this person
// may see in this workspace.
var ErrNotFound = errors.New("not found")

// Project groups the environments of one product.
type Project struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Name        string
	// Slug is its short name in the dashboard's addresses, unique in its workspace (migration 00038).
	Slug      string
	CreatedAt time.Time
	// Description is the app's "what" line, one short sentence; empty when
	// not given (migration 00052).
	Description string
	// BuildWhere is where the app's images are built: BuildServer (its own
	// server, from Git) or BuildGitHub (its GitHub workflow, #1800).
	BuildWhere string
	// BuildRepoID is the id of the GitHub repository the workflow was set up
	// in, and BuildPRURL the pull request that added it; both nil or empty
	// until Build on GitHub is set up.
	BuildRepoID *int64
	BuildPRURL  string
	// BuildSlug names the workflow's file and the images: Slug as it was when
	// the app moved to GitHub, whatever it is called since (#2185).
	BuildSlug string
}

// Where an app's images are built (#1800).
const (
	BuildServer = "server"
	BuildGitHub = "github"
)

const projectCols = `id, workspace_id, name, slug, created_at, description, build_where, build_repo_id, coalesce(build_pr_url, ''), coalesce(build_slug, slug)`

// ProductionEnvSQL is the SQL expression for the id of the production
// environment of the project aliased p: its stored mark (00039, filled in for
// every app by 00106), never a copy's name (#1351). One place, so a guard and
// the deploy agree on which environment moved to GitHub.
const ProductionEnvSQL = `p.production_env_id`

// ProductionEnvironment is the id of the app's production copy: its stored
// mark. The ids are checked against workspace wsID.
func ProductionEnvironment(ctx context.Context, q db.Querier, wsID, projectID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `select `+ProductionEnvSQL+`
		from projects p where p.workspace_id = $1 and p.id = $2`, wsID, projectID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err == nil && id == uuid.Nil {
		return uuid.Nil, ErrNotFound // an app with no environment yet
	}
	return id, err
}

// Environment is one copy of a project (production, staging) on one server.
type Environment struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	ProjectID   uuid.UUID
	Name        string
	ServerID    uuid.UUID
	CreatedAt   time.Time
	// GitBranch is the branch this environment's Git-built services follow.
	GitBranch string
	// DeployTags, when set, is the pattern of the tags that deploy it (v*):
	// a push to GitBranch then deploys nothing (#1843).
	DeployTags string
	// Production is whether this is its app's production copy: the app's
	// stored mark (projects.production_env_id), never the name (#1306, R1).
	Production bool
	// PullRequest is the number of the pull request this copy is the
	// preview of (#1306), or nil for an ordinary copy.
	PullRequest *int
}

// Visible returns the projects a person may see: all of them (all is true),
// or only ids. Owners, admins and system actors always see all; so does a
// member who is not limited to some projects. A limited member sees only
// those, and none once they are all deleted (#87).
func Visible(ctx context.Context, q db.Querier, a actions.Actor, wsID uuid.UUID) (all bool, ids []uuid.UUID, err error) {
	if a.Role.AtLeast(tenancy.RoleAdmin) || a.Kind == actions.ActorSystem || a.UserID == uuid.Nil {
		return true, nil, nil
	}
	var limited bool
	err = q.QueryRow(ctx, `select projects_limited from memberships where workspace_id = $1 and user_id = $2`, wsID, a.UserID).Scan(&limited)
	if errors.Is(err, pgx.ErrNoRows) {
		// No membership row: membership is not decided here (every request
		// checks it before an action runs). As before #87, nothing limits
		// this person.
		return true, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	if !limited {
		return true, nil, nil
	}
	rows, err := q.Query(ctx, `select project_id from member_projects where workspace_id = $1 and user_id = $2`, wsID, a.UserID)
	if err != nil {
		return false, nil, err
	}
	ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return false, nil, err
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return false, ids, nil
}

// VisibleTo is Visible for a call made with a key: the projects both the
// person and the key may see. A nil Scope is the person alone.
func VisibleTo(ctx context.Context, q db.Querier, c actions.Call) (all bool, ids []uuid.UUID, err error) {
	all, mine, err := Visible(ctx, q, c.Actor, c.WorkspaceID)
	if err != nil || c.Scope == nil || c.Scope.AllProjects {
		return all, mine, err
	}
	for _, p := range c.Scope.Projects {
		if all || slices.Contains(mine, p) {
			ids = append(ids, p)
		}
	}
	return false, ids, nil
}

// Can returns ErrNotFound unless the project exists in the workspace and the
// person may see it.
func Can(ctx context.Context, q db.Querier, a actions.Actor, wsID, projectID uuid.UUID) error {
	_, err := Get(ctx, q, a, wsID, projectID)
	return err
}

func scanProject(r pgx.Row) (Project, error) {
	var p Project
	err := r.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Slug, &p.CreatedAt, &p.Description, &p.BuildWhere, &p.BuildRepoID, &p.BuildPRURL, &p.BuildSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return p, err
}

// Get returns one project the person may see.
func Get(ctx context.Context, q db.Querier, a actions.Actor, wsID, id uuid.UUID) (Project, error) {
	p, err := scanProject(q.QueryRow(ctx, `select `+projectCols+` from projects where workspace_id = $1 and id = $2`, wsID, id))
	if err != nil {
		return Project{}, err
	}
	all, ids, err := Visible(ctx, q, a, wsID)
	if err != nil {
		return Project{}, err
	}
	if !all && !slices.Contains(ids, id) {
		return Project{}, ErrNotFound
	}
	return p, nil
}

// List returns the projects the person may see, by name.
func List(ctx context.Context, q db.Querier, a actions.Actor, wsID uuid.UUID) ([]Project, error) {
	all, ids, err := Visible(ctx, q, a, wsID)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `select `+projectCols+` from projects
		where workspace_id = $1 and ($2 or id = any($3)) order by lower(name)`, wsID, all, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Project, error) { return scanProject(r) })
}

const envCols = `id, workspace_id, project_id, name, server_id, created_at, git_branch,
	coalesce((select p.production_env_id = environments.id from projects p where p.id = environments.project_id), false), pull_request, coalesce(deploy_tags, '')`

func scanEnv(r pgx.Row) (Environment, error) {
	var e Environment
	err := r.Scan(&e.ID, &e.WorkspaceID, &e.ProjectID, &e.Name, &e.ServerID, &e.CreatedAt, &e.GitBranch, &e.Production, &e.PullRequest, &e.DeployTags)
	if errors.Is(err, pgx.ErrNoRows) {
		return Environment{}, ErrNotFound
	}
	return e, err
}

// GetEnvironment returns one environment in a project the person may see.
func GetEnvironment(ctx context.Context, q db.Querier, a actions.Actor, wsID, id uuid.UUID) (Environment, error) {
	e, err := scanEnv(q.QueryRow(ctx, `select `+envCols+` from environments where workspace_id = $1 and id = $2`, wsID, id))
	if err != nil {
		return Environment{}, err
	}
	if err := Can(ctx, q, a, wsID, e.ProjectID); err != nil {
		return Environment{}, err
	}
	return e, nil
}

// Environments returns a project's environments, by name. The caller has
// already checked the project.
func Environments(ctx context.Context, q db.Querier, wsID, projectID uuid.UUID) ([]Environment, error) {
	rows, err := q.Query(ctx, `select `+envCols+` from environments where workspace_id = $1 and project_id = $2 order by lower(name)`, wsID, projectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Environment, error) { return scanEnv(r) })
}
