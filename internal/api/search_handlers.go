// Searching a workspace (the dashboard's "Find anything"): services,
// databases, projects, servers, addresses, deployments, people and the
// names of variables, grouped, at most five of each, and only what the
// caller may see. A variable's value is never searched or returned.
package api

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/links"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// searchEach is how many items each group returns; its total counts all.
const searchEach = 5

var commitLike = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

func (s *server) mountSearch(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/workspaces/{ws}/search", s.requireAuth(s.requireWorkspace(s.search)))
	h("GET /api/v1/workspaces/{ws}/environments/{id}/on-server", s.requireAuth(s.requireWorkspace(s.onServer)))
}

// envPlace is where an environment sits, for the caller's visible projects.
type envPlace struct {
	projectID      uuid.UUID
	project, envNm string
	production     bool // the app's production copy, by its stored mark
}

// visibleEnvironments returns the environments of the projects the actor may
// see, with their project, and the projects themselves.
func (s *server) visibleEnvironments(ctx context.Context, actor actions.Actor, ws uuid.UUID) (map[uuid.UUID]envPlace, []uuid.UUID, []projects.Project, error) {
	list, err := projects.List(ctx, s.Pool, actor, ws)
	if err != nil {
		return nil, nil, nil, err
	}
	where := map[uuid.UUID]envPlace{}
	ids := []uuid.UUID{}
	names := map[uuid.UUID]string{}
	pids := make([]uuid.UUID, 0, len(list))
	for _, p := range list {
		names[p.ID] = p.Name
		pids = append(pids, p.ID)
	}
	// One query for every visible project's environments.
	rows, err := s.Pool.Query(ctx, `select e.id, e.project_id, e.name, e.id is not distinct from p.production_env_id
		from environments e join projects p on p.id = e.project_id
		where e.workspace_id = $1 and e.project_id = any($2) order by e.created_at`, ws, pids)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, pid uuid.UUID
		var name string
		var prod bool
		if err := rows.Scan(&id, &pid, &name, &prod); err != nil {
			return nil, nil, nil, err
		}
		where[id] = envPlace{pid, names[pid], name, prod}
		ids = append(ids, id)
	}
	return where, ids, list, rows.Err()
}

type searchItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
	State string `json:"state,omitempty"`
	To    string `json:"to"`
}

