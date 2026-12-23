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
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/robfig/cron/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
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

// mapRun is a scheduled job's run: when it started, its exit code, and how
// it ended (succeeded, failed or timed out).
type mapRun struct {
	At       time.Time `json:"at"`
	ExitCode *int      `json:"exitCode"`
	Outcome  string    `json:"outcome"`
}

// mapPart is one part of the app in the environment shown.
type mapPart struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Kind string    `json:"kind"`
	// Role is what the part does, for the map's icons and layers: web,
	// worker, job, database, cache, search, files or proxy. Derived from its
	// kind, engine, image, name, port and schedule (partRole).
	Role string `json:"role"`
	// Engine is a database Stackstead runs's engine (postgres, mariadb,
	// mysql, redis, valkey): its panel shows what that engine has.
	Engine     string      `json:"engine,omitempty"`
	Replicas   int         `json:"replicas"`
	Status     string      `json:"status"`
	Port       int         `json:"port"`
	Public     bool        `json:"public"`
	Domains    []string    `json:"domains"`
	MemBytes   int64       `json:"memBytes"`
	LimitBytes int64       `json:"limitBytes"`
	CPUPct     *float64    `json:"cpuPct"`
	Reaches    []uuid.UUID `json:"reaches"`
	// Exception is the app's exception about this part (project_notes.part),
	// for the map's flag; empty when the part runs the Stackstead way.
	Exception string `json:"exception,omitempty"`
	// HealthKind is how its new copies show they are ready: http, tcp, exec,
	// image or stays-up. Stays-up means no check: only running is known (#905).
	HealthKind string `json:"healthKind"`
	// Copies is how many copies its memory and CPU add up, in its newest
	// sample: more than its replicas while a deploy starts new ones (#1712).
	Copies int `json:"copies"`
	// PeakBytes is the highest one copy of it reached in a minute of the last
	// five, and PeakAt that minute (#1795), so a climb between two samples
	// still shows. One copy, not the sum: a copy is what runs out of memory,
	// against its own limit. Left out with no copy figures in those minutes.
	PeakBytes int64      `json:"peakBytes,omitempty"`
	PeakAt    *time.Time `json:"peakAt,omitempty"`
	// SampledAt is when its newest sample (the figures above) was taken on the
	// server, so the page can say how old they are; left out with none (#1795).
	SampledAt *time.Time `json:"sampledAt,omitempty"`
	// CPULine and MemLine are its last ten minutes, one point every 15 seconds,
	// oldest first, for its small graph (#2155); null where nothing was measured,
	// left out when nothing was in those minutes.
	CPULine []*float64 `json:"cpuLine,omitempty"`
	MemLine []*float64 `json:"memLine,omitempty"`
	// LastRun is a scheduled job's newest run and NextRun when it runs next,
	// by its schedule in UTC as the helper runs it: between runs it waits (#1712).
	LastRun *mapRun    `json:"lastRun,omitempty"`
	NextRun *time.Time `json:"nextRun,omitempty"`
	// LastSkip is the newest run skipped since LastRun: the run before was
	// still going, or the app was moving to another server (#1716). A job
	// stuck past the runs kept has no LastRun, only this.
	LastSkip *time.Time `json:"lastSkip,omitempty"`
	// Outside marks a part off the server that the app's own parts reach,
	// found from their variables (outsideParts); Where says what it is, for
	// example "Cloudflare R2, off the server". Its kind is "outside".
	Outside bool   `json:"outside"`
	Where   string `json:"where,omitempty"`

	// svc is what the temporary address needs (#814); not sent.
	svc services.Service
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
		join projects p on p.id = e.project_id
		where e.project_id = $1 and e.workspace_id = $2
		order by (e.id is not distinct from p.production_env_id) desc, e.created_at, e.name`, id, ws)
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
	// now is the server's clock, so the page can say how old a sample is without trusting its own (#1795).
	out := map[string]any{"environment": nil, "environments": envList(envs), "parts": []mapPart{}, "now": s.Now().UTC()}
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
		select sv.id, sv.name, sv.kind,
			-- a database stopped from its Settings (#1034) is stopped; a part
			-- Stackstead holds (marked held, or paused only in what runs: an
			-- upgrade, an import, a conversion, a switch) is paused (#1712, #1716)
			case when sv.kind = 'database' and coalesce((sv.settings->>'paused')::boolean, false)
					and not coalesce((sv.settings->>'held')::boolean, false) then 'stopped'
				when coalesce((sv.settings->>'paused')::boolean, false) and coalesce((sv.settings->>'held')::boolean, false) then 'paused'
				when coalesce((sv.live_settings->>'paused')::boolean, false) then 'paused'
				else sv.status end,
			coalesce((sv.live_settings->>'port')::int, (sv.settings->>'port')::int, 0),
			coalesce((sv.live_settings->>'replicas')::int, (sv.settings->>'replicas')::int, 1),
			coalesce(sv.live_settings->>'schedule', sv.settings->>'schedule', ''),
			sv.image, coalesce(sv.settings->'database'->>'engine', ''),
			coalesce((select n.text from project_notes n join environments e on e.project_id = n.project_id
				where e.id = sv.environment_id and n.kind = 'exception' and n.done_at is null and n.part = sv.name
				order by n.created_at limit 1), ''),
			coalesce((select array_agg(d.host order by d.role <> 'main', d.host) from domains d where d.service_id = sv.id), '{}'),
			coalesce(c.mem_bytes, 0), coalesce(c.mem_limit_bytes, 0), c.cpu_pct,
			coalesce((select array_agg(l.database_id order by l.database_id) from database_links l
				join services db on db.id = l.database_id
				where l.service_id = sv.id and db.environment_id = sv.environment_id), '{}'),
			sv.workspace_id, e.project_id, sv.created_at,
			coalesce(nullif(sv.live_settings->'health'->>'kind', ''), nullif(sv.settings->'health'->>'kind', ''), 'stays-up'),
			-- the copies its newest sample adds up: two sets of them during a deploy (#1712)
			coalesce((select count(distinct cm.container) from copy_memory cm where cm.service_id = sv.id and cm.step = 60
				and cm.at = date_trunc('minute', c.at)), 0),
			lr.started_at, lr.exit_code, lr.outcome,
			-- a skip after it: a run still going, or the app moving (#1716)
			(select max(js.started_at) from job_runs js where js.service_id = sv.id and js.outcome = 'skipped'
				and js.started_at > coalesce(lr.started_at, '-infinity')),
			pk.peak, pk.at, c.at
		from services sv
		join environments e on e.id = sv.environment_id
		left join lateral (
			select mem_bytes, mem_limit_bytes, cpu_pct, cs.at from container_samples cs
			where cs.service_id = sv.id and cs.at >= $2 order by cs.at desc limit 1
		) c on true
		-- the highest one copy reached in a minute of the last five (#1795)
		left join lateral (
			select cm.peak_bytes as peak, cm.at from copy_memory cm
			where cm.service_id = sv.id and cm.step = 60 and cm.at >= date_trunc('minute', $2::timestamptz)
			order by cm.peak_bytes desc, cm.at desc limit 1
		) pk on true
		-- a scheduled job's newest run (#1712)
		left join lateral (
			-- a skipped run (the one before still going) is no run (#1712 review)
			select started_at, exit_code, outcome from job_runs jr where jr.service_id = sv.id and jr.outcome <> 'skipped'
			order by jr.started_at desc limit 1
		) lr on true
		where sv.environment_id = $1
		order by sv.kind = 'database', sv.name`, env, s.Now().Add(-5*time.Minute))
	if err != nil {
		return nil, err
	}
	parts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mapPart, error) {
		var p mapPart
		var cpu *float32
		var schedule, image, engine string
		var ranAt *time.Time
		var exit *int
		var outcome *string
		var skipped, peakAt, sampled *time.Time
		var peak *int64
		if err := row.Scan(&p.ID, &p.Name, &p.Kind, &p.Status, &p.Port, &p.Replicas, &schedule, &image, &engine, &p.Exception,
			&p.Domains, &p.MemBytes, &p.LimitBytes, &cpu, &p.Reaches,
			&p.svc.WorkspaceID, &p.svc.ProjectID, &p.svc.CreatedAt, &p.HealthKind, &p.Copies, &ranAt, &exit, &outcome, &skipped, &peak, &peakAt, &sampled); err != nil {
			return p, err
		}
		if sampled != nil {
			at := sampled.UTC()
			p.SampledAt = &at
		}
		if peak != nil && peakAt != nil {
			at := peakAt.UTC()
			p.PeakBytes, p.PeakAt = *peak, &at
		}
		p.svc.ID, p.svc.Name, p.svc.Kind, p.svc.EnvironmentID = p.ID, p.Name, p.Kind, env
		p.svc.Settings.Port, p.svc.Settings.Schedule = p.Port, schedule
		p.Role = partRole(p.Kind, p.Port, schedule, image, engine, p.Name)
		if p.Kind == "database" {
			p.Engine = engine
		}
		if cpu != nil {
			v := float64(*cpu)
			p.CPUPct = &v
		}
		p.Public = len(p.Domains) > 0
		if schedule != "" {
			if ranAt != nil {
				p.LastRun = &mapRun{At: ranAt.UTC(), ExitCode: exit, Outcome: *outcome}
			}
			if skipped != nil {
				at := skipped.UTC()
				p.LastSkip = &at
			}
			if sched, err := cron.ParseStandard(schedule); err == nil {
				if next := sched.Next(s.Now().UTC()); !next.IsZero() {
					p.NextRun = &next
				}
			}
		}
		return p, nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return []mapPart{}, nil
	}
	if err != nil {
		return nil, err
	}
	// A part with a port has its temporary address too, after its own
	// domains: it is reached from the internet by it (#814).
	for i := range parts {
		if t := domains.Temporary(ctx, s.Pool, parts[i].svc); t != "" {
			parts[i].Domains = append(parts[i].Domains, t)
			parts[i].Public = true
		}
	}
	ids := make([]uuid.UUID, len(parts))
	for i := range parts {
		ids[i] = parts[i].ID
	}
	lines, err := metrics.Recent(ctx, s.Pool, ids, s.Now())
	if err != nil {
		return nil, err
	}
	for i := range parts {
		l := lines[parts[i].ID]
		parts[i].CPULine, parts[i].MemLine = l.CPU, l.Mem
	}
	// A proxy in front of nothing is the app itself, serving its own pages.
	others := 0
	for _, p := range parts {
		if p.Kind != "database" {
			others++
		}
	}
	for i := range parts {
		if parts[i].Role == "proxy" && others < 2 {
			parts[i].Role = "web"
		}
	}
	rows, err = s.Pool.Query(ctx, `select service_id, name from variables
		where environment_id = $1 and coalesce(live, next) is not null order by name`, env)
	if err != nil {
		return nil, err
	}
	vars, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mapVar, error) {
		var v mapVar
		return v, row.Scan(&v.service, &v.name)
	})
	if err != nil {
		return nil, err
	}
	return append(parts, outsideParts(env, parts, vars)...), nil
}

