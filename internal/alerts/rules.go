package alerts

// The fixed rules (design section 7). Each fires at one point and clears at
// a lower one, so a value hovering between them neither opens nor closes an
// alert. Errors, Stopped and Crashing wait while a service deploys; Server
// not reporting, Stopped and Crashing wait while the gate is shut.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/robfig/cron/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Rule points.
const (
	errorsWindow   = 5 * time.Minute
	errorsFirePct  = 5
	errorsClearPct = 2
	minRequests    = 20
	slowWindow     = 10 * time.Minute
	slowFireMs     = 3000
	slowClearMs    = 1500
	crashWindow    = 15 * time.Minute
	crashDeaths    = 3
	stoppedAfter   = 3 * time.Minute
	silentFor      = 5 * time.Minute
	// dockerDownFor is how long Docker may answer that it is not running before it is said (#1961).
	dockerDownFor = 2 * time.Minute
	diskFullPct   = 95
	diskFullOK    = 90
	runGrace      = 10 * time.Minute
	recentSample  = 5 * time.Minute
	RulesEvery    = 30 * time.Second
)

// Rules evaluates the fixed rules on every Tick, and hears deploys and
// scheduled runs end.
type Rules struct {
	E    *Engine
	Pool *pgxpool.Pool // nil: E.Pool
	// Actual is what a server last reported it runs.
	Actual func(server uuid.UUID) (proto.Actual, bool)
	// Deploying reports whether a service is being deployed now; nil asks
	// the database.
	Deploying func(ctx context.Context, service uuid.UUID) bool
	Gate      *Gate
	Now       func() time.Time
	// Started is when the control server started; servers get until five
	// minutes after it to report before they count as silent. Zero: no wait.
	Started time.Time
	// Mail says what a part's last deploy stopped filling of the
	// workspace's mail; nil asks notify.MailStopped.
	Mail func(ctx context.Context, ws, svc uuid.UUID) (*notify.MailStop, notify.MailState, error)

	mu           sync.Mutex
	stoppedSince map[uuid.UUID]time.Time
	// waitingSince is when each deploy waiting for a choice was first seen waiting (#1760).
	waitingSince map[waitKey]time.Time
	portSince    map[uuid.UUID]time.Time
	growth       growthState
}

func (r *Rules) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Rules) pool() *pgxpool.Pool {
	if r.Pool != nil {
		return r.Pool
	}
	return r.E.Pool
}

func (r *Rules) deploying(ctx context.Context, svc uuid.UUID) bool {
	if r.Deploying != nil {
		return r.Deploying(ctx, svc)
	}
	var on bool
	_ = r.pool().QueryRow(ctx, `select exists (select 1 from deployments where status in ('queued', 'running', 'waiting')
		and (service_id = $1 or $1 = any(service_ids)))`, svc).Scan(&on)
	return on
}

// watched is a service that should be running.
type watched struct {
	id, ws, server uuid.UUID
	name, kind     string
	replicas, port int
	paused         bool
	schedule       string
	// noCheck: its deploy is judged by staying up only, so nothing says when it
	// is failing but its own output (#905).
	noCheck bool
}

// partTabs maps what a link is for to the app tab it opens and, for Settings,
// the section of it (the dashboard's /w/<ws>/projects/<app>/<tab>?part=<id>;
// a part has no page of its own since the v6 rebuild, 2026-11-24).
var partTabs = map[string][2]string{
	"":          {"", ""},
	"logs":      {"logs", ""},
	"metrics":   {"metrics", ""},
	"runs":      {"deployments", ""},
	"domains":   {"domains", ""},
	"variables": {"variables", ""},
	"source":    {"settings", "code"},
	"resources": {"settings", "parts"},
	// An app's Notifications, where its limits are.
	"notifications": {"settings", "notifications"},
	// The app's Stackstead way, where Use the workspace's mail is.
	"way": {"way", ""},
}

// servicePage links to a part, as a tab of its app with the part and its
// environment chosen. A part that is gone links to the apps.
func servicePage(ctx context.Context, q db.Querier, ws, svc uuid.UUID, what string) string {
	return partURL(ctx, q, ws, svc, what, nil)
}

