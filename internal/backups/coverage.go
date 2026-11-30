package backups

// Coverage (design, 6.2): each service's backup state, from its runs.
//
//   - covered: every part has a fresh point in every storage of its policy;
//   - one-place: every part has a fresh point, but not in every storage;
//   - late: a part has had nothing succeed in 26 hours (or, on an hourly
//     policy, its last 3 runs failed in every storage);
//   - failing: the last run of a part failed and it has no fresh point;
//   - none: no policy, nothing to back up, or the first backup is on its way.
//
// "Fresh" is within 26 hours for daily policies and 3 hours for hourly ones.

import (
	"cmp"
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

// Coverage states.
const (
	StateCovered  = "covered"
	StateOnePlace = "one-place"
	StateLate     = "late"
	StateFailing  = "failing"
	StateNone     = "none"
)

// PartCoverage is one part of a service: when it last succeeded anywhere,
// and in how many of its storages it has a fresh point.
type PartCoverage struct {
	Part   string     `json:"part"`
	LastAt *time.Time `json:"lastAt"`
	Held   int        `json:"held"`
	Wanted int        `json:"wanted"`
}

// ServiceCoverage is a service's backup state.
type ServiceCoverage struct {
	ServiceID uuid.UUID      `json:"serviceId"`
	Name      string         `json:"name"`
	Kind      string         `json:"kind"`
	Engine    string         `json:"engine,omitempty"` // a database's engine
	ProjectID uuid.UUID      `json:"projectId"`
	Project   string         `json:"project"`
	Env       string         `json:"env"`
	PolicyID  *uuid.UUID     `json:"policyId"`
	Policy    string         `json:"policy"`
	State     string         `json:"state"`
	Reason    string         `json:"reason"`
	Parts     []PartCoverage `json:"parts"`
	LastOK    *time.Time     `json:"lastOk"` // the oldest of its parts' last success
	SQLite    bool           `json:"sqliteHint"`
	// LiveDB names the engine whose files a volume holds (#599), or "".
	LiveDB string `json:"liveDbHint"`
	// Places is where in each storage's bucket its backups are (#1097).
	Places []Place `json:"places"`
}

// Coverage is the backup state of every service the actor may see.
func Coverage(ctx context.Context, q db.Querier, ws uuid.UUID, actor actions.Actor, now time.Time) ([]ServiceCoverage, error) {
	list, err := projects.List(ctx, q, actor, ws)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(list))
	for i, p := range list {
		ids[i] = p.ID
	}
	out, err := coverageOf(ctx, q, ws, nil, ids, now)
	if err != nil || !actor.InstanceAdmin {
		return out, err
	}
	// Instance admins also see the platform's own backup.
	pc, err := PlatformCoverage(ctx, q, now)
	if err != nil {
		return nil, err
	}
	return append([]ServiceCoverage{pc}, out...), nil
}

// last is what the latest runs of one part in one storage say.
type last struct {
	statuses []string // newest first, up to 3
	reason   string   // of the newest
	at       time.Time
	lastOK   *time.Time
	firstAt  time.Time
	sqlite   bool
	liveDB   string
}

type partKey struct {
	service, storage uuid.UUID
	part             string
}

