package alerts

// Memory keeps growing (#308, design 0017): a copy of a part whose memory
// rises steadily, without levelling off and without repeating an earlier
// day's curve, and would reach its ceiling within 48 hours. Every copy is
// checked on its own every 10 minutes; the part's alert names the copy.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// KindMemoryGrowing is a copy whose memory keeps growing toward its ceiling.
const KindMemoryGrowing = "memory-growing"

// copyKey is one copy's line.
type copyKey struct {
	svc       uuid.UUID
	container string
	started   time.Time
}

// growthCopy is one live copy as a check reads it.
type growthCopy struct {
	key     copyKey
	server  uuid.UUID
	points  []memPoint
	from    time.Time // its line's start
	sh      shape
	checked bool    // its line is long enough to check
	hours   float64 // rule 5: hours until it runs out, when it passed
}

// growthLine is the copy an open alert names, and its server.
type growthLine struct {
	key    copyKey
	server uuid.UUID
}

// growthState is what the rule keeps between checks, in memory: after the
// control server restarts, an open alert is held a day more, never lost.
type growthState struct {
	at     time.Time                // the last check
	passed map[copyKey][]time.Time  // checks that passed rules 1 to 6, last 25 hours
	raised map[uuid.UUID]growthLine // the copy each open alert names
	last   map[uuid.UUID]time.Time  // the last pass of any copy of a part
}

// growthRule checks every copy of the watched parts, at most every 10 minutes.
func (r *Rules) growthRule(ctx context.Context, svcs []watched, now time.Time) error {
	r.mu.Lock()
	if now.Sub(r.growth.at) < growthEvery {
		r.mu.Unlock()
		return nil
	}
	r.growth.at = now
	if r.growth.passed == nil {
		r.growth.passed, r.growth.raised, r.growth.last = map[copyKey][]time.Time{}, map[uuid.UUID]growthLine{}, map[uuid.UUID]time.Time{}
	}
	r.mu.Unlock()
	byID := map[uuid.UUID]watched{}
	for _, s := range svcs {
		if !s.paused {
			byID[s.id] = s
		}
	}
	copies, err := r.liveCopies(ctx, byID, now)
	if err != nil {
		return err
	}
	// Rule 5 for copies with no limit: they share their server's free memory.
	type serverRun struct {
		free  float64
		known bool
		pace  float64
	}
	servers := map[uuid.UUID]*serverRun{}
	limits := map[uuid.UUID]int64{}
	for _, c := range copies {
		if _, ok := limits[c.key.svc]; !ok {
			limits[c.key.svc] = copyLimit(ctx, r.pool(), c.key.svc)
		}
		sr := servers[c.server]
		if sr == nil {
			sr = &serverRun{}
			var total, used *int64
			_ = r.pool().QueryRow(ctx, `select v.mem_total_bytes, (select m.mem_used_bytes from server_metrics m where m.server_id = v.id
				and m.at >= $2 and m.mem_used_bytes is not null order by m.at desc limit 1) from servers v where v.id = $1`,
				c.server, now.Add(-recentSample)).Scan(&total, &used)
			if total != nil && used != nil && *total > 0 {
				sr.free, sr.known = math.Max(float64(*total-*used), 0), true
			}
			servers[c.server] = sr
		}
		// Only one that rises steadily (rules 1 to 3): a cache that fills and
		// levels off never runs the server out (#1387).
		if c.checked && c.sh.ok && limits[c.key.svc] == 0 && c.sh.pace > 0 {
			sr.pace += c.sh.pace
		}
	}
	var errs []error
	firing := map[uuid.UUID]*growthCopy{}
	for _, c := range copies {
		if !c.checked || !c.sh.ok {
			continue
		}
		limit := limits[c.key.svc]
		var room, hours float64
		if limit > 0 {
			room = float64(limit) - c.sh.start
			hours = (float64(limit) - c.sh.end) / c.sh.pace
		} else {
			sr := servers[c.server]
			if !sr.known || sr.pace <= 0 {
				continue
			}
			room = sr.free + c.sh.rise()
			hours = sr.free / sr.pace
		}
		// 4 and 5.
		if !bigEnough(c.sh, room) || c.sh.pace <= 0 || hours > growthHorizon.Hours() {
			continue
		}
		// 6.
		if repeats(c.sh, r.earlierDays(ctx, c, now)) {
			continue
		}
		r.mu.Lock()
		ps := append(r.growth.passed[c.key], now)
		var keep []time.Time
		twice := false
		for _, p := range ps {
			if now.Sub(p) <= 25*time.Hour {
				keep = append(keep, p)
			}
			// 7. It passed on a check about an hour before too.
			if d := now.Sub(p); d >= 55*time.Minute && d <= 75*time.Minute {
				twice = true
			}
		}
		r.growth.passed[c.key] = keep
		r.growth.last[c.key.svc] = now
		r.mu.Unlock()
		if twice && firing[c.key.svc] == nil {
			cc := c
			cc.hours = hours
			firing[c.key.svc] = &cc
		}
	}
	for id, s := range byID {
		if c := firing[id]; c != nil {
			errs = append(errs, r.raiseGrowth(ctx, s, c, limits[id], now))
			continue
		}
		free := math.Inf(1)
		for _, c := range copies {
			if sr := servers[c.server]; c.key.svc == id && sr != nil && sr.known {
				free = sr.free
			}
		}
		errs = append(errs, r.endGrowth(ctx, s, copies, limits[id], free, now))
	}
	return errors.Join(errs...)
}

