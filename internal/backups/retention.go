package backups

// What a policy's keeps hold (#1271): the restore points restic forget
// keeps, so a save that lowers a keep can say how many points it removes.

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Keeps are a policy's keep counts.
type Keeps struct{ Hourly, Daily, Weekly, Monthly int }

// keepsOf are p's keep counts.
func keepsOf(p Policy) Keeps {
	return Keeps{p.KeepHourly, p.KeepDaily, p.KeepWeekly, p.KeepMonthly}
}

// Lowers reports whether to keeps fewer points of any kind than k.
func (k Keeps) Lowers(to Keeps) bool {
	return to.Hourly < k.Hourly || to.Daily < k.Daily || to.Weekly < k.Weekly || to.Monthly < k.Monthly
}

// point is one restore point of a group, for keptBy: pinned points (kept
// for good, undo points) are never removed, yet use up their buckets as
// restic counts them.
type point struct {
	at     time.Time
	pinned bool
}

// keptBy says which of points (one group's restore points, newest first)
// the keeps hold, as restic 0.19's forget picks them: each rule keeps the
// newest point of each of its last N hours, days, weeks (ISO) or months,
// and a rule with counts left over keeps the oldest point too.
func keptBy(points []point, k Keeps) []bool {
	type rule struct {
		n    int
		last int
		key  func(time.Time) int
	}
	rules := []*rule{
		{k.Hourly, -1, func(t time.Time) int { return ((t.Year()*100+int(t.Month()))*100+t.Day())*100 + t.Hour() }},
		{k.Daily, -1, func(t time.Time) int { return (t.Year()*100+int(t.Month()))*100 + t.Day() }},
		{k.Weekly, -1, func(t time.Time) int { y, w := t.ISOWeek(); return y*100 + w }},
		{k.Monthly, -1, func(t time.Time) int { return t.Year()*100 + int(t.Month()) }},
	}
	out := make([]bool, len(points))
	for i, p := range points {
		out[i] = p.pinned
		for _, r := range rules {
			if r.n <= 0 {
				continue
			}
			if v := r.key(p.at); v != r.last {
				r.last = v
				r.n--
				out[i] = true
			}
		}
	}
	for _, r := range rules {
		if r.n > 0 && len(points) > 0 {
			out[len(points)-1] = true
		}
	}
	return out
}

// lostBy is how many of points (newest first) from keeps and to does not.
func lostBy(points []point, from, to Keeps) int {
	before, after := keptBy(points, from), keptBy(points, to)
	n := 0
	for i := range points {
		if before[i] && !after[i] {
			n++
		}
	}
	return n
}

// PointsLost is about how many existing restore points the next backups
// would remove if keeps went from from to to: those of service, or (nil)
// of every service following policy, in storages (where forget runs).
// Points kept for good and undo points are never removed. Times are taken
// in UTC, as the helpers run; restic groups by the helper's own clock, so
// it is close, not exact.
func PointsLost(ctx context.Context, q db.Querier, ws, policy uuid.UUID, service *uuid.UUID, storages []uuid.UUID, from, to Keeps) (int, error) {
	rows, err := q.Query(ctx, `select r.storage_id, r.service_id, r.part, coalesce(r.started_at, r.finished_at, r.queued_at),
			r.kept or r.trigger = 'undo'
		from backup_runs r
		where r.workspace_id = $2 and r.status = $3 and r.snapshot_id <> '' and r.storage_id = any($5)
			and (($4::uuid is null and r.service_id in (select service_id from service_backup where policy_id = $1))
				or r.service_id = $4)
		order by r.storage_id, r.service_id, r.part, 4 desc`, policy, ws, RunSucceeded, service, storages)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type group struct {
		storage, service uuid.UUID
		part             string
	}
	var cur group
	var points []point
	lost := 0
	for rows.Next() {
		var g group
		var p point
		if err := rows.Scan(&g.storage, &g.service, &g.part, &p.at, &p.pinned); err != nil {
			return 0, err
		}
		if g != cur {
			lost += lostBy(points, from, to)
			cur, points = g, nil
		}
		p.at = p.at.UTC()
		points = append(points, p)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return lost + lostBy(points, from, to), nil
}