// coverageOf computes coverage for a workspace's services: one service when
// service is set, those in the given projects when projects is not nil.
func coverageOf(ctx context.Context, q db.Querier, ws uuid.UUID, service *uuid.UUID, projectIDs []uuid.UUID, now time.Time) ([]ServiceCoverage, error) {
	rows, err := q.Query(ctx, `select s.id, s.name, s.kind, coalesce(s.settings->'database'->>'engine', ''), e.project_id, p.name, e.name,
			coalesce(jsonb_array_length(s.settings->'volumes'), 0), b.parts, bp.id, coalesce(bp.name, ''), coalesce(bp.every, ''),
			coalesce((select array_agg(storage_id order by storage_id) from backup_policy_storages where policy_id = bp.id), '{}')
		from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		left join service_backup b on b.service_id = s.id left join backup_policies bp on bp.id = b.policy_id
		where s.workspace_id = $1 and s.restore_of is null and ($2::uuid is null or s.id = $2)
		and ($3::uuid[] is null or e.project_id = any($3))
		order by lower(p.name), lower(e.name), lower(s.name)`, ws, service, projectIDs)
	if err != nil {
		return nil, err
	}
	type svc struct {
		c        ServiceCoverage
		volumes  int
		parts    []string
		every    string
		storages []uuid.UUID
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (svc, error) {
		var x svc
		err := r.Scan(&x.c.ServiceID, &x.c.Name, &x.c.Kind, &x.c.Engine, &x.c.ProjectID, &x.c.Project, &x.c.Env, &x.volumes, &x.parts,
			&x.c.PolicyID, &x.c.Policy, &x.every, &x.storages)
		return x, err
	})
	if err != nil {
		return nil, err
	}

	runs := map[partKey]*last{}
	rows, err = q.Query(ctx, `select service_id, storage_id, part, status, reason, finished_at, sqlite, live_db, last_ok, first_at from (
			select service_id, storage_id, part, status, reason, finished_at, sqlite, live_db,
				row_number() over w as n,
				max(finished_at) filter (where status = 'succeeded') over p as last_ok,
				min(queued_at) over p as first_at
			from backup_runs
			where workspace_id = $1 and finished_at is not null and trigger <> 'undo' and ($2::uuid is null or service_id = $2)
			window w as (partition by service_id, storage_id, part order by finished_at desc, id desc),
				p as (partition by service_id, storage_id, part)
		) x where n <= 3 order by service_id, storage_id, part, finished_at desc`, ws, service)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k partKey
		var status, reason string
		var at, firstAt time.Time
		var lastOK *time.Time
		var sqlite bool
		var liveDB string
		if err := rows.Scan(&k.service, &k.storage, &k.part, &status, &reason, &at, &sqlite, &liveDB, &lastOK, &firstAt); err != nil {
			rows.Close()
			return nil, err
		}
		l := runs[k]
		if l == nil {
			l = &last{reason: reason, at: at, lastOK: lastOK, firstAt: firstAt}
			runs[k] = l
		}
		l.statuses = append(l.statuses, status)
		if status == RunSucceeded && k.part == PartVolumes && len(l.statuses) > 0 && !l.sqliteSeen() {
			l.sqlite, l.liveDB = sqlite, liveDB
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]ServiceCoverage, 0, len(list))
	for _, x := range list {
		c := x.c
		c.Parts = []PartCoverage{}
		a := attached{kind: c.Kind, volumes: x.volumes, parts: x.parts}
		wanted := a.wanted()
		switch {
		case c.PolicyID == nil:
			c.State, c.Reason = StateNone, "Not backed up: it follows no backup policy."
			out = append(out, c)
			continue
		case len(wanted) == 0:
			c.State, c.Reason = StateNone, "Nothing to back up yet: the parts it backs up are switched off or empty."
			out = append(out, c)
			continue
		case len(x.storages) == 0:
			c.State, c.Reason = StateNone, "Not backed up: its policy has no storage."
			out = append(out, c)
			continue
		}
		fresh := lateAfter
		if x.every == "hour" {
			fresh = hourlyFresh
		}
		allHeld, someLate, anyFinished, allSome := true, false, false, true
		reason := ""
		for _, part := range wanted {
			pc := PartCoverage{Part: part, Wanted: len(x.storages)}
			var first *time.Time
			failedEverywhere := x.every == "hour"
			for _, st := range x.storages {
				l := runs[partKey{c.ServiceID, st, part}]
				if l == nil {
					failedEverywhere = false
					continue
				}
				anyFinished = true
				if l.statuses[0] == RunSucceeded && now.Sub(l.at) <= fresh {
					pc.Held++
				} else if l.statuses[0] != RunSucceeded && reason == "" {
					reason = l.reason
				}
				if l.lastOK != nil && (pc.LastAt == nil || l.lastOK.After(*pc.LastAt)) {
					pc.LastAt = l.lastOK
				}
				if first == nil || l.firstAt.Before(*first) {
					f := l.firstAt
					first = &f
				}
				if len(l.statuses) < failsInARow {
					failedEverywhere = false
				} else {
					for _, s := range l.statuses[:failsInARow] {
						if s == RunSucceeded {
							failedEverywhere = false
						}
					}
				}
				if l.sqlite {
					c.SQLite = true
					if c.LiveDB == "" || c.LiveDB == "SQLite" {
						c.LiveDB = cmp.Or(l.liveDB, "SQLite")
					}
				}
			}
			switch {
			case pc.LastAt != nil && now.Sub(*pc.LastAt) > lateAfter:
				someLate = true
			case pc.LastAt == nil && first != nil && now.Sub(*first) > lateAfter:
				someLate = true
			case failedEverywhere:
				someLate = true
			}
			if pc.LastAt != nil && (c.LastOK == nil || pc.LastAt.Before(*c.LastOK)) {
				c.LastOK = pc.LastAt
			}
			allHeld = allHeld && pc.Held == pc.Wanted
			allSome = allSome && pc.Held > 0
			c.Parts = append(c.Parts, pc)
		}
		switch {
		case allHeld:
			c.State, c.Reason = StateCovered, "Backed up in every storage."
		case someLate:
			c.State, c.Reason = StateLate, "Nothing has been backed up recently."
			if reason != "" {
				c.Reason += " The last try: " + reason
			}
		case !anyFinished:
			c.State, c.Reason = StateNone, "The first backup is on its way."
		case allSome:
			c.State, c.Reason = StateOnePlace, "The latest backup is not in every storage."
			if reason != "" {
				c.Reason += " " + reason
			}
		default:
			c.State, c.Reason = StateFailing, reason
		}
		out = append(out, c)
	}
	storages := map[uuid.UUID][]uuid.UUID{}
	for _, x := range list {
		if x.c.PolicyID != nil && len(x.storages) > 0 {
			storages[x.c.ServiceID] = x.storages
		}
	}
	places, err := placesOf(ctx, q, ws, storages)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Places = places[out[i].ServiceID]
		if out[i].Places == nil {
			out[i].Places = []Place{}
		}
	}
	return out, nil
}

// sqliteSeen reports whether the newest successful volumes run was read.
func (l *last) sqliteSeen() bool {
	n := 0
	for _, s := range l.statuses {
		if s == RunSucceeded {
			n++
		}
	}
	return n > 1
}