// liveCopies are the copies with a sample in the last 5 minutes, each with
// its minute figures since its line began (48 hours at most).
func (r *Rules) liveCopies(ctx context.Context, byID map[uuid.UUID]watched, now time.Time) ([]growthCopy, error) {
	// Only a copy on a server of its part's own workspace (#1775).
	rows, err := r.pool().Query(ctx, `select m.service_id, m.server_id, m.container, m.started_at from copy_memory m
		join services s on s.id = m.service_id join servers v on v.id = m.server_id and v.workspace_id = s.workspace_id
		where m.step = 60 and m.at > $1 and m.at <= $2 group by 1, 2, 3, 4`, now.Add(-growthGap), now)
	if err != nil {
		return nil, err
	}
	var out []growthCopy
	for rows.Next() {
		var c growthCopy
		if err := rows.Scan(&c.key.svc, &c.server, &c.key.container, &c.key.started); err != nil {
			rows.Close()
			return nil, err
		}
		if _, ok := byID[c.key.svc]; ok {
			out = append(out, c) // each copy on its own server
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		c := &out[i]
		from := now.Add(-48 * time.Hour)
		if c.key.started.After(from) {
			from = c.key.started
		}
		c.points, err = r.copyPoints(ctx, c.key, from, now)
		if err != nil {
			return nil, err
		}
		c.from = lineStart(c.key.started, from, c.points)
		if now.Sub(c.from) >= growthWarm+growthWindow {
			c.checked = true
			c.sh = shapeOf(c.points, now.Add(-growthWindow))
		}
	}
	return out, nil
}

// copyPoints are a copy's minute figures in (from, to], oldest first.
func (r *Rules) copyPoints(ctx context.Context, k copyKey, from, to time.Time) ([]memPoint, error) {
	rows, err := r.pool().Query(ctx, `select at, avg_bytes from copy_memory where service_id = $1 and container = $2 and started_at = $3
		and step = 60 and at > $4 and at <= $5 order by at`, k.svc, k.container, k.started, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []memPoint
	for rows.Next() {
		var p memPoint
		var v int64
		if err := rows.Scan(&p.at, &v); err != nil {
			return nil, err
		}
		p.v = float64(v)
		out = append(out, p)
	}
	return out, rows.Err()
}

// earlierDays are the same 6 hours on each of the last 7 days (yesterday
// first; the 7th is the same weekday a week before) and on the same day a
// month before, counted from the month's end.
func (r *Rules) earlierDays(ctx context.Context, c growthCopy, now time.Time) []dayWindow {
	from := now.Add(-growthWindow)
	var out []dayWindow
	for d := 1; d <= 7; d++ {
		back := time.Duration(d) * 24 * time.Hour
		out = append(out, r.dayWindow(ctx, c, from.Add(-back), now.Add(-back), now))
	}
	return append(out, r.dayWindow(ctx, c, monthBefore(from), monthBefore(now), now))
}

// monthBefore is the same time on the same day counted from the month's end,
// a month before: the last day of a month goes to the last day of the one
// before.
func monthBefore(t time.Time) time.Time {
	y, m, d := t.Date()
	fromEnd := daysIn(y, m) - d
	py, pm := y, m-1
	if pm < 1 {
		py, pm = y-1, 12
	}
	pd := max(daysIn(py, pm)-fromEnd, 1)
	h, mi, s := t.Clock()
	return time.Date(py, pm, pd, h, mi, s, t.Nanosecond(), t.Location())
}

func daysIn(y int, m time.Month) int { return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day() }

// dayWindow reads where a past window started and how much it rose: from
// the copy's own minute rows (the last 48 hours) or hour rows when it ran
// then, past its first hour, else from the average per copy of the part's
// other copies on the server.
func (r *Rules) dayWindow(ctx context.Context, c growthCopy, from, to, now time.Time) dayWindow {
	if !c.key.started.Add(growthWarm).After(from) {
		if now.Sub(from) < 48*time.Hour {
			if ps, err := r.copyPoints(ctx, c.key, from, to); err == nil {
				var a, b []float64
				for _, p := range ps {
					switch d := p.at.Sub(from); {
					case d < time.Hour:
						a = append(a, p.v)
					case d >= growthWindow-time.Hour:
						b = append(b, p.v)
					}
				}
				if len(a) > 0 && len(b) > 0 {
					return dayWindow{start: median(a), rise: median(b) - median(a), ok: true}
				}
			}
		}
		if w := r.hourWindow(ctx, `container = $4 and started_at = $5`, c, from, to); w.ok {
			return w
		}
	}
	return r.hourWindow(ctx, `not (container = $4 and started_at = $5)`, c, from, to)
}

// hourWindow reads a past window from hour rows: per hour, the average of
// the copies cond picks; the first and last hour of the window.
func (r *Rules) hourWindow(ctx context.Context, cond string, c growthCopy, from, to time.Time) dayWindow {
	rows, err := r.pool().Query(ctx, `select at, avg(avg_bytes)::float8 from copy_memory
		where service_id = $1 and server_id = $2 and step = 3600 and at >= $3 and at < $6 and (`+cond+`)
		group by at order by at`, c.key.svc, c.server, from.Truncate(time.Hour), c.key.container, c.key.started, to)
	if err != nil {
		return dayWindow{}
	}
	defer rows.Close()
	var first time.Time
	var vs []float64
	for rows.Next() {
		var at time.Time
		var v float64
		if rows.Scan(&at, &v) == nil {
			if len(vs) == 0 {
				first = at
			}
			vs = append(vs, v)
		}
	}
	// Only a window the hours cover from its start: a copy that ran part
	// of it says nothing about the rest.
	if rows.Err() != nil || len(vs) < 6 || first.After(from) {
		return dayWindow{}
	}
	return dayWindow{start: vs[0], rise: vs[len(vs)-1] - vs[0], ok: true}
}

// raiseGrowth opens or keeps the part's alert, naming the copy, unless the
// part deploys or its Crashing or Out of memory alert already says it.
func (r *Rules) raiseGrowth(ctx context.Context, s watched, c *growthCopy, limit int64, now time.Time) error {
	if r.deploying(ctx, s.id) {
		return nil
	}
	for _, k := range []string{KindCrashing, KindOOMKill} {
		if _, open := OpenID(ctx, r.pool(), &s.ws, k, s.id); open {
			return nil
		}
	}
	r.mu.Lock()
	r.growth.raised[s.id] = growthLine{key: c.key, server: c.server}
	r.mu.Unlock()
	name := "A copy"
	if _, n, ok := proto.ParseContainerName(c.key.container); ok {
		name = fmt.Sprintf("Copy %d", n)
	}
	server := r.serverName(ctx, c.server)
	tz := WorkspaceZone(ctx, r.pool(), s.ws)
	what := fmt.Sprintf("%s of %s, on %s, grew from %s to %s over the last 6 hours, a little every hour, since it started at %s.",
		name, s.name, server, sizeWords(int64(c.sh.start)), sizeWords(int64(c.sh.end)), c.key.started.In(tz).Format("15:04"))
	hours := c.hours
	if limit > 0 {
		what += fmt.Sprintf(" At this pace it reaches its %s limit in about %s.", sizeWords(limit), hoursWords(hours))
	} else {
		what += fmt.Sprintf(" It has no memory limit: at this pace, with the server's other growing copies, %s runs out of memory in about %s.", server, hoursWords(hours))
	}
	if y := r.dayWindow(ctx, *c, now.Add(-growthWindow-24*time.Hour), now.Add(-24*time.Hour), now); y.ok && y.rise < growthFloor {
		what += " Yesterday at these hours it stayed flat."
	}
	app := s.name
	_ = r.pool().QueryRow(ctx, `select p.name from services v join environments e on e.id = v.environment_id join projects p on p.id = e.project_id
		where v.id = $1`, s.id).Scan(&app)
	return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindMemoryGrowing, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Action,
		Title:   "Memory keeps growing: " + s.name + " (" + app + ")",
		What:    what,
		Matters: "When it reaches its limit, the kernel kills its processes and visitors get errors.",
		Todo:    "Restart it to get memory back for now, then look for what grows: a leak, or a cache with no size.",
		Link:    servicePage(ctx, r.pool(), s.ws, s.id, "metrics"),
		Cause:   r.ServiceCause(ctx, s.ws, s.id, c.server, KindMemoryGrowing, c.from, nil),
	})
}

