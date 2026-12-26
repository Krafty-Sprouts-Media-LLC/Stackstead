package deploys

// Test copies (Phase 4, restore): a hidden service (services.restore_of set)
// that runs what a live service runs, restored from a backup, for people to
// check before anything live changes. Copies of one restore share a network
// of their own, where each carries its live service's address, so an app's
// copy reaches the database's copy by the address it already knows and never
// the live database. A copy has no schedule, no published ports and one
// replica; it is not deployed, so no release step runs.

import (
	"context"
	"maps"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// RestoreNetwork is the private network of one restore's copies.
func RestoreNetwork(restore uuid.UUID) string {
	return "ss-net-restore-" + proto.ShortID(restore.String(), 12)
}

// TestCopy is what a test copy runs: live, renamed, on the restore's network,
// with its volumes replaced by the new ones in volumes (stored -> new).
func TestCopy(live proto.DesiredService, id, name string, restore uuid.UUID, volumes map[string]string) proto.DesiredService {
	c := live
	c.ID, c.Name = id, name
	c.Network = RestoreNetwork(restore)
	c.Aliases = slices.Clone(live.Aliases)
	c.Env = maps.Clone(live.Env)
	c.Files = slices.Clone(live.Files)
	c.Volumes = make([]proto.Mount, len(live.Volumes))
	for i, m := range live.Volumes {
		c.Volumes[i] = m
		if to, ok := volumes[m.Volume]; ok {
			c.Volumes[i].Volume = to
		}
	}
	c.Ports, c.Schedule, c.Replicas = nil, "", 1
	// A copy never sends changes, so it can never write into live's
	// archive: no spool folder (Phase 9 point-in-time, design 5.3).
	c.Command = proto.ArchiveOff(live.Command)
	c.Labels = maps.Clone(live.Labels)
	if c.Labels == nil {
		c.Labels = map[string]string{}
	}
	c.Labels["stackstead.restore"] = restore.String()
	c.Auth = nil
	return c
}

// SaveRunning records what a service runs (sealed), as a deploy does; a
// restore records its test copies with it.
func SaveRunning(ctx context.Context, q db.Querier, box *secrets.Box, ws, id uuid.UUID, ds proto.DesiredService) error {
	e := &Engine{d: EngineDeps{Box: box}}
	return e.saveRunning(ctx, q, ws, id, ds)
}

// testCopies is what an environment's test copies run on serverID. A
// restore's copies run where the restore says (detail.server): a move's
// copies run on the server the environment moves to (#546).
func (e *Engine) testCopies(ctx context.Context, q db.Querier, envID, serverID uuid.UUID) ([]proto.DesiredService, error) {
	var out []proto.DesiredService
	if e.d.Box == nil {
		return out, nil
	}
	rows, err := q.Query(ctx, `select s.id from services s where s.environment_id = $1 and s.restore_of is not null and s.running_spec is not null
		and coalesce((select (r.detail->>'server')::uuid from restores r
			where r.workspace_id = s.workspace_id and r.copies ->> s.restore_of::text = s.id::text limit 1), $2) = $2
		order by s.created_at, s.id`, envID, serverID)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		ds, err := RunningOf(ctx, q, e.d.Box, id)
		if err != nil {
			return nil, err
		}
		if ds != nil {
			out = append(out, *ds)
		}
	}
	return out, nil
}

// copiesHere lists the environments on other servers whose restores run
// copies on serverID (a move's, #546).
func copiesHere(ctx context.Context, q db.Querier, serverID uuid.UUID) ([][2]uuid.UUID, error) {
	rows, err := q.Query(ctx, `select distinct e.id, e.workspace_id from services s
		join restores r on r.workspace_id = s.workspace_id and r.copies ->> s.restore_of::text = s.id::text
		join environments e on e.id = s.environment_id
		where s.restore_of is not null and s.running_spec is not null
			and (r.detail->>'server')::uuid = $1 and e.server_id is distinct from $1
		order by e.id`, serverID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) ([2]uuid.UUID, error) {
		var x [2]uuid.UUID
		err := r.Scan(&x[0], &x[1])
		return x, err
	})
}
