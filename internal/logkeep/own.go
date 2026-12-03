// A program's own log, kept like a service's output so the dashboard can
// read it (#880): the control server keeps its log and each helper keeps
// its own, without SSH or journalctl. Own is an io.Writer that the
// program's log.Logger writes to beside its usual output; every line is
// kept in a Store under its writer's own name and searched with the same
// Search and Around as app output.
package logkeep

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// OwnWriter is who keeps an own log: the name its lines are kept under,
// and the words each line's source shows. A control server that also runs
// apps has both writers on one machine (#1259); each reads only the lines
// kept under its own name.
type OwnWriter struct {
	Service string
	Source  string
}

// The two writers of an own log. The first builds of 1.6.1 kept both under
// "own"; those files are read by neither, and RemoveShared removes them.
var (
	ControlServer = OwnWriter{Service: "control", Source: "control server"}
	Helper        = OwnWriter{Service: "helper", Source: "helper"}
)

// OwnDailyCap bounds how much of its own log a program keeps per day.
const OwnDailyCap = 64 << 20

// ownMaxLine bounds one kept line; a longer one is cut, as app output is.
const ownMaxLine = 16 << 10

// stdPrefix is the date and time log.LstdFlags puts before each line; the
// kept line has its own time, so the prefix is left out of the text.
var stdPrefix = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}(\.\d+)? `)

// Own keeps a program's own log lines in Store.
type Own struct {
	Store *Store
	// Writer names who wrote the lines; its Source is kept as each line's
	// container.
	Writer OwnWriter

	mu      sync.Mutex
	partial []byte // the start of a line whose end has not been written yet
}

// NewOwn keeps w's own log under root.
func NewOwn(root string, w OwnWriter) *Own {
	return &Own{Store: &Store{Root: root, DailyCap: OwnDailyCap}, Writer: w}
}

// Write keeps every whole line in p. It never fails: a log that cannot be
// kept must not stop the program from logging.
func (o *Own) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	data := append(o.partial, p...)
	for {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			break
		}
		o.keep(string(data[:i]))
		data = data[i+1:]
	}
	if len(data) > ownMaxLine { // a very long line without an end: keep what came
		o.keep(string(data))
		data = nil
	}
	o.partial = append([]byte(nil), data...)
	return len(p), nil
}

// keep writes one line; the caller holds o.mu.
func (o *Own) keep(text string) {
	text = strings.TrimRight(stdPrefix.ReplaceAllString(text, ""), "\r")
	if strings.TrimSpace(text) == "" {
		return
	}
	if len(text) > ownMaxLine {
		text = text[:ownMaxLine]
	}
	_ = o.Store.Write(o.Writer.Service, proto.LogLine{At: o.Store.now(), Stream: "stderr", Text: text, Container: o.Writer.Source})
}

// Run writes kept lines to disk every second and deletes days past Keep
// once at start and then daily, until ctx ends.
func (o *Own) Run(ctx context.Context) {
	flush := time.NewTicker(time.Second)
	defer flush.Stop()
	var pruned time.Time
	said := false
	for {
		if time.Since(pruned) >= 24*time.Hour {
			o.Store.Prune(Keep)
			pruned = time.Now()
		}
		select {
		case <-ctx.Done():
			_ = o.Store.Flush()
			return
		case <-flush.C:
			// Said once on the usual output only: logging it through the
			// logger would come back here.
			if err := o.Store.Flush(); err != nil && !said {
				said = true
				_, _ = os.Stderr.WriteString("Could not keep this program's own log on disk, so the dashboard cannot show it: " + err.Error() + "\n")
			}
		}
	}
}

// Search searches the kept own log, only this writer's lines; q.ServiceID
// is ignored.
func (o *Own) Search(ctx context.Context, q proto.LogQuery) (proto.LogPage, error) {
	q.ServiceID = o.Writer.Service
	p, err := o.Store.Search(ctx, q)
	p.Writer = o.Writer.Service
	return p, err
}

// Around returns the lines kept just before and after the line at cursor.
func (o *Own) Around(ctx context.Context, cursor string) (proto.LogPage, error) {
	p, err := o.Store.Around(ctx, o.Writer.Service, cursor)
	p.Writer = o.Writer.Service
	return p, err
}

// RemoveShared removes, under root, the log the control server and its helper
// both wrote in 1.6.1's first builds (#1259). Either may run it at start;
// neither reads it, and a helper of those builds must not serve it.
//
// The helper runs it as root in a folder another user may own (#1273
// review), so it follows no link: it opens root from its parent, refusing a
// root that is a link out of it, and removes only inside root. Once it has
// removed the folder (or there was none), it writes done and never runs
// again.
func RemoveShared(root, done string) {
	if _, err := os.Lstat(done); err == nil {
		return
	}
	parent, err := os.OpenRoot(filepath.Dir(root))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			markDone(done)
		}
		return
	}
	defer func() { _ = parent.Close() }()
	seen, err := parent.Lstat(filepath.Base(root))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			markDone(done)
		}
		return
	}
	if !seen.IsDir() {
		return // a link or a file: not a folder of ours
	}
	dir, err := parent.OpenRoot(filepath.Base(root))
	if err != nil {
		return
	}
	defer func() { _ = dir.Close() }()
	// Swapped for a link since it was looked at: leave it.
	if opened, err := dir.Stat("."); err != nil || !os.SameFile(seen, opened) {
		return
	}
	fi, err := dir.Lstat("own")
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return
	case fi.Mode()&fs.ModeSymlink != 0:
		// A link where the folder was: remove the link, never what it names.
		if err := dir.Remove("own"); err != nil {
			return
		}
	default:
		if err := dir.RemoveAll("own"); err != nil {
			return
		}
	}
	markDone(done)
}

// markDone writes the file that says a one-time step ran.
func markDone(done string) {
	_ = os.MkdirAll(filepath.Dir(done), 0o700)
	_ = os.WriteFile(done, []byte("done\n"), 0o600)
}
