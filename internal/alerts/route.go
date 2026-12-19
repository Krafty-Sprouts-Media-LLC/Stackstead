// How loud an alert is, and where it goes. Every alert falls into one of
// three levels (Wake me, Tell me today, Just keep it), worked out from its
// kind, its severity and its app: an app that matters less, or a copy that
// is not production, waits for the morning, except when data is at risk,
// which always wakes (spec docs/superpowers/specs/2026-11-21-alert-routing-design.md, section 6).
package alerts

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// dataAtRisk are the kinds that mean data could be lost, whatever their
// severity: they wake people for every app and every copy.
var dataAtRisk = map[string]bool{
	KindBackupFailing:     true,
	KindBackupLate:        true,
	KindBackupGroup:       true,
	KindStorageFull:       true,
	KindPlatformBackup:    true,
	KindDiskFull:          true,
	KindRestoreTestFailed: true,
	KindBackupKeyWaiting:  true,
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

// LevelFor is the level a's messages go out at, from its route: what the
// list of alerts shows, so a label never disagrees with where the alert went
// (#1828). a needs its kind, severity, subject and workspace.
func LevelFor(ctx context.Context, q db.Querier, a Alert) notify.Level {
	return (&Engine{}).route(ctx, q, a).Level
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
	if a.Kind == KindSitesDown {
		// About a whole server: it follows its most important app (owner,
		// 2026-12-04). It wakes if any app on it would; otherwise it takes
		// the highest level among them.
		r.Level = serverLevel(ctx, q, a)
		return r
	}
	if a.Kind == KindBackupGroup {
		// About a server, for the people of the apps whose parts it holds.
		r.Level = LevelOf(a.Kind, a.Severity, false, false)
		r.Mine = e.groupPeople(ctx, q, a)
		// Its words name each app: a member who sees only some apps hears of
		// it only when they see all of them; its end names them as it began,
		// so only those it was sent to hear that (private security item, 2.0.5).
		if a.id != uuid.Nil {
			r.AppsUnknown = true
		} else if a.WorkspaceID != nil && a.ServerID != nil {
			for _, m := range GroupMembers(ctx, q, *a.WorkspaceID, *a.ServerID, a.Detail, e.now(), nil) {
				if !slices.Contains(r.Apps, m.App) {
					r.Apps = append(r.Apps, m.App)
				}
			}
		}
		return r
	}
	svc := serviceOf(ctx, q, a)
	if svc == nil {
		r.Level = LevelOf(a.Kind, a.Severity, false, false)
		return r
	}
	var project uuid.UUID
	var isDatabase, mattersLess, quietCopy bool
	// Production is the project's stored mark, always set (00106).
	err := q.QueryRow(ctx, `select p.id, s.kind = 'database', p.matters_less,
			not en.loud and en.id is distinct from p.production_env_id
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

// serverLevel is the highest level an alert of a's kind and severity would
// have on any app with a checked address on a's server, in a's workspace.
// An address whose Site down is muted wakes no one on its own, so it does
// not count (#1371 review).
// With no such app, it is the level the kind and severity give.
func serverLevel(ctx context.Context, q db.Querier, a Alert) notify.Level {
	rows, err := q.Query(ctx, `select distinct s.kind = 'database', p.matters_less,
			not en.loud and en.id is distinct from p.production_env_id,
			exists (select 1 from alert_mutes m where m.workspace_id = k.workspace_id and m.kind = $3 and m.subject_id = k.id)
		from uptime_checks k join services s on s.id = k.service_id join environments en on en.id = s.environment_id
		join projects p on p.id = en.project_id
		where en.server_id = $1 and k.workspace_id is not distinct from $2`,
		a.SubjectID, a.WorkspaceID, KindSiteDown)
	if err != nil {
		return LevelOf(a.Kind, a.Severity, false, false)
	}
	defer rows.Close()
	rank := map[notify.Level]int{notify.Keep: 1, notify.Today: 2, notify.Wake: 3}
	var best notify.Level
	muted := false
	for rows.Next() {
		var isDatabase, mattersLess, quietCopy, isMuted bool
		if rows.Scan(&isDatabase, &mattersLess, &quietCopy, &isMuted) != nil {
			continue
		}
		if isMuted {
			muted = true
			continue
		}
		if l := LevelOf(a.Kind, a.Severity, isDatabase, mattersLess || quietCopy); rank[l] > rank[best] {
			best = l
		}
	}
	if rows.Err() != nil {
		return LevelOf(a.Kind, a.Severity, false, false)
	}
	if best == "" {
		if muted {
			// Every address on it is muted: no app would wake anyone, but a
			// whole server down is still told, today.
			return notify.Today
		}
		return LevelOf(a.Kind, a.Severity, false, false)
	}
	return best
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

// groupPeople are the people added to any app that has a part in a grouped
// backup alert: those who take "only what is mine" are told of it for theirs.
func (e *Engine) groupPeople(ctx context.Context, q db.Querier, a Alert) []uuid.UUID {
	if a.id != uuid.Nil {
		// Ending: whoever was sent its opening or a reminder as theirs hears it ends.
		rows, err := q.Query(ctx, `select distinct user_id from notification_outbox where alert_id = $1 and mine and user_id is not null`, a.id)
		if err != nil {
			return nil
		}
		defer rows.Close()
		var out []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			if rows.Scan(&id) == nil {
				out = append(out, id)
			}
		}
		return out
	}
	if a.WorkspaceID == nil || a.ServerID == nil {
		return nil
	}
	var apps []uuid.UUID
	for _, m := range GroupMembers(ctx, q, *a.WorkspaceID, *a.ServerID, a.Detail, e.now(), nil) {
		apps = append(apps, m.App)
	}
	rows, err := q.Query(ctx, `select distinct user_id from project_people where project_id = any($1)`, apps)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}
