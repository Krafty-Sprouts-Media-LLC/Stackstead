// The workspace overview for Home (v6): traffic summed across every site the
// person may see, the last complete minute of it, and the memory of each part
// grouped by server and app, so Home can draw where everything runs. Any
// member; projects they may not see are left out.
package api

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func (s *server) mountOverview(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/workspaces/{ws}/overview", s.requireAuth(s.requireWorkspace(s.overview)))
}

// overviewPart is one service on one server, with its newest memory sample.
type overviewPart struct {
	ServiceID  uuid.UUID `json:"serviceId"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	Status     string    `json:"status"`
	MemBytes   int64     `json:"memBytes"`
	LimitBytes int64     `json:"limitBytes"`
	// BookedBytes is what its copies book of the server's memory (#1619).
	BookedBytes int64 `json:"bookedBytes"`
	// CPUPct is its newest CPU sample, as a share of the whole server (#2040).
	CPUPct float64 `json:"cpuPct"`
	// Learning is a running part without a day of its own samples yet: it counts its
	// estimate in full, not with the server's other parts at their busiest (#2045).
	Learning bool `json:"learning,omitempty"`
}

// overviewApp is one project's parts on one server.
type overviewApp struct {
	ProjectID uuid.UUID      `json:"projectId"`
	Name      string         `json:"name"`
	Parts     []overviewPart `json:"parts"`
}

// overviewServer is one server and the apps with parts on it.
type overviewServer struct {
	ID   uuid.UUID     `json:"id"`
	Apps []overviewApp `json:"apps"`
}

// overviewTraffic is the workspace's requests, server errors and median
// answer time per bucket. A bucket is null when no site reported in it.
type overviewTraffic struct {
	Requests []*float64 `json:"requests"`
	R5xx     []*float64 `json:"r5xx"`
	P50Ms    []*float64 `json:"p50Ms"`
}

// lastMinute is the newest complete minute of traffic.
type lastMinute struct {
	Requests  float64  `json:"requests"`
	FailedPct float64  `json:"failedPct"`
	P50Ms     *float64 `json:"p50Ms"`
}

// overviewService is a visible service as the overview reads it.
type overviewService struct {
	id, project, server uuid.UUID
	projectName         string
	part                overviewPart
	site                bool
}

func (s *server) overview(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("range")
	if name == "" {
		name = "1h"
	}
	if name != "1h" && name != "24h" && name != "7d" {
		WriteError(w, invalid("Choose a time range: 1h, 24h or 7d."), s.Logf)
		return
	}
	shift, ok := compareShift(r.URL.Query().Get("compare"))
	if !ok {
		WriteError(w, invalid("Compare with day or week, or leave it out."), s.Logf)
		return
	}
	rng, _ := metrics.ParseRange(name)
	minute, _ := metrics.ParseRange("1h")
	ctx, now := r.Context(), s.Now()
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	svcs, err := s.overviewServices(ctx, workspaceFrom(r), all, ids, now)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	traffic, times, err := s.sumTraffic(ctx, svcs, rng, now)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	lm := lastMinute{}
	if mt, _, err := s.sumTraffic(ctx, svcs, minute, now); err != nil {
		WriteError(w, err, s.Logf)
		return
	} else if n := len(mt.Requests); n >= 2 {
		// The newest bucket is the minute still running; the one before is complete.
		if v := mt.Requests[n-2]; v != nil {
			lm.Requests = *v
		}
		if v := mt.R5xx[n-2]; v != nil && lm.Requests > 0 {
			lm.FailedPct = math.Round(*v/lm.Requests*10000) / 100
		}
		lm.P50Ms = mt.P50Ms[n-2]
	}
	appReq, err := s.appRequests(ctx, svcs, minute, now)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := map[string]any{
		"range": rng.Name, "stepSeconds": int(rng.Step.Seconds()), "times": times,
		"traffic": traffic, "lastMinute": lm, "appRequests": appReq, "servers": groupByServer(svcs),
		"certificates": s.certSummary(ctx, svcs, now),
	}
	if shift > 0 {
		// The same hours a day (or on a week chart, a week) earlier, point for point.
		before, _, err := s.sumTraffic(ctx, svcs, rng, now.Add(-shift))
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		out["before"] = before
	}
	writeJSON(w, 200, out)
}

// overviewServices reads the visible services with their server, project and
// newest memory and CPU sample of the last five minutes.
func (s *server) overviewServices(ctx context.Context, ws uuid.UUID, all bool, ids []uuid.UUID, now time.Time) ([]overviewService, error) {
	rows, err := s.Pool.Query(ctx, `
		select sv.id, sv.name, sv.kind, sv.status, e.server_id, p.id, p.name,
			coalesce((sv.live_settings->>'port')::int, (sv.settings->>'port')::int, 0) > 0,
			coalesce(c.mem_bytes, 0), coalesce(c.mem_limit_bytes, 0), coalesce(c.cpu_pct, 0)::float8, `+booking.Part("sv", "e")+` * `+booking.Copies("sv")+`,
			(`+booking.Copies("sv")+` > 0 and coalesce(coalesce(sv.live_settings, sv.settings) ->> 'schedule', '') = ''
				and not coalesce(sv.book_full, false) and (sv.booked_why is distinct from 'measured' or sv.booked_peak_bytes is null))
		from services sv
		join environments e on e.id = sv.environment_id
		join projects p on p.id = e.project_id
		left join lateral (
			select mem_bytes, mem_limit_bytes, cpu_pct from container_samples cs
			where cs.service_id = sv.id and cs.at >= $4 order by cs.at desc limit 1
		) c on true
		where sv.workspace_id = $1 and ($2::bool or p.id = any($3))
		order by e.server_id, p.name, sv.name`, ws, all, ids, now.Add(-5*time.Minute))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []overviewService
	for rows.Next() {
		var x overviewService
		if err := rows.Scan(&x.id, &x.part.Name, &x.part.Kind, &x.part.Status, &x.server, &x.project, &x.projectName,
			&x.site, &x.part.MemBytes, &x.part.LimitBytes, &x.part.CPUPct, &x.part.BookedBytes, &x.part.Learning); err != nil {
			return nil, err
		}
		x.part.ServiceID = x.id
		out = append(out, x)
	}
	return out, rows.Err()
}

// sumTraffic adds up the site series of every service with a port. The median
// answer time of a bucket is the mean of the services' medians weighted by
// their requests, counting only the sites that reported a median.
func (s *server) sumTraffic(ctx context.Context, svcs []overviewService, rng metrics.Range, now time.Time) (overviewTraffic, []time.Time, error) {
	t := overviewTraffic{
		Requests: make([]*float64, rng.Points), R5xx: make([]*float64, rng.Points), P50Ms: make([]*float64, rng.Points),
	}
	var times []time.Time
	// The median is weighted by the requests of the sites that reported one.
	weighted, timed := make([]float64, rng.Points), make([]float64, rng.Points)
	add := func(dst []*float64, i int, v float64) {
		if dst[i] == nil {
			dst[i] = new(float64)
		}
		*dst[i] += v
	}
	for _, x := range svcs {
		if !x.site {
			continue
		}
		c, err := metrics.Points(ctx, s.Pool, metrics.KindSite, x.id.String(), metrics.Names[metrics.KindSite], rng, now)
		if err != nil {
			return t, nil, err
		}
		times = c.Times
		req, r5, p50 := c.Sum["requests"], c.Sum["r5xx"], c.Avg["p50_ms"]
		for i := 0; i < rng.Points && i < len(req); i++ {
			if req[i] != nil {
				add(t.Requests, i, *req[i])
				if p50[i] != nil {
					weighted[i] += *p50[i] * *req[i]
					timed[i] += *req[i]
				}
			}
			if r5[i] != nil {
				add(t.R5xx, i, *r5[i])
			}
		}
	}
	for i := range t.Requests {
		if timed[i] > 0 {
			v := math.Round(weighted[i] / timed[i])
			t.P50Ms[i] = &v
		}
	}
	if times == nil {
		last := now.UTC().Truncate(rng.Step)
		for i := rng.Points - 1; i >= 0; i-- {
			times = append(times, last.Add(-time.Duration(i)*rng.Step))
		}
	}
	return t, times, nil
}

// certSummary is the state of the certificates the proxies report for the
// own addresses of the sites the person sees (Home's Certificates, #862): how
// many there are, how many are not valid (the proxy reported an error, or the
// certificate has ended), and when the next one is renewed, which is
// domains.RenewBefore before it ends. A failed read gives no certificates, so
// Home leaves the line out rather than say they are fine.
func (s *server) certSummary(ctx context.Context, svcs []overviewService, now time.Time) map[string]any {
	ids := make([]uuid.UUID, 0, len(svcs))
	for _, x := range svcs {
		ids = append(ids, x.id)
	}
	out := map[string]any{"count": 0, "notValid": 0, "nextRenewAt": nil}
	rows, err := s.Pool.Query(ctx, `select cert from domains where service_id = any($1) and cert is not null`, ids)
	if err != nil {
		s.Logf("overview: reading the certificates: %v", err)
		return out
	}
	defer rows.Close()
	count, bad := 0, 0
	var next time.Time
	for rows.Next() {
		var raw []byte
		var c proto.CertState
		if rows.Scan(&raw) != nil || json.Unmarshal(raw, &c) != nil || c.NotAfter.IsZero() && c.LastError == "" {
			continue
		}
		count++
		if c.LastError != "" || !c.NotAfter.After(now) {
			bad++
			continue
		}
		if at := c.NotAfter.Add(-domains.RenewBefore); next.IsZero() || at.Before(next) {
			next = at
		}
	}
	if rows.Err() != nil {
		return map[string]any{"count": 0, "notValid": 0, "nextRenewAt": nil}
	}
	out["count"], out["notValid"] = count, bad
	if !next.IsZero() {
		out["nextRenewAt"] = next
	}
	return out
}

// appRequests is each app's requests in the newest complete minute, by project
// id: what the Apps list says in its Requests column. An app with no site, or
// no report in that minute, is left out.
func (s *server) appRequests(ctx context.Context, svcs []overviewService, rng metrics.Range, now time.Time) (map[string]float64, error) {
	by := map[uuid.UUID][]overviewService{}
	for _, x := range svcs {
		by[x.project] = append(by[x.project], x)
	}
	out := map[string]float64{}
	for p, list := range by {
		t, _, err := s.sumTraffic(ctx, list, rng, now)
		if err != nil {
			return nil, err
		}
		// The newest bucket is the minute still running; the one before is complete.
		if n := len(t.Requests); n >= 2 && t.Requests[n-2] != nil {
			out[p.String()] = *t.Requests[n-2]
		}
	}
	return out, nil
}

// groupByServer turns the services, sorted by server and project, into
// servers holding apps holding parts.
func groupByServer(svcs []overviewService) []overviewServer {
	out := []overviewServer{}
	for _, x := range svcs {
		if len(out) == 0 || out[len(out)-1].ID != x.server {
			out = append(out, overviewServer{ID: x.server, Apps: []overviewApp{}})
		}
		srv := &out[len(out)-1]
		if len(srv.Apps) == 0 || srv.Apps[len(srv.Apps)-1].ProjectID != x.project {
			srv.Apps = append(srv.Apps, overviewApp{ProjectID: x.project, Name: x.projectName})
		}
		app := &srv.Apps[len(srv.Apps)-1]
		app.Parts = append(app.Parts, x.part)
	}
	return out
}