// hoursWords is "9 hours", "1 hour", or "2 days" past 48 hours.
func hoursWords(h float64) string {
	n := int(math.Round(h))
	switch {
	case n <= 1:
		return "1 hour"
	case n < 48:
		return fmt.Sprintf("%d hours", n)
	}
	return fmt.Sprintf("%d days", n/24)
}

// endGrowth clears the part's alert when the copy it names restarted, or
// when no copy passed in the last 24 hours and none still grows over 3 hours.
// free is the server's memory not in use, the room of a copy with no limit.
func (r *Rules) endGrowth(ctx context.Context, s watched, copies []growthCopy, limit int64, free float64, now time.Time) error {
	if _, open := OpenID(ctx, r.pool(), &s.ws, KindMemoryGrowing, s.id); !open {
		r.mu.Lock()
		delete(r.growth.raised, s.id)
		r.mu.Unlock()
		return nil
	}
	r.mu.Lock()
	raised, known := r.growth.raised[s.id]
	last, seen := r.growth.last[s.id]
	if !seen {
		// Not seen since the control server started: held a day from now.
		last = now
		r.growth.last[s.id] = now
	}
	r.mu.Unlock()
	alive, others := false, false
	growing := false
	for _, c := range copies {
		if c.key.svc != s.id {
			continue
		}
		switch {
		case c.key == raised.key:
			alive = true
		case c.server == raised.server:
			others = true // the part's other copies there still report
		}
		room := free
		if limit > 0 && len(c.points) > 0 {
			room = float64(limit) - c.points[len(c.points)-1].v
		}
		if stillGrowing(c.points, now, room) {
			growing = true
		}
	}
	// The copy restarted: it no longer reports while the part's copies on
	// its server do. A helper that is away is not a restart.
	if known && !alive && others {
		return r.E.Clear(ctx, &s.ws, KindMemoryGrowing, s.id)
	}
	if !growing && now.Sub(last) > growthHold {
		return r.E.Clear(ctx, &s.ws, KindMemoryGrowing, s.id)
	}
	return nil
}
