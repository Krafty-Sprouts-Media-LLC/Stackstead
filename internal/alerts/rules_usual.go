package alerts

// The rules that compare a web part with its usual level for this hour of
// the week (Phase 8, usual levels, design section 4): much slower, many more
// failing, and visitors stop coming. Until an hour of the week has a usual,
// slow and errors use the fixed numbers they always used, and visitors is
// off. Nothing gets quieter than before: 5% or more failing is still an
// outage, whatever the usual.

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
)

// Usual rule points.
const (
	usualTimes        = 3.0 // fires at this many times the usual
	usualClearTimes   = 1.5 // clears under this many times the usual
	slowUsualFloorMs  = 500 // slower than usual needs at least this
	errorsUsualFloor  = 2.0 // more failing than usual needs at least this %
	visitorsWindow    = 15 * time.Minute
	visitorsMinUsual  = 60 // requests in 15 minutes this hour usually has, at least
	visitorsFireShare = 1.0 / 3
	visitorsClearHalf = 0.5
)

// KindVisitorsStopped is a web part whose visitors stopped coming: far fewer
// requests than usual at this hour.
const KindVisitorsStopped = "visitors-stopped"

// usualNow is the part's usual for this hour of the week, in its workspace's
// time zone.
func (r *Rules) usualNow(ctx context.Context, s watched, now time.Time) (Usual, bool, *time.Location) {
	tz := WorkspaceZone(ctx, r.pool(), s.ws)
	u, ok, err := UsualAt(ctx, r.pool(), s.id, now, tz)
	if err != nil || !ok {
		return Usual{}, false, tz
	}
	return u, true, tz
}

// partLabel is how the usual alerts name a part: its app's name when the app
// has no other web part, else "Telema's web".
func (r *Rules) partLabel(ctx context.Context, s watched) string {
	var app string
	var webParts int
	if err := r.pool().QueryRow(ctx, `select p.name, (select count(*) from services o where o.environment_id = s.environment_id
			and coalesce((o.live_settings ->> 'port')::int, 0) > 0)
		from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where s.id = $1`, s.id).Scan(&app, &webParts); err != nil || app == "" {
		return s.name
	}
	if webParts <= 1 || s.name == app {
		return app
	}
	return app + "'s " + s.name
}

// timeWords says a response time: "300 ms", "1.2 s".
func timeWords(ms float64) string {
	if ms < 1000 {
		return fmt.Sprintf("%.0f ms", ms)
	}
	return fmt.Sprintf("%.1f s", ms/1000)
}

// pctWords says a share: "18%", "0.4%".
func pctWords(p float64) string {
	if p >= 10 || p == math.Trunc(p) {
		return fmt.Sprintf("%.0f%%", p)
	}
	return fmt.Sprintf("%.1f%%", p)
}

// weekHour says an hour of the week as people do: "on a Tuesday afternoon".
func weekHour(at time.Time, tz *time.Location) string {
	l := at.In(tz)
	part := "night"
	switch h := l.Hour(); {
	case h >= 5 && h < 12:
		part = "morning"
	case h >= 12 && h < 17:
		part = "afternoon"
	case h >= 17 && h < 22:
		part = "evening"
	}
	return "on a " + l.Weekday().String() + " " + part
}

// minutesSince is how long a problem has lasted, in whole minutes, at least 1.
func minutesSince(from, now time.Time) int {
	m := int(now.Sub(from).Round(time.Minute) / time.Minute)
	if m < 1 {
		m = 1
	}
	return m
}

// escalate makes an open alert that becomes an outage say so now, at the
// outage's level, rather than waiting for its next reminder: an alert raised
// below an outage must never hide one.
func (r *Rules) escalate(ctx context.Context, ws uuid.UUID, kind string, subject uuid.UUID) error {
	_, err := r.pool().Exec(ctx, `update alerts set last_sent_at = null
		where workspace_id = $1 and kind = $2 and subject_id = $3 and state = 'open' and severity <> $4`, ws, kind, subject, Outage)
	return err
}

