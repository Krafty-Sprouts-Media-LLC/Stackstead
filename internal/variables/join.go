package variables

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// JoinParts gives a part that joins a deploy group the shared values limited
// to the group's other parts, every one of them; a value limited to only
// some of them was limited by hand and is left as it is: a part added to an app is one of the app's
// parts, so it reads the app's values (Add an app limits them to its parts,
// #1242). Both what is staged and what is live take it, so nothing shows as
// waiting for the other parts. It returns the names the part reads now.
func JoinParts(ctx context.Context, q db.Querier, wsID, envID, serviceID uuid.UUID, peers []uuid.UUID) ([]string, error) {
	if len(peers) == 0 {
		return nil, nil
	}
	ids := make([]string, len(peers))
	for i, p := range peers {
		ids[i] = p.String()
	}
	me := serviceID.String()
	rows, err := q.Query(ctx, `update variables v
		set next = jsonb_set(v.next, '{limitedTo}', (v.next->'limitedTo') || to_jsonb($3::text)),
		    live = case when v.live is not null and v.live ? 'limitedTo' and v.live->'limitedTo' @> to_jsonb($4::text[]) and not v.live->'limitedTo' ? $3
		                then jsonb_set(v.live, '{limitedTo}', (v.live->'limitedTo') || to_jsonb($3::text)) else v.live end
		where v.workspace_id = $1 and v.environment_id = $2 and v.service_id is null and v.next is not null
		  and jsonb_typeof(v.next->'limitedTo') = 'array' and v.next->'limitedTo' @> to_jsonb($4::text[]) and not v.next->'limitedTo' ? $3
		returning v.name`, wsID, envID, me, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
