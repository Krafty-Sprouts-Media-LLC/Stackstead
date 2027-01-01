// Searching a service's kept output: the search runs on the server that ran
// the service (its helper keeps the output), and every line is masked here
// before it is answered. Developers and above only, as for live output.
// An app's Every-part search (Phase 8 rest) fans out to every part's server.
package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/loglevel"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logs"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var (
	errNoLogRange  = invalid("Choose a time range to search, with its start before its end.")
	errBadLogLevel = invalid("Choose a level: debug, info, warn or error, or none for every line.")
	errLogsOffline = &Error{Status: 503, Code: "unavailable", Message: "The server running this app is not connected, so its kept output cannot be searched right now."}
)

// logService checks the role and finds the service and its server.
func (s *server) logService(w http.ResponseWriter, r *http.Request) (services.Service, uuid.UUID, bool) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, errViewerLogs, s.Logf)
		return services.Service{}, uuid.Nil, false
	}
	x, ok := s.pathService(w, r)
	if !ok {
		return services.Service{}, uuid.Nil, false
	}
	var server uuid.UUID
	if err := s.Pool.QueryRow(r.Context(), `select server_id from environments where id = $1`, x.EnvironmentID).Scan(&server); err != nil {
		WriteError(w, err, s.Logf)
		return services.Service{}, uuid.Nil, false
	}
	return x, server, true
}

// logLevels reads the level filters of a search: level (only that level) and
// min (that level and above, so min=warn is warnings and errors). Either is
// debug, info, warn or error; omitted means every line.
func logLevels(w http.ResponseWriter, v url.Values, logf func(string, ...any)) (level, min string, ok bool) {
	level, min = v.Get("level"), v.Get("min")
	for _, l := range []string{level, min} {
		if l != "" && !loglevel.Valid(l) {
			WriteError(w, errBadLogLevel, logf)
			return "", "", false
		}
	}
	return level, min, true
}

// runLogJob sends a log job and answers with its page, masked.
func (s *server) runLogJob(w http.ResponseWriter, r *http.Request, x services.Service, server uuid.UUID, kind proto.JobKind, q proto.LogQuery) {
	clean, err := variables.CleanerFor(r.Context(), s.Pool, s.Box, x.WorkspaceID, x.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	page, err := logs.Search(r.Context(), s.LogJobs, server, kind, q, clean)
	var je *logs.JobError
	switch {
	case errors.As(err, &je):
		WriteError(w, invalid(je.Message), s.Logf)
		return
	case err != nil:
		WriteError(w, errLogsOffline, s.Logf)
		return
	}
	writeJSON(w, 200, page)
}

func (s *server) searchLogs(w http.ResponseWriter, r *http.Request) {
	x, server, ok := s.logService(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, v.Get("from"))
	to, err2 := time.Parse(time.RFC3339, v.Get("to"))
	if err1 != nil || err2 != nil || !from.Before(to) {
		WriteError(w, errNoLogRange, s.Logf)
		return
	}
	level, minLevel, ok := logLevels(w, v, s.Logf)
	if !ok {
		return
	}
	s.runLogJob(w, r, x, server, proto.JobLogSearch, proto.LogQuery{ServiceID: x.ID.String(), From: from, To: to,
		Text: v.Get("q"), Level: level, MinLevel: minLevel, Cursor: v.Get("cursor")})
}

func (s *server) logsAround(w http.ResponseWriter, r *http.Request) {
	x, server, ok := s.logService(w, r)
	if !ok {
		return
	}
	s.runLogJob(w, r, x, server, proto.JobLogAround, proto.LogQuery{ServiceID: x.ID.String(), Around: r.URL.Query().Get("cursor")})
}

func (s *server) logCounts(w http.ResponseWriter, r *http.Request) {
	x, _, ok := s.logService(w, r)
	if !ok {
		return
	}
	rng, err := metrics.ParseRange(r.URL.Query().Get("range"))
	if err != nil {
		WriteError(w, invalid("Choose a time range: 1h, 6h, 24h, 7d or 30d."), s.Logf)
		return
	}
	c, err := metrics.CountLogs(r.Context(), s.Pool, x.ID, rng, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"range": rng.Name, "stepSeconds": int(rng.Step.Seconds()), "times": c.Times, "errors": c.Errors, "warns": c.Warns})
}

