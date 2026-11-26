// An app's map (v6): its parts in one environment, each with its state, port,
// addresses, memory and CPU now, and which part reaches which, so the app's
// page can draw the parts and the wires between them. Wires come only from
// real links (database_links with both ends in the environment shown); a part
// is reached by visitors when it has an address. Any member who sees the
// project; others get "not found".
package api

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

func (s *server) mountAppMap(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/workspaces/{ws}/projects/{id}/map", s.requireAuth(s.requireWorkspace(s.appMap)))
}

// mapEnv is an environment as the map names it.
type mapEnv struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	ServerID   uuid.UUID `json:"serverId"`
	ServerName string    `json:"serverName"`
}

// mapPart is one part of the app in the environment shown.
type mapPart struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Kind string    `json:"kind"`
	// Role is what the part does, for the map's icons and layers: web, worker,
	// job or database. Derived from its kind, its port and its schedule.
	Role       string      `json:"role"`
	Replicas   int         `json:"replicas"`
	Status     string      `json:"status"`
	Port       int         `json:"port"`
	Public     bool        `json:"public"`
	Domains    []string    `json:"domains"`
	MemBytes   int64       `json:"memBytes"`
	LimitBytes int64       `json:"limitBytes"`
	CPUPct     *float64    `json:"cpuPct"`
	Reaches    []uuid.UUID `json:"reaches"`
}

func (s *server) appMap(w http.ResponseWriter, r *http.Request) {
	ctx, ws := r.Context(), workspaceFrom(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, projects.ErrNotFound, s.Logf)
		return
	}
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var exists bool
	err = s.Pool.QueryRow(ctx, `select true from projects where id = $1 and workspace_id = $2`, id, ws).Scan(&exists)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, err, s.Logf)
		return
	}
	if !exists || (!all && !slices.Contains(ids, id)) {
		WriteError(w, projects.ErrNotFound, s.Logf)
		return
	}
	// Production first, then the oldest: the environment shown unless one is asked for.
	rows, err := s.Pool.Query(ctx, `
		select e.id, e.name, e.server_id, sv.name from environments e join servers sv on sv.id = e.server_id
		where e.project_id = $1 and e.workspace_id = $2
		order by (lower(e.name) = 'production') desc, e.created_at, e.name`, id, ws)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	envs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mapEnv, error) {
		var x mapEnv
		return x, row.Scan(&x.ID, &x.Name, &x.ServerID, &x.ServerName)
	})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := map[string]any{"environment": nil, "environments": envList(envs), "parts": []mapPart{}}
	if len(envs) == 0 {
		writeJSON(w, 200, out)
		return
	}
	shown := envs[0]
	if want, err := uuid.Parse(r.URL.Query().Get("env")); err == nil {
		i := slices.IndexFunc(envs, func(e mapEnv) bool { return e.ID == want })
		if i < 0 {
			WriteError(w, projects.ErrNotFound, s.Logf)
			return
		}
		shown = envs[i]
	}
	parts, err := s.mapParts(r, shown.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out["environment"], out["parts"] = shown, parts
	writeJSON(w, 200, out)
}

// envList is the environments' names and ids, for the switcher.
func envList(envs []mapEnv) []map[string]any {
	out := make([]map[string]any, 0, len(envs))
	for _, e := range envs {
		out = append(out, map[string]any{"id": e.ID, "name": e.Name})
	}
	return out
}

// mapParts reads the environment's services with their newest sample of the
// last five minutes, their addresses and their links inside the environment.
func (s *server) mapParts(r *http.Request, env uuid.UUID) ([]mapPart, error) {
	ctx := r.Context()
	rows, err := s.Pool.Query(ctx, `
		select sv.id, sv.name, sv.kind, sv.status,
			coalesce((sv.live_settings->>'port')::int, (sv.settings->>'port')::int, 0),
			coalesce((sv.settings->>'replicas')::int, 1),
			coalesce(sv.live_settings->>'schedule', sv.settings->>'schedule', ''),
			coalesce((select array_agg(d.host order by d.host) from domains d where d.service_id = sv.id), '{}'),
			coalesce(c.mem_bytes, 0), coalesce(c.mem_limit_bytes, 0), c.cpu_pct,
			coalesce((select array_agg(l.database_id order by l.database_id) from database_links l
				join services db on db.id = l.database_id
				where l.service_id = sv.id and db.environment_id = sv.environment_id), '{}')
		from services sv
		left join lateral (
			select mem_bytes, mem_limit_bytes, cpu_pct from container_samples cs
			where cs.service_id = sv.id and cs.at >= $2 order by cs.at desc limit 1
		) c on true
		where sv.environment_id = $1
		order by sv.kind = 'database', sv.name`, env, s.Now().Add(-5*time.Minute))
	if err != nil {
		return nil, err
	}
	parts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mapPart, error) {
		var p mapPart
		var cpu *float32
		var schedule string
		if err := row.Scan(&p.ID, &p.Name, &p.Kind, &p.Status, &p.Port, &p.Replicas, &schedule, &p.Domains, &p.MemBytes, &p.LimitBytes, &cpu, &p.Reaches); err != nil {
			return p, err
		}
		p.Role = partRole(p.Kind, p.Port, schedule)
		if cpu != nil {
			v := float64(*cpu)
			p.CPUPct = &v
		}
		p.Public = len(p.Domains) > 0
		return p, nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return []mapPart{}, nil
	}
	return parts, err
}

// partRole is what a part does: a database; a job when it has a schedule; a
// web part when it listens on a port; otherwise a worker. The map draws each
// role with its own icon and layer.
func partRole(kind string, port int, schedule string) string {
	switch {
	case kind == "database":
		return "database"
	case schedule != "":
		return "job"
	case port > 0:
		return "web"
	default:
		return "worker"
	}
}
