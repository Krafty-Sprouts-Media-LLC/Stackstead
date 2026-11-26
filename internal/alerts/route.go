// How loud an alert is, and where it goes. Every alert falls into one of
// three levels (Wake me, Tell me today, Just keep it), worked out from its
// kind, its severity and its app: an app that matters less, or a copy that
// is not production, waits for the morning, except when data is at risk,
// which always wakes (spec docs/superpowers/specs/2026-11-21-alert-routing-design.md, section 6).
package alerts

import (
	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// dataAtRisk are the kinds that mean data could be lost, whatever their
// severity: they wake people for every app and every copy.
var dataAtRisk = map[string]bool{
	KindBackupFailing:     true,
	KindBackupLate:        true,
	KindStorageFull:       true,
	KindPlatformBackup:    true,
	KindDiskFull:          true,
	KindRestoreTestFailed: true,
}

// DataAtRisk reports whether an alert of this kind means data could be
// lost: a database that stopped or is crashing counts too.
func DataAtRisk(kind string, isDatabase bool) bool {
	return dataAtRisk[kind] || isDatabase && (kind == KindStopped || kind == KindCrashing)
}

// LevelOf is an alert's level. Data at risk always wakes; otherwise an
// outage wakes, an action is for today and an advisory is kept. quietApp
// (an app that matters less, or a copy that is not production) turns a
// wake into today.
func LevelOf(kind, severity string, isDatabase, quietApp bool) notify.Level {
	if DataAtRisk(kind, isDatabase) {
		return notify.Wake
	}
	switch severity {
	case Outage:
		if quietApp {
			return notify.Today
		}
		return notify.Wake
	case Advisory:
		return notify.Keep
	}
	return notify.Today
}

// serviceOf is the service an alert is about, when it is about one: the
// service itself, or the service an uptime check or a check-in watches.
func serviceOf(ctx context.Context, q db.Querier, a Alert) *uuid.UUID {
	var id *uuid.UUID
	switch a.SubjectKind {
	case "service":
		return &a.SubjectID
	case "check":
		_ = q.QueryRow(ctx, `select service_id from uptime_checks where id = $1`, a.SubjectID).Scan(&id)
	case "checkin":
		_ = q.QueryRow(ctx, `select service_id from checkins where id = $1`, a.SubjectID).Scan(&id)
	case "limit":
		// The part it watches, or an app's first web part: the app decides its routing.
		_ = q.QueryRow(ctx, `select coalesce(l.service_id, (select s.id from services s where s.environment_id = l.environment_id
			and coalesce((coalesce(s.live_settings, s.settings) ->> 'port')::int, 0) > 0 order by s.created_at, s.id limit 1),
			(select s.id from services s where s.environment_id = l.environment_id order by s.created_at, s.id limit 1))
			from limits l where l.id = $1`, a.SubjectID).Scan(&id)
	}
	return id
}

// route is where a's messages go: its level, worked out from its app (does
// it matter less, is this its production copy or a copy marked as loud) and
// whether it is about a database. An alert about no app keeps the level its
// kind and severity give.
func (e *Engine) route(ctx context.Context, q db.Querier, a Alert) notify.Route {
	r := notify.Route{}
	if a.SubjectKind == "notification-channel" {
		// A channel's own trouble is not told through that channel.
		ch := a.SubjectID
		r.Skip = &ch
	}
	svc := serviceOf(ctx, q, a)
	if svc == nil {
		r.Level = LevelOf(a.Kind, a.Severity, false, false)
		return r
	}
	var project uuid.UUID
	var isDatabase, mattersLess, quietCopy bool
	// Production is the project's mark; a project without one (made after
	// the mark arrived, or whose production was removed) falls back to the
	// environment named production, else the first made.
	err := q.QueryRow(ctx, `select p.id, s.kind = 'database', p.matters_less,
			not en.loud and en.id is distinct from coalesce(p.production_env_id,
				(select e2.id from environments e2 where e2.project_id = p.id
				 order by lower(e2.name) = 'production' desc, e2.created_at, e2.id limit 1))
		from services s join environments en on en.id = s.environment_id join projects p on p.id = en.project_id
		where s.id = $1`, *svc).Scan(&project, &isDatabase, &mattersLess, &quietCopy)
	if err != nil {
		r.Level = LevelOf(a.Kind, a.Severity, false, false)
		return r
	}
	r.ProjectID = &project
	r.Level = LevelOf(a.Kind, a.Severity, isDatabase, mattersLess || quietCopy)
	r.Mine = mine(ctx, q, a.Kind, *svc, project)
	return r
}

// mine are the people an alert is theirs for: the people added to its app,
// and, for a failed deploy, whoever started it.
func mine(ctx context.Context, q db.Querier, kind string, svc, project uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	rows, err := q.Query(ctx, `select user_id from project_people where project_id = $1
		union select started_by_user from (select started_by_user from deployments
			where $3 and (service_id = $2 or $2 = any(service_ids)) and status = 'failed' order by created_at desc limit 1) d
		where started_by_user is not null`, project, svc, kind == KindDeployFailed)
	if err != nil {
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}
