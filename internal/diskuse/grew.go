package diskuse

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Grew is how much more something takes than a day, a week and a month
// before; nil where the disk was not measured then, so it is not known.
type Grew struct {
	Day   *int64 `json:"day,omitempty"`
	Week  *int64 `json:"week,omitempty"`
	Month *int64 `json:"month,omitempty"`
}

// Add sums two: known only where both are.
func (g Grew) Add(o Grew) Grew {
	sum := func(a, b *int64) *int64 {
		if a == nil || b == nil {
			return nil
		}
		n := *a + *b
		return &n
	}
	return Grew{sum(g.Day, o.Day), sum(g.Week, o.Week), sum(g.Month, o.Month)}
}

// Before is what each thing on a server took a day, a week and a month before
// now; a span with no measure near it is nil.
type Before struct{ day, week, month map[string]int64 }

// Of is how much thing grew to bytes. What was not there then grew by all
// of it.
func (b Before) Of(thing string, bytes int64) Grew {
	since := func(m map[string]int64) *int64 {
		if m == nil {
			return nil
		}
		n := bytes - m[thing]
		return &n
	}
	return Grew{since(b.day), since(b.week), since(b.month)}
}

// ReadBefore reads the days a growth is told from: for each span the newest
// day measured at least that long ago, and not much longer.
func ReadBefore(ctx context.Context, q db.Querier, server uuid.UUID, now time.Time) (Before, error) {
	var b Before
	for _, s := range []struct {
		to          *map[string]int64
		days, slack int
	}{{&b.day, 1, 1}, {&b.week, 7, 3}, {&b.month, 30, 7}} {
		rows, err := q.Query(ctx, `select thing, bytes from disk_days where server_id = $1 and day = (select max(day) from disk_days
			where server_id = $1 and day <= $2::date - $3::int and day >= $2::date - $3::int - $4::int)`, server, now.UTC().Format(time.DateOnly), s.days, s.slack)
		if err != nil {
			return b, err
		}
		for rows.Next() {
			var thing string
			var n int64
			if err := rows.Scan(&thing, &n); err != nil {
				rows.Close()
				return b, err
			}
			if *s.to == nil {
				*s.to = map[string]int64{}
			}
			(*s.to)[thing] = n
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return b, err
		}
	}
	return b, nil
}
