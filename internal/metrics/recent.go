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
	// recentFresh is how long the newest reading still counts: the next comes a
	// little early or late.
	recentFresh = 45 * time.Second
	// recentJoin is how far apart two readings may be and still be one line: a
	// server with many copies takes over a minute for each (#2464). Longer
	// without one is a gap.
	recentJoin = 3 * time.Minute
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
		where service_id = any($1) and at > $2 and at <= $3 order by at`, services, first.Add(-recentJoin), last)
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
			if next == 0 {
				continue
			}
			x := xs[next-1]
			if next < len(xs) {
				// Between two readings: on the line from one to the other.
				y := xs[next]
				apart := y.at.Sub(x.at)
				if apart > recentJoin {
					if t.Sub(x.at) >= recentFresh {
						continue
					}
					y = x
				}
				part := float64(t.Sub(x.at)) / float64(max(apart, 1))
				l.CPU[i] = plus(l.CPU[i], between(x.cpu, y.cpu, part))
				l.Mem[i] = plus(l.Mem[i], between(x.mem, y.mem, part))
				continue
			}
			// After the newest: it counts until the next is due, by how far
			// apart they have been coming.
			fresh := recentFresh
			if next > 1 {
				fresh = min(max(fresh, x.at.Sub(xs[next-2].at)*3/2), recentJoin)
			}
			if t.Sub(x.at) >= fresh {
				continue
			}
			l.CPU[i] = plus(l.CPU[i], x.cpu)
			l.Mem[i] = plus(l.Mem[i], x.mem)
		}
	}
	return out, nil
}

// between is the value part of the way (0 to 1) from a to b; with only one of
// them measured, that one.
func between(a, b *float64, part float64) *float64 {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	v := *a + (*b-*a)*part
	return &v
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