type searchGroup struct {
	Kind  string       `json:"kind"`
	Total int          `json:"total"`
	Items []searchItem `json:"items"`
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	ctx, ws := r.Context(), workspaceFrom(r)
	// Setup (domains, variables) is for developers and above: a viewer is
	// never offered a variable, and an address opens its service's overview.
	setup := actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if n := utf8.RuneCountInString(q); n < 2 || n > 100 {
		WriteError(w, invalid("Type at least 2 and at most 100 characters to search."), s.Logf)
		return
	}
	where, envIDs, list, err := s.visibleEnvironments(ctx, actorFrom(r), ws)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	base := "/w/" + ws.String()
	// A part is a tab of its app, with its environment and the part chosen.
	partTo := func(env, svc uuid.UUID, tab string) string {
		at := where[env]
		v := url.Values{"env": {at.envNm}}
		p := base + "/projects/" + at.projectID.String()
		if tab != "" {
			p += "/" + tab
			v.Set("part", svc.String())
		}
		return p + "?" + v.Encode()
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
	lower := strings.ToLower(q)
	groups := []searchGroup{}
	looked := map[string]int{"projects": len(list)}
	var exact map[string]string

	// An ID, or a name met on a server (#2493), before names that hold the same letters.
	all, _, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ids, err := s.byID(ctx, ws, q, where, all, setup)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	groups = append(groups, ids)

	// Services and databases, the name that starts with the query first.
	for _, kind := range []string{"app", "database"} {
		g := searchGroup{Kind: map[string]string{"app": "services", "database": "databases"}[kind], Items: []searchItem{}}
		rows, err := s.Pool.Query(ctx, `select id, environment_id, name, status, count(*) over ()
			from services where workspace_id = $1 and kind = $2 and environment_id = any($3) and restore_of is null and name ilike $4
			order by (lower(name) like $5 || '%') desc, lower(name) limit $6`, ws, kind, envIDs, like, lower, searchEach)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		for rows.Next() {
			var id, env uuid.UUID
			var name, status string
			if rows.Scan(&id, &env, &name, &status, &g.Total) == nil {
				at, to := where[env], partTo(env, id, "deployments")
				if kind == "database" {
					// A database is a part of its app (ruling 2026-11-24): its
					// settings tab, or its metrics for a viewer, who has no settings.
					tab := "metrics"
					if setup {
						tab = "settings"
					}
					to = partTo(env, id, tab)
				}
				g.Items = append(g.Items, searchItem{id.String(), name, at.project + " · " + at.envNm, status, to})
			}
		}
		rows.Close()
		groups = append(groups, g)
	}

	// Projects, from the visible list.
	pg := searchGroup{Kind: "projects", Items: []searchItem{}}
	for _, p := range list {
		if strings.Contains(strings.ToLower(p.Name), lower) {
			pg.Total++
			if len(pg.Items) < searchEach {
				pg.Items = append(pg.Items, searchItem{ID: p.ID.String(), Label: p.Name, Hint: "Project", To: base + "/projects/" + p.ID.String()})
			}
		}
	}
	groups = append(groups, pg)

	// Servers, by name or host name; a whole name opens it at once.
	sg := searchGroup{Kind: "servers", Items: []searchItem{}}
	rows, err := s.Pool.Query(ctx, `select id, name, coalesce(hostname, ''), count(*) over ()
		from servers where workspace_id = $1 and removed_at is null and (name ilike $2 or hostname ilike $2)
		order by lower(name) limit $3`, ws, like, searchEach)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for rows.Next() {
		var id uuid.UUID
		var name, host string
		if rows.Scan(&id, &name, &host, &sg.Total) == nil {
			sg.Items = append(sg.Items, searchItem{ID: id.String(), Label: name, Hint: host, To: base + "/servers/" + id.String()})
			if strings.EqualFold(name, q) || strings.EqualFold(host, q) {
				exact = map[string]string{"kind": "server", "id": id.String(), "to": base + "/servers/" + id.String()}
			}
		}
	}
	rows.Close()
	groups = append(groups, sg)

	// Addresses: a service's own domains; a whole address opens its service.
	ag := searchGroup{Kind: "addresses", Items: []searchItem{}}
	rows, err = s.Pool.Query(ctx, `select d.host, sv.id, sv.environment_id, sv.name, count(*) over ()
		from domains d join services sv on sv.id = d.service_id
		where d.workspace_id = $1 and sv.environment_id = any($2) and sv.restore_of is null and d.host ilike $3
		order by lower(d.host) limit $4`, ws, envIDs, like, searchEach)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for rows.Next() {
		var host, name string
		var svc, env uuid.UUID
		if rows.Scan(&host, &svc, &env, &name, &ag.Total) == nil {
			to := partTo(env, svc, "deployments")
			if setup {
				to = partTo(env, svc, "domains")
			}
			ag.Items = append(ag.Items, searchItem{ID: svc.String(), Label: host, Hint: name, To: to})
			if strings.EqualFold(host, q) {
				exact = map[string]string{"kind": "address", "id": svc.String(), "to": to}
			}
		}
	}
	rows.Close()
	groups = append(groups, ag)

	// Deployments, by commit or by its message; a commit opens the newest.
	dg := searchGroup{Kind: "deployments", Items: []searchItem{}}
	isCommit := commitLike.MatchString(lower)
	rows, err = s.Pool.Query(ctx, `select d.id, coalesce(d.commit_sha, ''), d.commit_message, d.tag, d.status,
			coalesce((select name from services where id = d.service_ids[1]), ''), count(*) over ()
		from deployments d where d.workspace_id = $1 and d.environment_id = any($2)
		and (d.commit_message ilike $3 or ($4 and d.commit_sha like $5 || '%'))
		order by d.created_at desc limit $6`, ws, envIDs, like, isCommit, lower, searchEach)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for rows.Next() {
		var id uuid.UUID
		var sha, msg, tag, status, svc string
		if rows.Scan(&id, &sha, &msg, &tag, &status, &svc, &dg.Total) == nil {
			label, short := msg, tag
			if len(sha) >= 7 {
				short = sha[:7]
			}
			if label == "" {
				label = "Deployed " + short
			}
			to := base + "/deployments/" + id.String()
			dg.Items = append(dg.Items, searchItem{id.String(), label, strings.Trim(short+" · "+svc, " ·"), status, to})
			if isCommit && strings.HasPrefix(sha, lower) && exact == nil {
				exact = map[string]string{"kind": "deployment", "id": id.String(), "to": to}
			}
		}
	}
	rows.Close()
	groups = append(groups, dg)

	// People: members of the workspace, by email.
	mg := searchGroup{Kind: "people", Items: []searchItem{}}
	rows, err = s.Pool.Query(ctx, `select u.id, u.email, m.role, count(*) over ()
		from memberships m join users u on u.id = m.user_id
		where m.workspace_id = $1 and u.email ilike $2 order by lower(u.email) limit $3`, ws, like, searchEach)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for rows.Next() {
		var id uuid.UUID
		var email, role string
		if rows.Scan(&id, &email, &role, &mg.Total) == nil {
			mg.Items = append(mg.Items, searchItem{ID: id.String(), Label: email, Hint: role, To: base + "/settings/people"})
		}
	}
	rows.Close()
	groups = append(groups, mg)

	// Variables: names only. A deleted one (next is null) is not found. Not
	// for viewers, who may not open a service's or project's variables.
	vg := searchGroup{Kind: "variables", Items: []searchItem{}}
	if setup {
		rows, err = s.Pool.Query(ctx, `select v.name, v.environment_id, v.service_id, coalesce(sv.name, ''), count(*) over ()
			from variables v left join services sv on sv.id = v.service_id
			where v.workspace_id = $1 and v.environment_id = any($2) and v.next is not null and v.name ilike $3
			order by lower(v.name) limit $4`, ws, envIDs, like, searchEach)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		for rows.Next() {
			var name, svcName string
			var env uuid.UUID
			var svc *uuid.UUID
			if rows.Scan(&name, &env, &svc, &svcName, &vg.Total) == nil {
				at := where[env]
				it := searchItem{ID: name, Label: name, Hint: "Shared in " + at.project + " · " + at.envNm,
					To: base + "/projects/" + at.projectID.String() + "/variables?" + url.Values{"env": {at.envNm}}.Encode()}
				if svc != nil {
					it.ID, it.Hint, it.To = svc.String()+"/"+name, svcName, partTo(env, *svc, "variables")
				}
				vg.Items = append(vg.Items, it)
			}
		}
		rows.Close()
	}
	groups = append(groups, vg)

	for _, kind := range []struct{ name, sql string }{
		{"services", `select count(*) from services where workspace_id = $1 and environment_id = any($2) and restore_of is null`},
		{"deployments", `select count(*) from deployments where workspace_id = $1 and environment_id = any($2)`},
	} {
		var n int
		_ = s.Pool.QueryRow(ctx, kind.sql, ws, envIDs).Scan(&n)
		looked[kind.name] = n
	}
	var servers, people int
	_ = s.Pool.QueryRow(ctx, `select count(*) from servers where workspace_id = $1 and removed_at is null`, ws).Scan(&servers)
	_ = s.Pool.QueryRow(ctx, `select count(*) from memberships where workspace_id = $1`, ws).Scan(&people)
	looked["servers"], looked["people"] = servers, people

	// Links are written with ids; the dashboard's addresses use names (issue 453).
	for gi := range groups {
		for ii := range groups[gi].Items {
			groups[gi].Items[ii].To = links.Named(ctx, s.Pool, groups[gi].Items[ii].To)
		}
	}
	out := map[string]any{"query": q, "groups": groups, "looked": looked}
	if exact != nil {
		exact["to"] = links.Named(ctx, s.Pool, exact["to"])
		out["exact"] = exact
	}
	writeJSON(w, 200, out)
}
