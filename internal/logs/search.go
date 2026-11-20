// Package logs searches a service's kept output on its server's helper, for
// the dashboard and for AI clients, cleaning every line before it leaves
// (Phase 5 log search; shared with the Phase 7 investigation tools).
package logs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Jobs runs a job on a server's helper (deploys.Engine).
type Jobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// JobTimeout bounds one search.
const JobTimeout = 20 * time.Second

// ErrOffline is a server that is not connected, so its output cannot be
// searched now.
var ErrOffline = errors.New("the server running this app is not connected, so its kept output cannot be searched right now")

// JobError is a search the helper refused or could not run, in its words.
type JobError struct{ Message string }

func (e *JobError) Error() string { return e.Message }

// Search runs a log job (JobLogSearch or JobLogAround) on server and cleans
// every line with clean.
func Search(ctx context.Context, jobs Jobs, server uuid.UUID, kind proto.JobKind, q proto.LogQuery, clean func(string) string) (proto.LogPage, error) {
	ctx, cancel := context.WithTimeout(ctx, JobTimeout)
	defer cancel()
	res, err := jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: kind, Timeout: JobTimeout, Logs: &q}, nil)
	if err != nil {
		return proto.LogPage{}, ErrOffline
	}
	if !res.OK || res.Logs == nil {
		return proto.LogPage{}, &JobError{Message: res.Message}
	}
	// Clean into new lines: the result's own may be shared with its sender.
	page := *res.Logs
	page.Lines = make([]proto.LogLine, len(res.Logs.Lines))
	for i, l := range res.Logs.Lines {
		l.Text = clean(l.Text)
		page.Lines[i] = l
	}
	return page, nil
}