const defaultProjectLogBuckets = 30

var errLogQueryShort = invalid("Type at least 3 characters to search logs in every app.")

// searchWorkspaceLogs searches every app the person may read, last 24 hours,
// for Find anything. Buckets 0; counts (and newest) only.
func (s *server) searchWorkspaceLogs(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, errViewerLogs, s.Logf)
		return
	}
	qtext := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(qtext)) < 3 {
		WriteError(w, errLogQueryShort, s.Logf)
		return
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	all, pids, err := projects.Visible(ctx, s.Pool, actorFrom(r), ws)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	type partRow struct {
		svcID, serverID, projID uuid.UUID
		partName, appName       string
		appSlug                 *string
	}
	var (
		rows pgx.Rows
		qerr error
	)
	if all {
		rows, qerr = s.Pool.Query(ctx, `select s.id, e.server_id, p.id, s.name, p.name, p.slug
			from services s
			join environments e on e.id = s.environment_id
			join projects p on p.id = e.project_id
			where s.workspace_id = $1 and s.restore_of is null
			order by p.name, s.name, s.id`, ws)
	} else {
		if len(pids) == 0 {
			writeJSON(w, 200, map[string]any{"hits": []any{}, "missing": []any{}})
			return
		}
		rows, qerr = s.Pool.Query(ctx, `select s.id, e.server_id, p.id, s.name, p.name, p.slug
			from services s
			join environments e on e.id = s.environment_id
			join projects p on p.id = e.project_id
			where s.workspace_id = $1 and s.restore_of is null and p.id = any($2)
			order by p.name, s.name, s.id`, ws, pids)
	}
	if qerr != nil {
		WriteError(w, qerr, s.Logf)
		return
	}
	var parts []logs.PartOn
	var ids []uuid.UUID
	meta := map[uuid.UUID]partRow{}
	for rows.Next() {
		var pr partRow
		if err := rows.Scan(&pr.svcID, &pr.serverID, &pr.projID, &pr.partName, &pr.appName, &pr.appSlug); err != nil {
			rows.Close()
			WriteError(w, err, s.Logf)
			return
		}
		parts = append(parts, logs.PartOn{ServiceID: pr.svcID, ServerID: pr.serverID})
		ids = append(ids, pr.svcID)
		meta[pr.svcID] = pr
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	clean, err := cleanersFor(ctx, s, ws, ids)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	now := time.Now().UTC()
	if s.Now != nil {
		now = s.Now()
	}
	merged, err := logs.SearchParts(ctx, s.LogJobs, parts, proto.LogQuery{
		From: now.Add(-24 * time.Hour), To: now, Text: qtext, Limit: 1, CountParts: true,
	}, clean)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	type hit struct {
		AppID    string    `json:"appId"`
		AppSlug  string    `json:"appSlug"`
		App      string    `json:"app"`
		PartName string    `json:"partName"`
		Part     string    `json:"part"`
		Matches  int       `json:"matches"`
		NewestAt time.Time `json:"newestAt"`
	}
	hits := []hit{}
	for _, c := range merged.Counts {
		if c.Matches <= 0 {
			continue
		}
		id, err := uuid.Parse(c.ServiceID)
		if err != nil {
			continue
		}
		pr, ok := meta[id]
		if !ok {
			continue
		}
		slug := pr.projID.String()
		if pr.appSlug != nil && *pr.appSlug != "" {
			slug = *pr.appSlug
		}
		hits = append(hits, hit{
			AppID: pr.projID.String(), AppSlug: slug, App: pr.appName,
			PartName: pr.partName, Part: pr.svcID.String(),
			Matches: c.Matches, NewestAt: c.NewestAt,
		})
	}
	if len(merged.Missing) > 0 {
		names := serverNames(ctx, s, merged.Missing)
		for i := range merged.Missing {
			merged.Missing[i].Name = names[merged.Missing[i].ServerID]
		}
	}
	if merged.Missing == nil {
		merged.Missing = []logs.MissingServer{}
	}
	writeJSON(w, 200, map[string]any{"hits": hits, "missing": merged.Missing})
}

// searchProjectLogs searches every part of an app (project) on a copy
// (environment), merges lines, and returns buckets and per-part counts.
func (s *server) searchProjectLogs(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, errViewerLogs, s.Logf)
		return
	}
	pid, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	if _, err := projects.Get(ctx, s.Pool, actorFrom(r), ws, pid); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	v := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, v.Get("from"))
	to, err2 := time.Parse(time.RFC3339, v.Get("to"))
	if err1 != nil || err2 != nil || !from.Before(to) {
		WriteError(w, errNoLogRange, s.Logf)
		return
	}
	level, minLevel, ok := logLevels(w, v, s.Logf)
	if !ok {
		return
	}
	// The copy asked for by name, else the app's production copy (its
	// stored mark, never a name).
	envName := strings.TrimSpace(v.Get("env"))
	var envID, serverID uuid.UUID
	err = s.Pool.QueryRow(ctx, `select e.id, e.server_id from environments e join projects p on p.id = e.project_id
		where e.workspace_id = $1 and e.project_id = $2 and ($3 = '' and e.id = p.production_env_id or $3 <> '' and lower(e.name) = lower($3))`,
		ws, pid, envName).Scan(&envID, &serverID)
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	_ = serverID
	rows, err := s.Pool.Query(ctx, `select s.id, e.server_id from services s
		join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and s.environment_id = $2 and s.restore_of is null
		order by s.name, s.id`, ws, envID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var parts []logs.PartOn
	var ids []uuid.UUID
	for rows.Next() {
		var p logs.PartOn
		if err := rows.Scan(&p.ServiceID, &p.ServerID); err != nil {
			rows.Close()
			WriteError(w, err, s.Logf)
			return
		}
		parts = append(parts, p)
		ids = append(ids, p.ServiceID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	clean, err := cleanersFor(ctx, s, ws, ids)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	q := proto.LogQuery{From: from, To: to, Text: v.Get("q"), Level: level, MinLevel: minLevel, Cursor: v.Get("cursor"), Buckets: defaultProjectLogBuckets}
	merged, err := logs.SearchParts(ctx, s.LogJobs, parts, q, clean)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if len(merged.Missing) > 0 {
		names := serverNames(ctx, s, merged.Missing)
		for i := range merged.Missing {
			merged.Missing[i].Name = names[merged.Missing[i].ServerID]
		}
	}
	// Empty lists go out as [], never null: the dashboard reads each as a list.
	if merged.Lines == nil {
		merged.Lines = []proto.LogLine{}
	}
	if merged.Buckets == nil {
		merged.Buckets = []proto.LogBucket{}
	}
	if merged.Counts == nil {
		merged.Counts = []proto.LogCountByPart{}
	}
	if merged.Missing == nil {
		merged.Missing = []logs.MissingServer{}
	}
	out := map[string]any{
		"lines":   merged.Lines,
		"buckets": merged.Buckets,
		"counts":  merged.Counts,
		"missing": merged.Missing,
		"next":    merged.Next,
	}
	if merged.Partial {
		// Not everything was searched: an empty answer is not "none" (#2284).
		out["partial"], out["readUntil"] = true, merged.ReadUntil
	}
	writeJSON(w, 200, out)
}

func cleanersFor(ctx context.Context, s *server, ws uuid.UUID, ids []uuid.UUID) (func(string) string, error) {
	if len(ids) == 0 {
		return func(t string) string { return t }, nil
	}
	var fns []func(string) string
	for _, id := range ids {
		fn, err := variables.CleanerFor(ctx, s.Pool, s.Box, ws, id)
		if err != nil {
			return nil, err
		}
		fns = append(fns, fn)
	}
	return func(t string) string {
		for _, fn := range fns {
			t = fn(t)
		}
		return t
	}, nil
}

func serverNames(ctx context.Context, s *server, missing []logs.MissingServer) map[uuid.UUID]string {
	out := map[uuid.UUID]string{}
	if len(missing) == 0 {
		return out
	}
	ids := make([]uuid.UUID, len(missing))
	for i, m := range missing {
		ids[i] = m.ServerID
	}
	rows, err := s.Pool.Query(ctx, `select id, name from servers where id = any($1)`, ids)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var name string
		if rows.Scan(&id, &name) == nil {
			out[id] = name
		}
	}
	return out
}
