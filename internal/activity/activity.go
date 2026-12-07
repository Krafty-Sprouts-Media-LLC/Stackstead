// Package activity stores and lists the audit log: every change, who or what
// made it (a person, the assistant, an MCP client, GitHub, the scheduler), and when.
package activity

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Entry is one Activity record. WorkspaceID is nil for installation-level events.
type Entry struct {
	WorkspaceID *uuid.UUID
	ActorKind   string
	ActorID     *uuid.UUID
	ActorLabel  string
	Action      string
	TargetKind  string
	TargetID    string
	Summary     string
	Tag         string
	Detail      map[string]any
}

// Row is a stored Entry with its id and time.
type Row struct {
	Entry
	ID int64
	At time.Time
}

// Filter narrows a listing. Before is an id cursor for paging (exclusive).
type Filter struct {
	ActorKind string
	Limit     int
	Before    int64
	// Actions keeps only entries whose action matches one of these SQL LIKE
	// patterns (platform.update%); none keeps every entry.
	Actions []string
}

// actions is the patterns as the query takes them: never a nil array.
func actions(p []string) []string {
	if p == nil {
		return []string{}
	}
	return p
}

// ClampLimit applies the default (100) and maximum (500) page size.
func ClampLimit(n int) int {
	switch {
	case n <= 0:
		return 100
	case n > 500:
		return 500
	}
	return n
}

// Insert writes one entry. Use the action's transaction so the change and its
// record commit together.
func Insert(ctx context.Context, q db.Querier, e Entry) error {
	detail := e.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("encode activity detail: %w", err)
	}
	_, err = q.Exec(ctx,
		`insert into activity (workspace_id, actor_kind, actor_id, actor_label, action, target_kind, target_id, summary, tag, detail)
		 values ($1, $2, $3, $4, $5, nullif($6, ''), nullif($7, ''), $8, nullif($9, ''), $10)`,
		e.WorkspaceID, e.ActorKind, e.ActorID, e.ActorLabel, e.Action, e.TargetKind, e.TargetID, e.Summary, e.Tag, raw)
	return err
}

// List returns one workspace's entries, newest first.
func List(ctx context.Context, q db.Querier, wsID uuid.UUID, f Filter) ([]Row, error) {
	return list(ctx, q, "workspace_id = $1", wsID, f)
}

// ListInstance returns installation-level entries (no workspace), newest first.
func ListInstance(ctx context.Context, q db.Querier, f Filter) ([]Row, error) {
	return list(ctx, q, "workspace_id is null and $1::uuid is null", nil, f)
}

func list(ctx context.Context, q db.Querier, scope string, wsID any, f Filter) ([]Row, error) {
	rows, err := q.Query(ctx, `
		select id, at, workspace_id, actor_kind, actor_id, actor_label, action,
		       coalesce(target_kind, ''), coalesce(target_id, ''), summary, coalesce(tag, ''), detail
		from activity
		where `+scope+`
		  and ($2 = '' or actor_kind = $2)
		  and ($3 = 0 or id < $3)
		  and (cardinality($5::text[]) = 0 or action like any($5::text[]))
		order by id desc
		limit $4`, wsID, f.ActorKind, f.Before, ClampLimit(f.Limit), actions(f.Actions))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Row, error) {
		var x Row
		var raw []byte
		err := r.Scan(&x.ID, &x.At, &x.WorkspaceID, &x.ActorKind, &x.ActorID, &x.ActorLabel, &x.Action,
			&x.TargetKind, &x.TargetID, &x.Summary, &x.Tag, &raw)
		if err == nil && len(raw) > 0 {
			err = json.Unmarshal(raw, &x.Detail)
		}
		return x, err
	})
}

// thingQueries read the name of a kind of target from its own table: each
// takes the ids ($1) and the workspace ($2) and returns (id, name). A
// deployment is named by its first service, which its summary names too
// ("Started a deploy of Teme").
var thingQueries = map[string]string{
	"service":     `select id, name from services where id = any($1) and workspace_id = $2`,
	"server":      `select id, name from servers where id = any($1) and workspace_id = $2`,
	"project":     `select id, name from projects where id = any($1) and workspace_id = $2`,
	"environment": `select id, name from environments where id = any($1) and workspace_id = $2`,
	"domain":      `select id, host from domains where id = any($1) and workspace_id = $2`,
	"deployment": `select d.id, s.name from deployments d join services s on s.id = coalesce(d.service_ids[1], d.service_id)
		where d.id = any($1) and d.workspace_id = $2`,
}

// Things returns, for each row whose target still exists, the target's name:
// the thing the entry acted on, which the dashboard writes in bold inside the
// summary. It only reads, so it also names old entries. A target that is gone
// or is of a kind without a name of its own has no entry.
func Things(ctx context.Context, q db.Querier, ws uuid.UUID, rows []Row) (map[int64]string, error) {
	ids := map[string][]uuid.UUID{}
	for _, x := range rows {
		if _, ok := thingQueries[x.TargetKind]; !ok {
			continue
		}
		if id, err := uuid.Parse(x.TargetID); err == nil {
			ids[x.TargetKind] = append(ids[x.TargetKind], id)
		}
	}
	names := map[string]string{} // kind/id to name
	for kind, list := range ids {
		found, err := q.Query(ctx, thingQueries[kind], list, ws)
		if err != nil {
			return nil, err
		}
		for found.Next() {
			var id uuid.UUID
			var name string
			if err := found.Scan(&id, &name); err != nil {
				found.Close()
				return nil, err
			}
			names[kind+"/"+id.String()] = name
		}
		if err := found.Err(); err != nil {
			return nil, err
		}
	}
	out := map[int64]string{}
	for _, x := range rows {
		if n, ok := names[x.TargetKind+"/"+x.TargetID]; ok {
			out[x.ID] = n
		}
	}
	return out, nil
}
