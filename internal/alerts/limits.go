package alerts

// Limits a person sets on an app's measures (Phase 8 rest, task 8; spec
// section 6.2): "tell me when requests go above 400 a minute for 5 minutes".
// A limit belongs to one copy of an app. The rules tick reads the last
// minutes of the measure from the same roll-ups the charts use, raises a
// "limit" alert while every one of the limit's minutes is past it, and
// clears it after five minutes back under. The alert follows routing like
// any other: its level is the limit's (Wake me is an outage, Tell me today
// an action), quiet hours and an app that matters less still apply.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Measures a limit can watch.
const (
	MeasureRequests   = "requests"    // requests a minute, added up over the app's web parts on the copy
	MeasureResponseMs = "response_ms" // half answer within, the busiest web part's
	MeasureErrorsPct  = "errors_pct"  // server errors (5xx) as a share of requests
	MeasureCPUPct     = "cpu_pct"     // one part's CPU
	MeasureMemPct     = "mem_pct"     // one part's memory, as a share of its limit
)

// Levels of a limit: how loud its alert is.
const (
	LimitWake  = "wake"
	LimitToday = "today"
)

const (
	limitAbove = "above"
	limitBelow = "below"
	// limitClearAfter is how many minutes back under the limit end its alert.
	limitClearAfter = 5
	// limitHistory is how many finished minutes a check reads: enough to say
	// how long the limit has been passed.
	limitHistory = 60
	// maxLimitsPerApp keeps the rules tick's work bounded.
	maxLimitsPerApp = 50
)

// Limit is one limit as stored.
type Limit struct {
	ID            uuid.UUID
	WorkspaceID   uuid.UUID
	ProjectID     uuid.UUID
	EnvironmentID uuid.UUID
	ServiceID     *uuid.UUID // the part, for cpu and memory
	Measure       string
	Direction     string
	Value         float64
	Minutes       int
	Level         string
	CreatedBy     *uuid.UUID
	CreatedAt     time.Time
}

// partMeasure reports whether a measure is read per part.
func partMeasure(m string) bool { return m == MeasureCPUPct || m == MeasureMemPct }

func validMeasure(m string) bool {
	return slices.Contains([]string{MeasureRequests, MeasureResponseMs, MeasureErrorsPct, MeasureCPUPct, MeasureMemPct}, m)
}

// Phrase is a limit as one line says it: "Requests above 400 a minute for
// 5 minutes, Tell me today".
func (l Limit) Phrase() string {
	m := ""
	switch l.Measure {
	case MeasureRequests:
		m = "Requests"
	case MeasureResponseMs:
		m = "Response time"
	case MeasureErrorsPct:
		m = "Errors"
	case MeasureCPUPct:
		m = "CPU"
	case MeasureMemPct:
		m = "Memory"
	}
	loud := "Tell me today"
	if l.Level == LimitWake {
		loud = "Wake me"
	}
	return fmt.Sprintf("%s %s %s for %s, %s", m, l.Direction, limitAmount(l.Measure, l.Value), minutesWord(l.Minutes), loud)
}

func minutesWord(n int) string {
	if n == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", n)
}

// limitAmount is a value with its unit: "400 a minute", "800 ms", "5% of requests".
func limitAmount(measure string, v float64) string {
	n := formatNumber(v)
	switch measure {
	case MeasureRequests:
		return n + " a minute"
	case MeasureResponseMs:
		return n + " ms"
	case MeasureErrorsPct:
		return n + "% of requests"
	case MeasureMemPct:
		return n + "% of its limit"
	}
	return n + "%"
}

func formatNumber(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%d", int64(v))
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.1f", v), "0"), ".")
}

// floors are the smallest reading that counts as a spike for a measure.
var floors = map[string]float64{MeasureRequests: 20, MeasureResponseMs: 500, MeasureCPUPct: 50, MeasureMemPct: 80}

// roundings are what a suggested value is rounded to.
var roundings = map[string]float64{MeasureRequests: 10, MeasureResponseMs: 50, MeasureCPUPct: 5, MeasureMemPct: 5, MeasureErrorsPct: 5}