func partURL(ctx context.Context, q db.Querier, ws, svc uuid.UUID, what string, extra url.Values) string {
	base := "/w/" + ws.String()
	var app uuid.UUID
	var env string
	if err := q.QueryRow(ctx, `select e.project_id, e.name from services s join environments e on e.id = s.environment_id
		where s.id = $1 and s.workspace_id = $2`, svc, ws).Scan(&app, &env); err != nil {
		return base + "/projects"
	}
	t := partTabs[what]
	p := base + "/projects/" + app.String()
	if t[0] != "" {
		p += "/" + t[0]
	}
	v := url.Values{}
	for k, x := range extra {
		v[k] = x
	}
	v.Set("env", env)
	if t[0] != "" {
		v.Set("part", svc.String())
	}
	if t[1] != "" {
		v.Set("sec", t[1])
	}
	return p + "?" + v.Encode()
}

// logsAt links to a part's logs at the moment a problem started.
func logsAt(ctx context.Context, q db.Querier, ws, svc uuid.UUID, at time.Time) string {
	return partURL(ctx, q, ws, svc, "logs", url.Values{"at": {at.UTC().Format(time.RFC3339)}})
}

// sweep ends, without a message, the open alerts whose subject is gone: a
// deleted service, a removed server, a check whose address went, a check-in
// or storage removed, a part-errors alert for a part no longer watched
// (stopped, scheduled), and a sites-down alert for a server with fewer than
// two addresses left. They would otherwise stay open for good.
func (r *Rules) sweep(ctx context.Context, now time.Time) error {
	_, err := r.pool().Exec(ctx, `update alerts set state = 'resolved', resolved_at = $1 where state = 'open' and (
		(subject_kind = 'service' and not exists (select 1 from services where id = alerts.subject_id)) or
		(subject_kind = 'server' and kind <> $4 and not exists (select 1 from servers where id = alerts.subject_id and removed_at is null)) or
		(kind = $4 and (server_id is null or not exists (select 1 from servers where id = alerts.server_id and removed_at is null))) or
		(subject_kind = 'check' and not exists (select 1 from uptime_checks where id = alerts.subject_id)) or
		(subject_kind = 'checkin' and not exists (select 1 from checkins where id = alerts.subject_id)) or
		(subject_kind = 'limit' and not exists (select 1 from limits where id = alerts.subject_id)) or
		(subject_kind = 'backup-storage' and not exists (select 1 from backup_storages where id = alerts.subject_id)) or
		(kind = $2 and not exists (select 1 from services s join environments e on e.id = s.environment_id join servers v on v.id = e.server_id
			where s.id = alerts.subject_id and s.status = 'running' and s.live_settings is not null and v.removed_at is null
			and s.kind = 'app' and coalesce(s.live_settings ->> 'schedule', '') = '')) or
		(kind = $3 and (select count(*) from uptime_checks k join services s on s.id = k.service_id join environments e on e.id = s.environment_id
			where e.server_id = alerts.subject_id and k.workspace_id = alerts.workspace_id) < 2))`, now, KindPartErrors, KindSitesDown, KindBackupGroup)
	if err != nil {
		return err
	}
	if r.E == nil {
		return nil
	}
	// Alerts held under one that was swept are let go the way Clear lets
	// them go: a site still down is sent at its next raise, and a waiting
	// one-off (a failed deploy, a failed run), which nothing raises again,
	// is sent now.
	tx, err := r.pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `select distinct c.id from alerts a join alerts c on c.id = a.caused_by
		where a.state = 'open' and c.state = 'resolved'`)
	if err != nil {
		return err
	}
	var ended []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ended = append(ended, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ended {
		if err := r.E.release(ctx, tx, id, now); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// since is where a service's window starts: window ago, or when its last
// deploy ended if that is later, so a deploy's own errors and stopped
// copies never count once it is over.
func (r *Rules) since(ctx context.Context, svc uuid.UUID, now time.Time, window time.Duration) time.Time {
	from := now.Add(-window)
	var ended *time.Time
	_ = r.pool().QueryRow(ctx, `select max(finished_at) from deployments
		where (service_id = $1 or $1 = any(service_ids)) and finished_at is not null and finished_at <= $2`, svc, now).Scan(&ended)
	if ended != nil && ended.After(from) {
		return *ended
	}
	return from
}

// Tick evaluates every rule once.
func (r *Rules) Tick(ctx context.Context) error {
	now := r.now()
	if err := r.sweep(ctx, now); err != nil {
		return err
	}
	svcs, err := r.watchedServices(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, s := range svcs {
		if s.paused {
			// Held stopped on purpose (a database stopped, #1034, or a part
			// paused while its database moves): it should not run.
			r.forgetStopped(s.id)
			for _, k := range []string{KindStopped, KindCrashing, KindErrors, KindSlow, KindVisitorsStopped, KindPartErrors, KindWrongPort, KindRunMissed,
				KindOOMKill, KindMemoryGrowing} { // it uses no memory now (#2342)
				errs = append(errs, r.E.Clear(ctx, &s.ws, k, s.id))
			}
			continue
		}
		deploying := r.deploying(ctx, s.id)
		open := r.Gate.Open(s.ws)
		if s.port > 0 {
			if !deploying {
				errs = append(errs, r.errorsRule(ctx, s, now))
			}
			errs = append(errs, r.slowRule(ctx, s, now))
			if s.schedule == "" {
				errs = append(errs, r.visitorsRule(ctx, s, now, deploying, open))
			}
		}
		if open && !deploying {
			errs = append(errs, r.crashingRule(ctx, s, now))
		}
		if !deploying {
			errs = append(errs, r.oomKillRule(ctx, s, now))
		}
		if s.kind == "app" && s.schedule == "" && !deploying {
			errs = append(errs, r.partErrorsRule(ctx, s, now))
		}
		if s.port > 0 && s.schedule == "" && s.kind == "app" && !deploying {
			errs = append(errs, r.portRule(ctx, s, now))
		}
		switch {
		case s.schedule != "":
			errs = append(errs, r.missedRule(ctx, s, now))
		case s.replicas > 0 && deploying:
			r.forgetStopped(s.id) // a deploy stops copies on purpose
		case s.replicas > 0 && open:
			errs = append(errs, r.stoppedRule(ctx, s, now))
		}
	}
	errs = append(errs, r.serverRules(ctx, now), r.limitsRule(ctx, now), r.growthRule(ctx, svcs, now), r.deployWaitingRule(ctx, now), r.outsideRule(ctx))
	return errors.Join(errs...)
}

// watchedServices are the services that should be running.
func (r *Rules) watchedServices(ctx context.Context) ([]watched, error) {
	rows, err := r.pool().Query(ctx, `select s.id, s.workspace_id, e.server_id, s.name, s.kind,
			coalesce((s.live_settings ->> 'replicas')::int, 0), coalesce((s.live_settings ->> 'port')::int, 0),
			coalesce(s.live_settings ->> 'schedule', ''),
			coalesce(s.live_settings -> 'health' ->> 'kind', 'stays-up') in ('', 'stays-up'),
			coalesce((s.live_settings ->> 'paused')::boolean, false)
		from services s join environments e on e.id = s.environment_id join servers v on v.id = e.server_id
		where s.status = 'running' and s.live_settings is not null and v.removed_at is null`)
	if err != nil {
		return nil, err
	}
	var svcs []watched
	for rows.Next() {
		var w watched
		if err := rows.Scan(&w.id, &w.ws, &w.server, &w.name, &w.kind, &w.replicas, &w.port, &w.schedule, &w.noCheck, &w.paused); err != nil {
			rows.Close()
			return nil, err
		}
		svcs = append(svcs, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return svcs, nil
}

func (r *Rules) errorsRule(ctx context.Context, s watched, now time.Time) error {
	var req, bad int64
	if err := r.pool().QueryRow(ctx, `select coalesce(sum(requests), 0), coalesce(sum(r5xx), 0) from site_samples
		where service_id = $1 and at >= $2 and at <= $3`, s.id, r.since(ctx, s.id, now, errorsWindow), now).Scan(&req, &bad); err != nil {
		return err
	}
	var pct float64
	if req > 0 {
		pct = float64(bad) * 100 / float64(req)
	}
	// The usual adds earlier, smaller alerts between 2% and 5%; at 5% it is
	// an outage, as it always was.
	u, hasUsual, _ := r.usualNow(ctx, s, now)
	usual := hasUsual && u.FailPct != nil
	clearPct := float64(errorsClearPct)
	if usual {
		clearPct = math.Min(clearPct, usualClearTimes**u.FailPct)
	}
	switch {
	case req >= minRequests && bad*100 > req*errorsFirePct:
		if err := r.escalate(ctx, s.ws, KindErrors, s.id); err != nil {
			return err
		}
		return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindErrors, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Outage,
			Title:   "Errors: " + s.name,
			What:    fmt.Sprintf("%.0f%% of requests to %s failed in the last 5 minutes (%d of %d).", pct, s.name, bad, req),
			Matters: "Visitors are seeing error pages.",
			Todo:    "Open its logs at the moment it started to see what failed.",
			Link:    logsAt(ctx, r.pool(), s.ws, s.id, now.Add(-errorsWindow)),
			Cause:   r.SiteCause(ctx, s.ws, s.id, s.server, KindErrors, r.began(ctx, s, KindErrors, now, errorsWindow), ""),
		})
	case usual && req >= minRequests && pct >= errorsUsualFloor && pct >= usualTimes**u.FailPct:
		label := r.partLabel(ctx, s)
		began := r.began(ctx, s, KindErrors, now, errorsWindow)
		return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindErrors, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Action,
			Title: "More failing than usual: " + label,
			What: fmt.Sprintf("Many more of %s's requests fail than usual: %s for %d minutes; usually %s at this hour.",
				label, pctWords(pct), minutesSince(began, now), pctWords(*u.FailPct)),
			Matters: "Some visitors are seeing error pages.",
			Todo:    "Open its logs at the moment it started to see what failed.",
			Link:    logsAt(ctx, r.pool(), s.ws, s.id, began),
			Cause:   r.SiteCause(ctx, s.ws, s.id, s.server, KindErrors, began, ""),
		})
	case req == 0 || bad == 0 || pct < clearPct:
		return r.E.Clear(ctx, &s.ws, KindErrors, s.id)
	}
	return nil
}

// began is when a problem a rule sees over a window began: the window's
// start, or the end of a deploy inside it, counted from when its alert
// opened while it is open, so the cause stays as the window moves on.
func (r *Rules) began(ctx context.Context, s watched, kind string, now time.Time, window time.Duration) time.Time {
	if opened, ok := Opened(ctx, r.pool(), &s.ws, kind, s.id); ok {
		now = opened
	}
	return r.since(ctx, s.id, now, window)
}

// stoppedBegan is when a service was first seen with no running copy. The
// time is kept in memory, so after the control server restarts the open
// alert's start is the earlier and truer one.
func (r *Rules) stoppedBegan(ctx context.Context, s watched, since time.Time) time.Time {
	if opened, ok := Opened(ctx, r.pool(), &s.ws, KindStopped, s.id); ok && opened.Add(-stoppedAfter).Before(since) {
		return opened.Add(-stoppedAfter)
	}
	return since
}

// crashBegan is the first death of the crashing that is open now: deaths
// leave the 15-minute window, but the crashing began with the first.
func (r *Rules) crashBegan(ctx context.Context, s watched, first time.Time) time.Time {
	from := Began(ctx, r.pool(), &s.ws, KindCrashing, s.id, crashWindow, first)
	if !from.Before(first) {
		return first
	}
	var earliest *time.Time
	_ = r.pool().QueryRow(ctx, `select min(at) from service_deaths where service_id = $1 and at >= $2`, s.id, from).Scan(&earliest)
	if earliest != nil && earliest.Before(first) {
		return *earliest
	}
	return first
}

func (r *Rules) slowRule(ctx context.Context, s watched, now time.Time) error {
	var req int64
	var p50 *float64
	if err := r.pool().QueryRow(ctx, `select coalesce(sum(requests), 0),
			sum(p50_ms::float8 * requests) filter (where p50_ms is not null) / nullif(sum(requests) filter (where p50_ms is not null), 0)
		from site_samples where service_id = $1 and at >= $2 and at <= $3`, s.id, now.Add(-slowWindow), now).Scan(&req, &p50); err != nil {
		return err
	}
	// With a usual for this hour, slower is measured against it; without,
	// the fixed 3 seconds.
	if u, ok, tz := r.usualNow(ctx, s, now); ok && u.P50Ms != nil && *u.P50Ms > 0 {
		usual := *u.P50Ms
		switch {
		case req >= minRequests && p50 != nil && *p50 >= usualTimes*usual && *p50 >= slowUsualFloorMs:
			label := r.partLabel(ctx, s)
			began := r.began(ctx, s, KindSlow, now, slowWindow)
			return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindSlow, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Action,
				Title: "Slower than usual: " + label,
				What: fmt.Sprintf("%s answers %.0f times slower than usual. Half its requests take over %s, for %d minutes; %s it is usually %s.",
					label, math.Floor(*p50/usual), timeWords(*p50), minutesSince(began, now), weekHour(now, tz), timeWords(usual)),
				Matters: "Visitors wait, and some leave.",
				Todo:    "Open its charts to see when it slowed down, then its logs from that moment.",
				Link:    servicePage(ctx, r.pool(), s.ws, s.id, "metrics"),
				Cause:   r.SiteCause(ctx, s.ws, s.id, s.server, KindSlow, began, ""),
			})
		case req == 0 || p50 != nil && *p50 < usualClearTimes*usual:
			return r.E.Clear(ctx, &s.ws, KindSlow, s.id)
		}
		return nil
	}
	switch {
	case req >= minRequests && p50 != nil && *p50 > slowFireMs:
		return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindSlow, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Action,
			Title:   "Slow: " + s.name,
			What:    fmt.Sprintf("Half the requests to %s took over %.1f s in the last 10 minutes.", s.name, *p50/1000),
			Matters: "Visitors wait, and some leave.",
			Todo:    "Open its charts to see when it slowed down, then its logs from that moment.",
			Link:    servicePage(ctx, r.pool(), s.ws, s.id, "metrics"),
			Cause:   r.SiteCause(ctx, s.ws, s.id, s.server, KindSlow, r.began(ctx, s, KindSlow, now, slowWindow), ""),
		})
	case req == 0 || p50 != nil && *p50 < slowClearMs:
		return r.E.Clear(ctx, &s.ws, KindSlow, s.id)
	}
	return nil
}

