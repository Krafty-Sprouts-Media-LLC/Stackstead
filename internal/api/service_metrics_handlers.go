// A service's charts: CPU and memory (its copies on every server summed),
// and for a service with a site its requests, errors and response times,
// with the copies that died marked. Any member who sees the project.
package api

import (
	"net/http"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
)

func (s *server) mountServiceMetrics(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/workspaces/{ws}/services/{id}/metrics", s.requireAuth(s.requireWorkspace(s.serviceMetrics)))
}

// series picks the parts of a chart a line shows: avg, peak or sum.
func series(c metrics.Chart, name string, parts ...string) map[string]any {
	out := map[string]any{}
	for _, p := range parts {
		switch p {
		case "avg":
			out[p] = c.Avg[name]
		case "peak":
			out[p] = c.Peak[name]
		case "sum":
			out[p] = c.Sum[name]
		}
	}
	return out
}

func (s *server) serviceMetrics(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	rng, err := metrics.ParseRange(r.URL.Query().Get("range"))
	if err != nil {
		WriteError(w, invalid("Choose a time range: 1h, 6h, 24h, 7d or 30d."), s.Logf)
		return
	}
	ctx, now, id := r.Context(), s.Now(), x.ID.String()
	box, err := metrics.Points(ctx, s.Pool, metrics.KindContainer, id, []string{"cpu", "mem"}, rng, now)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := map[string]any{
		"range": rng.Name, "stepSeconds": int(rng.Step.Seconds()), "times": box.Times,
		"cpu": series(box, "cpu", "avg", "peak"), "mem": series(box, "mem", "avg", "peak"),
	}
	var limit int64
	if err := s.Pool.QueryRow(ctx, `select coalesce(sum(mem_limit_bytes), 0) from (
		select distinct on (server_id) mem_limit_bytes from container_samples
		where service_id = $1 order by server_id, at desc) l`, x.ID).Scan(&limit); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out["memLimitBytes"] = limit
	port := x.Settings.Port
	if x.LiveSettings != nil && x.LiveSettings.Port != 0 {
		port = x.LiveSettings.Port
	}
	if port != 0 {
		site, err := metrics.Points(ctx, s.Pool, metrics.KindSite, id, metrics.Names[metrics.KindSite], rng, now)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		out["requests"] = series(site, "requests", "sum")
		out["r4xx"] = series(site, "r4xx", "sum")
		out["r5xx"] = series(site, "r5xx", "sum")
		out["p50Ms"] = series(site, "p50_ms", "avg")
		out["p95Ms"] = series(site, "p95_ms", "avg", "peak")
	}
	first := now.UTC().Truncate(rng.Step).Add(-time.Duration(rng.Points-1) * rng.Step)
	rows, err := s.Pool.Query(ctx, `select at, exit_code from service_deaths where service_id = $1 and at >= $2 order by at`, x.ID, first)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer rows.Close()
	deaths := []map[string]any{}
	for rows.Next() {
		var at time.Time
		var code *int // nil: Docker restarted the copy before its exit was seen
		if err := rows.Scan(&at, &code); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		deaths = append(deaths, map[string]any{"at": at, "exitCode": code})
	}
	out["deaths"] = deaths
	writeJSON(w, 200, out)
}
