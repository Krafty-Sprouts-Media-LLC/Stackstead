// Alerts, uptime checks and check-ins. Everyone sees the alerts and checks of
// the projects they see, and every server alert; developers snooze; admins
// mute rules, set a check's path and word, and make check-ins (and alone see
// a check-in's URL).
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/uptime"
)

func (s *server) mountAlerts(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, 200, path) })
	}
	id := map[string]string{"id": "id"}
	base := "/api/v1/workspaces/{ws}"
	h("GET "+base+"/alerts", ws(s.listAlerts))
	h("GET "+base+"/alerts/count", ws(s.alertCount))
	h("GET "+base+"/alerts/mutes", ws(s.listMutes))
	h("GET "+base+"/alerts/{id}", ws(s.getAlert))
	h("POST "+base+"/alerts/{id}/snooze", act("alert.snooze", id))
	h("POST "+base+"/alerts/mute", act("alert.mute", nil))
	h("DELETE "+base+"/alerts/mute", act("alert.unmute", nil))
	h("GET "+base+"/uptime", ws(s.listUptime))
	h("GET "+base+"/uptime/{id}", ws(s.getUptimeCheck))
	h("PUT "+base+"/uptime/{id}", act("uptime.check.set", id))
	h("GET "+base+"/checkins", ws(s.listCheckins))
	h("POST "+base+"/checkins", act("checkin.save", nil))
	h("PUT "+base+"/checkins/{id}", act("checkin.save", id))
	h("POST "+base+"/checkins/{id}/renew", act("checkin.renew", id))
	h("DELETE "+base+"/checkins/{id}", act("checkin.delete", id))
}

// visible gives the project filter for a request: all, or these ids.
func (s *server) visible(r *http.Request) (bool, []uuid.UUID, error) {
	return projects.Visible(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r))
}

// alertScope joins an alert to the project it is about, if any: a service,
// a check of a service, a check-in on a service, or a limit set on an app.
// Alerts about no project (servers, storages) are for everyone in the workspace.
const alertScope = `from alerts a
	left join uptime_checks uc on a.subject_kind = 'check' and uc.id = a.subject_id
	left join checkins ck on a.subject_kind = 'checkin' and ck.id = a.subject_id
	left join services sv on sv.id = case when a.subject_kind = 'service' then a.subject_id else coalesce(uc.service_id, ck.service_id) end
	left join limits lm on a.subject_kind = 'limit' and lm.id = a.subject_id
	left join environments en on en.id = coalesce(sv.environment_id, lm.environment_id)
	left join ai_requests ar on a.subject_kind = 'ai-request' and ar.id = a.subject_id
	where a.workspace_id = $1 and ($2::bool or (ar.id is null and en.project_id is null) or en.project_id = any($3) or ar.project_id = any($3))`

// alertsKept is how far back alerts that ended are listed.
const alertsKept = 90 * 24 * time.Hour

// alertFilter narrows the alerts read.
type alertFilter struct {
	state string // open or resolved; empty for either
	limit int
	// project and env keep one app's alerts (#2530): of its parts, addresses,
	// check-ins and limits, and of the server it runs on, which hit it too.
	project, env *uuid.UUID
	id           *uuid.UUID // this one alone
}

func (s *server) listAlerts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := alertFilter{state: "open"}
	if q.Get("state") == "resolved" {
		f.state = "resolved"
	}
	f.limit, _ = strconv.Atoi(q.Get("limit"))
	for name, to := range map[string]**uuid.UUID{"project": &f.project, "env": &f.env} {
		if raw := q.Get(name); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				WriteError(w, errNotFound, s.Logf)
				return
			}
			*to = &id
		}
	}
	list, err := s.readAlerts(r, f)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"alerts": list})
}

// alertStep is one moment of an alert's story.
type alertStep struct {
	At   time.Time `json:"at"`
	Step string    `json:"step"` // began, told, ended
	Text string    `json:"text"`
}

