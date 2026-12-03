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

// keptBy says which of times (one group's restore points, newest first)
// the keeps hold, as restic forget picks them: each rule keeps the newest
// point of each of its last N hours, days, weeks (ISO) or months.
func keptBy(times []time.Time, k Keeps) []bool {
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
	out := make([]bool, len(times))
	for i, t := range times {
		for _, r := range rules {
			if r.n <= 0 {
				continue
			}
			if v := r.key(t); v != r.last {
				r.last = v
				r.n--
				out[i] = true
			}
		}
	}
	return out
}

// lostBy is how many of times (newest first) from keeps and to does not.
func lostBy(times []time.Time, from, to Keeps) int {
	before, after := keptBy(times, from), keptBy(times, to)
	n := 0
	for i := range times {
		if before[i] && !after[i] {
			n++
		}
	}
	return n
}

// PointsLost is about how many existing restore points of the policy's
// services the next backups would remove if its keeps went from from to
// to. Points kept for good and undo points are never removed. Times are
// taken in UTC; restic groups by the helper's own clock, so it is close,
// not exact.
func PointsLost(ctx context.Context, q db.Querier, ws, policy uuid.UUID, from, to Keeps) (int, error) {
	rows, err := q.Query(ctx, `select r.storage_id, r.service_id, r.part, coalesce(r.started_at, r.finished_at, r.queued_at)
		from backup_runs r join service_backup b on b.service_id = r.service_id
		where b.policy_id = $1 and r.workspace_id = $2 and r.status = $3 and r.snapshot_id <> '' and not r.kept
			and r.trigger <> 'undo'
		order by r.storage_id, r.service_id, r.part, 4 desc`, policy, ws, RunSucceeded)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type group struct {
		storage, service uuid.UUID
		part             string
	}
	var cur group
	var times []time.Time
	lost := 0
	for rows.Next() {
		var g group
		var at time.Time
		if err := rows.Scan(&g.storage, &g.service, &g.part, &at); err != nil {
			return 0, err
		}
		if g != cur {
			lost += lostBy(times, from, to)
			cur, times = g, nil
		}
		times = append(times, at.UTC())
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return lost + lostBy(times, from, to), nil
}