// SuggestLimit looks for a spike in a chart's points: one at least twice the
// median and at least the measure's floor, so a quiet app does not trigger
// it. The suggested value is half-way between the median and the spike,
// rounded (requests to 10, ms to 50, percentages to 5).
func SuggestLimit(series []float64, measure string) (value float64, ok bool) {
	floor, has := floors[measure]
	if !has || len(series) == 0 {
		return 0, false
	}
	sorted := slices.Clone(series)
	sort.Float64s(sorted)
	median := sorted[len(sorted)/2]
	if len(sorted)%2 == 0 {
		median = (sorted[len(sorted)/2-1] + sorted[len(sorted)/2]) / 2
	}
	peak := sorted[len(sorted)-1]
	if peak < 2*median || peak < floor {
		return 0, false
	}
	step := roundings[measure]
	return math.Round((median+peak)/2/step) * step, true
}

// limitRow is a limit with the names its alert and its line need.
type limitRow struct {
	Limit
	Project, Env, Part, CreatedByEmail string
	Production                         bool
}

// subject is what the limit watches, as people say it: "Telema's requests",
// "Telema's requests on staging" for a copy that is not production, and the
// part's name for cpu and memory.
func (l limitRow) subject() string {
	what := map[string]string{MeasureRequests: "requests", MeasureResponseMs: "response time", MeasureErrorsPct: "errors",
		MeasureCPUPct: "CPU", MeasureMemPct: "memory"}[l.Measure]
	s := l.Project + "'s "
	if l.Part != "" {
		s += l.Part + " "
	}
	s += what
	if !l.Production {
		s += " on " + l.Env
	}
	return s
}

const limitCols = `l.id, l.workspace_id, l.project_id, l.environment_id, l.service_id, l.measure, l.direction, l.value, l.minutes, l.level,
	l.created_by, l.created_at, p.name, e.name, coalesce(s.name, ''), coalesce(u.email, ''),
	e.id is not distinct from coalesce(p.production_env_id,
		(select e2.id from environments e2 where e2.project_id = p.id order by lower(e2.name) = 'production' desc, e2.created_at, e2.id limit 1))`

const limitFrom = ` from limits l join projects p on p.id = l.project_id join environments e on e.id = l.environment_id
	left join services s on s.id = l.service_id left join users u on u.id = l.created_by`

func scanLimit(r pgx.CollectableRow) (limitRow, error) {
	var l limitRow
	err := r.Scan(&l.ID, &l.WorkspaceID, &l.ProjectID, &l.EnvironmentID, &l.ServiceID, &l.Measure, &l.Direction, &l.Value, &l.Minutes, &l.Level,
		&l.CreatedBy, &l.CreatedAt, &l.Project, &l.Env, &l.Part, &l.CreatedByEmail, &l.Production)
	return l, err
}