func (r *Rules) crashingRule(ctx context.Context, s watched, now time.Time) error {
	var n int
	var first *time.Time
	var code *int
	if err := r.pool().QueryRow(ctx, `select count(*), min(at), (array_agg(exit_code order by at desc))[1] from service_deaths
		where service_id = $1 and at >= $2`, s.id, r.since(ctx, s.id, now, crashWindow)).Scan(&n, &first, &code); err != nil {
		return err
	}
	switch {
	case n >= crashDeaths:
		detail := ""
		if code != nil {
			detail = fmt.Sprintf("The last copy ended with exit code %d.", *code)
		}
		return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindCrashing, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Outage,
			Title:   "Crashing: " + s.name,
			What:    fmt.Sprintf("Copies of %s stopped %d times in the last 15 minutes.", s.name, n),
			Matters: "Each time, requests fail while a new copy starts, and the problem comes back.",
			Todo:    "Open its logs at the moment it started to see why it stops.",
			Detail:  detail,
			Link:    logsAt(ctx, r.pool(), s.ws, s.id, *first),
			Cause:   r.ServiceCause(ctx, s.ws, s.id, s.server, KindCrashing, r.crashBegan(ctx, s, *first), nil),
		})
	case n == 0:
		return r.E.Clear(ctx, &s.ws, KindCrashing, s.id)
	}
	return nil
}

