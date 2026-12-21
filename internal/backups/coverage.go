package backups

// Coverage (design, 6.2): each service's backup state, from its runs.
//
//   - covered: every part has a fresh point in every storage of its policy;
//   - one-place: every part has a fresh point, but not in every storage;
//   - late: a part has had nothing succeed in 26 hours, or the gap between
//     two of its policy's runs plus 2 hours when that is longer (#987) (or, on
//     an hourly policy, its last 3 runs failed in every storage);
//   - failing: the last run of a part failed and it has no fresh point;
//   - none: no policy, nothing to back up, or the first backup is on its way.
//
// "Fresh" is within 26 hours for daily policies and 3 hours for hourly ones.

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// What backup_runs.dump and ServiceCoverage.Dump say (#1428).
const (
	DumpDone    = "dump"    // proto.DumpedDump
	DumpStopped = "stopped" // proto.DumpedStopped
	DumpOne     = "one"     // proto.DumpedOne: only its own database was dumped (#1561 item 3)
	DumpMissing = "missing" // asked, and the helper did not: an older helper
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
	// Dump says how the newest volumes backup of a MySQL or MariaDB app
	// part made its database safe to restore (#1428): DumpDone,
	// DumpStopped, DumpMissing, or "" for any other part.
	Dump string `json:"dump"`
	// DumpFile is where a dumped app part's dump is in its data folder when
	// it is not stackstead-dump.sql: ClickHouse's own backup (#2061).
	DumpFile string `json:"dumpFile,omitempty"`
	// Places is where in each storage's bucket its backups are (#1097).
	Places []Place `json:"places"`
	// SizeBytes is what the newest successful backup of each of its parts
	// holds, added up; AddedBytes what those added to storage; Unmeasured how
	// many of those parts have no size recorded (backups from before it was)
	// (#1947).
	SizeBytes  int64 `json:"sizeBytes"`
	AddedBytes int64 `json:"addedBytes"`
	Unmeasured int   `json:"unmeasured"`
	// Now is a backup running now, or one started by hand that ended in
	// the last 15 minutes (#1095); nil otherwise.
	Now *BackupNow `json:"now"`
}

// BackupNow is what Back up now shows (#1095): running since when, or how
// the last one started by hand ended.
type BackupNow struct {
	// State is running (a part is queued or being copied), done or failed.
	State string `json:"state"`
	// Since is when the running backup's first part was queued.
	Since *time.Time `json:"since,omitempty"`
	// At is when the one started by hand ended; Bytes what it added; Reason
	// why a part failed.
	At     *time.Time `json:"at,omitempty"`
	Bytes  int64      `json:"bytes"`
	Reason string     `json:"reason,omitempty"`
	// WaitingForKey: every queued part waits for its server to be given
	// the backup key (#1629); Reason then says what puts it right.
	WaitingForKey bool `json:"waitingForKey,omitempty"`
}

// nowShownFor is how long the end of a backup started by hand is shown.
const nowShownFor = 15 * time.Minute