// mapVar is a variable's name and the part it belongs to (nil: every part
// of the environment). Only names are read: values stay sealed.
type mapVar struct {
	service *uuid.UUID
	name    string
}

// outsideParts are the parts off the server that the app reaches. Today that
// is file storage: a part whose variables name a bucket (S3_BUCKET,
// R2_BUCKET_NAME, AWS_S3_BUCKET...) or a storage endpoint (S3_ENDPOINT...)
// keeps its files outside, unless the app runs its own file storage on the
// server, which those variables then point at.
func outsideParts(env uuid.UUID, parts []mapPart, vars []mapVar) []mapPart {
	for _, p := range parts {
		if p.Role == "files" {
			return nil
		}
	}
	where := ""
	reached := map[uuid.UUID]bool{}
	all := false
	for _, v := range vars {
		label, ok := storageVar(v.name)
		if !ok {
			continue
		}
		if where == "" || label != storageGeneric {
			where = label
		}
		if v.service == nil {
			all = true
		} else {
			reached[*v.service] = true
		}
	}
	if where == "" {
		return nil
	}
	files := mapPart{ID: uuid.NewSHA1(env, []byte("outside:files")), Name: "Files", Kind: "outside", Role: "files", Status: "outside",
		Domains: []string{}, Reaches: []uuid.UUID{}, Outside: true, Where: where}
	linked := false
	for i, p := range parts {
		if p.Kind == "database" || p.Role == "proxy" || (!all && !reached[p.ID]) {
			continue
		}
		parts[i].Reaches = append(parts[i].Reaches, files.ID)
		linked = true
	}
	if !linked {
		return nil
	}
	return []mapPart{files}
}