func (r *Rules) forgetStopped(svc uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.stoppedSince, svc)
}

func (r *Rules) stoppedRule(ctx context.Context, s watched, now time.Time) error {
	if r.Actual == nil {
		return nil
	}
	a, ok := r.Actual(s.server)
	if !ok {
		r.forgetStopped(s.id) // nothing known about the server: Server not reporting covers it
		return nil
	}
	running := false
	for _, as := range a.Services {
		if as.ID != s.id.String() {
			continue
		}
		for _, c := range as.Containers {
			running = running || c.State == "running"
		}
	}
	if running {
		r.forgetStopped(s.id)
		return r.E.Clear(ctx, &s.ws, KindStopped, s.id)
	}
	r.mu.Lock()
	if r.stoppedSince == nil {
		r.stoppedSince = map[uuid.UUID]time.Time{}
	}
	since, seen := r.stoppedSince[s.id]
	if !seen {
		since = now
		r.stoppedSince[s.id] = now
	}
	r.mu.Unlock()
	if now.Sub(since) < stoppedAfter {
		return nil
	}
	return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindStopped, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Outage,
		Title:   "Stopped: " + s.name,
		What:    s.name + " has had no running copy for " + Lasted(now.Sub(since)) + ".",
		Matters: "Its site, and anything that depends on it, is down.",
		Todo:    "Open its logs to see why it cannot start.",
		Link:    logsAt(ctx, r.pool(), s.ws, s.id, since),
		Cause:   r.ServiceCause(ctx, s.ws, s.id, s.server, KindStopped, r.stoppedBegan(ctx, s, since), nil),
	})
}

