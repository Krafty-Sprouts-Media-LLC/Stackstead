// A service's charts: CPU and memory (its copies on every server summed),
// and for a service with a site its requests, errors and response times,
// with the copies that died marked, and for a database the numbers its
// engine reports. Any member who sees the project.
package api

import (
	"net/http"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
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

// compareShift is how far back "against yesterday" looks: a day, or on a
// week-long chart the week before. Empty means no comparison.
func compareShift(v string) (time.Duration, bool) {
	switch v {
	case "":
		return 0, true
	case "day":
		return 24 * time.Hour, true
	case "week":
		return 7 * 24 * time.Hour, true
	}
	return 0, false
}

// withBefore adds the same measure one shift earlier, on the same points, as
// "before" to a series made by series: the first part the series shows.
func withBefore(out map[string]any, before metrics.Chart, name, part string) map[string]any {
	switch part {
	case "avg":
		out["before"] = before.Avg[name]
	case "peak":
		out["before"] = before.Peak[name]
	case "sum":
		out["before"] = before.Sum[name]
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
	shift, ok := compareShift(r.URL.Query().Get("compare"))
	if !ok {
		WriteError(w, invalid("Compare with day or week, or leave it out."), s.Logf)
		return
	}
	ctx, now, id := r.Context(), s.Now(), x.ID.String()
	box, err := metrics.Points(ctx, s.Pool, metrics.KindContainer, id, []string{"cpu", "mem"}, rng, now)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// With a comparison, the same charts one shift earlier.
	var boxBefore metrics.Chart
	if shift > 0 {
		if boxBefore, err = metrics.Points(ctx, s.Pool, metrics.KindContainer, id, []string{"cpu", "mem"}, rng, now.Add(-shift)); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
	}
	cpu, mem := series(box, "cpu", "avg", "peak"), series(box, "mem", "avg", "peak")
	if shift > 0 {
		withBefore(cpu, boxBefore, "cpu", "avg")
		withBefore(mem, boxBefore, "mem", "avg")
	}
	out := map[string]any{
		"range": rng.Name, "stepSeconds": int(rng.Step.Seconds()), "times": box.Times,
		"cpu": cpu, "mem": mem,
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
		if shift > 0 {
			siteBefore, err := metrics.Points(ctx, s.Pool, metrics.KindSite, id, metrics.Names[metrics.KindSite], rng, now.Add(-shift))
			if err != nil {
				WriteError(w, err, s.Logf)
				return
			}
			withBefore(out["requests"].(map[string]any), siteBefore, "requests", "sum")
			withBefore(out["r4xx"].(map[string]any), siteBefore, "r4xx", "sum")
			withBefore(out["r5xx"].(map[string]any), siteBefore, "r5xx", "sum")
			withBefore(out["p50Ms"].(map[string]any), siteBefore, "p50_ms", "avg")
			withBefore(out["p95Ms"].(map[string]any), siteBefore, "p95_ms", "avg")
		}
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
	// A database's own numbers, from its engine; none while it is starting.
	if x.Kind == services.KindDatabase {
		eng, err := metrics.DatabaseEngine(ctx, s.Pool, id, now)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		out["engine"] = eng
	}
	writeJSON(w, 200, out)
}
