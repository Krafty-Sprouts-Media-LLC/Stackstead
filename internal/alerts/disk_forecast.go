package alerts

// When a disk will be full (Phase 8, usual levels, design section 4, rule 4):
// at its pace over the last 7 days, the slope of its daily averages. A day
// that shrank (a cleanup) is left out of the pace rather than cancelling the
// growth around it, so a cleanup does not make a filling disk look "not
// filling" for a week.
//
// A server's first days are not a pace (#1798): its first builds leave images
// kept for rollback and build cache, which read as steady growth for a week.
// So a pace needs 7 full days of history and growth on most of them, and the
// build cache the helper last reported, which Stackstead gives back itself,
// is left out of what the disk holds when working out the room that is left.

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Disk forecast points, in days.
const (
	diskPaceDays    = 7
	diskSoonDays    = 14 // Tell me today
	diskUrgentDays  = 3  // Wake me
	diskClearDays   = 21 // clears beyond this, under diskClearPct
	diskClearPct    = 90
	diskMinDays     = 8 // daily averages needed for a pace: 7 full days and today
	diskMinGrowDays = 4 // of which days that grew: most of the week, not two builds
)

// DiskFullIn is how many days until server's disk is full at its pace over
// the last 7 days. growing is false when it is not filling, or there is not
// yet enough history to say (then days is 0).
func DiskFullIn(ctx context.Context, q db.Querier, server uuid.UUID, now time.Time) (days float64, growing bool, err error) {
	var total, cache int64
	var used *float64
	if err := q.QueryRow(ctx, `select v.disk_total_bytes, v.build_cache_bytes, (select m.disk_used_bytes::float8 from server_metrics m
			where m.server_id = v.id and m.disk_used_bytes is not null order by m.at desc limit 1)
		from servers v where v.id = $1`, server).Scan(&total, &cache, &used); err != nil {
		return 0, false, err
	}
	if used != nil && cache > 0 {
		u := math.Max(*used-float64(cache), 0)
		used = &u
	}
	return fullIn(ctx, q, "server", server.String(), total, used, now)
}

// ControlDiskFullIn is DiskFullIn for the control server's own disk (#827),
// from its own rows: total is its size and used what it holds now.
func ControlDiskFullIn(ctx context.Context, q db.Querier, total, used uint64, now time.Time) (days float64, growing bool, err error) {
	u := float64(used)
	return fullIn(ctx, q, "control", "control", int64(total), &u, now)
}

// fullIn is how many days until a disk of total bytes, used bytes full now (nil: its
// last daily average), is full at the pace of one subject's daily disk averages.
func fullIn(ctx context.Context, q db.Querier, kind, subject string, total int64, used *float64, now time.Time) (days float64, growing bool, err error) {
	rows, err := q.Query(ctx, `select avg(avg) from metric_rollups
		where step = 3600 and kind = $1 and subject = $2 and name = 'disk' and at >= $3 and at < $4 and avg is not null
		group by date_trunc('day', at) order by date_trunc('day', at)`,
		kind, subject, now.UTC().Truncate(24*time.Hour).Add(-diskPaceDays*24*time.Hour), now)
	if err != nil {
		return 0, false, err
	}
	defer rows.Close()
	var daily []float64
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err != nil {
			return 0, false, err
		}
		daily = append(daily, v)
	}
	if err := rows.Err(); err != nil {
		return 0, false, err
	}
	if used == nil && len(daily) > 0 {
		used = &daily[len(daily)-1]
	}
	if total <= 0 || used == nil || len(daily) < diskMinDays {
		return 0, false, nil
	}
	var grew float64
	var n, up int
	for i := 1; i < len(daily); i++ {
		if d := daily[i] - daily[i-1]; d >= 0 {
			grew += d
			n++
			if d > 0 {
				up++
			}
		}
	}
	if up < diskMinGrowDays || grew <= 0 {
		return 0, false, nil
	}
	perDay := grew / float64(n)
	left := float64(total) - *used
	if left < 0 {
		left = 0
	}
	return left / perDay, true, nil
}

// daysWords says a forecast: "about 9 days", "about 1 day", "less than a day".
func daysWords(days float64) string {
	switch d := math.Round(days); {
	case days < 1:
		return "less than a day"
	case d == 1:
		return "about 1 day"
	default:
		return fmt.Sprintf("about %.0f days", d)
	}
}

// diskCacheLine says how much of a disk is build cache, the way out the strip
// offers (#1798): it is rebuilt by the next build, so clearing it loses nothing.
// Under 100 MB it is not worth a line.
func diskCacheLine(bytes int64) string {
	if bytes < 100<<20 {
		return ""
	}
	return " " + sizeWords(bytes) + " of it is build cache, safe to clear."
}

// diskForecastRule raises Disk filling when the disk will be full within 14
// days at its pace (Tell me today), within 3 days (Wake me), and clears when
// the forecast is beyond 21 days, or it is not filling, and it is under 90%.
// Past 95% whatever the pace is Disk nearly full, its own rule.
func (r *Rules) diskForecastRule(ctx context.Context, ws, server uuid.UUID, name string, pct float64, now time.Time) error {
	days, growing, err := DiskFullIn(ctx, r.pool(), server, now)
	if err != nil {
		return err
	}
	var cache int64
	if err := r.pool().QueryRow(ctx, `select build_cache_bytes from servers where id = $1`, server).Scan(&cache); err != nil {
		return err
	}
	switch {
	case growing && days <= diskSoonDays:
		sev := Action
		if days <= diskUrgentDays {
			sev = Outage
			if err := r.escalate(ctx, ws, KindDiskFilling, server); err != nil {
				return err
			}
		}
		return r.E.Raise(ctx, Alert{WorkspaceID: &ws, Kind: KindDiskFilling, SubjectKind: "server", SubjectID: server, Name: name, Severity: sev,
			Title:   "Disk filling: " + name,
			What:    fmt.Sprintf("%s's disk will be full in %s at its pace (%.0f%% now).", name, daysWords(days), pct) + diskCacheLine(cache),
			Matters: "When it is full, apps on it cannot write and may stop.",
			Todo:    "Remove old images and build cache from the server's page, or give it a bigger disk.",
			Link:    "/w/" + ws.String() + "/servers/" + server.String(),
		})
	case (!growing || days > diskClearDays) && pct < diskClearPct:
		return r.E.Clear(ctx, &ws, KindDiskFilling, server)
	}
	return nil
}