func (r *Rules) missedRule(ctx context.Context, s watched, now time.Time) error {
	sched, err := cron.ParseStandard(s.schedule)
	if err != nil {
		return nil
	}
	var base *time.Time
	if err := r.pool().QueryRow(ctx, `select coalesce(
			(select max(started_at) from job_runs where service_id = $1),
			(select max(finished_at) from deployments where status = 'succeeded' and (service_id = $1 or $1 = any(service_ids))))`,
		s.id).Scan(&base); err != nil {
		return err
	}
	if base == nil {
		return nil
	}
	// Runs due while it was stopped are not missed (#2192).
	var resumed *time.Time
	if err := r.pool().QueryRow(ctx, `select resumed_at from services where id = $1`, s.id).Scan(&resumed); err != nil {
		return err
	}
	if resumed != nil && resumed.After(*base) {
		base = resumed
	}
	due := sched.Next(base.UTC())
	if due.IsZero() {
		// A date that never comes: nothing is ever missed.
		return r.E.Clear(ctx, &s.ws, KindRunMissed, s.id)
	}
	if now.Before(due.Add(runGrace)) {
		return r.E.Clear(ctx, &s.ws, KindRunMissed, s.id)
	}
	return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindRunMissed, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Action,
		Title:   "Scheduled run missed: " + s.name,
		What:    s.name + " was due to run at " + due.UTC().Format("2 Jan 15:04 UTC") + " and has not run.",
		Matters: "Whatever it does on schedule (emails, clean-ups, reports) did not happen.",
		Todo:    "Check that its server is online, then open its runs.",
		Link:    servicePage(ctx, r.pool(), s.ws, s.id, "runs"),
	})
}