// LimitView is a limit as the API shows it.
type LimitView struct {
	ID             uuid.UUID  `json:"id"`
	EnvironmentID  uuid.UUID  `json:"environmentId"`
	Environment    string     `json:"environment"`
	ServiceID      *uuid.UUID `json:"serviceId"`
	Part           string     `json:"part,omitempty"`
	Measure        string     `json:"measure"`
	Direction      string     `json:"direction"`
	Value          float64    `json:"value"`
	Minutes        int        `json:"minutes"`
	Level          string     `json:"level"`
	Line           string     `json:"line"`
	CreatedByEmail string     `json:"createdBy,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	Production     bool       `json:"production"`
}

// ListLimits are an app's limits, oldest first, for a person who can see it.
func ListLimits(ctx context.Context, q db.Querier, a actions.Actor, ws, project uuid.UUID) ([]LimitView, error) {
	if _, err := projects.Get(ctx, q, a, ws, project); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `select `+limitCols+limitFrom+` where l.workspace_id = $1 and l.project_id = $2 order by l.created_at, l.id`, ws, project)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, scanLimit)
	if err != nil {
		return nil, err
	}
	out := make([]LimitView, 0, len(list))
	for _, l := range list {
		line := l.Phrase()
		if !l.Production {
			line += " (" + l.Env + ")"
		}
		out = append(out, LimitView{ID: l.ID, EnvironmentID: l.EnvironmentID, Environment: l.Env, ServiceID: l.ServiceID, Part: l.Part,
			Measure: l.Measure, Direction: l.Direction, Value: l.Value, Minutes: l.Minutes, Level: l.Level, Line: line,
			CreatedByEmail: l.CreatedByEmail, CreatedAt: l.CreatedAt, Production: l.Production})
	}
	return out, nil
}

// limitInput is what limit.add and limit.change take; change leaves out what
// stays as it is.
type limitInput struct {
	ID            uuid.UUID  `json:"id"`
	ProjectID     uuid.UUID  `json:"projectId"`
	EnvironmentID *uuid.UUID `json:"environmentId"` // default: the app's production copy
	ServiceID     *uuid.UUID `json:"serviceId"`
	Measure       string     `json:"measure"`
	Direction     string     `json:"direction"`
	Value         *float64   `json:"value"`
	Minutes       *int       `json:"minutes"`
	Level         string     `json:"level"`
}

// webParts is the services of a copy that serve a site: an app with a port.
const webParts = `select s.id from services s where s.environment_id = $1 and s.kind = 'app'
	and coalesce((coalesce(s.live_settings, s.settings) ->> 'port')::int, 0) > 0`

// check says whether a limit can be made as asked, in the words of a message.
func (in limitInput) check() error {
	if !validMeasure(in.Measure) {
		return actions.Invalid("Choose what to watch: requests, response time, errors, CPU or memory.")
	}
	if in.Direction != limitAbove && in.Direction != limitBelow {
		return actions.Invalid("Choose above or below.")
	}
	if in.Value == nil || *in.Value <= 0 {
		return actions.Invalid("Give a limit above zero.")
	}
	if partPct := in.Measure == MeasureErrorsPct || partMeasure(in.Measure); partPct && *in.Value > 100 {
		return actions.Invalid("A percentage limit is between 0 and 100.")
	}
	if in.Minutes == nil || *in.Minutes < 1 || *in.Minutes > 60 {
		return actions.Invalid("Choose how many minutes, from 1 to 60.")
	}
	if in.Level != LimitWake && in.Level != LimitToday {
		return actions.Invalid("Choose how loud: Wake me, or Tell me today.")
	}
	return nil
}

// RegisterLimitActions adds limit.add, limit.change and limit.remove:
// developers and above, on apps they can see.
func RegisterLimitActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "limit.add", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in limitInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if err := in.check(); err != nil {
				return actions.Result{}, err
			}
			p, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			env, err := limitEnvironment(ctx, tx, p.ID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := checkLimitTarget(ctx, tx, env, in); err != nil {
				return actions.Result{}, err
			}
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from limits where project_id = $1`, p.ID).Scan(&n); err != nil {
				return actions.Result{}, err
			}
			if n >= maxLimitsPerApp {
				return actions.Result{}, actions.Invalid("An app can have up to 50 limits. Remove one you no longer need first.")
			}
			id := uuid.Must(uuid.NewV7())
			var by *uuid.UUID
			if c.Actor.UserID != uuid.Nil {
				by = &c.Actor.UserID
			}
			svc := in.ServiceID
			if !partMeasure(in.Measure) {
				svc = nil
			}
			if _, err := tx.Exec(ctx, `insert into limits (id, workspace_id, project_id, environment_id, service_id, measure, direction, value, minutes, level, created_by)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
				id, c.WorkspaceID, p.ID, env, svc, in.Measure, in.Direction, *in.Value, *in.Minutes, in.Level, by); err != nil {
				return actions.Result{}, err
			}
			l := Limit{Measure: in.Measure, Direction: in.Direction, Value: *in.Value, Minutes: *in.Minutes, Level: in.Level}
			return actions.Result{Output: map[string]any{"id": id},
				Activity: activity.Entry{TargetKind: "limit", TargetID: id.String(),
					Summary: "Added a limit on " + p.Name + ": " + strings.ToLower(l.Phrase()[:1]) + l.Phrase()[1:] + "."}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "limit.change", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in limitInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			cur, err := visibleLimit(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			// What the caller left out stays as it is; the result is checked whole.
			if in.Measure == "" {
				in.Measure = cur.Measure
			}
			if in.Direction == "" {
				in.Direction = cur.Direction
			}
			if in.Value == nil {
				in.Value = &cur.Value
			}
			if in.Minutes == nil {
				in.Minutes = &cur.Minutes
			}
			if in.Level == "" {
				in.Level = cur.Level
			}
			if in.ServiceID == nil {
				in.ServiceID = cur.ServiceID
			}
			if err := in.check(); err != nil {
				return actions.Result{}, err
			}
			if err := checkLimitTarget(ctx, tx, cur.EnvironmentID, in); err != nil {
				return actions.Result{}, err
			}
			svc := in.ServiceID
			if !partMeasure(in.Measure) {
				svc = nil
			}
			if _, err := tx.Exec(ctx, `update limits set measure = $2, direction = $3, value = $4, minutes = $5, level = $6, service_id = $7 where id = $1`,
				cur.ID, in.Measure, in.Direction, *in.Value, *in.Minutes, in.Level, svc); err != nil {
				return actions.Result{}, err
			}
			l := Limit{Measure: in.Measure, Direction: in.Direction, Value: *in.Value, Minutes: *in.Minutes, Level: in.Level}
			return actions.Result{Output: map[string]any{"id": cur.ID},
				Activity: activity.Entry{TargetKind: "limit", TargetID: cur.ID.String(),
					Summary: "Changed a limit on " + cur.Project + ": " + strings.ToLower(l.Phrase()[:1]) + l.Phrase()[1:] + "."}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "limit.remove", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in limitInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			cur, err := visibleLimit(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `delete from limits where id = $1`, cur.ID); err != nil {
				return actions.Result{}, err
			}
			// Its open alert ends with it, without a message: the limit is gone.
			if _, err := tx.Exec(ctx, `update alerts set state = 'resolved', resolved_at = now() where subject_id = $1 and kind = $2 and state = 'open'`,
				cur.ID, KindLimit); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"id": cur.ID},
				Activity: activity.Entry{TargetKind: "limit", TargetID: cur.ID.String(),
					Summary: "Removed a limit on " + cur.Project + ": " + strings.ToLower(cur.Phrase()[:1]) + cur.Phrase()[1:] + "."}}, nil
		},
	})
}

// visibleLimit is a limit of the workspace whose app the person can see, or
// not found.
func visibleLimit(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (limitRow, error) {
	rows, err := tx.Query(ctx, `select `+limitCols+limitFrom+` where l.id = $1 and l.workspace_id = $2`, id, c.WorkspaceID)
	if err != nil {
		return limitRow{}, err
	}
	list, err := pgx.CollectRows(rows, scanLimit)
	if err != nil {
		return limitRow{}, err
	}
	if len(list) == 0 {
		return limitRow{}, projects.ErrNotFound
	}
	if err := projects.Can(ctx, tx, c.Actor, c.WorkspaceID, list[0].ProjectID); err != nil {
		return limitRow{}, err
	}
	return list[0], nil
}

// limitEnvironment is the copy a limit watches: the one asked for, which must
// be the app's, or its production copy.
func limitEnvironment(ctx context.Context, tx pgx.Tx, project uuid.UUID, asked *uuid.UUID) (uuid.UUID, error) {
	var env uuid.UUID
	var err error
	if asked != nil {
		err = tx.QueryRow(ctx, `select id from environments where id = $1 and project_id = $2`, *asked, project).Scan(&env)
	} else {
		err = tx.QueryRow(ctx, `select coalesce(p.production_env_id,
			(select e.id from environments e where e.project_id = p.id order by lower(e.name) = 'production' desc, e.created_at, e.id limit 1))
			from projects p where p.id = $1`, project).Scan(&env)
	}
	if errors.Is(err, pgx.ErrNoRows) || env == uuid.Nil {
		return uuid.Nil, actions.Invalid("Choose one of this app's copies.")
	}
	return env, err
}

// checkLimitTarget makes sure the copy has what the measure reads: a web part
// for requests, response time and errors, and the named part for CPU and memory.
func checkLimitTarget(ctx context.Context, tx pgx.Tx, env uuid.UUID, in limitInput) error {
	if partMeasure(in.Measure) {
		if in.ServiceID == nil {
			return actions.Invalid("Choose which part of the app to watch.")
		}
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from services where id = $1 and environment_id = $2)`, *in.ServiceID, env).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return actions.Invalid("That part is not in this copy of the app.")
		}
		return nil
	}
	var web bool
	if err := tx.QueryRow(ctx, `select exists (`+webParts+`)`, env).Scan(&web); err != nil {
		return err
	}
	if !web {
		return actions.Invalid("This copy has no part that serves a site, so there are no requests to watch. Choose CPU or memory of a part instead.")
	}
	return nil
}

