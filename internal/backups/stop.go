// Stopping a restore while it prepares or checks (#866): the preparing work
// is cancelled, every restore job it has running on the server is told to
// stop (proto.JobCancel), and only once that work has ended are the copies
// and their new volumes removed. A live service and its data are never
// touched: preparing only ever writes into the copy's own new volumes.
package backups

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// prepStopWait is how long Stop waits for the preparing work to end before it
// cleans up anyway.
const prepStopWait = 2 * time.Minute

// prepRun is one restore's preparing work.
type prepRun struct {
	cancel context.CancelFunc
	done   chan struct{}
	jobs   map[string]bool // its restore jobs running on the server
}

// startPrep registers a restore's preparing work; end unregisters it.
func (d *Deps) startPrep(ctx context.Context, id uuid.UUID) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	p := &prepRun{cancel: cancel, done: make(chan struct{}), jobs: map[string]bool{}}
	d.prepMu.Lock()
	if d.preps == nil {
		d.preps = map[uuid.UUID]*prepRun{}
	}
	d.preps[id] = p
	d.prepMu.Unlock()
	return ctx, func() {
		d.prepMu.Lock()
		if d.preps[id] == p {
			delete(d.preps, id)
		}
		d.prepMu.Unlock()
		cancel()
		close(p.done)
	}
}

// trackJob notes a restore job running for restore id; the returned func
// forgets it.
func (d *Deps) trackJob(id uuid.UUID, job string) func() {
	d.prepMu.Lock()
	defer d.prepMu.Unlock()
	p := d.preps[id]
	if p == nil {
		return func() {}
	}
	p.jobs[job] = true
	return func() {
		d.prepMu.Lock()
		delete(p.jobs, job)
		d.prepMu.Unlock()
	}
}

// stopPrep ends restore id's preparing work, if any: it cancels it, tells
// the server to stop its running restore jobs, and waits for it to end.
func (d *Deps) stopPrep(ctx context.Context, id uuid.UUID, server uuid.UUID) {
	// Cancel and list its jobs in one step: a job tracked before this is on
	// the list; one after finds its context ended and is never sent.
	d.prepMu.Lock()
	p := d.preps[id]
	var jobs []string
	if p != nil {
		p.cancel()
		for j := range p.jobs {
			jobs = append(jobs, j)
		}
	}
	d.prepMu.Unlock()
	if p == nil {
		return
	}
	for _, j := range jobs {
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		_, _ = d.Jobs.RunJob(cctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobCancel, Target: j, Timeout: 30 * time.Second}, nil)
		cancel()
	}
	select {
	case <-p.done:
	case <-time.After(prepStopWait):
		d.logf("backups: restore %s: its preparing work did not end within %s of Stop; cleaning up anyway", id, prepStopWait)
	case <-ctx.Done():
	}
}

// setStateIf moves restore id to state only while it is in one of from, so
// a restore stopped meanwhile is never shown as ready again (#866).
func (d *Deps) setStateIf(ctx context.Context, id uuid.UUID, state, errMsg string, from ...string) {
	if _, err := d.Pool.Exec(ctx, `update restores set state = $2, error = $3, updated_at = $4 where id = $1 and state = any($5)`,
		id, state, errMsg, d.now(), from); err != nil {
		d.logf("backups: restore %s: could not record %s: %v", id, state, err)
	}
}