// serverRules are Server not reporting, Server out of memory, Server
// memory running short and the two disk rules.
func (r *Rules) serverRules(ctx context.Context, now time.Time) error {
	type server struct {
		id, ws      uuid.UUID
		name        string
		lastSeen    time.Time
		dockerError *string
		dockerSince *time.Time
	}
	rows, err := r.pool().Query(ctx, `select id, workspace_id, name, last_seen_at, docker_error, docker_error_at from servers where removed_at is null and last_seen_at is not null`)
	if err != nil {
		return err
	}
	var list []server
	for rows.Next() {
		var s server
		if err := rows.Scan(&s.id, &s.ws, &s.name, &s.lastSeen, &s.dockerError, &s.dockerSince); err != nil {
			rows.Close()
			return err
		}
		list = append(list, s)
	}
	rows.Close()
	var errs []error
	for _, s := range list {
		// Kills are counted on the server itself, so the gate does not hold them.
		errs = append(errs, r.serverOOMRule(ctx, s.ws, s.id, s.name, now))
		if !r.Gate.Open(s.ws) {
			continue
		}
		errs = append(errs, r.serverShortRule(ctx, s.ws, s.id, s.name, now))
		// After a restart of the control server, helpers get silentFor to
		// reconnect before their old last report counts against them.
		seen := s.lastSeen
		if r.Started.After(seen) {
			seen = r.Started
		}
		if now.Sub(seen) > silentFor {
			errs = append(errs, r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindServerSilent, SubjectKind: "server", SubjectID: s.id, Name: s.name, Severity: Outage,
				Title:   "Not reporting: " + s.name,
				What:    s.name + " has not reported for " + Lasted(now.Sub(s.lastSeen)) + "." + r.downWith(ctx, s.id),
				Matters: "Apps on it may be down, and Stackstead cannot see them.",
				Todo:    "Check that the server is on and online, and that its helper runs (systemctl status stackstead-agent).",
				Link:    "/w/" + s.ws.String() + "/servers/" + s.id.String(),
				Cause:   r.ServerCause(ctx, s.ws, s.id, s.lastSeen),
			}))
		} else {
			errs = append(errs, r.E.Clear(ctx, &s.ws, KindServerSilent, s.id))
		}
		// Docker answers that it is not running while the helper is heard (#1961).
		if s.dockerError != nil && s.dockerSince != nil && now.Sub(*s.dockerSince) > dockerDownFor {
			errs = append(errs, r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindDockerDown, SubjectKind: "server", SubjectID: s.id, Name: s.name, Severity: Outage,
				Title:   "Docker not answering: " + s.name,
				What:    s.name + "'s Docker has not answered for " + Lasted(now.Sub(*s.dockerSince)) + ". It says: " + *s.dockerError,
				Matters: "Apps on it may be down. The server and Stackstead's helper are fine, so its CPU, memory and disk are still shown.",
				Todo:    "On the server, check Docker (systemctl status docker) and start it (systemctl start docker). A full disk is a common cause: see the server's disk on its page.",
				Link:    "/w/" + s.ws.String() + "/servers/" + s.id.String(),
			}))
		} else {
			errs = append(errs, r.E.Clear(ctx, &s.ws, KindDockerDown, s.id))
		}
	}
	rows, err = r.pool().Query(ctx, `select distinct on (m.server_id) m.server_id, v.workspace_id, v.name, m.disk_used_bytes, v.disk_total_bytes
		from server_metrics m join servers v on v.id = m.server_id
		where m.at >= $1 and v.removed_at is null and v.disk_total_bytes > 0 and m.disk_used_bytes is not null
		order by m.server_id, m.at desc`, now.Add(-recentSample))
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	type disk struct {
		id, ws      uuid.UUID
		name        string
		used, total int64
	}
	var disks []disk
	for rows.Next() {
		var d disk
		if err := rows.Scan(&d.id, &d.ws, &d.name, &d.used, &d.total); err != nil {
			rows.Close()
			return err
		}
		disks = append(disks, d)
	}
	rows.Close()
	for _, d := range disks {
		pct := float64(d.used) * 100 / float64(d.total)
		page := "/w/" + d.ws.String() + "/servers/" + d.id.String()
		errs = append(errs,
			r.diskForecastRule(ctx, d.ws, d.id, d.name, pct, now),
			r.band(ctx, d.ws, d.id, KindDiskFull, pct, diskFullPct, diskFullOK, Alert{Name: d.name, Severity: Outage, SubjectKind: "server",
				Title:   "Disk nearly full: " + d.name,
				What:    fmt.Sprintf("The disk of %s is %.0f%% full.", d.name, pct),
				Matters: "Apps on it are about to fail to write, and databases may stop.",
				Todo:    "Free space now: remove old images and build cache from the server's page, then give it a bigger disk.",
				Link:    page}))
	}
	return errors.Join(errs...)
}

