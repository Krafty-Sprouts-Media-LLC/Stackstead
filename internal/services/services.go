// Package services stores apps and databases, the deploy groups that move
// several services to one version together, and the actions that create and
// change them. Every read checks project access (internal/projects).
package services

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

// Service kinds.
const (
	KindApp      = "app"
	KindDatabase = "database"
)

// Service is one app or database in an environment.
type Service struct {
	ID            uuid.UUID
	WorkspaceID   uuid.UUID
	EnvironmentID uuid.UUID
	ProjectID     uuid.UUID
	Kind          string
	Name          string
	GroupID       *uuid.UUID
	Image         string
	Tag           string
	Settings      Settings  // what the next deploy uses
	LiveSettings  *Settings // what runs now; nil before the first deploy
	LiveImage     string    // the image and tag running now; empty before the first deploy
	LiveTag       string
	Status        string
	CreatedAt     time.Time
	// Source is where the next deploy's image comes from: both sources,
	// and which one is active.
	Source Source
	// SourceAccessLostAt is set while GitHub no longer lets the app read
	// the Git source's repository.
	SourceAccessLostAt *time.Time
	// Protected keeps its app from being deleted until it is turned off
	// (#1034); a database starts protected.
	Protected bool
}

// Group is services that deploy together, at one version.
type Group struct {
	ID             uuid.UUID
	WorkspaceID    uuid.UUID
	EnvironmentID  uuid.UUID
	Name           string
	ImageRepo      string
	ReleaseCommand []string
	// BeforeRelease runs once before the release step; AfterDeploy once when
	// the deploy ends, whether it worked or not (#732).
	BeforeRelease []string
	AfterDeploy   []string
	// ReleasePart names the part whose image the release step runs in
	// (#1267); empty is the first part built from the repository.
	ReleasePart  string
	WatchPattern string
	WatchEvery   time.Duration
	WatchLast    string // the digest a watched fixed tag last pointed at
	// WatchChecked is when registry watching last asked the registry (#947).
	WatchChecked *time.Time
	CreatedAt    time.Time
}

const cols = `s.id, s.workspace_id, s.environment_id, e.project_id, s.kind, s.name, s.group_id, s.image, s.tag, s.settings, s.live_settings, s.status, s.created_at, coalesce(s.live_image, ''), coalesce(s.live_tag, ''), s.source, s.source_access_lost_at, s.protected`

func scan(r pgx.Row) (Service, error) {
	var s Service
	var settings []byte
	var live, source []byte
	err := r.Scan(&s.ID, &s.WorkspaceID, &s.EnvironmentID, &s.ProjectID, &s.Kind, &s.Name, &s.GroupID, &s.Image, &s.Tag, &settings, &live, &s.Status, &s.CreatedAt, &s.LiveImage, &s.LiveTag, &source, &s.SourceAccessLostAt, &s.Protected)
	if errors.Is(err, pgx.ErrNoRows) {
		return Service{}, projects.ErrNotFound
	}
	if err != nil {
		return Service{}, err
	}
	s.Settings = Defaults()
	if err := json.Unmarshal(settings, &s.Settings); err != nil {
		return Service{}, err
	}
	if live != nil {
		ls := Defaults()
		if err := json.Unmarshal(live, &ls); err != nil {
			return Service{}, err
		}
		s.LiveSettings = &ls
	}
	if err := json.Unmarshal(source, &s.Source); err != nil {
		return Service{}, err
	}
	s.Source = s.Source.filled(s.Image, s.Tag)
	return s, nil
}

// Get returns one service in a project the person may see.
func Get(ctx context.Context, q db.Querier, a actions.Actor, wsID, id uuid.UUID) (Service, error) {
	s, err := scan(q.QueryRow(ctx, `select `+cols+` from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and s.id = $2`, wsID, id))
	if err != nil {
		return Service{}, err
	}
	if err := projects.Can(ctx, q, a, wsID, s.ProjectID); err != nil {
		return Service{}, err
	}
	return s, nil
}

// InEnvironment returns an environment's services, by name, leaving out test
// copies made by a restore (restore_of set). The caller has already checked
// the environment.
func InEnvironment(ctx context.Context, q db.Querier, wsID, envID uuid.UUID) ([]Service, error) {
	rows, err := q.Query(ctx, `select `+cols+` from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and s.environment_id = $2 and s.restore_of is null order by lower(s.name)`, wsID, envID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Service, error) { return scan(r) })
}

// OnServer returns every service of every workspace with an environment on
// a server, test copies included (#227: what names a volume there). An
// environment moved away from the server counts until 30 days after its
// move ended, as its volumes there are the way back (design 0018).
func OnServer(ctx context.Context, q db.Querier, serverID uuid.UUID) ([]Service, error) {
	rows, err := q.Query(ctx, `select `+cols+` from services s join environments e on e.id = s.environment_id
		where e.server_id = $1 or e.id in (select m.environment_id from moves m where m.from_server = $1
			and (m.ended_at is null or m.ended_at > now() - interval '30 days'))
		order by s.created_at`, serverID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Service, error) { return scan(r) })
}

// InGroup returns a deploy group's services, by name.
func InGroup(ctx context.Context, q db.Querier, wsID, groupID uuid.UUID) ([]Service, error) {
	rows, err := q.Query(ctx, `select `+cols+` from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and s.group_id = $2 and s.restore_of is null order by lower(s.name)`, wsID, groupID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Service, error) { return scan(r) })
}

const groupCols = `id, workspace_id, environment_id, name, image_repo, coalesce(release_command, '{}'), coalesce(before_release, '{}'), coalesce(after_deploy, '{}'), coalesce(release_part, ''), coalesce(watch_pattern, ''), watch_every, coalesce(watch_last, ''), watch_checked_at, created_at`

func scanGroup(r pgx.Row) (Group, error) {
	var g Group
	err := r.Scan(&g.ID, &g.WorkspaceID, &g.EnvironmentID, &g.Name, &g.ImageRepo, &g.ReleaseCommand, &g.BeforeRelease, &g.AfterDeploy, &g.ReleasePart, &g.WatchPattern, &g.WatchEvery, &g.WatchLast, &g.WatchChecked, &g.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Group{}, projects.ErrNotFound
	}
	return g, err
}

// GetGroup returns one deploy group in a project the person may see.
func GetGroup(ctx context.Context, q db.Querier, a actions.Actor, wsID, id uuid.UUID) (Group, error) {
	g, err := scanGroup(q.QueryRow(ctx, `select `+groupCols+` from deploy_groups where workspace_id = $1 and id = $2`, wsID, id))
	if err != nil {
		return Group{}, err
	}
	if _, err := projects.GetEnvironment(ctx, q, a, wsID, g.EnvironmentID); err != nil {
		return Group{}, err
	}
	return g, nil
}

// Groups returns an environment's deploy groups, by name.
func Groups(ctx context.Context, q db.Querier, wsID, envID uuid.UUID) ([]Group, error) {
	rows, err := q.Query(ctx, `select `+groupCols+` from deploy_groups where workspace_id = $1 and environment_id = $2 order by lower(name)`, wsID, envID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Group, error) { return scanGroup(r) })
}
