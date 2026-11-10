// Snapshot records: a PostgreSQL database's snapshots taken before a
// release step, kept on its server, and which databases and apps are linked
// to which. Taking and restoring them is the deploy engine's and the
// helper's; this is what they are told and what they remember.
package databases

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// KeepSnapshots is how many snapshots a database keeps.
const KeepSnapshots = 3

// SnapshotMaxBytes is the largest database a snapshot is taken of; a bigger
// one asks to continue without one or cancel.
const SnapshotMaxBytes = 10 << 30

// Snapshot is one snapshot of a database.
type Snapshot struct {
	ID           uuid.UUID  `json:"id"`
	WorkspaceID  uuid.UUID  `json:"-"`
	DatabaseID   uuid.UUID  `json:"databaseId"`
	DeploymentID *uuid.UUID `json:"deploymentId"`
	ServerID     uuid.UUID  `json:"serverId"`
	Path         string     `json:"-"`
	Size         int64      `json:"size"`
	SHA256       string     `json:"sha256"`
	PGVersion    string     `json:"pgVersion"`
	Commit       string     `json:"commit,omitempty"`
	TakenAt      time.Time  `json:"takenAt"`
	RemovedAt    *time.Time `json:"removedAt"`
}

// RecordSnapshot keeps a snapshot a helper took.
func RecordSnapshot(ctx context.Context, q db.Querier, s Snapshot) (uuid.UUID, error) {
	id := uuid.Must(uuid.NewV7())
	_, err := q.Exec(ctx, `insert into snapshots (id, workspace_id, database_id, deployment_id, server_id, path, size, sha256, pg_version, commit_sha, taken_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, nullif($10, ''), $11)`,
		id, s.WorkspaceID, s.DatabaseID, s.DeploymentID, s.ServerID, s.Path, s.Size, s.SHA256, s.PGVersion, s.Commit, s.TakenAt)
	return id, err
}

// SnapshotsRemoved marks the snapshots a server let go of.
func SnapshotsRemoved(ctx context.Context, q db.Querier, serverID uuid.UUID, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := q.Exec(ctx, `update snapshots set removed_at = now() where server_id = $1 and path = any($2) and removed_at is null`, serverID, paths)
	return err
}

const snapCols = `id, workspace_id, database_id, deployment_id, server_id, path, size, sha256, pg_version, coalesce(commit_sha, ''), taken_at, removed_at`

func scanSnapshot(r pgx.Row) (Snapshot, error) {
	var s Snapshot
	err := r.Scan(&s.ID, &s.WorkspaceID, &s.DatabaseID, &s.DeploymentID, &s.ServerID, &s.Path, &s.Size, &s.SHA256, &s.PGVersion, &s.Commit, &s.TakenAt, &s.RemovedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, projects.ErrNotFound
	}
	return s, err
}

// GetSnapshot returns one snapshot of the workspace.
func GetSnapshot(ctx context.Context, q db.Querier, wsID, id uuid.UUID) (Snapshot, error) {
	return scanSnapshot(q.QueryRow(ctx, `select `+snapCols+` from snapshots where workspace_id = $1 and id = $2`, wsID, id))
}

// SnapshotsOf lists a database's snapshots still kept, newest first.
func SnapshotsOf(ctx context.Context, q db.Querier, wsID, databaseID uuid.UUID) ([]Snapshot, error) {
	rows, err := q.Query(ctx, `select `+snapCols+` from snapshots where workspace_id = $1 and database_id = $2 and removed_at is null order by taken_at desc`, wsID, databaseID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Snapshot, error) { return scanSnapshot(r) })
}

// LinkedPostgres lists the PostgreSQL databases linked to any of the services.
func LinkedPostgres(ctx context.Context, q db.Querier, wsID uuid.UUID, serviceIDs []uuid.UUID) ([]services.Service, error) {
	rows, err := q.Query(ctx, `select d.id, min(l.created_at) from database_links l join services d on d.id = l.database_id
		where l.service_id = any($1) and d.workspace_id = $2 group by d.id order by 2`, serviceIDs, wsID)
	if err != nil {
		return nil, err
	}
	type link struct {
		id uuid.UUID
		at time.Time
	}
	links, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (link, error) {
		var l link
		return l, r.Scan(&l.id, &l.at)
	})
	if err != nil {
		return nil, err
	}
	var out []services.Service
	for _, l := range links {
		s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, wsID, l.id)
		if err != nil {
			continue
		}
		if d, err := Of(s); err == nil && d.Engine == Postgres {
			out = append(out, s)
		}
	}
	return out, nil
}

// LinkedApps lists the services a database is linked to.
func LinkedApps(ctx context.Context, q db.Querier, wsID, databaseID uuid.UUID) ([]services.Service, error) {
	rows, err := q.Query(ctx, `select l.service_id from database_links l join services s on s.id = l.service_id
		where l.database_id = $1 and s.workspace_id = $2 order by l.created_at`, databaseID, wsID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	var out []services.Service
	for _, id := range ids {
		if s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, wsID, id); err == nil {
			out = append(out, s)
		}
	}
	return out, nil
}
