// A program's own log, kept like a service's output so the dashboard can
// read it (#880): the control server keeps its log and each helper keeps
// its own, without SSH or journalctl. Own is an io.Writer that the
// program's log.Logger writes to beside its usual output; every line is
// kept in a Store under OwnService and searched with the same Search and
// Around as app output.
package logkeep

import (
	"bytes"
	"context"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// OwnService is the name the program's own lines are kept under.
const OwnService = "own"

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
	// Source names who wrote the lines ("control server", "helper"); it is
	// kept as each line's container.
	Source string

	mu      sync.Mutex
	partial []byte // the start of a line whose end has not been written yet
}

// NewOwn keeps source's own log under root.
func NewOwn(root, source string) *Own {
	return &Own{Store: &Store{Root: root, DailyCap: OwnDailyCap}, Source: source}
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
	_ = o.Store.Write(OwnService, proto.LogLine{At: o.Store.now(), Stream: "stderr", Text: text, Container: o.Source})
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

// Search searches the kept own log; q.ServiceID is ignored.
func (o *Own) Search(ctx context.Context, q proto.LogQuery) (proto.LogPage, error) {
	q.ServiceID = OwnService
	return o.Store.Search(ctx, q)
}

// Around returns the lines kept just before and after the line at cursor.
func (o *Own) Around(ctx context.Context, cursor string) (proto.LogPage, error) {
	return o.Store.Around(ctx, OwnService, cursor)
}
