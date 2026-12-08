package deploys

import (
	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// KeptConverted names, of ids, the MariaDB/MySQL app parts that became a
// managed database and are kept held stopped for their backups (#1532,
// #1535), with the managed database each became. Such a part does not run
// again (#1558): the apps' variables name the new database, so it would
// only take writes from something with its old host written in, outside
// the managed database. A rollback to its settings from before the
// conversion would start it, as they hold no "paused". One a person
// started again on purpose (no longer held) is theirs, and deploys.
func KeptConverted(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select s.id, coalesce(c.detail->>'newName', '') from services s
		join mysql_conversions c on c.part_id = s.id and c.workspace_id = s.workspace_id and c.kind = 'convert' and c.state = 'passed'
		where s.id = any($1) and coalesce((s.settings->>'paused')::boolean, false)
		order by c.started_at`, ids) // the newest conversion names it last (#1563 item 3)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// keptRefusal is what a deploy of a kept converted part says.
func keptRefusal(part, became string) error {
	if became == "" {
		became = "a managed database"
	} else {
		became = "the managed database " + became
	}
	return actions.Invalid(part + " became " + became + ". It is kept stopped for its backups and does not run; deploy " +
		"the managed database instead.")
}

// refuseKeptDirect refuses a deploy (or rollback) asked of one kept
// converted part itself, before it is widened to its deploy group.
func refuseKeptDirect(ctx context.Context, q db.Querier, req Request) error {
	if req.ServiceID == nil {
		return nil
	}
	kept, err := KeptConverted(ctx, q, []uuid.UUID{*req.ServiceID})
	if err != nil {
		return err
	}
	became, ok := kept[*req.ServiceID]
	if !ok {
		return nil
	}
	s, err := services.Get(ctx, q, req.Actor, req.WorkspaceID, *req.ServiceID)
	if err != nil {
		return err
	}
	return keptRefusal(s.Name, became)
}

// leaveKeptOut takes kept converted parts out of a group, app or staged
// deploy, which goes on with the rest. A deploy of nothing else is refused.
func leaveKeptOut(ctx context.Context, q db.Querier, svcs []services.Service) ([]services.Service, error) {
	ids := make([]uuid.UUID, 0, len(svcs))
	for _, s := range svcs {
		ids = append(ids, s.ID)
	}
	kept, err := KeptConverted(ctx, q, ids)
	if err != nil || len(kept) == 0 {
		return svcs, err
	}
	out := make([]services.Service, 0, len(svcs))
	var first services.Service
	for _, s := range svcs {
		if _, ok := kept[s.ID]; ok {
			if first.Name == "" {
				first = s
			}
			continue
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, keptRefusal(first.Name, kept[first.ID])
	}
	return out, nil
}
