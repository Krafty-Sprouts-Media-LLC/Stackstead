package alerts

// The shape tests of Memory keeps growing (#308, design 0017): pure
// functions over one copy's minute figures, so curves can be tested without
// a database. rules_growth.go reads the rows and raises the alert.

import (
	"math"
	"slices"
	"time"
)

// Points of the growth rule.
const (
	growthEvery   = 10 * time.Minute // how often copies are checked
	growthWarm    = time.Hour        // the first hour of a line is skipped
	growthWindow  = 6 * time.Hour    // the window checked
	growthGap     = 5 * time.Minute  // a gap this long starts a new line
	growthHorizon = 48 * time.Hour   // rule 5: it runs out within this
	growthHold    = 24 * time.Hour   // it ends a day after it last passed
	growthCover   = 0.9              // rule 1: share of minutes with a sample
	growthFloor   = 16 << 20         // rule 4: always at least this
	growthEnough  = 64 << 20         // rule 4: this, or 10% of the room left
)

// memPoint is one minute's average memory of a copy.
type memPoint struct {
	at time.Time
	v  float64
}

// lineStart is where a copy's line starts: its start, or the first minute
// after a gap of more than growthGap in its samples, the minutes between
// being unknown. points are oldest first, read from since (its start, or
// later when it is older than what is read).
func lineStart(started, since time.Time, points []memPoint) time.Time {
	start := started
	if len(points) > 0 && points[0].at.Sub(since) > growthGap {
		start = points[0].at
	}
	for i := 1; i < len(points); i++ {
		if points[i].at.Sub(points[i-1].at) > growthGap {
			start = points[i].at
		}
	}
	return start
}

// shape is what one window of a copy shows.
type shape struct {
	ok      bool       // rules 1 to 3 hold
	medians [6]float64 // each hour's median, oldest first
	start   float64    // the first hour's median
	end     float64    // the last hour's median
	pace    float64    // bytes an hour: the median of the slopes between hours
}

// rise is how much it grew over the window.
func (s shape) rise() float64 { return s.end - s.start }

// shapeOf reads the window [from, from+6h) of a copy's minute points. It
// checks rules 1 (enough data), 2 (rises steadily) and 3 (not slowing).
func shapeOf(points []memPoint, from time.Time) shape {
	var hours [6][]float64
	var first, last []memPoint
	n := 0
	for _, p := range points {
		d := p.at.Sub(from)
		if d < 0 || d >= growthWindow {
			continue
		}
		n++
		h := int(d / time.Hour)
		hours[h] = append(hours[h], p.v)
		if d < 2*time.Hour {
			first = append(first, p)
		}
		if d >= 4*time.Hour {
			last = append(last, p)
		}
	}
	var s shape
	for i := range hours {
		if len(hours[i]) == 0 {
			return s
		}
		s.medians[i] = median(hours[i])
	}
	s.start, s.end = s.medians[0], s.medians[5]
	s.pace = pairSlope(s.medians[:])
	// 1. Enough data.
	if float64(n) < growthCover*growthWindow.Minutes() {
		return s
	}
	// 2. Rises steadily: at least 4 of 5 steps up, and the last hour highest.
	up := 0
	for i := 1; i < 6; i++ {
		if s.medians[i] > s.medians[i-1] {
			up++
		}
	}
	for i := range 5 {
		if s.medians[5] <= s.medians[i] {
			return s
		}
	}
	if up < 4 {
		return s
	}
	// 3. Not slowing down: the last 2 hours' slope is at least half the first 2 hours'.
	if a, b := slope(first), slope(last); b < a/2 {
		return s
	}
	s.ok = true
	return s
}

// bigEnough is rule 4: it grew by at least the smaller of 10% of the room
// it had left at the window's start and 64 MB, and by at least 16 MB.
func bigEnough(s shape, room float64) bool {
	need := math.Min(0.1*room, growthEnough)
	return s.rise() >= need && s.rise() >= growthFloor
}

// median is the middle value (the mean of the two middle ones).
func median(v []float64) float64 {
	c := slices.Clone(v)
	slices.Sort(c)
	if len(c)%2 == 1 {
		return c[len(c)/2]
	}
	return (c[len(c)/2-1] + c[len(c)/2]) / 2
}

// pairSlope is the median of the slopes between every pair of hourly
// figures, per hour: a robust pace one odd hour cannot move.
func pairSlope(v []float64) float64 {
	var s []float64
	for i := range v {
		for j := i + 1; j < len(v); j++ {
			s = append(s, (v[j]-v[i])/float64(j-i))
		}
	}
	if len(s) == 0 {
		return 0
	}
	return median(s)
}

// slope is the least-squares slope of points, in bytes an hour.
func slope(ps []memPoint) float64 {
	if len(ps) < 2 {
		return 0
	}
	t0 := ps[0].at
	var sx, sy, sxx, sxy float64
	for _, p := range ps {
		x := p.at.Sub(t0).Hours()
		sx += x
		sy += p.v
		sxx += x * x
		sxy += x * p.v
	}
	n := float64(len(ps))
	d := n*sxx - sx*sx
	if d == 0 {
		return 0
	}
	return (n*sxy - sx*sy) / d
}

// dayWindow is the same 6 hours on an earlier day: where it started and
// how much it rose. ok is false when that day has no data.
type dayWindow struct {
	start, rise float64
	ok          bool
}

// repeats is rule 6: the window repeats an earlier day when the shape
// matches one day (it rose by half as much as today or more, in proportion
// to where it started) and today's start is within a quarter of the largest
// matching rise of where every matching day started. A day that did not
// rise like this (a flat Sunday before a Monday ramp) says nothing. days[0] is yesterday; with no
// yesterday it cannot pass, so it counts as a repeat.
func repeats(today shape, days []dayWindow) bool {
	if len(days) == 0 || !days[0].ok {
		return true
	}
	ratio := func(rise, start float64) float64 {
		if start <= 0 {
			return rise
		}
		return rise / start
	}
	want := ratio(today.rise(), today.start) / 2
	tol := -1.0
	for _, d := range days {
		if d.ok && d.rise > 0 && ratio(d.rise, d.start) >= want {
			tol = max(tol, d.rise/4)
		}
	}
	if tol < 0 {
		return false // no day rose like this: not a repeat
	}
	for _, d := range days {
		if d.ok && d.rise > 0 && ratio(d.rise, d.start) >= want && math.Abs(today.start-d.start) > tol {
			return false
		}
	}
	return true
}

// stillGrowing is the test that keeps an open alert (0017 "When it ends"):
// over the last 3 hours, each hour's median is above the one before, and at
// their pace it still reaches its ceiling (room bytes away) within 48
// hours. A copy that levels off, or slows past 48 hours, no longer grows.
func stillGrowing(points []memPoint, now time.Time, room float64) bool {
	from := now.Add(-3 * time.Hour)
	var hours [3][]float64
	for _, p := range points {
		d := p.at.Sub(from)
		if d < 0 || d >= 3*time.Hour {
			continue
		}
		hours[int(d/time.Hour)] = append(hours[int(d/time.Hour)], p.v)
	}
	var m [3]float64
	for i := range hours {
		if len(hours[i]) == 0 {
			return false
		}
		m[i] = median(hours[i])
	}
	if m[1] <= m[0] || m[2] <= m[1] {
		return false
	}
	pace := pairSlope(m[:])
	return pace > 0 && room/pace <= growthHorizon.Hours()
}