// limitsRule evaluates every limit once: raises the alert of one whose last
// minutes are all past it, and clears the alert of one back under for five.
func (r *Rules) limitsRule(ctx context.Context, now time.Time) error {
	rows, err := r.pool().Query(ctx, `select `+limitCols+limitFrom)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, scanLimit)
	if err != nil {
		return err
	}
	var errs []error
	for _, l := range list {
		if !r.Gate.Open(l.WorkspaceID) {
			continue // helpers cannot report while the control server is cut off
		}
		errs = append(errs, r.limitRule(ctx, l, now))
	}
	return errors.Join(errs...)
}

// minuteValues is a limit's measure for each of the last limitHistory
// finished minutes, oldest first; nil is a minute with nothing to say.
func (r *Rules) minuteValues(ctx context.Context, l limitRow, now time.Time) ([]*float64, error) {
	rng := metrics.Range{Name: "limit", Points: limitHistory, Step: time.Minute}
	// The minute in progress is not finished, so it is left out.
	end := now.UTC().Truncate(time.Minute).Add(-time.Second)
	out := make([]*float64, limitHistory)
	if partMeasure(l.Measure) {
		c, err := metrics.Points(ctx, r.pool(), metrics.KindContainer, l.ServiceID.String(), []string{"cpu", "mem"}, rng, end)
		if err != nil {
			return nil, err
		}
		if l.Measure == MeasureCPUPct {
			copy(out, c.Avg["cpu"])
			return out, nil
		}
		var limit int64
		if err := r.pool().QueryRow(ctx, `select coalesce(sum(mem_limit_bytes), 0) from (
			select distinct on (server_id) mem_limit_bytes from container_samples
			where service_id = $1 order by server_id, at desc) m`, *l.ServiceID).Scan(&limit); err != nil {
			return nil, err
		}
		if limit == 0 {
			return out, nil // no memory limit to be a share of
		}
		for i, v := range c.Avg["mem"] {
			if v != nil && i < len(out) {
				p := *v * 100 / float64(limit)
				out[i] = &p
			}
		}
		return out, nil
	}
	ids, err := func() ([]uuid.UUID, error) {
		rows, err := r.pool().Query(ctx, webParts, l.EnvironmentID)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	}()
	if err != nil {
		return nil, err
	}
	req := make([]float64, limitHistory)
	bad := make([]float64, limitHistory)
	slow := make([]*float64, limitHistory)
	for _, id := range ids {
		c, err := metrics.Points(ctx, r.pool(), metrics.KindSite, id.String(), metrics.Names[metrics.KindSite], rng, end)
		if err != nil {
			return nil, err
		}
		for i := 0; i < limitHistory && i < len(c.Times); i++ {
			if v := c.Sum["requests"][i]; v != nil {
				req[i] += *v
			}
			if v := c.Sum["r5xx"][i]; v != nil {
				bad[i] += *v
			}
			if v := c.Avg["p50_ms"][i]; v != nil && (slow[i] == nil || *v > *slow[i]) {
				slow[i] = v
			}
		}
	}
	for i := range out {
		switch l.Measure {
		case MeasureRequests:
			v := req[i]
			out[i] = &v
		case MeasureErrorsPct:
			v := 0.0
			if req[i] > 0 {
				v = bad[i] * 100 / req[i]
			}
			out[i] = &v
		case MeasureResponseMs:
			out[i] = slow[i]
		}
	}
	return out, nil
}