// visitorsRule raises Visitors stopped coming: requests over the last 15
// minutes under a third of this hour's usual, when this hour usually has 60
// or more. It holds off while the part is being deployed, is stopped or
// crashing or ended a deploy less than 15 minutes ago, while its server is
// not reporting, while the alerts gate is shut, and while its app already
// has a Down alert open, so one cause never wakes
// twice; and it needs the server's samples for the whole 15 minutes.
func (r *Rules) visitorsRule(ctx context.Context, s watched, now time.Time, deploying, gateOpen bool) error {
	u, ok, _ := r.usualNow(ctx, s, now)
	if !ok || u.Requests15m == nil || *u.Requests15m < visitorsMinUsual {
		return r.E.Clear(ctx, &s.ws, KindVisitorsStopped, s.id) // no usual to compare with at this hour
	}
	if deploying || !gateOpen || r.visitorsHeld(ctx, s, now) {
		return nil
	}
	var req int64
	if err := r.pool().QueryRow(ctx, `select coalesce(sum(requests), 0) from site_samples where service_id = $1 and at > $2 and at <= $3`,
		s.id, now.Add(-visitorsWindow), now).Scan(&req); err != nil {
		return err
	}
	usual := *u.Requests15m
	switch {
	case float64(req) < usual*visitorsFireShare:
		label := r.partLabel(ctx, s)
		began := r.began(ctx, s, KindVisitorsStopped, now, visitorsWindow)
		return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindVisitorsStopped, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Outage,
			Title: "Visitors stopped coming: " + label,
			What: fmt.Sprintf("Visitors stopped coming to %s: %d requests in 15 minutes; usually %.0f at this hour.",
				label, req, usual),
			Matters: "It may be up but unreachable: an address, a proxy, or a deploy that answers with nothing.",
			Todo:    "Open its address yourself, then its logs from the moment it went quiet.",
			Link:    logsAt(ctx, r.pool(), s.ws, s.id, now.Add(-visitorsWindow)),
			Cause:   r.SiteCause(ctx, s.ws, s.id, s.server, KindVisitorsStopped, began, ""),
		})
	case float64(req) >= usual*visitorsClearHalf:
		return r.E.Clear(ctx, &s.ws, KindVisitorsStopped, s.id)
	}
	return nil
}

// visitorsHeld reports whether another cause already explains a quiet part,
// or the numbers cannot be trusted: it is stopped or crashing, its app has a
// Down alert open, its server is unreachable or not reporting, or the
// server's samples do not cover the whole 15 minutes (missing samples are
// unknown, not zero).
func (r *Rules) visitorsHeld(ctx context.Context, s watched, now time.Time) bool {
	if r.Actual != nil {
		a, ok := r.Actual(s.server)
		if !ok {
			return true
		}
		running := false
		for _, as := range a.Services {
			if as.ID == s.id.String() {
				for _, c := range as.Containers {
					running = running || c.State == "running"
				}
			}
		}
		if !running {
			return true
		}
	}
	var held bool
	if err := r.pool().QueryRow(ctx, `select exists (select 1 from alerts a where a.state = 'open' and (
			(a.subject_id = $1 and a.kind = any($3))
			or (a.subject_id = $2 and a.kind = any($4))
			or (a.kind = $5 and a.subject_id in (select c.id from uptime_checks c join services o on o.id = c.service_id
				join environments e on e.id = o.environment_id
				where e.project_id = (select e2.project_id from services s2 join environments e2 on e2.id = s2.environment_id where s2.id = $1)))))`,
		s.id, s.server, []string{KindStopped, KindCrashing}, []string{KindServerSilent, KindUnreachable, KindSitesDown}, KindSiteDown).Scan(&held); err != nil || held {
		return true
	}
	// A deploy that ended inside the window restarted the part in it.
	if r.since(ctx, s.id, now, visitorsWindow).After(now.Add(-visitorsWindow)) {
		return true
	}
	// The server's samples, every 15 seconds, must cover the window: a gap
	// of more than 2 minutes, or none near its start or end, is unknown.
	var minutes int
	var last *time.Time
	if err := r.pool().QueryRow(ctx, `select count(distinct date_trunc('minute', at)), max(at) from server_metrics
		where server_id = $1 and at > $2 and at <= $3`, s.server, now.Add(-visitorsWindow), now).Scan(&minutes, &last); err != nil {
		return true
	}
	return minutes < int(visitorsWindow/time.Minute)-2 || last == nil || now.Sub(*last) > 2*time.Minute
}
