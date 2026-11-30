// Searching the output a helper keeps (logstore.go). The search text is
// matched as plain text, ignoring case: never a pattern, never a command.
// Results come newest first in pages of at most 500 lines; a search stops
// after SearchTimeout and says how far back it got.
package agent

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/loglevel"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Search limits.
const (
	MaxLogPage           = 500
	DefaultSearchTimeout = 10 * time.Second
	AroundLines          = 50
)

// errNoRange refuses a search with no time range.
var errNoRange = errors.New("Choose a time range to search, with its start before its end.") //nolint:staticcheck // a sentence for people

// cursor names a kept line: its day file and its place in it.
type cursor struct {
	day string
	n   int
}

func (c cursor) String() string { return c.day + "." + strconv.Itoa(c.n) }

func parseCursor(s string) (cursor, bool) {
	day, n, ok := strings.Cut(s, ".")
	if !ok {
		return cursor{}, false
	}
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return cursor{}, false
	}
	i, err := strconv.Atoi(n)
	if err != nil || i < 0 {
		return cursor{}, false
	}
	return cursor{day, i}, true
}

// readDay calls fn with each line kept for service on day, in order, until fn
// returns false. A missing day is empty; a file still being written ends at
// its last whole line.
func (s *LogStore) readDay(service, day string, fn func(n int, l storedLine) bool) error {
	f, err := os.Open(filepath.Join(s.dir(service), day+".log.gz"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	sc := bufio.NewScanner(zr)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for n := 0; sc.Scan(); n++ {
		if s.onLine != nil {
			s.onLine()
		}
		var l storedLine
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		if !fn(n, l) {
			return nil
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}
	return nil
}

func toLine(day string, n int, l storedLine) proto.LogLine {
	return proto.LogLine{At: l.T, Stream: l.S, Text: l.X, Container: l.C, Level: loglevel.Classify(l.X), Cursor: cursor{day, n}.String()}
}

// makeBuckets builds n empty buckets covering [from, to).
func makeBuckets(from, to time.Time, n int) []proto.LogBucket {
	if n <= 0 || !from.Before(to) {
		return nil
	}
	span := to.Sub(from)
	out := make([]proto.LogBucket, n)
	for i := range out {
		out[i].At = from.Add(span * time.Duration(i) / time.Duration(n))
	}
	return out
}

// bucketIndex is which bucket holds t in [from, to) with n buckets.
func bucketIndex(from, to time.Time, n int, t time.Time) int {
	if n <= 0 || !t.Before(to) || t.Before(from) {
		return -1
	}
	span := to.Sub(from)
	i := int(t.Sub(from) * time.Duration(n) / span)
	if i >= n {
		i = n - 1
	}
	if i < 0 {
		return -1
	}
	return i
}

// Search returns a page of a service's kept lines in q's range that hold
// q.Text and have q.Level, newest first, starting below q.Cursor. When
// q.Buckets > 0 it fills Buckets and Counts; when q.CountParts it fills
// Counts (and NewestAt) without buckets (Phase 8 rest).
func (s *LogStore) Search(ctx context.Context, q proto.LogQuery) (proto.LogPage, error) {
	p, err := s.search(ctx, q)
	if err == nil {
		fitPage(&p, true, "")
	}
	return p, err
}

func (s *LogStore) search(ctx context.Context, q proto.LogQuery) (proto.LogPage, error) {
	if q.ServiceID == "" || strings.ContainsAny(q.ServiceID, `/\.`) {
		return proto.LogPage{}, errors.New("not a service id")
	}
	if q.From.IsZero() || q.To.IsZero() || !q.From.Before(q.To) {
		return proto.LogPage{}, errNoRange
	}
	limit := q.Limit
	if limit <= 0 || limit > MaxLogPage {
		limit = MaxLogPage
	}
	timeout := s.SearchTimeout
	if timeout <= 0 {
		timeout = DefaultSearchTimeout
	}
	now := time.Now
	if s.clock != nil {
		now = s.clock
	}
	deadline := now().Add(timeout)
	text := strings.ToLower(q.Text)
	from, to := q.From.UTC(), q.To.UTC()
	below, hasCursor := parseCursor(q.Cursor)
	page := proto.LogPage{Lines: []proto.LogLine{}}
	wantBuckets := q.Buckets > 0
	wantCounts := wantBuckets || q.CountParts
	wantStats := wantBuckets || wantCounts
	if wantBuckets {
		page.Buckets = makeBuckets(from, to, q.Buckets)
	}
	if wantCounts {
		page.Counts = []proto.LogCountByPart{{ServiceID: q.ServiceID}}
	}
	pageFull := false // we already have Limit lines; keep scanning only for stats

	first := to.Add(-time.Nanosecond).Truncate(24 * time.Hour)
	for dayStart := first; !dayStart.Before(from.Truncate(24 * time.Hour)); dayStart = dayStart.AddDate(0, 0, -1) {
		day := dayStart.Format(time.DateOnly)
		skipDayForPage := hasCursor && day > below.day
		if skipDayForPage && !wantStats {
			continue
		}
		need := limit - len(page.Lines)
		var ring []proto.LogLine // the newest `need` matches of this day, oldest first
		matches, late := 0, false
		err := s.readDay(q.ServiceID, day, func(n int, l storedLine) bool {
			if now().After(deadline) || ctx.Err() != nil {
				late = true
				return false
			}
			pastCursor := hasCursor && day == below.day && n >= below.n
			if pastCursor && !wantStats {
				return false
			}
			if l.T.Before(from) || !l.T.Before(to) {
				return true
			}
			if text != "" && !strings.Contains(strings.ToLower(l.X), text) {
				return true
			}
			full := loglevel.Classify(l.X)
			if q.Level != "" && full != q.Level {
				return true
			}
			if !loglevel.AtLeast(full, q.MinLevel) {
				return true
			}
			lvl := Level(l.X)
			if wantStats {
				if wantBuckets {
					if i := bucketIndex(from, to, q.Buckets, l.T); i >= 0 {
						page.Buckets[i].Matches++
						if lvl == "error" {
							page.Buckets[i].Errors++
						}
					}
				}
				if wantCounts {
					if page.Counts[0].NewestAt.IsZero() || l.T.After(page.Counts[0].NewestAt) {
						page.Counts[0].NewestAt = l.T
					}
					page.Counts[0].Matches++
					switch lvl {
					case "error":
						page.Counts[0].Errors++
					case "warn":
						page.Counts[0].Warnings++
					}
				}
			}
			if pageFull || skipDayForPage || pastCursor {
				return true
			}
			matches++
			line := toLine(day, n, l)
			line.ServiceID = q.ServiceID
			ring = append(ring, line)
			if len(ring) > need {
				ring = ring[1:]
			}
			return true
		})
		if err != nil {
			return proto.LogPage{}, err
		}
		if late {
			// This day was not searched to the end: only the newer days count.
			page.Partial, page.ReadUntil = true, dayStart.AddDate(0, 0, 1)
			return page, nil
		}
		if !pageFull && !skipDayForPage {
			slices.Reverse(ring)
			page.Lines = append(page.Lines, ring...)
			if len(page.Lines) == limit {
				if matches > need || dayStart.After(from) {
					page.Next = page.Lines[len(page.Lines)-1].Cursor
				}
				if !wantStats {
					return page, nil
				}
				pageFull = true
			}
		}
	}
	return page, nil
}

// Around returns the lines kept just before and after the line at at (a
// cursor), AroundLines each side, oldest first, from that line's day.
func (s *LogStore) Around(ctx context.Context, service, at string) (proto.LogPage, error) {
	p, err := s.around(ctx, service, at)
	if err == nil {
		keep := at
		if c, ok := parseCursor(at); ok {
			keep = c.String()
		}
		fitPage(&p, false, keep)
	}
	return p, err
}

func (s *LogStore) around(ctx context.Context, service, at string) (proto.LogPage, error) {
	if service == "" || strings.ContainsAny(service, `/\.`) {
		return proto.LogPage{}, errors.New("not a service id")
	}
	c, ok := parseCursor(at)
	if !ok {
		return proto.LogPage{}, fmt.Errorf("%q does not name a line", at)
	}
	page := proto.LogPage{Lines: []proto.LogLine{}}
	err := s.readDay(service, c.day, func(n int, l storedLine) bool {
		if ctx.Err() != nil || n > c.n+AroundLines {
			return false
		}
		if n >= c.n-AroundLines {
			page.Lines = append(page.Lines, toLine(c.day, n, l))
		}
		return true
	})
	return page, err
}

// pageBytes bounds a page's lines once encoded, well under the control
// server's 1 MiB read limit on the helper connection (#1124): a page of long
// lines (up to proto.LogLineMax each, growing sixfold in JSON) could pass it
// and drop the whole connection.
const pageBytes = 512 << 10

// fitPage drops lines until the page fits pageBytes, keeping at least one.
// A search page (newest first) drops its oldest and continues below the last
// it kept, so the next page picks up the rest; lines around one line drop
// from the end farther from it, never the line itself (keep: its cursor).
func fitPage(p *proto.LogPage, search bool, keep string) {
	size, sizes := 0, make([]int, len(p.Lines))
	for i, l := range p.Lines {
		b, _ := json.Marshal(l)
		sizes[i] = len(b) + 1
		size += sizes[i]
	}
	if size <= pageBytes {
		return
	}
	lo, hi := 0, len(p.Lines)
	// The line asked for (lines around one line): never dropped.
	center := len(p.Lines) / 2
	for i, l := range p.Lines {
		if keep != "" && l.Cursor == keep {
			center = i
		}
	}
	for size > pageBytes && hi-lo > 1 {
		dropEnd := search || lo == center || (hi-1 != center && hi-1-center >= center-lo)
		if dropEnd {
			hi--
			size -= sizes[hi]
		} else {
			size -= sizes[lo]
			lo++
		}
	}
	p.Lines = p.Lines[lo:hi]
	if search && len(p.Lines) > 0 {
		p.Next = p.Lines[len(p.Lines)-1].Cursor
	}
}
