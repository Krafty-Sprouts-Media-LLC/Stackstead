package alerts

// What is usual for each web part, hour by hour of the week (Phase 8, usual
// levels, design section 4). For each part and each of the 168 hours of the
// week in its workspace's time zone, the median of that hour over the last
// 4 weeks of hour roll-ups, so one bad hour cannot move it. An hour is left
// out when the part had any alert open in it (its Down checks' too), was being deployed, or its
// server had stopped reporting, so an outage is never learned as normal. A
// measure needs at least 2 weeks with a good value; without them that hour
// has no usual for it. Missing samples are unknown, never zero: an hour with
// no roll-up row is simply not there.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// UsualWeeks is how far back the usual looks; UsualMinWeeks is how many of
// those weeks an hour needs for a measure to have a usual.
const (
	UsualWeeks    = 4
	UsualMinWeeks = 2
)

// Usual is what a part usually does in one hour of the week. A nil measure
// has no usual for that hour.
type Usual struct {
	P50Ms       *float64 // the median response time, ms
	FailPct     *float64 // the share of requests answered 5xx, %
	Requests15m *float64 // requests in 15 minutes
	Weeks       int
}

// HourOfWeek is at's hour of the week in tz: Monday 00:00 is 0, Sunday 23:00
// is 167.
func HourOfWeek(at time.Time, tz *time.Location) int {
	l := at.In(tz)
	day := (int(l.Weekday()) + 6) % 7 // Monday 0
	return day*24 + l.Hour()
}

// WorkspaceZone is a workspace's time zone, UTC when it has none or one Go
// does not know.
func WorkspaceZone(ctx context.Context, q db.Querier, ws uuid.UUID) *time.Location {
	var name string
	_ = q.QueryRow(ctx, `select time_zone from workspaces where id = $1`, ws).Scan(&name)
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// usualSQL computes the usual of every web part of workspace $1 from the hour
// roll-ups in [$2, $3), in the time zone $4: it writes them, computed at $3,
// and removes the hours that no longer have one.
const usualSQL = `
with hours as (
	select s.id as service_id, e.server_id, r.at,
	       max(r.sum) filter (where r.name = 'requests') as req,
	       max(r.sum) filter (where r.name = 'r5xx') as r5,
	       max(r.avg) filter (where r.name = 'p50_ms') as p50
	from metric_rollups r
	join services s on s.id::text = r.subject and s.workspace_id = $1
	join environments e on e.id = s.environment_id
	where r.step = 3600 and r.kind = 'site' and r.at >= $2 and r.at < $3
	group by 1, 2, 3
), good as (
	select h.* from hours h
	where h.req is not null
	  and not exists (select 1 from alerts a
		where (a.subject_id = h.service_id
		       or a.subject_kind = 'check' and a.subject_id in (select id from uptime_checks where service_id = h.service_id))
		  and a.opened_at < h.at + interval '1 hour' and coalesce(a.resolved_at, 'infinity') > h.at)
	  and not exists (select 1 from alerts a
		where a.kind = 'server-silent' and a.subject_id = h.server_id and a.opened_at < h.at + interval '1 hour'
		  and coalesce(a.resolved_at, 'infinity') > h.at)
	  and not exists (select 1 from deployments d
		where (d.service_id = h.service_id or h.service_id = any(d.service_ids))
		  and d.status <> 'cancelled'
		  and coalesce(d.started_at, d.created_at) < h.at + interval '1 hour'
		  and coalesce(d.finished_at, 'infinity') > h.at)
), local as (
	select service_id,
	       (extract(isodow from at at time zone $4)::int - 1) * 24 + extract(hour from at at time zone $4)::int as how,
	       date_trunc('week', at at time zone $4) as week, req, r5, p50
	from good
), weekly as (
	-- A clock change can give a week two hours of the same label, or none.
	select service_id, how, week, sum(req) / count(*) as req, sum(r5) / count(*) as r5, avg(p50) as p50
	from local group by 1, 2, 3
), usual as (
	select service_id, how, count(*) as weeks,
	       count(p50) as n_p50,
	       percentile_cont(0.5) within group (order by p50) as p50,
	       count(*) filter (where req > 0) as n_fail,
	       percentile_cont(0.5) within group (order by case when req > 0 then 100 * coalesce(r5, 0) / req end) as fail,
	       percentile_cont(0.5) within group (order by req / 4) as req15
	from weekly group by 1, 2
), fresh as (
insert into usual_levels (service_id, how, p50_ms, fail_pct, requests_15m, weeks, computed_at)
select service_id, how,
       case when n_p50 >= $5 then p50 end,
       case when n_fail >= $5 then fail end,
       case when weeks >= $5 then req15 end,
       weeks, $3
from usual where weeks >= $5
on conflict (service_id, how) do update
set p50_ms = excluded.p50_ms, fail_pct = excluded.fail_pct, requests_15m = excluded.requests_15m,
    weeks = excluded.weeks, computed_at = excluded.computed_at
returning service_id, how
)
-- Hours that no longer have a usual go.
delete from usual_levels u
where u.service_id in (select id from services where workspace_id = $1)
  and not exists (select 1 from fresh f where f.service_id = u.service_id and f.how = u.how)`

// ComputeUsual recomputes every workspace's usual levels from the last 4
// weeks of finished hours before now. Run it hourly.
func ComputeUsual(ctx context.Context, q db.Querier, now time.Time) error {
	rows, err := q.Query(ctx, `select id, time_zone from workspaces`)
	if err != nil {
		return err
	}
	type wsZone struct {
		id   uuid.UUID
		zone string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (wsZone, error) {
		var w wsZone
		return w, r.Scan(&w.id, &w.zone)
	})
	if err != nil {
		return err
	}
	to := now.UTC().Truncate(time.Hour)
	from := to.Add(-UsualWeeks * 7 * 24 * time.Hour)
	var errs []error
	for _, w := range list {
		zone := "UTC"
		if loc, err := time.LoadLocation(w.zone); err == nil && w.zone != "" {
			zone = loc.String()
		}
		if _, err := q.Exec(ctx, usualSQL, w.id, from, to, zone, UsualMinWeeks); err != nil {
			errs = append(errs, fmt.Errorf("usual levels of workspace %s: %w", w.id, err))
		}
	}
	return errors.Join(errs...)
}

// UsualAt is what service usually does in the hour of the week at falls in,
// in tz. false: that hour has no usual yet.
func UsualAt(ctx context.Context, q db.Querier, service uuid.UUID, at time.Time, tz *time.Location) (Usual, bool, error) {
	var u Usual
	err := q.QueryRow(ctx, `select p50_ms, fail_pct, requests_15m, weeks from usual_levels where service_id = $1 and how = $2`,
		service, HourOfWeek(at, tz)).Scan(&u.P50Ms, &u.FailPct, &u.Requests15m, &u.Weeks)
	if errors.Is(err, pgx.ErrNoRows) {
		return Usual{}, false, nil
	}
	if err != nil {
		return Usual{}, false, err
	}
	return u, true, nil
}