// past reports whether a reading is past the limit; a minute with nothing to
// say is not.
func (l Limit) past(v *float64) bool {
	if v == nil {
		return false
	}
	if l.Direction == limitBelow {
		return *v < l.Value
	}
	return *v > l.Value
}

// settled reports whether a reading shows the problem over. A minute with no
// reading counts only where nothing to read means nothing is slow: response
// time with no requests. For CPU and memory, silence is not good news.
func (l Limit) settled(v *float64) bool {
	if v == nil {
		return l.Measure == MeasureResponseMs && l.Direction == limitAbove
	}
	return !l.past(v)
}

func (r *Rules) limitRule(ctx context.Context, l limitRow, now time.Time) error {
	vals, err := r.minuteValues(ctx, l, now)
	if err != nil {
		return err
	}
	// The newest minutes are last.
	tail := func(n int) []*float64 { return vals[len(vals)-n:] }
	all := func(vs []*float64, f func(*float64) bool) bool {
		for _, v := range vs {
			if !f(v) {
				return false
			}
		}
		return true
	}
	ws := l.WorkspaceID
	switch {
	case all(tail(l.Minutes), func(v *float64) bool { return v != nil && l.past(v) }):
		// How long it has been past, and what it averaged over that time.
		run, sum := 0, 0.0
		for i := len(vals) - 1; i >= 0 && vals[i] != nil && l.past(vals[i]); i-- {
			run++
			sum += *vals[i]
		}
		avg := sum / float64(run)
		sev := Action
		if l.Level == LimitWake {
			sev = Outage
		}
		what := fmt.Sprintf("%s went %s %s (%s for %s).", l.subject(), l.Direction, limitAmount(l.Measure, l.Value), limitNumber(l.Measure, avg), minutesWord(run))
		return r.E.Raise(ctx, Alert{WorkspaceID: &ws, Kind: KindLimit, SubjectKind: "limit", SubjectID: l.ID, Name: l.subject(), Severity: sev,
			Title:   "Over your limit: " + l.subject(),
			What:    what,
			Matters: "You asked to be told when this went past " + limitAmount(l.Measure, l.Value) + ".",
			Todo:    "Open its charts to see when it started, then its logs from that moment.",
			Link:    r.limitLink(ctx, l, "metrics"),
			Cause:   l.cause(r.limitLink(ctx, l, "notifications")),
		})
	case all(tail(limitClearAfter), l.settled):
		return r.E.Clear(ctx, &ws, KindLimit, l.ID)
	}
	return nil
}

