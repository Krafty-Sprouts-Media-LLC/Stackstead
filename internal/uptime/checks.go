// Package uptime checks every public address of every app from the control
// server, once a minute, and takes check-ins from jobs that run inside apps.
// An address is down only after two failed checks in a row (the second a
// re-check 30 seconds after the first); one good check brings it back.
package uptime

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// Retention of results, daily rows and incidents.
const (
	ResultsKept = 7 * 24 * time.Hour
	DaysKept    = 90 * 24 * time.Hour
)

// Sync makes one check for each own domain of every running app with a
// port, or for its temporary address when it has none, and removes checks
// whose address is gone. A check's path and word are kept, and a new check
// takes them from the part, not from the address (#2007): from another check
// of the same part, also one whose address is going now, else the path of its
// health check, else /.
func Sync(ctx context.Context, q db.Querier) error {
	rows, err := q.Query(ctx, `select id, workspace_id from services
		where kind = 'app' and status = 'running' and live_settings is not null
		  and coalesce((live_settings ->> 'port')::int, 0) > 0 and coalesce(live_settings ->> 'schedule', '') = ''`)
	if err != nil {
		return err
	}
	type ref struct{ id, ws uuid.UUID }
	var refs []ref
	for rows.Next() {
		var r ref
		if err := rows.Scan(&r.id, &r.ws); err != nil {
			rows.Close()
			return err
		}
		refs = append(refs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	keep := map[uuid.UUID][]string{}
	for _, r := range refs {
		own, err := domains.OfService(ctx, q, r.id)
		if err != nil {
			return err
		}
		var addrs []string
		for _, d := range own {
			// An address that sends visitors to the main one is not the
			// site; the main one is checked (#1089).
			if !strings.HasPrefix(d.Host, "*.") && d.Role != domains.RoleRedirect {
				addrs = append(addrs, strings.ToLower(d.Host))
			}
		}
		if len(addrs) == 0 {
			if s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, r.ws, r.id); err == nil {
				if t := domains.Temporary(ctx, q, s); t != "" {
					addrs = append(addrs, t)
				}
			}
		}
		keep[r.id] = addrs
		for _, a := range addrs {
			if _, err := q.Exec(ctx, `insert into uptime_checks (id, workspace_id, service_id, address, path, word)
				select $1, $2, s.id, $4, coalesce(c.path, h.path, '/'), coalesce(c.word, '')
				from services s
				left join lateral (select path, word from uptime_checks where service_id = s.id and (path <> '/' or word <> '')
					order by created_at, address limit 1) c on true
				left join lateral (select live_settings -> 'health' ->> 'path' as path
					where live_settings -> 'health' ->> 'kind' = 'http' and live_settings -> 'health' ->> 'path' like '/%'
					  and coalesce((live_settings -> 'health' ->> 'port')::int, 0) in (0, (live_settings ->> 'port')::int)) h on true
				where s.id = $3
				on conflict (service_id, address) do nothing`, uuid.Must(uuid.NewV7()), r.ws, r.id, a); err != nil {
				return err
			}
		}
	}
	ids := make([]uuid.UUID, 0, len(keep))
	for id := range keep {
		ids = append(ids, id)
	}
	if _, err := q.Exec(ctx, `delete from uptime_checks where not (service_id = any($1))`, ids); err != nil {
		return err
	}
	for id, addrs := range keep {
		if _, err := q.Exec(ctx, `delete from uptime_checks where service_id = $1 and not (address = any($2))`, id, addrs); err != nil {
			return err
		}
	}
	return nil
}

// Rollup writes a row a day (the share of checks up, and the slowest) for
// each finished day still in the results, and deletes results, days and
// incidents past their time.
func Rollup(ctx context.Context, q db.Querier, now time.Time) error {
	today := now.UTC().Truncate(24 * time.Hour)
	// The oldest day in the results has lost its first hours already: a row it
	// has was made from all of it, and stays (#2307).
	whole := today.Add(-ResultsKept)
	if whole.Before(now.Add(-ResultsKept)) {
		whole = whole.Add(24 * time.Hour)
	}
	if _, err := q.Exec(ctx, `insert into uptime_days (check_id, day, up_share, slowest_ms)
		select check_id, (at at time zone 'UTC')::date,
		       (count(*) filter (where up))::real / nullif(count(*) filter (where up is not null), 0), max(ms)
		from uptime_results where at >= $1 and at < $2
		group by 1, 2
		on conflict (check_id, day) do update set up_share = excluded.up_share, slowest_ms = excluded.slowest_ms
		where excluded.day >= $3::date`,
		today.Add(-ResultsKept), today, whole.Format(time.DateOnly)); err != nil {
		return err
	}
	for _, s := range []struct {
		sql string
		age time.Duration
	}{
		{`delete from uptime_results where at < $1`, ResultsKept},
		{`delete from uptime_days where day < ($1 at time zone 'UTC')::date`, DaysKept},
		{`delete from uptime_incidents where ended_at < $1`, DaysKept},
	} {
		if _, err := q.Exec(ctx, s.sql, now.Add(-s.age)); err != nil {
			return err
		}
	}
	return nil
}
