package alerts

// Which app fills a disk, and a part that writes much outside its volumes
// (#2524), both from the measures internal/diskuse keeps.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// KindDiskOutside is a part that wrote much in its container, outside its
// volumes: it fills the server's disk, and the next deploy throws it away.
const KindDiskOutside = "disk-outside"

const (
	// outsideOver raises it, outsideOK clears it, in bytes.
	outsideOver = 5 << 30
	outsideOK   = 4 << 30
	// grewWorth is the least growth in a week worth naming.
	grewWorth = 1 << 30
)

// paceWords says a pace after "at its pace": " of 3.1 GB a day"; empty when
// it is under 1 MB.
func paceWords(perDay float64) string {
	if perDay < 1<<20 {
		return ""
	}
	return " of " + sizeWords(int64(perDay)) + " a day"
}

// grewMost names the app whose data grew most on server this week, as a
// sentence with a space before it; empty when that is not known, or little.
func grewMost(ctx context.Context, q db.Querier, server uuid.UUID, now time.Time) (string, error) {
	var app string
	var grew int64
	err := q.QueryRow(ctx, `with now as (select max(day) as day from disk_days where server_id = $1 and day > $2::date - 3),
		week as (select max(day) as day from disk_days where server_id = $1 and day between $2::date - 10 and $2::date - 7)
		select p.name || case when e.id = p.production_env_id then '' else ' (' || e.name || ')' end,
			sum(case when d.day = now.day then d.bytes else -d.bytes end)::bigint as grew
		from disk_days d cross join now cross join week
			join environments e on e.id = d.environment_id join projects p on p.id = e.project_id
		where d.server_id = $1 and week.day is not null and d.day in (now.day, week.day)
		group by e.id, p.id order by grew desc limit 1`, server, now.UTC().Format(time.DateOnly)).Scan(&app, &grew)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && grew < grewWorth {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(" %s grew most this week, by %s.", app, sizeWords(grew)), nil
}

// outsideRule raises Writing outside its volumes for each part whose
// containers hold 5 GB or more beside their image, by its server's last
// measure, and clears it when a later measure finds under 4 GB or a deploy
// has replaced the containers since.
func (r *Rules) outsideRule(ctx context.Context) error {
	rows, err := r.pool().Query(ctx, `with m as (
			select (d ->> 'service')::uuid as id, (d ->> 'bytes')::bigint as bytes, r.at
			from disk_reports r cross join lateral jsonb_array_elements(case when jsonb_typeof(r.report -> 'data') = 'array' then r.report -> 'data' else '[]' end) d
			where coalesce(d ->> 'service', '') <> '')
		select s.id, s.workspace_id, s.name, v.name, coalesce(m.bytes, 0),
			exists (select 1 from deployments x where (x.service_id = s.id or s.id = any(x.service_ids)) and x.status = 'succeeded' and x.finished_at > r.at),
			exists (select 1 from alerts a where a.workspace_id = s.workspace_id and a.kind = $1 and a.subject_id = s.id and a.state = 'open')
		from services s join environments e on e.id = s.environment_id join servers v on v.id = e.server_id
			join disk_reports r on r.server_id = v.id left join m on m.id = s.id
		where v.removed_at is null and r.at is not null
			and (m.bytes >= $2 or exists (select 1 from alerts a where a.workspace_id = s.workspace_id and a.kind = $1 and a.subject_id = s.id and a.state = 'open'))`,
		KindDiskOutside, int64(outsideOver))
	if err != nil {
		return err
	}
	type part struct {
		id, ws         uuid.UUID
		name, server   string
		bytes          int64
		replaced, open bool
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p part, err error) {
		err = row.Scan(&p.id, &p.ws, &p.name, &p.server, &p.bytes, &p.replaced, &p.open)
		return p, err
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range list {
		switch {
		case p.replaced || p.bytes < outsideOK:
			if p.open {
				errs = append(errs, r.E.Clear(ctx, &p.ws, KindDiskOutside, p.id))
			}
		case p.bytes >= outsideOver:
			errs = append(errs, r.E.Raise(ctx, Alert{WorkspaceID: &p.ws, Kind: KindDiskOutside, SubjectKind: "service", SubjectID: p.id, Name: p.name, Severity: Action,
				Title:   "Writing outside its volumes: " + p.name,
				What:    fmt.Sprintf("%s has written %s on %s outside its volumes.", p.name, sizeWords(p.bytes), p.server),
				Matters: "It fills the server's disk, and the next deploy throws these files away.",
				Todo:    "If the files matter, give the folder a volume in the app's settings. If they do not, such as a cache or logs, have the app keep fewer. A deploy removes what is there now.",
				Link:    servicePage(ctx, r.pool(), p.ws, p.id, "metrics"),
			}))
		}
	}
	return errors.Join(errs...)
}