// backupsNow is BackupNow for each service of ws that has one.
func backupsNow(ctx context.Context, q db.Querier, ws uuid.UUID, service *uuid.UUID, now time.Time) (map[uuid.UUID]*BackupNow, error) {
	out := map[uuid.UUID]*BackupNow{}
	// Running: any part queued or being copied, whatever started it.
	// Waiting for the key: every part is queued on a server not given the
	// key yet (#1629). A key change's switch is a pause, not a wait.
	rows, err := q.Query(ctx, `select r.service_id, min(r.queued_at),
			bool_and(r.status = 'queued' and r.server_id is not null and not `+hasCurrentWrap("r.workspace_id", "r.server_id")+`
				and not `+keySwitching("r.workspace_id")+`)
		from backup_runs r
		where r.workspace_id = $1 and r.service_id is not null and r.status in ('queued', 'running') and r.trigger <> 'undo'
		and ($2::uuid is null or r.service_id = $2) group by r.service_id`, ws, service)
	if err != nil {
		return nil, err
	}
	waiting := false
	for rows.Next() {
		var id uuid.UUID
		var since time.Time
		var wait bool
		if err := rows.Scan(&id, &since, &wait); err != nil {
			rows.Close()
			return nil, err
		}
		s := since.UTC()
		out[id] = &BackupNow{State: "running", Since: &s, WaitingForKey: wait}
		waiting = waiting || wait
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if waiting {
		reason, err := KeyWaitReason(ctx, q, ws, now)
		if err != nil {
			return nil, err
		}
		for _, n := range out {
			if n.WaitingForKey {
				n.Reason = reason
			}
		}
	}
	// Ended: the newest Back up now (its parts are queued within seconds of
	// each other), once every part of it finished.
	rows, err = q.Query(ctx, `with last as (
			select distinct on (service_id) service_id, queued_at from backup_runs
			where workspace_id = $1 and trigger = 'manual' and ($2::uuid is null or service_id = $2)
			order by service_id, queued_at desc)
		select r.service_id, bool_and(r.finished_at is not null), max(r.finished_at), coalesce(sum(r.bytes), 0),
			coalesce(string_agg(nullif(r.reason, ''), ' ' order by r.part) filter (where r.status <> 'succeeded'), ''),
			bool_or(r.status <> 'succeeded')
		from backup_runs r join last l on l.service_id = r.service_id
		where r.workspace_id = $1 and r.trigger = 'manual' and r.queued_at >= l.queued_at - interval '1 minute'
		group by r.service_id`, ws, service)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var ended bool
		var at *time.Time
		var bytes int64
		var reason string
		var failed bool
		if err := rows.Scan(&id, &ended, &at, &bytes, &reason, &failed); err != nil {
			return nil, err
		}
		if out[id] != nil || !ended || at == nil || now.Sub(*at) > nowShownFor {
			continue
		}
		t := at.UTC()
		n := &BackupNow{State: "done", At: &t, Bytes: bytes}
		if failed {
			n.State, n.Reason = "failed", reason
		}
		out[id] = n
	}
	return out, rows.Err()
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
	if err != nil {
		return out, err
	}
	if err := addSizes(ctx, q, ws, out); err != nil {
		return nil, err
	}
	// What held a skipped backup is named only to someone who sees that app.
	all, _, err := projects.Visible(ctx, q, actor, ws)
	if err != nil {
		return nil, err
	}
	names, err := VisibleNames(ctx, q, ws, all, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Reason = HideHolder(out[i].Reason, names)
		if out[i].Now != nil {
			out[i].Now.Reason = HideHolder(out[i].Now.Reason, names)
		}
	}
	if !actor.InstanceAdmin {
		return out, nil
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
	dump     string // of the newest successful volumes run (#1428)
}

type partKey struct {
	service, storage uuid.UUID
	part             string
}

// coverageOf computes coverage for a workspace's services: one service when
// service is set, those in the given projects when projects is not nil.
func coverageOf(ctx context.Context, q db.Querier, ws uuid.UUID, service *uuid.UUID, projectIDs []uuid.UUID, now time.Time) ([]ServiceCoverage, error) {
	rows, err := q.Query(ctx, `select s.id, s.name, s.kind, coalesce(s.settings->'database'->>'engine', ''), s.image, e.project_id, p.name, e.name,
			coalesce(jsonb_array_length(s.settings->'volumes'), 0), b.parts, bp.id, coalesce(bp.name, ''), coalesce(bp.every, ''), coalesce(bp.hours, 1), coalesce(bp.at, ''),
			coalesce(bp.at2, ''), coalesce(bp.days, '{}'), coalesce(bp.month_day, 0),
			coalesce((select array_agg(storage_id order by storage_id) from backup_policy_storages where policy_id = bp.id), '{}'),
			(s.kind = 'database' and coalesce((s.settings->>'paused')::boolean, false))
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
		policy   Policy // its schedule only
		storages []uuid.UUID
		stopped  bool
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (svc, error) {
		var x svc
		var image string
		err := r.Scan(&x.c.ServiceID, &x.c.Name, &x.c.Kind, &x.c.Engine, &image, &x.c.ProjectID, &x.c.Project, &x.c.Env, &x.volumes, &x.parts,
			&x.c.PolicyID, &x.c.Policy, &x.policy.Every, &x.policy.Hours, &x.policy.At,
			&x.policy.At2, &x.policy.Days, &x.policy.MonthDay, &x.storages, &x.stopped)
		if x.c.Kind == "app" && proto.ClickHouseImage(image) {
			x.c.DumpFile = "backups/" + proto.ClickHouseDumpFile
		}
		return x, err
	})
	if err != nil {
		return nil, err
	}

	runs := map[partKey]*last{}
	rows, err = q.Query(ctx, `select service_id, storage_id, part, status, reason, finished_at, sqlite, live_db, dump, last_ok, first_at from (
			select service_id, storage_id, part, status, reason, finished_at, sqlite, live_db, dump,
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
		var liveDB, dump string
		if err := rows.Scan(&k.service, &k.storage, &k.part, &status, &reason, &at, &sqlite, &liveDB, &dump, &lastOK, &firstAt); err != nil {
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
			l.sqlite, l.liveDB, l.dump = sqlite, liveDB, dump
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
		// A part is held while its last backup is not older than the gap
		// between two runs, plus 2 hours; late after that (#987).
		late := x.policy.lateWindow()
		fresh := late
		if x.policy.Every == "hour" {
			fresh = max(hourlyFresh, time.Duration(x.policy.everyHours())*time.Hour+2*time.Hour)
		}
		allHeld, someLate, anyFinished, allSome := true, false, false, true
		reason := ""
		for _, part := range wanted {
			pc := PartCoverage{Part: part, Wanted: len(x.storages)}
			var first *time.Time
			failedEverywhere := x.policy.Every == "hour"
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
				if l.dump == DumpMissing || (l.dump != "" && c.Dump != DumpMissing) {
					c.Dump = l.dump
				}
				if l.sqlite {
					c.SQLite = true
					if c.LiveDB == "" || c.LiveDB == "SQLite" {
						c.LiveDB = cmp.Or(l.liveDB, "SQLite")
					}
				}
			}
			switch {
			case pc.LastAt != nil && now.Sub(*pc.LastAt) > late:
				someLate = true
			case pc.LastAt == nil && first != nil && now.Sub(*first) > late:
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
			if c.Dump == DumpMissing {
				// Its files were copied while the server ran, with no dump
				// first: that copy may not start again, so it is not "Covered"
				// (#1428).
				c.State, c.Reason = StateFailing, "Its database files were copied while it ran, without a dump first, so this copy may not restore. Update this server's helper: the next backup dumps it first."
			}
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
		// A database held stopped (#1034) is not copied, and its data cannot
		// change, so it is not late: it says so instead. A backup that failed
		// or reached only some storages before it stopped keeps saying so
		// (#1034 review): stopping it does not make that copy whole.
		switch {
		case !x.stopped:
		case reason != "" && c.State != StateOnePlace:
			// The last try failed: still failing, however long ago, and
			// never turned into "late" then "nothing to copy".
			c.State, c.Reason = StateFailing, strings.TrimSpace(reason+" It is stopped now, so nothing is copied until it starts again.")
		case c.State == StateFailing || c.State == StateOnePlace:
			c.Reason = strings.TrimSpace(c.Reason + " It is stopped now, so nothing is copied until it starts again.")
		default:
			c.State, c.Reason = StateNone, "It is stopped, so nothing is copied until it starts again; its newest copy is from before it stopped."
			if c.LastOK == nil {
				c.Reason = "It is stopped and was not backed up before; nothing is copied until it starts again."
			}
		}
		out = append(out, c)
	}
	nows, err := backupsNow(ctx, q, ws, service, now)
	if err != nil {
		return nil, err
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
		out[i].Now = nows[out[i].ServiceID]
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

// addSizes fills each service's size from the newest successful run of each
// of its parts, however many runs came since (#1947).
func addSizes(ctx context.Context, q db.Querier, ws uuid.UUID, list []ServiceCoverage) error {
	ids := make([]uuid.UUID, len(list))
	at := make(map[uuid.UUID]int, len(list))
	for i, c := range list {
		ids[i], at[c.ServiceID] = c.ServiceID, i
	}
	// Only the parts the service backs up now: one it no longer backs up
	// leaves the total (#1967). backup_runs_newest_succeeded keeps it quick.
	rows, err := q.Query(ctx, `select distinct on (r.service_id, r.part) r.service_id, r.bytes, r.source_bytes from backup_runs r
		join service_backup b on b.service_id = r.service_id and r.part = any(b.parts)
		where r.workspace_id = $1 and r.service_id = any($2) and r.status = 'succeeded'
		order by r.service_id, r.part, coalesce(r.finished_at, r.queued_at) desc, r.id desc`, ws, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var added int64
		var source *int64
		if err := rows.Scan(&id, &added, &source); err != nil {
			return err
		}
		c := &list[at[id]]
		c.AddedBytes += added
		if source == nil {
			c.Unmeasured++
		} else {
			c.SizeBytes += *source
		}
	}
	return rows.Err()
}