// getAlert is one alert with its story (#2530): when it began, which channels
// were told (messages are kept 30 days), and how it ended.
func (s *server) getAlert(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	list, err := s.readAlerts(r, alertFilter{id: &id})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if len(list) == 0 {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	a, ctx, ws := list[0], r.Context(), workspaceFrom(r)
	story := []alertStep{{At: a["openedAt"].(time.Time), Step: "began", Text: a["what"].(string)}}
	var toldAt *time.Time
	var told string
	if err := s.Pool.QueryRow(ctx, `select min(o.sent_at), coalesce(string_agg(distinct c.name, ', '), '') from notification_outbox o
		join notification_channels c on c.id = o.channel_id where o.alert_id = $1 and o.role = 'opened' and o.sent_at is not null`, id).Scan(&toldAt, &told); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if toldAt != nil {
		story = append(story, alertStep{At: *toldAt, Step: "told", Text: told})
	}
	if ended, _ := a["resolvedAt"].(*time.Time); ended != nil {
		var how string
		all, ids, err := s.visible(r)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		// A grouped alert's own words may name apps this person cannot see.
		if all || a["kind"] != alerts.KindBackupGroup {
			err = s.Pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'alert.resolved' and target_id = $2 and detail ->> 'alert' = $3
				order by id desc limit 1`, ws, a["subjectId"].(uuid.UUID).String(), id.String()).Scan(&how)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				WriteError(w, err, s.Logf)
				return
			}
			names, err := backups.VisibleNames(ctx, s.Pool, ws, all, ids)
			if err != nil {
				WriteError(w, err, s.Logf)
				return
			}
			how = backups.HideHolder(how, names)
		}
		story = append(story, alertStep{At: *ended, Step: "ended", Text: how})
	}
	writeJSON(w, 200, map[string]any{"alert": a, "story": story})
}

// readAlerts reads the alerts a person may see that f keeps: open ones worst
// first, ended ones newest first.
func (s *server) readAlerts(r *http.Request, f alertFilter) ([]map[string]any, error) {
	list := []map[string]any{}
	all, ids, err := s.visible(r)
	if err != nil {
		return nil, err
	}
	if f.project != nil && !all && !slices.Contains(ids, *f.project) {
		return list, nil // not even its server's alerts: that would say where it runs
	}
	if f.limit <= 0 || f.limit > 500 {
		f.limit = 200
	}
	order := `case a.severity when 'outage' then 0 when 'action' then 1 else 2 end, a.opened_at desc`
	if f.state == "resolved" {
		order = `a.resolved_at desc`
	}
	// times is how often this trouble of this subject came in the 30 days up to it.
	rows, err := s.Pool.Query(r.Context(), `select a.id, a.kind, a.subject_kind, a.subject_id, a.name, a.severity, a.state, a.opened_at, a.resolved_at,
			a.snoozed_until, a.snoozed_till_resolved, a.title, a.what, a.matters, a.todo, a.detail, a.link, sv.id,
			a.cause_strength, a.cause_text, a.cause_short, a.cause_facts, a.cause_action, a.caused_by, a.held, a.full_in_days, a.server_id,
			coalesce(en.project_id, ar.project_id), en.id,
			(select count(*) from alerts b where b.workspace_id = a.workspace_id and b.kind = a.kind and b.subject_id = a.subject_id
				and b.opened_at > a.opened_at - interval '30 days' and b.opened_at <= a.opened_at)
		`+alertScope+` and ($4 = '' or a.state = $4) and (a.state = 'open' or a.resolved_at > $5) and ($7::uuid is null or a.id = $7)
			and ($8::uuid is null or (coalesce(en.project_id, ar.project_id) = $8 and ($9::uuid is null or en.id = $9))
				or (a.subject_kind = 'server' and coalesce(a.server_id, a.subject_id) in (select e.server_id from environments e
					where e.workspace_id = a.workspace_id and e.project_id = $8 and ($9::uuid is null or e.id = $9) and coalesce(a.resolved_at, now()) > e.created_at)))
		order by `+order+` limit $6`, workspaceFrom(r), all, ids, f.state, s.Now().Add(-alertsKept), f.limit, f.id, f.project, f.env)
	if err != nil {
		return nil, err
	}
	// Read to the end before anything else is asked: a list that holds its
	// connection while it waits for another can use up the pool with a few more.
	type alertRow struct {
		id, subject                                                                     uuid.UUID
		svc                                                                             *uuid.UUID
		kind, subjectKind, name, severity, st, title, what, matters, todo, detail, link string
		opened                                                                          time.Time
		resolved, snoozedUntil                                                          *time.Time
		tillResolved, held                                                              bool
		strength, causeText, short                                                      string
		facts, action                                                                   []byte
		causedBy                                                                        *uuid.UUID
		fullIn                                                                          *float64
		groupServer, project, env                                                       *uuid.UUID
		times                                                                           int
	}
	read, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (a alertRow, err error) {
		err = row.Scan(&a.id, &a.kind, &a.subjectKind, &a.subject, &a.name, &a.severity, &a.st, &a.opened, &a.resolved, &a.snoozedUntil, &a.tillResolved,
			&a.title, &a.what, &a.matters, &a.todo, &a.detail, &a.link, &a.svc, &a.strength, &a.causeText, &a.short, &a.facts, &a.action, &a.causedBy, &a.held, &a.fullIn, &a.groupServer,
			&a.project, &a.env, &a.times)
		return a, err
	})
	if err != nil {
		return nil, err
	}
	ws := workspaceFrom(r)
	// A skipped backup's reason names what held its server's slot: not an app this person cannot see.
	names, err := backups.VisibleNames(r.Context(), s.Pool, ws, all, ids)
	if err != nil {
		return nil, err
	}
	for _, a := range read {
		detail, what, causeText, short := backups.HideHolder(a.detail, names), backups.HideHolder(a.what, names),
			backups.HideHolder(a.causeText, names), backups.HideHolder(a.short, names)
		item := map[string]any{"id": a.id, "kind": a.kind, "subjectKind": a.subjectKind, "subjectId": a.subject, "serviceId": a.svc,
			"name": a.name, "severity": a.severity, "state": a.st,
			"level": alerts.LevelFor(r.Context(), s.Pool, alerts.Alert{WorkspaceID: &ws, Kind: a.kind, Severity: a.severity, SubjectKind: a.subjectKind, SubjectID: a.subject}), "openedAt": a.opened, "resolvedAt": a.resolved,
			"snoozedUntil": a.snoozedUntil, "snoozedTillResolved": a.tillResolved,
			"title": a.title, "what": what, "matters": a.matters, "todo": a.todo, "detail": detail, "link": a.link,
			"projectId": a.project, "environmentId": a.env, "times": a.times,
			"cause": causeJSON(a.strength, causeText, short, a.facts, a.action, a.causedBy, a.held)}
		// The fix right under an open alert, when its cause has one (#850): worked out now, never stored.
		if a.st == "open" {
			if fix := alerts.FixFor(r.Context(), s.Pool, s.Servers, ws, a.kind, a.subject, short); fix != nil {
				item["fix"] = fix
			}
		}
		if a.groupServer != nil {
			item["serverId"] = *a.groupServer
		}
		// The parts a grouped backup alert is about, those of apps this person can see; for
		// someone who sees only some apps, its words name only those (#1951).
		if a.kind == alerts.KindBackupGroup {
			members := []map[string]any{}
			var seen []alerts.GroupMember
			every := alerts.GroupMembersOf(r.Context(), s.Pool, a.id, s.Now()) // none once it has ended
			for _, m := range every {
				if all || slices.Contains(ids, m.App) {
					seen = append(seen, m)
					members = append(members, map[string]any{"serviceId": m.Service, "name": m.Name, "appId": m.App, "app": m.AppName})
				}
			}
			if a.st == "open" {
				item["members"] = members
			}
			// It is an app's only when the app is in it; which apps were is not kept once it ends.
			if f.project != nil && !slices.ContainsFunc(seen, func(m alerts.GroupMember) bool { return m.App == *f.project }) {
				continue
			}
			if !all {
				item["title"], item["what"], item["todo"] = alerts.GroupWords(a.name, detail, seen, len(every))
			}
		}
		// What a filling disk's alert said when it was last raised, so the header and the strip agree (#1798).
		if a.st == "open" && a.fullIn != nil {
			item["fullInDays"] = *a.fullIn
		}
		list = append(list, item)
	}
	return list, nil
}

// listMutes lists the rules turned off for one thing each (#2325), named as
// their last alert was: a rule is turned off on an alert. What is gone since
// has nothing left to turn on.
func (s *server) listMutes(w http.ResponseWriter, r *http.Request) {
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	rows, err := s.Pool.Query(r.Context(), `select distinct on (a.kind, a.subject_id) a.kind, a.subject_id, a.name, coalesce(en.project_id, ar.project_id), en.id `+
		alertScope+` and exists (select 1 from alert_mutes m where m.workspace_id = a.workspace_id and m.kind = a.kind and m.subject_id = a.subject_id)
			and (a.subject_kind not in ('service', 'check', 'checkin', 'limit') or en.id is not null)
			and (a.subject_kind <> 'server' or exists (select 1 from servers v where v.id = a.subject_id and v.removed_at is null))
		order by a.kind, a.subject_id, a.opened_at desc`, workspaceFrom(r), all, ids)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	type mute struct {
		Kind          string     `json:"kind"`
		SubjectID     uuid.UUID  `json:"subjectId"`
		Name          string     `json:"name"`
		ProjectID     *uuid.UUID `json:"projectId,omitempty"`
		EnvironmentID *uuid.UUID `json:"environmentId,omitempty"`
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[mute])
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"mutes": append([]mute{}, list...)})
}

func (s *server) alertCount(w http.ResponseWriter, r *http.Request) {
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var open, outage int
	if err := s.Pool.QueryRow(r.Context(), `select count(*), count(*) filter (where a.severity = 'outage') `+alertScope+` and a.state = 'open'`,
		workspaceFrom(r), all, ids).Scan(&open, &outage); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// paused: Site down, Not reporting, Stopped and Crashing wait, so sites,
	// apps and servers are unknown rather than up or down; cutOff: because
	// the control server cannot reach the internet.
	writeJSON(w, 200, map[string]any{"open": open, "outage": outage,
		"paused": !s.Gate.Open(workspaceFrom(r)), "cutOff": !s.Gate.Connected()})
}

// checkScope limits checks to the projects a person sees.
const checkScope = `from uptime_checks c join services sv on sv.id = c.service_id join environments en on en.id = sv.environment_id
	where c.workspace_id = $1 and ($2::bool or en.project_id = any($3))`

// noServerCert says the server's web proxy has no certificate that works for
// a check's address (#2023).
const noServerCert = `exists (select 1 from domains d where d.service_id = c.service_id and lower(d.host) = lower(c.address) and (coalesce(d.cert ->> 'lastError', '') <> '' or d.cert is not null and coalesce(d.cert ->> 'notAfter', '0001-') like '0001-%'))`

func (s *server) listUptime(w http.ResponseWriter, r *http.Request) {
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ctx := r.Context()
	rows, err := s.Pool.Query(ctx, `select c.id, c.address, c.path, c.word, c.service_id, sv.name, c.cert_expires_at,
			lr.at, lr.up, lr.status, lr.ms, lr.error,
			exists (select 1 from alerts a where a.kind = 'site-down' and a.subject_id = c.id and a.state = 'open'),
			`+noServerCert+`, coalesce((sv.live_settings ->> 'paused')::boolean, false)
		from uptime_checks c join services sv on sv.id = c.service_id join environments en on en.id = sv.environment_id
		left join lateral (select at, up, status, ms, error from uptime_results where check_id = c.id order by at desc limit 1) lr on true
		where c.workspace_id = $1 and ($2::bool or en.project_id = any($3))
		order by sv.name, c.address`, workspaceFrom(r), all, ids)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	type row struct {
		m  map[string]any
		id uuid.UUID
	}
	var list []row
	for rows.Next() {
		var id, svc uuid.UUID
		var address, path, word, svcName string
		var certEnds, at *time.Time
		var up *bool
		var status, ms *int
		var lastErr *string
		var down, noCert, stopped bool
		if err := rows.Scan(&id, &address, &path, &word, &svc, &svcName, &certEnds, &at, &up, &status, &ms, &lastErr, &down, &noCert, &stopped); err != nil {
			rows.Close()
			WriteError(w, err, s.Logf)
			return
		}
		state := "unknown"
		switch {
		case stopped:
			state = "stopped" // someone stopped its part (#2192): not checked
		case down:
			state = "down"
		case up != nil && *up:
			state = "up"
		case up != nil:
			state = "failing" // one failure, being checked again
		}
		list = append(list, row{id: id, m: map[string]any{"id": id, "address": address, "path": path, "word": word, "serviceId": svc,
			"serviceName": svcName, "certExpiresAt": certEnds, "certMissing": noCert, "state": state, "lastAt": at, "lastStatus": status, "lastMs": ms,
			"lastError": lastErr, "days": []map[string]any{}}})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	checkIDs := make([]uuid.UUID, len(list))
	at := map[uuid.UUID]int{}
	for i, c := range list {
		checkIDs[i], at[c.id] = c.id, i
	}
	days, err := s.Pool.Query(ctx, `select check_id, day, up_share, slowest_ms from uptime_days
		where check_id = any($1) and day >= current_date - 89 order by day`, checkIDs)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer days.Close()
	for days.Next() {
		var id uuid.UUID
		var day time.Time
		var share *float32
		var slowest *int
		if err := days.Scan(&id, &day, &share, &slowest); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		m := list[at[id]].m
		m["days"] = append(m["days"].([]map[string]any), map[string]any{"day": day.Format(time.DateOnly), "upShare": share, "slowestMs": slowest})
	}
	out := make([]map[string]any, len(list))
	for i, c := range list {
		out[i] = c.m
	}
	writeJSON(w, 200, map[string]any{"checks": out})
}

func (s *server) getUptimeCheck(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ctx := r.Context()
	var address, path, word, svcName string
	var svc uuid.UUID
	var certEnds *time.Time
	var noCert bool
	if err := s.Pool.QueryRow(ctx, `select c.address, c.path, c.word, c.service_id, sv.name, c.cert_expires_at, `+noServerCert+` `+checkScope+` and c.id = $4`,
		workspaceFrom(r), all, ids, id).Scan(&address, &path, &word, &svc, &svcName, &certEnds, &noCert); err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	rows, err := s.Pool.Query(ctx, `select at, up, status, ms, error from uptime_results where check_id = $1 and at > $2 order by at desc`,
		id, s.Now().Add(-24*time.Hour))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	results := []map[string]any{}
	for rows.Next() {
		var at time.Time
		var up *bool
		var status, ms *int
		var e string
		if err := rows.Scan(&at, &up, &status, &ms, &e); err != nil {
			rows.Close()
			WriteError(w, err, s.Logf)
			return
		}
		results = append(results, map[string]any{"at": at, "up": up, "status": status, "ms": ms, "error": e})
	}
	rows.Close()
	rows, err = s.Pool.Query(ctx, `select started_at, ended_at, cause from uptime_incidents where check_id = $1 order by started_at desc limit 100`, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer rows.Close()
	incidents := []map[string]any{}
	for rows.Next() {
		var started time.Time
		var ended *time.Time
		var cause string
		if err := rows.Scan(&started, &ended, &cause); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		incidents = append(incidents, map[string]any{"startedAt": started, "endedAt": ended, "cause": cause})
	}
	writeJSON(w, 200, map[string]any{"id": id, "address": address, "path": path, "word": word, "serviceId": svc, "serviceName": svcName,
		"certExpiresAt": certEnds, "certMissing": noCert, "results": results, "incidents": incidents})
}

func (s *server) listCheckins(w http.ResponseWriter, r *http.Request) {
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ctx, ws, now := r.Context(), workspaceFrom(r), s.Now()
	list, err := uptime.Checkins(ctx, s.Pool, ws)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	allowed := map[uuid.UUID]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	admin := actorFrom(r).Role.AtLeast(tenancy.RoleAdmin)
	out := []map[string]any{}
	for _, c := range list {
		if c.ServiceID != nil && !all {
			var project uuid.UUID
			if err := s.Pool.QueryRow(ctx, `select en.project_id from services sv join environments en on en.id = sv.environment_id where sv.id = $1`,
				*c.ServiceID).Scan(&project); err != nil || !allowed[project] {
				continue
			}
		}
		_, missed := c.Due(now)
		state := "ok"
		switch {
		case c.LastFailAt != nil && (c.LastOKAt == nil || c.LastFailAt.After(*c.LastOKAt)):
			state = "failed"
		case missed:
			state = "missed"
		case c.LastOKAt == nil:
			state = "waiting"
		}
		m := map[string]any{"id": c.ID, "serviceId": c.ServiceID, "name": c.Name, "everyMinutes": c.EveryMinutes, "dailyAt": c.DailyAt,
			"timeZone": c.TimeZone, "graceMinutes": c.GraceMinutes, "graceUsedMinutes": int(c.Grace() / time.Minute),
			"lastOkAt": c.LastOKAt, "lastFailAt": c.LastFailAt, "state": state}
		if admin {
			if token, err := uptime.Token(ctx, s.Pool, ws, c.ID); err == nil {
				m["url"] = s.publicURL() + "/c/" + token
			}
		}
		out = append(out, m)
	}
	writeJSON(w, 200, map[string]any{"checkins": out})
}

// causeJSON is an alert's cause as the dashboard reads it, or nil when the
// kind takes none (design 2026-11-20-alert-cause).
func causeJSON(strength, text, short string, facts, action []byte, causedBy *uuid.UUID, held bool) any {
	if strength == "" {
		return nil
	}
	out := map[string]any{"strength": strength, "text": text, "short": short, "facts": json.RawMessage(facts), "held": held}
	if len(facts) == 0 {
		out["facts"] = []any{}
	}
	if len(action) > 0 {
		out["action"] = json.RawMessage(action)
	}
	if causedBy != nil {
		out["causedBy"] = causedBy
	}
	return out
}