// limitNumber is a reading as the alert says it: "850", "62%", "1200 ms".
func limitNumber(measure string, v float64) string {
	switch measure {
	case MeasureResponseMs:
		return fmt.Sprintf("%.0f ms", v)
	case MeasureErrorsPct, MeasureCPUPct, MeasureMemPct:
		return fmt.Sprintf("%.0f%%", v)
	}
	return fmt.Sprintf("%.0f", v)
}

// limitLink opens a tab of the app at the part the limit watches, or at its
// first web part.
func (r *Rules) limitLink(ctx context.Context, l limitRow, what string) string {
	svc := uuid.Nil
	if l.ServiceID != nil {
		svc = *l.ServiceID
	} else {
		_ = r.pool().QueryRow(ctx, webParts+` order by s.created_at, s.id limit 1`, l.EnvironmentID).Scan(&svc)
	}
	if svc == uuid.Nil {
		_ = r.pool().QueryRow(ctx, `select id from services where environment_id = $1 order by created_at, id limit 1`, l.EnvironmentID).Scan(&svc)
	}
	return partURL(ctx, r.pool(), l.WorkspaceID, svc, what, nil)
}

// cause says the limit and who set it: the reason this alert exists is a
// choice a person made, so it is known.
func (l limitRow) cause(settings string) *Cause {
	who := "someone who has since left"
	if l.CreatedByEmail != "" {
		who = l.CreatedByEmail
	}
	text := fmt.Sprintf("your limit, %s, set by %s on %s.", strings.ToLower(l.Phrase()[:1])+l.Phrase()[1:], who, l.CreatedAt.UTC().Format("2 Jan"))
	return &Cause{Strength: Known, Text: text, Short: "Your limit",
		Action: &CauseAction{Label: "Open the limits", Link: settings}}
}
