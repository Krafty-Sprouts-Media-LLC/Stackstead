// Quiet hours: one window per workspace, in its time zone, off until turned
// on (23:00 to 07:00 suggested). During it Tell me today waits for the
// window's end; Wake me never waits. The installation has none (spec
// section 10).
package notify

import (
	"context"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // a server without zone files still knows every zone

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Quiet is a workspace's quiet hours.
type Quiet struct {
	On    bool   `json:"on"`
	From  string `json:"from"`  // "23:00"
	Until string `json:"until"` // "07:00"
	Zone  string `json:"zone"`  // IANA, "Europe/London"
}

// QuietOf is a workspace's quiet hours; the installation (ws nil) has none.
func QuietOf(ctx context.Context, q db.Querier, ws *uuid.UUID) (Quiet, error) {
	if ws == nil {
		return Quiet{Zone: "UTC", From: "23:00", Until: "07:00"}, nil
	}
	var z Quiet
	err := q.QueryRow(ctx, `select quiet_on, quiet_from, quiet_until, time_zone from workspaces where id = $1`, *ws).Scan(&z.On, &z.From, &z.Until, &z.Zone)
	return z, err
}

// Location is the zone, or UTC when it is not known.
func (z Quiet) Location() *time.Location {
	if loc, err := time.LoadLocation(z.Zone); err == nil {
		return loc
	}
	return time.UTC
}

// clock is "HH:MM" as hours and minutes; ok is false for anything else.
func clock(s string) (h, m int, ok bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, 0, false
	}
	if _, err := fmt.Sscanf(s, "%02d:%02d", &h, &m); err != nil || h > 23 || m > 59 || h < 0 || m < 0 {
		return 0, 0, false
	}
	return h, m, true
}

// at is the day of local time t at "HH:MM", in t's zone. On the night
// clocks change, a time that does not exist is moved on by Go's rules.
func at(t time.Time, h, m int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), h, m, 0, 0, t.Location())
}

// HeldUntil is the end of the window when t is inside it; false when quiet
// hours are off or t is outside them.
func (z Quiet) HeldUntil(t time.Time) (time.Time, bool) {
	fh, fm, ok1 := clock(z.From)
	uh, um, ok2 := clock(z.Until)
	if !z.On || !ok1 || !ok2 || z.From == z.Until {
		return time.Time{}, false
	}
	local := t.In(z.Location())
	from, until := at(local, fh, fm), at(local, uh, um)
	if z.From < z.Until { // within one day, 13:00 to 15:00
		if !local.Before(from) && local.Before(until) {
			return until, true
		}
		return time.Time{}, false
	}
	// Across midnight, 23:00 to 07:00.
	switch {
	case local.Before(until):
		return until, true
	case !local.Before(from):
		next := local.AddDate(0, 0, 1)
		return at(next, uh, um), true
	}
	return time.Time{}, false
}

// Next says whether it is quiet at t, and when that changes: the end of the
// window when it is quiet, else its next start. Zero when quiet hours are
// off.
func (z Quiet) Next(t time.Time) (quiet bool, change time.Time) {
	if end, ok := z.HeldUntil(t); ok {
		return true, end
	}
	fh, fm, ok := clock(z.From)
	if !z.On || !ok || z.From == z.Until {
		return false, time.Time{}
	}
	local := t.In(z.Location())
	start := at(local, fh, fm)
	if !start.After(local) {
		start = at(local.AddDate(0, 0, 1), fh, fm)
	}
	return false, start
}

// registerQuiet adds notify.quiet.set: owners and admins set a workspace's
// quiet hours and its time zone.
func registerQuiet(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "notify.quiet.set", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in Quiet
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			in.Zone = strings.TrimSpace(in.Zone)
			if _, err := time.LoadLocation(in.Zone); err != nil || in.Zone == "" || in.Zone == "Local" {
				return actions.Result{}, actions.Invalid("Choose a time zone, for example Europe/London.")
			}
			_, _, ok1 := clock(in.From)
			_, _, ok2 := clock(in.Until)
			if !ok1 || !ok2 {
				return actions.Result{}, actions.Invalid("Give quiet hours as two times, for example 23:00 and 07:00.")
			}
			if in.From == in.Until {
				return actions.Result{}, actions.Invalid("Quiet hours need to start and end at different times.")
			}
			if _, err := tx.Exec(ctx, `update workspaces set quiet_on = $2, quiet_from = $3, quiet_until = $4, time_zone = $5 where id = $1`,
				c.WorkspaceID, in.On, in.From, in.Until, in.Zone); err != nil {
				return actions.Result{}, err
			}
			said := "Quiet hours are off. Everything is sent when it happens."
			if in.On {
				said = "Quiet hours are " + in.From + " to " + in.Until + " (" + in.Zone + "): Tell me today waits for the morning; Wake me is never held."
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{Summary: said, TargetKind: "workspace", TargetID: c.WorkspaceID.String()}}, nil
		},
	})
}

// morningLine is one held message, as the morning message says it.
type morningLine struct {
	role             string
	m                Message
	title            string
	opened, resolved *time.Time
}

// morningMessage folds what waited through quiet hours into one message:
// what is still going on, each with its link, and what ended in the night,
// with when it started and ended, in the workspace's time.
func morningMessage(ls []morningLine, loc *time.Location) Message {
	var going, ended []string
	for _, l := range ls {
		switch {
		case l.role == "resolved":
			line := l.title
			if line == "" {
				line = l.m.Subject
			}
			if l.opened != nil && l.resolved != nil {
				line += " since " + l.opened.In(loc).Format("15:04") + ", back at " + l.resolved.In(loc).Format("15:04")
			}
			ended = append(ended, line+".")
		default:
			line := l.m.Subject
			if l.m.Link != "" {
				line += ": " + l.m.Link
			}
			going = append(going, line)
		}
	}
	problems := func(n int) string {
		if n == 1 {
			return "1 problem"
		}
		return fmt.Sprintf("%d problems", n)
	}
	m := Message{Matters: "These waited for the end of quiet hours. Anything that would wake you was sent at once.",
		Todo: "Open each link to see what to do. The dashboard and Activity keep what started and ended in the night."}
	var b strings.Builder
	switch {
	case len(going) > 0:
		m.Subject = "Overnight: " + problems(len(going)) + " still going on"
	default:
		m.Subject = "Overnight: " + problems(len(ended)) + " ended"
	}
	if len(going) > 0 {
		b.WriteString("Still going on:\n- " + strings.Join(going, "\n- "))
	}
	if len(ended) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("Ended:\n- " + strings.Join(ended, "\n- "))
	}
	m.What = b.String()
	return m
}
