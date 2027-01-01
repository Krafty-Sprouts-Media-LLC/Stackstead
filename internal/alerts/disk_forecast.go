package alerts

// When a disk will be full (Phase 8, usual levels, design section 4, rule 4):
// at its pace over the last 7 days, from its daily averages of what is kept
// (the disk used less the build cache). A day that shrank counts too: a disk that
// goes up with deploys and down with the clean-up is not filling (#2077). Only the
// one biggest cleanup is left out, so it does not hide the growth around it.
//
// A one-off step is not a pace (#1798): an app's first build, or a new app on an
// older server, leaves images kept for rollback that would read as steady
// growth. So the pace is the mean of the daily steps without the two biggest
// (one when there are few), build cache, which Stackstead gives back itself,
// is taken out of each day and of what the disk holds now, each day is its last
// hour's level (so a build at midday is one step), a disk whose last 3 days all
// grew alike is paced by them, and a server with
// under 4 full days of history is not forecast at all. Only finished days
// count, because hour roll-ups exist only for finished hours: from midnight
// to 1am today has no row.

import (
	"context"
	"fmt"
	"math"
	"slices"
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
	diskMinHistory  = 4   // full days of history before there is a pace
	diskMinPoints   = 3   // finished days with a figure, of those
	diskTrimTop     = 2   // the biggest daily steps left out of the pace
	diskTrimFromN   = 5   // ... when there are at least this many steps (else one)
	diskTrimMinStep = 3   // ... and none under this many steps
	diskSteadyDays  = 365 // a pace that takes longer than this is no pace
)

// DiskState is what a forecast can say.
type DiskState int

// The three outcomes: there is not enough history to say, the disk is not filling, it is filling.
// Not enough history neither raises nor clears an alert.
const (
	DiskUnknown DiskState = iota
	DiskSteady
	DiskFilling
)

// DiskForecast is a server's disk forecast: its state, the days left when it is filling,
// and the build cache the helper last reported.
type DiskForecast struct {
	State DiskState
	Days  float64
	Cache int64
	// PerDay is the pace, in bytes a day.
	PerDay float64
}

// DiskFullIn is how many days until server's disk is full at its pace over
// the last 7 days. growing is false when it is not filling, or there is not
// yet enough history to say (then days is 0).
func DiskFullIn(ctx context.Context, q db.Querier, server uuid.UUID, now time.Time) (days float64, growing bool, err error) {
	f, err := ForecastDisk(ctx, q, server, now)
	if err != nil || f.State != DiskFilling {
		return 0, false, err
	}
	return f.Days, true, nil
}

// ForecastDisk is DiskFullIn with its three outcomes and the build cache it left out.
func ForecastDisk(ctx context.Context, q db.Querier, server uuid.UUID, now time.Time) (DiskForecast, error) {
	var total, cache int64
	var used *float64
	if err := q.QueryRow(ctx, `select v.disk_total_bytes, v.build_cache_bytes, (select m.disk_used_bytes::float8 from server_metrics m
			where m.server_id = v.id and m.disk_used_bytes is not null order by m.at desc limit 1)
		from servers v where v.id = $1`, server).Scan(&total, &cache, &used); err != nil {
		return DiskForecast{}, err
	}
	if used != nil {
		u := math.Max(*used-float64(cache), 0)
		used = &u
	}
	f, err := fullIn(ctx, q, "server", server.String(), total, used, now)
	f.Cache = cache
	return f, err
}

// ControlDiskFullIn is DiskFullIn for the control server's own disk (#827),
// from its own rows: total is its size and used what it holds now.
func ControlDiskFullIn(ctx context.Context, q db.Querier, total, used uint64, now time.Time) (days float64, growing bool, err error) {
	u := float64(used)
	f, err := fullIn(ctx, q, "control", "control", int64(total), &u, now)
	if err != nil || f.State != DiskFilling {
		return 0, false, err
	}
	return f.Days, true, nil
}

