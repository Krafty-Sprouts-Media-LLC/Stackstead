package variables

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// JoinGroup gives a part that joins a deploy group the app's values (those
// Add an app saved, marked ForApp) limited to the group's other parts: a part
// in the app's group is one of the app's parts (#1242). Both what is staged
// and what is live take it, so nothing shows as waiting for the other parts;
// the part itself gets them with its next deploy.
//
// Any other shared value limited to some of the group's parts was limited by
// a person, perhaps a secret: it is not widened (#1244). could names them, so
// the person can choose (variable.share_with). reads names what it now reads.
func JoinGroup(ctx context.Context, q db.Querier, wsID, envID, serviceID, groupID uuid.UUID) (reads, could []string, err error) {
	var peers []string
	if err := q.QueryRow(ctx, `select coalesce(array_agg(id::text), '{}') from services
		where workspace_id = $1 and environment_id = $2 and group_id = $3 and id <> $4`, wsID, envID, groupID, serviceID).Scan(&peers); err != nil {
		return nil, nil, err
	}
	if len(peers) == 0 {
		return nil, nil, nil
	}
	me := serviceID.String()
	reads, err = names(ctx, q, `update variables v
		set next = jsonb_set(v.next, '{limitedTo}', (v.next->'limitedTo') || to_jsonb($3::text)),
		    live = case when jsonb_typeof(v.live->'limitedTo') = 'array' and v.live->'limitedTo' ?| $4::text[] and not v.live->'limitedTo' ? $3
		                then jsonb_set(v.live, '{limitedTo}', (v.live->'limitedTo') || to_jsonb($3::text)) else v.live end
		where v.workspace_id = $1 and v.environment_id = $2 and v.service_id is null and v.next is not null
		  and coalesce((v.next->>'forApp')::boolean, false)
		  and jsonb_typeof(v.next->'limitedTo') = 'array' and v.next->'limitedTo' ?| $4::text[] and not v.next->'limitedTo' ? $3
		returning v.name`, wsID, envID, me, peers)
	if err != nil {
		return nil, nil, err
	}
	could, err = names(ctx, q, `select v.name from variables v
		where v.workspace_id = $1 and v.environment_id = $2 and v.service_id is null and v.next is not null
		  and not coalesce((v.next->>'forApp')::boolean, false)
		  and jsonb_typeof(v.next->'limitedTo') = 'array' and v.next->'limitedTo' ?| $4::text[] and not v.next->'limitedTo' ? $3`, wsID, envID, me, peers)
	if err != nil {
		return nil, nil, err
	}
	return reads, could, nil
}

// LeaveApp takes a part that leaves its deploy group off the app's values
// (ForApp), staged and live, and returns their names: it is no longer one of
// the app's parts (#1244). It gives them up with its next deploy. A value it
// is the only part listed for is left as it is, since an empty list would
// give it to every part, and is named in kept, so the person is told it still
// reads it (#1249). Values a person gave it by hand stay.
func LeaveApp(ctx context.Context, q db.Querier, wsID, envID, serviceID uuid.UUID) (dropped, kept []string, err error) {
	kept, err = names(ctx, q, `select v.name from variables v
		where v.workspace_id = $1 and v.environment_id = $2 and v.service_id is null and v.next is not null
		  and coalesce((v.next->>'forApp')::boolean, false)
		  and jsonb_typeof(v.next->'limitedTo') = 'array' and v.next->'limitedTo' = jsonb_build_array($3::text)`, wsID, envID, serviceID.String())
	if err != nil {
		return nil, nil, err
	}
	dropped, err = names(ctx, q, `update variables v
		set next = jsonb_set(v.next, '{limitedTo}', (v.next->'limitedTo') - $3::text),
		    live = case when jsonb_typeof(v.live->'limitedTo') = 'array' and v.live->'limitedTo' ? $3 and jsonb_array_length(v.live->'limitedTo') > 1
		                then jsonb_set(v.live, '{limitedTo}', (v.live->'limitedTo') - $3::text) else v.live end
		where v.workspace_id = $1 and v.environment_id = $2 and v.service_id is null and v.next is not null
		  and coalesce((v.next->>'forApp')::boolean, false)
		  and jsonb_typeof(v.next->'limitedTo') = 'array' and v.next->'limitedTo' ? $3 and jsonb_array_length(v.next->'limitedTo') > 1
		returning v.name`, wsID, envID, serviceID.String())
	return dropped, kept, err
}

// names runs a query that returns variable names, sorted, each once.
func names(ctx context.Context, q db.Querier, sql string, args ...any) ([]string, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// MoveGroup is a part moving from one deploy group to another (either may be
// none): leaving takes it off the app's values, joining gives it those of
// the group it joins. dropped leaves out what it reads again at once.
// kept names the app's values it keeps because it is the only part listed.
func MoveGroup(ctx context.Context, q db.Querier, wsID, envID, serviceID uuid.UUID, from, to *uuid.UUID) (reads, could, dropped, kept []string, err error) {
	same := from != nil && to != nil && *from == *to
	if from != nil && !same {
		if dropped, kept, err = LeaveApp(ctx, q, wsID, envID, serviceID); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	if to != nil && !same {
		if reads, could, err = JoinGroup(ctx, q, wsID, envID, serviceID, *to); err != nil {
			return nil, nil, nil, nil, err
		}
		// Joining another of the app's groups, it reads them anyway.
		kept = nil
	}
	// Moving between two of the app's groups keeps what it read: neither
	// list names it.
	left := slices.Clone(dropped)
	dropped = slices.DeleteFunc(dropped, func(n string) bool { return slices.Contains(reads, n) })
	reads = slices.DeleteFunc(reads, func(n string) bool { return slices.Contains(left, n) })
	return reads, could, dropped, kept, nil
}
