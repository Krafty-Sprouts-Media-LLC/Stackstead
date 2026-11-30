// The service output each helper keeps on its own server, so it can be
// searched later: one gzip file per service per day under Root, 14 days,
// and at most DailyCap bytes of output per service per day. Lines are held
// in memory and written as a whole gzip member at each Flush (every second),
// so a file on disk is always readable, even while it grows.
package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// LogRoot is where services' output is kept on a server.
const LogRoot = "/var/lib/stackstead/logs"

// Log keeping limits.
const (
	LogKeep         = 14 * 24 * time.Hour
	DefaultDailyCap = 500 << 20 // bytes of output per service per day
)

// capNotice is the line written once when a service passes the daily cap.
const capNotice = "Stackstead stopped keeping this app's output for today: it wrote more than 500 MB. Keeping starts again at midnight (UTC)."

// storedLine is one line as kept on disk.
type storedLine struct {
	T time.Time `json:"t"`
	C string    `json:"c"`
	S string    `json:"s"`
	X string    `json:"x"`
}

// LogStore keeps service output in day files.
type LogStore struct {
	Root     string
	Now      func() time.Time
	DailyCap int64 // 0 means DefaultDailyCap
	// SearchTimeout bounds one search (DefaultSearchTimeout when zero).
	SearchTimeout time.Duration

	onLine func()           // tests: called for each line a search reads
	clock  func() time.Time // tests: the search's clock, so its budget does not depend on how fast the machine is

	mu     sync.Mutex
	days   map[string]*logDay               // service -> the day being written
	counts map[string]map[time.Time]*[2]int // service -> minute -> errors, warns
	last   map[string]map[string]time.Time  // service -> container -> newest line kept
}

// logDay is a service's day file being written.
type logDay struct {
	day     string
	pending bytes.Buffer // lines not yet flushed
	written int64        // bytes of output kept this day, flushed or not
	capped  bool
}

func (s *LogStore) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *LogStore) dailyCap() int64 {
	if s.DailyCap > 0 {
		return s.DailyCap
	}
	return DefaultDailyCap
}

func (s *LogStore) dir(service string) string { return filepath.Join(s.Root, service) }

// init makes the maps; the caller holds s.mu.
func (s *LogStore) init() {
	if s.days == nil {
		s.days, s.counts, s.last = map[string]*logDay{}, map[string]map[time.Time]*[2]int{}, map[string]map[string]time.Time{}
	}
}

// Write keeps one line of a service's output.
func (s *LogStore) Write(service string, l proto.LogLine) error {
	if service == "" || strings.ContainsAny(service, `/\.`) {
		return errors.New("not a service id")
	}
	if l.At.IsZero() {
		l.At = s.now()
	}
	l.At = l.At.UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	day := l.At.Format(time.DateOnly)
	d := s.days[service]
	if d == nil || d.day != day {
		if d != nil {
			if err := s.flushDay(service, d); err != nil {
				return err
			}
		}
		d = &logDay{day: day, written: s.sizeOf(service, day)}
		d.capped = d.written > s.dailyCap()
		s.days[service] = d
	}
	s.count(service, l)
	if s.last[service] == nil {
		s.last[service] = s.loadLast(service)
	}
	if l.Container != "" && l.At.After(s.last[service][l.Container]) {
		s.last[service][l.Container] = l.At
	}
	if d.capped {
		return nil
	}
	if d.written+int64(len(l.Text)) > s.dailyCap() {
		d.capped = true
		d.written = s.dailyCap() + 1
		return appendLine(d, storedLine{T: l.At, S: "stackstead", X: capNotice})
	}
	d.written += int64(len(l.Text))
	return appendLine(d, storedLine{T: l.At, C: l.Container, S: l.Stream, X: l.Text})
}

func appendLine(d *logDay, l storedLine) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	d.pending.Write(b)
	d.pending.WriteByte('\n')
	return nil
}

// count adds an error or warning line to its minute; the caller holds s.mu.
func (s *LogStore) count(service string, l proto.LogLine) {
	lvl := Level(l.Text)
	if lvl == "" {
		return
	}
	m := s.counts[service]
	if m == nil {
		m = map[time.Time]*[2]int{}
		s.counts[service] = m
	}
	minute := l.At.Truncate(time.Minute)
	c := m[minute]
	if c == nil {
		c = &[2]int{}
		m[minute] = c
	}
	if lvl == "error" {
		c[0]++
	} else {
		c[1]++
	}
}

// Counts returns the errors and warnings per service per minute since the
// last call, oldest first.
func (s *LogStore) Counts() []proto.LogCount {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []proto.LogCount
	for svc, m := range s.counts {
		for minute, c := range m {
			out = append(out, proto.LogCount{ServiceID: svc, Minute: minute, Errors: c[0], Warns: c[1]})
		}
	}
	s.counts = map[string]map[time.Time]*[2]int{}
	slices.SortFunc(out, func(a, b proto.LogCount) int {
		if c := a.Minute.Compare(b.Minute); c != 0 {
			return c
		}
		return strings.Compare(a.ServiceID, b.ServiceID)
	})
	return out
}

