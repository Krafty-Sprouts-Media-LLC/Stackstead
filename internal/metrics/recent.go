package metrics

import (
	"context"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"

	"github.com/google/uuid"
)

// The last ten minutes of a part, as its small graphs show them: one point per
// raw sample a helper sends (every 15 seconds), so the line moves as readings come.
const (
	RecentPoints = 40
	RecentStep   = 15 * time.Second
	// recentFresh is how long one reading still counts: readings come a little
	// early or late, so a point may fall between two. Longer without one is a gap.
	recentFresh = 45 * time.Second
)

// Line is one part's CPU and memory over the last ten minutes, oldest first,
// its servers added up. Nil means nothing was measured then.
type Line struct {
	CPU []*float64
	Mem []*float64
}

// Recent returns the line of each of the services that has a reading in the
// last ten minutes, RecentPoints points long and ending now.
func Recent(ctx context.Context, q db.Querier, services []uuid.UUID, now time.Time) (map[uuid.UUID]Line, error) {
	last := now.UTC().Truncate(RecentStep).Add(RecentStep)
	first := last.Add(-(RecentPoints - 1) * RecentStep)
	rows, err := q.Query(ctx, `select service_id, server_id, at, cpu_pct::float8, mem_bytes::float8 from container_samples
		where service_id = any($1) and at > $2 and at <= $3 order by at`, services, first.Add(-recentFresh), last)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type key struct{ service, server uuid.UUID }
	type reading struct {
		at       time.Time
		cpu, mem *float64
	}
	samples := map[key][]reading{}
	for rows.Next() {
		var k key
		var x reading
		if err := rows.Scan(&k.service, &k.server, &x.at, &x.cpu, &x.mem); err != nil {
			return nil, err
		}
		samples[k] = append(samples[k], x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[uuid.UUID]Line{}
	for k, xs := range samples {
		l, ok := out[k.service]
		if !ok {
			l = Line{CPU: make([]*float64, RecentPoints), Mem: make([]*float64, RecentPoints)}
			out[k.service] = l
		}
		next := 0 // the first reading after the point
		for i := range RecentPoints {
			t := first.Add(time.Duration(i) * RecentStep)
			for next < len(xs) && !xs[next].at.After(t) {
				next++
			}
			if next == 0 || t.Sub(xs[next-1].at) >= recentFresh {
				continue
			}
			l.CPU[i] = plus(l.CPU[i], xs[next-1].cpu)
			l.Mem[i] = plus(l.Mem[i], xs[next-1].mem)
		}
	}
	return out, nil
}

// plus adds a reading to a sum; with neither, there is still nothing.
func plus(sum, v *float64) *float64 {
	if v == nil {
		return sum
	}
	n := *v
	if sum != nil {
		n += *sum
	}
	return &n
}
