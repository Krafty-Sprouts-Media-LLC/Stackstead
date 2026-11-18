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
	return proto.LogLine{At: l.T, Stream: l.S, Text: l.X, Container: l.C, Level: Level(l.X), Cursor: cursor{day, n}.String()}
}

// Search returns a page of a service's kept lines in q's range that hold
// q.Text and have q.Level, newest first, starting below q.Cursor.
func (s *LogStore) Search(ctx context.Context, q proto.LogQuery) (proto.LogPage, error) {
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
	deadline := time.Now().Add(timeout)
	text := strings.ToLower(q.Text)
	from, to := q.From.UTC(), q.To.UTC()
	below, hasCursor := parseCursor(q.Cursor)
	page := proto.LogPage{Lines: []proto.LogLine{}}

	first := to.Add(-time.Nanosecond).Truncate(24 * time.Hour)
	for dayStart := first; !dayStart.Before(from.Truncate(24 * time.Hour)); dayStart = dayStart.AddDate(0, 0, -1) {
		day := dayStart.Format(time.DateOnly)
		if hasCursor && day > below.day {
			continue
		}
		need := limit - len(page.Lines)
		var ring []proto.LogLine // the newest `need` matches of this day, oldest first
		matches, late := 0, false
		err := s.readDay(q.ServiceID, day, func(n int, l storedLine) bool {
			if time.Now().After(deadline) || ctx.Err() != nil {
				late = true
				return false
			}
			if hasCursor && day == below.day && n >= below.n {
				return false
			}
			if l.T.Before(from) || !l.T.Before(to) {
				return true
			}
			if text != "" && !strings.Contains(strings.ToLower(l.X), text) {
				return true
			}
			if q.Level != "" && Level(l.X) != q.Level {
				return true
			}
			matches++
			ring = append(ring, toLine(day, n, l))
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
		slices.Reverse(ring)
		page.Lines = append(page.Lines, ring...)
		if len(page.Lines) == limit {
			if matches > need || dayStart.After(from) {
				page.Next = page.Lines[len(page.Lines)-1].Cursor
			}
			return page, nil
		}
	}
	return page, nil
}

// Around returns the lines kept just before and after the line at at (a
// cursor), AroundLines each side, oldest first, from that line's day.
func (s *LogStore) Around(ctx context.Context, service, at string) (proto.LogPage, error) {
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
