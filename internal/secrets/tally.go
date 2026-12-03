package secrets

// Counting what opens (#1307): a rehearsal of a rebuild proves the restored
// master key opens every secret the control server keeps. The openers that
// mask the control log skip a row that will not open; with a Tally in their
// context, they also count it.

import (
	"context"
	"regexp"
	"sync"

	"github.com/google/uuid"
)

// Tally counts the sealed values opened, and names those that did not open
// ("table row-id"), never their contents.
type Tally struct {
	mu     sync.Mutex
	Opened int
	Failed []string
}

type tallyKey struct{}

// WithTally makes the openers called with the returned context count into t.
func WithTally(ctx context.Context, t *Tally) context.Context {
	return context.WithValue(ctx, tallyKey{}, t)
}

// tableOf is the table a query reads, for naming a row that did not open.
var tableOf = regexp.MustCompile(`(?is)\bfrom\s+([a-z_]+)`)

// note counts one row into the context's tally, if there is one.
func note(ctx context.Context, query string, id uuid.UUID, opened bool) {
	t, _ := ctx.Value(tallyKey{}).(*Tally)
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if opened {
		t.Opened++
		return
	}
	table := "?"
	if m := tableOf.FindStringSubmatch(query); m != nil {
		table = m[1]
	}
	t.Failed = append(t.Failed, table+" "+id.String())
}

// Note counts one value opened, or not, outside OpenRows (for example a
// variable): table names where it is kept.
func Note(ctx context.Context, table string, id uuid.UUID, opened bool) {
	note(ctx, "from "+table, id, opened)
}