// fullIn is the forecast for a disk of total bytes, used bytes full now (nil: its
// last daily average), at the pace of one subject's daily disk averages less its daily
// build cache (the control server has none).
func fullIn(ctx context.Context, q db.Querier, kind, subject string, total int64, used *float64, now time.Time) (DiskForecast, error) {
	today := now.UTC().Truncate(24 * time.Hour)
	// Each day's level is its last finished hour's, not the day's average: an average splits a
	// build at midday over two days, so leaving out the biggest steps would remove half of one.
	rows, err := q.Query(ctx, `select distinct on (date_trunc('day', at)) date_trunc('day', at), at, avg
		from metric_rollups
		where step = 3600 and kind = $1 and subject = $2 and name = 'disk' and at >= $3 and at < $4 and avg is not null
		order by date_trunc('day', at), at desc`,
		kind, subject, today.Add(-diskPaceDays*24*time.Hour), today)
	if err != nil {
		return DiskForecast{}, err
	}
	defer rows.Close()
	var days, ats []time.Time
	var disk []float64
	for rows.Next() {
		var d, at time.Time
		var v float64
		if err := rows.Scan(&d, &at, &v); err != nil {
			return DiskForecast{}, err
		}
		days, ats, disk = append(days, d), append(ats, at), append(disk, v)
	}
	if err := rows.Err(); err != nil {
		return DiskForecast{}, err
	}
	rows.Close()
	// The build cache at or before each day's disk row: its latest figure by then. Before its
	// history began the first figure stands in, so its first day is no step either way.
	crows, err := q.Query(ctx, `select at, avg from metric_rollups
		where step = 3600 and kind = $1 and subject = $2 and name = 'cache' and at < $3 and avg is not null order by at`,
		kind, subject, today)
	if err != nil {
		return DiskForecast{}, err
	}
	defer crows.Close()
	var cat []time.Time
	var cval []float64
	for crows.Next() {
		var at time.Time
		var v float64
		if err := crows.Scan(&at, &v); err != nil {
			return DiskForecast{}, err
		}
		cat, cval = append(cat, at), append(cval, v)
	}
	if err := crows.Err(); err != nil {
		return DiskForecast{}, err
	}
	kept := make([]float64, len(disk))
	for i := range disk {
		c := 0.0
		if len(cval) > 0 {
			c = cval[0]
			for k := range cat {
				if cat[k].After(ats[i]) {
					break
				}
				c = cval[k]
			}
		}
		kept[i] = math.Max(disk[i]-c, 0)
	}
	// By age, not by rows: the oldest finished day must be 4 days back or more.
	if total <= 0 || len(days) < diskMinPoints || days[0].After(today.Add(-diskMinHistory*24*time.Hour)) {
		return DiskForecast{}, nil
	}
	if used == nil {
		u := kept[len(kept)-1]
		used = &u
	}
	// A step is per day: across a day with no rows it is spread over the days it spans.
	var all []float64
	n := 0
	for i := 1; i < len(kept); i++ {
		n++
		gap := days[i].Sub(days[i-1]).Hours() / 24
		all = append(all, (kept[i]-kept[i-1])/gap)
	}
	steps := slices.Clone(all)
	slices.Sort(steps)
	drop := 1
	if n >= diskTrimFromN {
		drop = diskTrimTop
	}
	if n < diskTrimMinStep {
		drop = 0
	}
	var perDay float64
	if n >= diskTrimFromN && steps[0] < 0 {
		steps = steps[1:]
	}
	if drop < len(steps) {
		var grew float64
		for _, d := range steps[:len(steps)-drop] {
			grew += d
		}
		perDay = grew / float64(len(steps)-drop)
	}
	// A disk that starts to fill fast has its newest steps as the biggest, which the trim
	// leaves out: when the last 3 days all grew, and alike, that is the pace. Two builds on
	// back-to-back days are not that.
	if len(all) >= 3 {
		last := all[len(all)-3:]
		lo, hi := math.Min(last[0], math.Min(last[1], last[2])), math.Max(last[0], math.Max(last[1], last[2]))
		if lo > 0 && lo >= hi/2 {
			perDay = math.Max(perDay, (last[0]+last[1]+last[2])/3)
		}
	}
	if perDay <= 0 {
		return DiskForecast{State: DiskSteady}, nil
	}
	left := math.Max(float64(total)-*used, 0)
	if left/perDay > diskSteadyDays {
		return DiskForecast{State: DiskSteady}, nil
	}
	return DiskForecast{State: DiskFilling, Days: left / perDay, PerDay: perDay}, nil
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
	f, err := ForecastDisk(ctx, r.pool(), server, now)
	if err != nil {
		return err
	}
	days, growing, cache := f.Days, f.State == DiskFilling, f.Cache
	switch {
	case f.State == DiskUnknown:
		// Not enough history to say: neither raise nor clear, or it would flap at midnight.
		return nil
	case growing && days <= diskSoonDays:
		sev := Action
		if days <= diskUrgentDays {
			sev = Outage
			if err := r.escalate(ctx, ws, KindDiskFilling, server); err != nil {
				return err
			}
		}
		most, err := grewMost(ctx, r.pool(), server, now)
		if err != nil {
			return err
		}
		what := fmt.Sprintf("%s's disk will be full in %s at its pace%s (%.0f%% now).", name, daysWords(days), paceWords(f.PerDay), pct) + most + diskCacheLine(cache)
		a := Alert{WorkspaceID: &ws, Kind: KindDiskFilling, SubjectKind: "server", SubjectID: server, Name: name, Severity: sev, FullInDays: days,
			Title:   "Disk filling: " + name,
			What:    what,
			Matters: "When it is full, apps on it cannot write and may stop.",
			Todo:    "Clear the build cache in the server's Settings, Builds, or give it a bigger disk.",
			Link:    "/w/" + ws.String() + "/servers/" + server.String(),
		}
		if diskCacheLine(cache) != "" {
			// The way out is a field, so the dashboard offers it without matching words.
			a.Cause = &Cause{Strength: Known, Text: what, Short: "Build cache",
				Action: &CauseAction{Label: "Clear the build cache", Link: a.Link + buildsSettings}}
		}
		return r.E.Raise(ctx, a)
	case (!growing || days > diskClearDays) && pct < diskClearPct:
		return r.E.Clear(ctx, &ws, KindDiskFilling, server)
	}
	return nil
}