// storageGeneric is file storage whose provider the variable names do not say.
const storageGeneric = "S3-compatible storage, off the server"

// storageVar reports whether a variable's name says the part keeps files in
// object storage, and where when the name says so.
func storageVar(name string) (string, bool) {
	words := strings.Split(strings.ToUpper(name), "_")
	has := func(w string) bool { return slices.Contains(words, w) }
	switch {
	case has("BUCKET"):
	case has("ENDPOINT") && (has("S3") || has("R2") || has("B2") || has("SPACES")):
	default:
		return "", false
	}
	switch {
	case has("R2"):
		return "Cloudflare R2, off the server", true
	case has("B2"):
		return "Backblaze B2, off the server", true
	case has("SPACES"):
		return "DigitalOcean Spaces, off the server", true
	}
	return storageGeneric, true
}

// Images and part names that tell what a plain part does, by role.
var roleNames = map[string][]string{
	"proxy":    {"nginx", "caddy", "traefik", "haproxy", "envoy", "openresty"},
	"cache":    {"redis", "valkey", "memcached", "keydb", "dragonfly"},
	"files":    {"minio", "rustfs", "seaweedfs", "garage"},
	"search":   {"meilisearch", "typesense", "elasticsearch", "opensearch", "manticore"},
	"database": {"postgres", "postgresql", "mysql", "mariadb", "mongo", "mongodb", "clickhouse"},
}

// imageBase is an image's own name: "docker.io/library/nginx:1.27" -> "nginx".
func imageBase(image string) string {
	image = image[strings.LastIndex(image, "/")+1:]
	if i := strings.IndexAny(image, ":@"); i >= 0 {
		image = image[:i]
	}
	return strings.ToLower(image)
}

// partRole is what a part does. A database Stackstead runs is a database,
// or a cache when its engine is Redis or Valkey. A part with a schedule is a job.
// Otherwise its image (or its name, for a part built from the repository,
// such as an app's own nginx) can say it is a proxy, cache, file store,
// search engine or database. Failing that, a part that listens on a port is
// web, and one that does not is a worker. The map draws each role with its
// own icon and layer.
func partRole(kind string, port int, schedule, image, engine, name string) string {
	switch {
	case kind == "database" && (engine == "redis" || engine == "valkey"):
		return "cache"
	case kind == "database":
		return "database"
	case schedule != "":
		return "job"
	}
	for _, n := range []string{imageBase(image), strings.ToLower(name)} {
		for _, role := range []string{"proxy", "cache", "files", "search", "database"} {
			if slices.Contains(roleNames[role], n) {
				return role
			}
		}
	}
	if port > 0 {
		return "web"
	}
	return "worker"
}
