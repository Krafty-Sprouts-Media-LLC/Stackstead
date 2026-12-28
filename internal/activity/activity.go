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
	// Limited keeps, for a member who sees only some apps, the entries about
	// the apps in Projects and about the workspace itself: never another
	// app's, nor a grouped backup alert that names other apps.
	Limited  bool
	Projects []uuid.UUID
}

// workspaceKinds are the kinds of entry about the workspace itself, which
// every member reads. Any kind not here and not tied to an app is left out
// for a limited member: unknown is not shown.
var workspaceKinds = []string{"workspace", "member", "user", "invite", "token", "installation", "github_app", "integration",
	"backup-storage", "backup-policy", "backup-key-change", "notification-channel", "notification-mail", "notification-choice",
	"instance", "limit"}

// limitedScope is the condition for a limited member's entries ($6 the
// workspace kinds, $7 the projects they see): each kind tied to an app is
// joined to it, a server's entry shows when they run something on it.
const limitedScope = ` and (not $8::boolean or a.target_kind = any($6::text[])
	or (a.target_kind = 'project' and a.target_id = any($7::uuid[]::text[]))
	or (a.target_kind = 'service' and exists (select 1 from services s join environments e on e.id = s.environment_id
		where s.id::text = a.target_id and e.project_id = any($7)))
	or (a.target_kind = 'environment' and exists (select 1 from environments e where e.id::text = a.target_id and e.project_id = any($7)))
	or (a.target_kind = 'deployment' and exists (select 1 from deployments d join environments e on e.id = d.environment_id
		where d.id::text = a.target_id and e.project_id = any($7)))
	or (a.target_kind = 'domain' and exists (select 1 from domains m join services s on s.id = m.service_id join environments e on e.id = s.environment_id
		where m.id::text = a.target_id and e.project_id = any($7)))
	or (a.target_kind = 'group' and exists (select 1 from deploy_groups g join environments e on e.id = g.environment_id
		where g.id::text = a.target_id and e.project_id = any($7)))
	or (a.target_kind = 'project-note' and exists (select 1 from project_notes n where n.id::text = a.target_id and n.project_id = any($7)))
	or (a.target_kind = 'variable' and exists (select 1 from variables v join environments e on e.id = v.environment_id
		where v.id::text = a.target_id and e.project_id = any($7)))
	or (a.target_kind = 'server' and coalesce(a.detail->>'kind', '') <> 'backup-group'
		and exists (select 1 from environments e where e.server_id::text = a.target_id and e.project_id = any($7))))`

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
		from activity a
		where `+scope+`
		  and ($2 = '' or actor_kind = $2)
		  and ($3 = 0 or id < $3)
		  and (cardinality($5::text[]) = 0 or action like any($5::text[]))`+limitedScope+`
		order by id desc
		limit $4`, wsID, f.ActorKind, f.Before, ClampLimit(f.Limit), actions(f.Actions), workspaceKinds, projectsOf(f.Projects), f.Limited)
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

// App is the app an entry is about (#2514): several apps may each have a part
// called web. Part is the part's name when the entry is about one; Copy is
// the copy's, when it is not the app's production.
type App struct {
	Name string `json:"name"`
	Part string `json:"part,omitempty"`
	Copy string `json:"copy,omitempty"`
}

// appOf are the columns of App for a part s, of the copy e of the app p.
const appOf = `, p.name, s.name, case when e.id is distinct from p.production_env_id then e.name else '' end`

var appQueries = map[string]string{
	"service": `select s.id` + appOf + ` from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where s.id = any($1) and s.workspace_id = $2`,
	"domain": `select d.id` + appOf + ` from domains d join services s on s.id = d.service_id join environments e on e.id = s.environment_id
		join projects p on p.id = e.project_id where d.id = any($1) and d.workspace_id = $2`,
	"deployment": `select d.id` + appOf + ` from deployments d join services s on s.id = coalesce(d.service_ids[1], d.service_id)
		join environments e on e.id = s.environment_id join projects p on p.id = e.project_id where d.id = any($1) and d.workspace_id = $2`,
	"environment": `select e.id, p.name, '', case when e.id is distinct from p.production_env_id then e.name else '' end
		from environments e join projects p on p.id = e.project_id where e.id = any($1) and e.workspace_id = $2`,
	"variable": `select v.id, p.name, coalesce(s.name, ''), case when e.id is distinct from p.production_env_id then e.name else '' end
		from variables v join environments e on e.id = v.environment_id join projects p on p.id = e.project_id
		left join services s on s.id = v.service_id where v.id = any($1) and e.workspace_id = $2`,
	"project": `select id, name, '', '' from projects where id = any($1) and workspace_id = $2`,
}

// Apps returns the app each row is about, for the rows about one that still
// exists. It only reads, so it also names old entries. A row whose own target
// is gone (a removed address) is placed by the part its detail names, when it
// names one (serviceId).
func Apps(ctx context.Context, q db.Querier, ws uuid.UUID, rows []Row) (map[int64]App, error) {
	type target struct {
		kind string
		id   uuid.UUID
	}
	ids := map[string][]uuid.UUID{}
	of := map[int64][]target{} // where to look, best first
	add := func(row int64, kind, raw string) {
		id, err := uuid.Parse(raw)
		if _, ok := appQueries[kind]; !ok || err != nil {
			return
		}
		ids[kind] = append(ids[kind], id)
		of[row] = append(of[row], target{kind, id})
	}
	for _, x := range rows {
		add(x.ID, x.TargetKind, x.TargetID)
		if svc, ok := x.Detail["serviceId"].(string); ok {
			add(x.ID, "service", svc)
		}
	}
	apps := map[target]App{}
	for kind, list := range ids {
		found, err := q.Query(ctx, appQueries[kind], list, ws)
		if err != nil {
			return nil, err
		}
		for found.Next() {
			var id uuid.UUID
			var a App
			if err := found.Scan(&id, &a.Name, &a.Part, &a.Copy); err != nil {
				found.Close()
				return nil, err
			}
			apps[target{kind, id}] = a
		}
		if err := found.Err(); err != nil {
			return nil, err
		}
	}
	out := map[int64]App{}
	for row, targets := range of {
		for _, t := range targets {
			if a, ok := apps[t]; ok {
				out[row] = a
				break
			}
		}
	}
	return out, nil
}

// projectsOf is the projects as the query takes them: never a nil array.
func projectsOf(p []uuid.UUID) []uuid.UUID {
	if p == nil {
		return []uuid.UUID{}
	}
	return p
}