// band raises a above fire and clears it under ok.
func (r *Rules) band(ctx context.Context, ws, subject uuid.UUID, kind string, v, fire, ok float64, a Alert) error {
	a.WorkspaceID, a.Kind, a.SubjectID = &ws, kind, subject
	switch {
	case v > fire:
		return r.E.Raise(ctx, a)
	case v < ok:
		return r.E.Clear(ctx, &ws, kind, subject)
	}
	return nil
}

func (r *Rules) serviceName(ctx context.Context, svc uuid.UUID) string {
	var name string
	if err := r.pool().QueryRow(ctx, `select name from services where id = $1`, svc).Scan(&name); errors.Is(err, pgx.ErrNoRows) || err != nil {
		return "a service"
	}
	return name
}

// DeployFailed raises Deploy failed for a service.
func (r *Rules) DeployFailed(ctx context.Context, ws, svc, deployment uuid.UUID, step, reason string) {
	r.deployFailed(ctx, ws, svc, r.serviceName(ctx, svc), deployment, step, reason)
}

// AppDeployFailed raises one Deploy failed for a whole deployment of an app,
// named for the app, when it failed at a step that runs once for the app
// (the release step). The alert is held by the first of its parts, so the
// next successful deploy of it clears it (#1827).
func (r *Rules) AppDeployFailed(ctx context.Context, ws, svc, deployment uuid.UUID, step, reason string) {
	name := r.serviceName(ctx, svc)
	var app string
	if err := r.pool().QueryRow(ctx, `select p.name from services s join environments en on en.id = s.environment_id
		join projects p on p.id = en.project_id where s.id = $1`, svc).Scan(&app); err == nil && app != "" {
		name = app
	}
	r.deployFailed(ctx, ws, svc, name, deployment, step, reason)
}

// deployFailed raises Deploy failed about svc under the name given.
func (r *Rules) deployFailed(ctx context.Context, ws, svc uuid.UUID, name string, deployment uuid.UUID, step, reason string) {
	err := r.E.Raise(ctx, Alert{WorkspaceID: &ws, Kind: KindDeployFailed, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Action,
		Title:   "Deploy failed: " + name,
		What:    "The deploy of " + name + " failed at the " + step + " step.",
		Matters: "The version that was running keeps running; your change is not live.",
		Todo:    "Open the deployment to read its log, put it right, and deploy again.",
		Detail:  reason,
		Link:    "/w/" + ws.String() + "/deployments/" + deployment.String(),
		Cause:   r.deployCause(ctx, ws, svc, deployment, step, reason),
	})
	if err != nil {
		r.E.logf("alerts: could not raise a failed deploy: %v", err)
	}
}

// DeploySucceeded clears Deploy failed for a service, and raises or clears
// Mail stopped.
func (r *Rules) DeploySucceeded(ctx context.Context, ws, svc uuid.UUID) {
	if err := r.E.Clear(ctx, &ws, KindDeployFailed, svc); err != nil {
		r.E.logf("alerts: could not resolve a failed deploy: %v", err)
	}
	r.mailStopped(ctx, ws, svc)
}

