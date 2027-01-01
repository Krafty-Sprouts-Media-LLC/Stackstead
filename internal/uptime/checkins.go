package uptime

// Check-ins: a job that runs inside an app (a worker's nightly import, a
// WordPress cron) calls its check-in's URL when it finishes, or the URL with
// /fail when it fails. No call within the rhythm and its grace is a missed
// run; runs missed while the control server was down make one alert, not one
// per rhythm, because an alert opens only once.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/robfig/cron/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Checkin is one check-in.
type Checkin struct {
	ID           uuid.UUID  `json:"id"`
	WorkspaceID  uuid.UUID  `json:"-"`
	ServiceID    *uuid.UUID `json:"serviceId,omitempty"`
	Name         string     `json:"name"`
	EveryMinutes int        `json:"everyMinutes,omitempty"`
	DailyAt      string     `json:"dailyAt,omitempty"`  // HH:MM in TimeZone
	Schedule     string     `json:"schedule,omitempty"` // 5-field cron in TimeZone (#737)
	TimeZone     string     `json:"timeZone"`
	GraceMinutes int        `json:"graceMinutes"` // 0: the default
	LastOKAt     *time.Time `json:"lastOkAt,omitempty"`
	LastFailAt   *time.Time `json:"lastFailAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// Rhythm is how often the job should call. A schedule's is the shortest gap
// between its next runs (a month for a monthly job, a day for one on
// weekdays, whatever day it is now: #2308).
func (c Checkin) Rhythm() time.Duration {
	if c.EveryMinutes > 0 {
		return time.Duration(c.EveryMinutes) * time.Minute
	}
	if sched, ok := c.cron(); ok {
		a := sched.Next(time.Now().In(c.location()))
		var gap time.Duration
		for range 12 {
			b := sched.Next(a)
			if d := b.Sub(a); gap == 0 || d < gap {
				gap = d
			}
			a = b
		}
		return gap
	}
	return 24 * time.Hour
}

// cron is the check-in's schedule, when it has one.
func (c Checkin) cron() (cron.Schedule, bool) {
	if c.Schedule == "" {
		return nil, false
	}
	s, err := cron.ParseStandard(c.Schedule)
	// A date that never comes (30 February) has no next time, and stepping
	// through its runs would never end: it is no schedule.
	if err != nil || s.Next(time.Now()).IsZero() {
		return nil, false
	}
	return s, true
}

// Grace is how late a call may be: the set grace, or 10% of the rhythm and
// at least 5 minutes.
func (c Checkin) Grace() time.Duration {
	if c.GraceMinutes > 0 {
		return time.Duration(c.GraceMinutes) * time.Minute
	}
	return max(c.Rhythm()/10, 5*time.Minute)
}

func (c Checkin) location() *time.Location {
	if loc, err := time.LoadLocation(c.TimeZone); err == nil && c.TimeZone != "" {
		return loc
	}
	return time.UTC
}

// Due returns the run the job last owed a call for, and whether that call is
// missing: past its time and grace with no good call since.
func (c Checkin) Due(now time.Time) (time.Time, bool) {
	grace := c.Grace()
	if c.EveryMinutes > 0 {
		base := c.CreatedAt
		if c.LastOKAt != nil && c.LastOKAt.After(base) {
			base = *c.LastOKAt
		}
		due := base.Add(c.Rhythm())
		return due, now.After(due.Add(grace))
	}
	if sched, ok := c.cron(); ok {
		// The latest run whose grace has passed, found by stepping forward
		// from a little more than two rhythms back (a few steps for a
		// monthly job, a few hundred for an every-minute one). With no run
		// in that time (a weekend, the night of an office-hours job) it is
		// looked for further back: the run missed before it is still owed
		// (#2308).
		loc := c.location()
		var due time.Time
		for back := 2*c.Rhythm() + grace; due.IsZero(); back *= 2 {
			from := now.Add(-back).In(loc)
			for t := sched.Next(from); !t.Add(grace).After(now); t = sched.Next(t) {
				due = t
			}
			if from.Before(c.CreatedAt) {
				break
			}
		}
		if due.IsZero() || due.Before(c.CreatedAt) {
			return due, false
		}
		return due, c.LastOKAt == nil || c.LastOKAt.Before(due.Add(-grace))
	}
	h, m, ok := parseHHMM(c.DailyAt)
	if !ok {
		return time.Time{}, false
	}
	loc := c.location()
	local := now.In(loc)
	due := time.Date(local.Year(), local.Month(), local.Day(), h, m, 0, 0, loc)
	if due.Add(grace).After(now) {
		due = due.AddDate(0, 0, -1)
	}
	if due.Before(c.CreatedAt) {
		return due, false
	}
	return due, c.LastOKAt == nil || c.LastOKAt.Before(due.Add(-grace))
}

func parseHHMM(s string) (int, int, bool) {
	hs, ms, ok := strings.Cut(s, ":")
	if !ok || len(hs) != 2 || len(ms) != 2 {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(hs)
	m, err2 := strconv.Atoi(ms)
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

const checkinCols = `id, workspace_id, service_id, name, coalesce(every_minutes, 0), coalesce(daily_at, ''), coalesce(schedule, ''), time_zone, grace_minutes, last_ok_at, last_fail_at, created_at`

func scanCheckin(r pgx.Row) (Checkin, error) {
	var c Checkin
	err := r.Scan(&c.ID, &c.WorkspaceID, &c.ServiceID, &c.Name, &c.EveryMinutes, &c.DailyAt, &c.Schedule, &c.TimeZone, &c.GraceMinutes, &c.LastOKAt, &c.LastFailAt, &c.CreatedAt)
	return c, err
}

// Checkins lists a workspace's check-ins, oldest first.
func Checkins(ctx context.Context, q db.Querier, ws uuid.UUID) ([]Checkin, error) {
	rows, err := q.Query(ctx, `select `+checkinCols+` from checkins where workspace_id = $1 order by created_at`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Checkin, error) { return scanCheckin(r) })
}

// Token returns a check-in's token, for admins to see its URL again.
func Token(ctx context.Context, q db.Querier, ws, id uuid.UUID) (string, error) {
	var t string
	err := q.QueryRow(ctx, `select token from checkins where workspace_id = $1 and id = $2`, ws, id).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", projects.ErrNotFound
	}
	return t, err
}

func missedAlert(c Checkin, due time.Time) alerts.Alert {
	return alerts.Alert{WorkspaceID: &c.WorkspaceID, Kind: alerts.KindCheckinMissed, SubjectKind: "checkin", SubjectID: c.ID, Name: c.Name,
		Severity: alerts.Action,
		Title:    "Check-in missed: " + c.Name,
		What:     c.Name + " should have checked in by " + due.Add(c.Grace()).UTC().Format("2 Jan 15:04 UTC") + " and has not.",
		Matters:  "The job it watches did not finish, or did not run at all.",
		Todo:     "Check the app's logs around the time it was due, and that its schedule still runs.",
		Link:     "/w/" + c.WorkspaceID.String() + "/addresses",
	}
}

func failedAlert(c Checkin, at time.Time) alerts.Alert {
	return alerts.Alert{WorkspaceID: &c.WorkspaceID, Kind: alerts.KindCheckinMissed, SubjectKind: "checkin", SubjectID: c.ID, Name: c.Name,
		Severity: alerts.Action,
		Title:    "Check-in failed: " + c.Name,
		What:     c.Name + " reported a failure at " + at.UTC().Format("2 Jan 15:04 UTC") + ".",
		Matters:  "The job it watches did not do its work this time.",
		Todo:     "Check the app's logs at that time to see what went wrong.",
		Link:     "/w/" + c.WorkspaceID.String() + "/addresses",
	}
}

// CheckinTick raises a missed alert for each check-in past its time, and
// clears one whose job called since, unless its last call was a failure.
// Nothing is judged missed while gate is shut.
func CheckinTick(ctx context.Context, q db.Querier, e *alerts.Engine, gate *alerts.Gate, now time.Time) error {
	rows, err := q.Query(ctx, `select `+checkinCols+` from checkins`)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Checkin, error) { return scanCheckin(r) })
	if err != nil {
		return err
	}
	// A job of a part someone stopped owes no call, nor one for the time it
	// was stopped (#2192).
	type rest struct {
		ID      uuid.UUID
		Stopped bool
		Resumed *time.Time
	}
	if rows, err = q.Query(ctx, `select c.id, coalesce((s.live_settings ->> 'paused')::boolean, false), s.resumed_at
		from checkins c join services s on s.id = c.service_id`); err != nil {
		return err
	}
	parts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[rest])
	if err != nil {
		return err
	}
	rests := map[uuid.UUID]rest{}
	for _, r := range parts {
		rests[r.ID] = r
	}
	var errs []error
	for _, c := range list {
		r := rests[c.ID]
		if r.Stopped {
			errs = append(errs, e.Clear(ctx, &c.WorkspaceID, alerts.KindCheckinMissed, c.ID))
			continue
		}
		if r.Resumed != nil && r.Resumed.After(c.CreatedAt) {
			c.CreatedAt = *r.Resumed
		}
		due, missed := c.Due(now)
		failing := c.LastFailAt != nil && (c.LastOKAt == nil || c.LastFailAt.After(*c.LastOKAt))
		switch {
		case missed && gate != nil && !gate.Open(c.WorkspaceID):
			// Calls come over the internet to the control server: while it
			// is cut off, a missing call says nothing about the job.
		case missed:
			errs = append(errs, e.Raise(ctx, missedAlert(c, due)))
		case !failing:
			errs = append(errs, e.Clear(ctx, &c.WorkspaceID, alerts.KindCheckinMissed, c.ID))
		}
	}
	return errors.Join(errs...)
}

// Call records a job's call to its check-in's URL: ok, or a failure. It
// reports whether the token named a check-in.
func Call(ctx context.Context, q db.Querier, e *alerts.Engine, token string, ok bool, now time.Time) (bool, error) {
	col := "last_ok_at"
	if !ok {
		col = "last_fail_at"
	}
	c, err := scanCheckin(q.QueryRow(ctx, `update checkins set `+col+` = $2 where token = $1 returning `+checkinCols, token, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := q.Exec(ctx, `insert into checkin_events (checkin_id, at, ok) values ($1, $2, $3)`, c.ID, now, ok); err != nil {
		return true, err
	}
	if _, err := q.Exec(ctx, `delete from checkin_events where checkin_id = $1 and at < $2`, c.ID, now.Add(-ResultsKept)); err != nil {
		return true, err
	}
	if ok {
		return true, e.Clear(ctx, &c.WorkspaceID, alerts.KindCheckinMissed, c.ID)
	}
	return true, e.Raise(ctx, failedAlert(c, now))
}

// newToken is 32 random bytes, as URL-safe text.
func newToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// checkinInput is what admins set.
type checkinInput struct {
	ID           *uuid.UUID `json:"id"`
	ServiceID    *uuid.UUID `json:"serviceId"`
	Name         string     `json:"name"`
	EveryMinutes int        `json:"everyMinutes"`
	DailyAt      string     `json:"dailyAt"`
	Schedule     string     `json:"schedule"`
	TimeZone     string     `json:"timeZone"`
	GraceMinutes int        `json:"graceMinutes"`
}

func (in *checkinInput) check() error {
	in.Name, in.DailyAt, in.TimeZone = strings.TrimSpace(in.Name), strings.TrimSpace(in.DailyAt), strings.TrimSpace(in.TimeZone)
	in.Schedule = strings.Join(strings.Fields(in.Schedule), " ")
	if in.Name == "" || len(in.Name) > 80 {
		return actions.Invalid("Give the check-in a name of up to 80 characters, such as nightly import.")
	}
	rhythms := 0
	for _, set := range []bool{in.EveryMinutes > 0, in.DailyAt != "", in.Schedule != ""} {
		if set {
			rhythms++
		}
	}
	if rhythms != 1 {
		return actions.Invalid("Choose one rhythm: every so many minutes, a time each day, or a schedule.")
	}
	if in.Schedule != "" {
		sched, err := cron.ParseStandard(in.Schedule)
		if err != nil || len(strings.Fields(in.Schedule)) != 5 {
			return actions.Invalid("Write the schedule as 5 cron fields, such as 0 6 1 * * for 06:00 on the 1st of each month.")
		}
		if sched.Next(time.Now()).IsZero() {
			return actions.Invalid("That schedule never runs: no such date comes. Check the day and the month.")
		}
	}
	if in.EveryMinutes < 0 || in.EveryMinutes > 7*24*60 {
		return actions.Invalid("Choose every 1 minute to every 7 days.")
	}
	if in.DailyAt != "" {
		if _, _, ok := parseHHMM(in.DailyAt); !ok {
			return actions.Invalid("Write the daily time as HH:MM, such as 02:30.")
		}
	}
	if in.TimeZone == "" {
		in.TimeZone = "UTC"
	}
	if _, err := time.LoadLocation(in.TimeZone); err != nil {
		return actions.Invalid(fmt.Sprintf("%s is not a time zone Stackstead knows. Use a name such as Europe/London or Africa/Lagos.", in.TimeZone))
	}
	if in.GraceMinutes < 0 || in.GraceMinutes > 24*60 {
		return actions.Invalid("Choose a grace time from 0 (the default) to 24 hours.")
	}
	return nil
}

func nullInt(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func nullText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// registerCheckinActions adds checkin.save, checkin.renew and checkin.delete.
func registerCheckinActions(reg *actions.Registry, now func() time.Time, public func() string) {
	url := func(token string) string { return strings.TrimRight(public(), "/") + "/c/" + token }
	reg.Register(actions.Definition{
		Name: "checkin.save", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in checkinInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if err := in.check(); err != nil {
				return actions.Result{}, err
			}
			if in.ServiceID != nil {
				var n int
				_ = tx.QueryRow(ctx, `select count(*) from services where id = $1 and workspace_id = $2`, *in.ServiceID, c.WorkspaceID).Scan(&n)
				if n == 0 {
					return actions.Result{}, projects.ErrNotFound
				}
			}
			out := map[string]any{}
			if in.ID == nil {
				id, token := uuid.Must(uuid.NewV7()), newToken()
				if _, err := tx.Exec(ctx, `insert into checkins (id, workspace_id, service_id, name, every_minutes, daily_at, schedule, time_zone, grace_minutes, token, created_at)
					values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`, id, c.WorkspaceID, in.ServiceID, in.Name, nullInt(in.EveryMinutes), nullText(in.DailyAt), nullText(in.Schedule),
					in.TimeZone, in.GraceMinutes, token, now()); err != nil {
					return actions.Result{}, err
				}
				out["id"], out["url"] = id, url(token)
			} else {
				tag, err := tx.Exec(ctx, `update checkins set service_id = $3, name = $4, every_minutes = $5, daily_at = $6, time_zone = $7, grace_minutes = $8, schedule = $9
					where id = $1 and workspace_id = $2`, *in.ID, c.WorkspaceID, in.ServiceID, in.Name, nullInt(in.EveryMinutes), nullText(in.DailyAt), in.TimeZone, in.GraceMinutes, nullText(in.Schedule))
				if err != nil {
					return actions.Result{}, err
				}
				if tag.RowsAffected() == 0 {
					return actions.Result{}, projects.ErrNotFound
				}
				out["id"] = *in.ID
			}
			return actions.Result{Output: out, Activity: activity.Entry{Action: "checkin.save", TargetKind: "checkin",
				TargetID: fmt.Sprint(out["id"]), Summary: "Saved the check-in " + in.Name + "."}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "checkin.renew", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID `json:"id"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			token := newToken()
			var name string
			err := tx.QueryRow(ctx, `update checkins set token = $3 where id = $1 and workspace_id = $2 returning name`, in.ID, c.WorkspaceID, token).Scan(&name)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"id": in.ID, "url": url(token)}, Activity: activity.Entry{Action: "checkin.renew",
				TargetKind: "checkin", TargetID: in.ID.String(), Summary: "Gave the check-in " + name + " a new URL; the old one stopped working."}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "checkin.delete", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID `json:"id"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var name string
			err := tx.QueryRow(ctx, `delete from checkins where id = $1 and workspace_id = $2 returning name`, in.ID, c.WorkspaceID).Scan(&name)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update alerts set state = 'resolved', resolved_at = $3 where workspace_id = $1 and kind = $4 and subject_id = $2 and state = 'open'`,
				c.WorkspaceID, in.ID, now(), alerts.KindCheckinMissed); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"id": in.ID}, Activity: activity.Entry{Action: "checkin.delete",
				TargetKind: "checkin", TargetID: in.ID.String(), Summary: "Removed the check-in " + name + "."}}, nil
		},
	})
}