// Flush writes the lines held in memory to their day files, each batch as a
// whole gzip member, and records each copy's newest line kept.
func (s *LogStore) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []error
	for svc, d := range s.days {
		errs = append(errs, s.flushDay(svc, d))
	}
	return errors.Join(errs...)
}

// flushDay writes one service's held lines; the caller holds s.mu.
func (s *LogStore) flushDay(service string, d *logDay) error {
	if d.pending.Len() == 0 {
		return nil
	}
	if err := os.MkdirAll(s.dir(service), 0o700); err != nil {
		return err
	}
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write(d.pending.Bytes()); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.dir(service), d.day+".log.gz"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(gz.Bytes()); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	d.pending.Reset()
	size, _ := json.Marshal(d.written)
	_ = os.WriteFile(filepath.Join(s.dir(service), d.day+".size"), size, 0o600)
	if last, err := json.Marshal(s.last[service]); err == nil {
		_ = os.WriteFile(filepath.Join(s.dir(service), "last.json"), last, 0o600)
	}
	return nil
}

// sizeOf is how much output was already kept for a service on day, from the
// note written beside the day file.
func (s *LogStore) sizeOf(service, day string) int64 {
	var n int64
	if b, err := os.ReadFile(filepath.Join(s.dir(service), day+".size")); err == nil {
		_ = json.Unmarshal(b, &n)
	}
	return n
}

func (s *LogStore) loadLast(service string) map[string]time.Time {
	m := map[string]time.Time{}
	if b, err := os.ReadFile(filepath.Join(s.dir(service), "last.json")); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if m == nil {
		m = map[string]time.Time{}
	}
	return m
}

// Last returns the newest line kept for a copy of a service, or zero.
func (s *LogStore) Last(service, container string) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	if s.last[service] == nil {
		s.last[service] = s.loadLast(service)
	}
	return s.last[service][container]
}

// Prune deletes day files older than keep, and the folders of services left
// with none.
func (s *LogStore) Prune(keep time.Duration) {
	oldest := s.now().UTC().Add(-keep).Format(time.DateOnly)
	services, _ := os.ReadDir(s.Root)
	for _, svc := range services {
		if !svc.IsDir() {
			continue
		}
		dir := filepath.Join(s.Root, svc.Name())
		files, _ := os.ReadDir(dir)
		left := 0
		for _, f := range files {
			day, ok := strings.CutSuffix(f.Name(), ".log.gz")
			if !ok {
				day, ok = strings.CutSuffix(f.Name(), ".size")
			}
			if ok && day < oldest {
				_ = os.Remove(filepath.Join(dir, f.Name()))
				continue
			}
			if strings.HasSuffix(f.Name(), ".log.gz") {
				left++
			}
		}
		if left == 0 {
			_ = os.RemoveAll(dir)
		}
	}
}

// KeepLogs follows every running copy of every service and keeps its output
// in s, looking for new copies every scan, until ctx ends. A copy is read
// from just after the newest line already kept, so a restarted helper adds
// no line twice.
func (r *Reconciler) KeepLogs(ctx context.Context, s *LogStore, scan time.Duration) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	following := map[string]bool{}
	look := func() {
		list, err := r.Driver.List(ctx, "")
		if err != nil {
			return
		}
		for _, c := range list {
			if c.State != "running" || c.ServiceID == "" || isProxy(c.ServiceID) || c.ServiceID == BuilderName {
				continue
			}
			mu.Lock()
			seen := following[c.Name]
			following[c.Name] = true
			mu.Unlock()
			if seen {
				continue
			}
			since := s.Last(c.ServiceID, c.Name)
			if !since.IsZero() {
				since = since.Add(time.Nanosecond)
			}
			ch, err := r.Driver.Logs(ctx, c.Name, since, true)
			if err != nil {
				mu.Lock()
				delete(following, c.Name)
				mu.Unlock()
				continue
			}
			wg.Add(1)
			go func(svc, name string) {
				defer wg.Done()
				for l := range ch {
					if l.Container == "" {
						l.Container = name
					}
					if err := s.Write(svc, l); err != nil {
						r.Logf("Could not keep a line of %s's output: %v", name, err)
					}
				}
				mu.Lock()
				delete(following, name)
				mu.Unlock()
			}(c.ServiceID, c.Name)
		}
	}
	look()
	t := time.NewTicker(scan)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case <-t.C:
			look()
		}
	}
}

// keepLastOutput keeps what a copy that stopped wrote since the newest line
// already kept, before it is removed. A copy that dies within seconds is
// often gone before the follower in KeepLogs sees it running.
func (r *Reconciler) keepLastOutput(ctx context.Context, c proto.ContainerState) {
	if r.Logs == nil || c.ServiceID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	since := r.Logs.Last(c.ServiceID, c.Name)
	if !since.IsZero() {
		since = since.Add(time.Nanosecond)
	}
	ch, err := r.Driver.Logs(ctx, c.Name, since, false)
	if err != nil {
		return
	}
	for l := range ch {
		if l.Container == "" {
			l.Container = c.Name
		}
		_ = r.Logs.Write(c.ServiceID, l)
	}
}
