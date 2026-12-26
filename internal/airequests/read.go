package airequests

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
)

// readCompose gives the names of a Compose file's services, and which are
// databases Stackstead can run.
func readCompose(ctx context.Context, file string) (parts, dbs []string, err error) {
	p, err := compose.Plan(ctx, []byte(file), nil)
	if err != nil {
		return nil, nil, actions.Invalid(err.Error())
	}
	for _, s := range p.Services {
		parts = append(parts, s.Name)
	}
	for _, d := range p.Databases {
		dbs = append(dbs, d.Name)
	}
	return parts, dbs, nil
}

// buildLimits are what builds may use on a server now.
func buildLimits(ctx context.Context, tx pgx.Tx, ws, id uuid.UUID) (servers.BuildLimits, error) {
	var s servers.Server
	var saved []byte
	if err := tx.QueryRow(ctx, `select coalesce(cpu_count, 0), coalesce(mem_total_bytes, 0), coalesce(disk_total_bytes, 0), build_limits from servers where workspace_id = $1 and id = $2`,
		ws, id).Scan(&s.CPUCount, &s.MemTotalBytes, &s.DiskTotalBytes, &saved); err != nil {
		return servers.BuildLimits{}, err
	}
	if len(saved) > 0 {
		if err := json.Unmarshal(saved, &s.SavedBuildLimits); err != nil {
			return servers.BuildLimits{}, err
		}
	}
	return servers.EffectiveBuildLimits(s), nil
}