// mailStopped raises Mail stopped when the deploy that just succeeded no
// longer fills the workspace's mail it filled before, for a part with the
// switch on, because the part sets a mail variable itself (#1286 review);
// it clears it otherwise.
func (r *Rules) mailStopped(ctx context.Context, ws, svc uuid.UUID) {
	look := r.Mail
	if look == nil {
		look = func(ctx context.Context, ws, svc uuid.UUID) (*notify.MailStop, notify.MailState, error) {
			return notify.MailStopped(ctx, r.pool(), ws, svc)
		}
	}
	stop, state, err := look(ctx, ws, svc)
	if err != nil {
		r.E.logf("alerts: could not read a part's mail: %v", err)
		return
	}
	if state == notify.MailOff {
		// Not filled again: closed without "Mail filled again" (#1292 review).
		if err := notify.CloseMailStopped(ctx, r.pool(), ws, svc, "Mail stopped closed: "+r.serviceName(ctx, svc)+" no longer uses the workspace's mail."); err != nil {
			r.E.logf("alerts: could not close mail stopped: %v", err)
		}
		return
	}
	if stop == nil && state == notify.MailBlocked {
		return // still blocked: an open alert stays open
	}
	if stop == nil {
		if err := r.E.Clear(ctx, &ws, KindMailStopped, svc); err != nil {
			r.E.logf("alerts: could not resolve mail stopped: %v", err)
		}
		return
	}
	name := r.serviceName(ctx, svc)
	blockers := notify.Words(stop.Blockers)
	action := &CauseAction{Label: "Use the workspace's mail", Link: servicePage(ctx, r.pool(), ws, svc, "way")}
	if stop.Shared {
		action = &CauseAction{Label: "Open its variables", Link: servicePage(ctx, r.pool(), ws, svc, "variables")}
	}
	err = r.E.Raise(ctx, Alert{WorkspaceID: &ws, Kind: KindMailStopped, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Action,
		Title:   "Mail stopped: " + name,
		What:    name + " no longer gets the workspace's mail: it sets " + blockers + " itself, so its last deploy did not fill " + notify.Words(stop.Lost) + ".",
		Matters: "Mail it sends through those settings, such as password resets and invitations, fails or goes nowhere.",
		Todo:    stop.Todo() + ".",
		Link:    action.Link,
		Cause: &Cause{Strength: Known, Short: "sets " + blockers + " itself",
			Text:   name + " sets " + blockers + " itself; the workspace's mail is never filled beside a mail setting of the app's own.",
			Action: action},
	})
	if err != nil {
		r.E.logf("alerts: could not raise mail stopped: %v", err)
	}
}

// RunFinished hears a scheduled run end: a success clears Scheduled run
// failed and missed; a failure or time-out raises Scheduled run failed.
func (r *Rules) RunFinished(ctx context.Context, ws, svc uuid.UUID, outcome string, exitCode int, at time.Time) {
	var err error
	switch outcome {
	case "succeeded":
		err = errors.Join(r.E.Clear(ctx, &ws, KindRunFailed, svc), r.E.Clear(ctx, &ws, KindRunMissed, svc))
	case "failed", "timed out":
		name := r.serviceName(ctx, svc)
		what := fmt.Sprintf("The scheduled run of %s at %s ended with exit code %d.", name, at.UTC().Format("2 Jan 15:04 UTC"), exitCode)
		if outcome == "timed out" {
			what = "The scheduled run of " + name + " at " + at.UTC().Format("2 Jan 15:04 UTC") + " did not finish in time and was stopped."
		}
		err = r.E.Raise(ctx, Alert{WorkspaceID: &ws, Kind: KindRunFailed, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Action,
			Title:   "Scheduled run failed: " + name,
			What:    what,
			Matters: "Whatever it does on schedule did not finish this time.",
			Todo:    "Open its runs to read the output.",
			Link:    servicePage(ctx, r.pool(), ws, svc, "runs"),
			Cause:   r.ServiceCause(ctx, ws, svc, uuid.Nil, KindRunFailed, at, &exitCode),
		})
	}
	if err != nil {
		r.E.logf("alerts: could not record a scheduled run: %v", err)
	}
}

// GateEvery is how often the gate checks the control server's reach.
const GateEvery = time.Minute

// Run checks the gate every minute and the rules every 30 seconds, until
// ctx ends.
func Run(ctx context.Context, g *Gate, r *Rules, logf func(string, ...any)) {
	t := time.NewTicker(RulesEvery)
	defer t.Stop()
	var gated time.Time
	for {
		if time.Since(gated) >= GateEvery {
			g.Tick(ctx)
			gated = time.Now()
		}
		if err := r.Tick(ctx); err != nil && ctx.Err() == nil {
			logf("alerts: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
