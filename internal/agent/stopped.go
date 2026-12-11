// What a helper reports about a copy that stopped: its last lines, kept by the
// control server for 7 days so a crash can be read after the copy is gone
// (#960). A copy is read just before it is removed; nothing is kept for a
// copy that wrote nothing, unless Stackstead replaced it (#1786).
package agent

import (
	"context"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// maxStoppedPending bounds the stopped copies held while none are taken.
const maxStoppedPending = 100

// noteStopped records the last lines of copy c, which is about to be
// removed. replaced says Stackstead stopped it; otherwise it stopped on its
// own, with the exit code Docker shows.
func (r *Reconciler) noteStopped(ctx context.Context, c proto.ContainerState, replaced bool) {
	if c.ServiceID == "" || isProxy(c.ServiceID) || c.ServiceID == BuilderName {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Only the last lines are read where the driver can (Docker's tail), so a
	// long log is never read whole: that kept lines from its middle when the
	// 5 seconds ran out, and held up removing the copy (#1008 review).
	var ch <-chan proto.LogLine
	var err error
	if t, ok := r.Driver.(tailLogger); ok {
		ch, err = t.LogsTail(ctx, c.Name, proto.StoppedCopyMaxLines)
	} else {
		ch, err = r.Driver.Logs(ctx, c.Name, time.Time{}, false)
	}
	if err != nil {
		return
	}
	// Only the newest lines are held while reading, so a long log costs no memory.
	var lines []proto.LogLine
	for l := range ch {
		if l.Container == "" {
			l.Container = c.Name
		}
		lines = append(lines, l)
		if len(lines) > 2*proto.StoppedCopyMaxLines {
			lines = proto.CutStoppedLines(lines)
		}
	}
	lines = proto.CutStoppedLines(lines)
	// A copy that wrote nothing is kept only when Stackstead replaced it: a deploy's stop
	// records no death, so this is Logs' only sign of where it stopped (#1786). One that
	// stopped on its own has its death.
	if len(lines) == 0 && !replaced {
		return
	}
	// A read that ran out of time saw nothing, which is not a copy that wrote nothing.
	if len(lines) == 0 && ctx.Err() != nil {
		return
	}
	sc := proto.StoppedCopy{ServiceID: c.ServiceID, Container: c.Name, At: r.Now(), Replaced: replaced, Lines: lines}
	if !replaced {
		code := c.ExitCode
		sc.ExitCode = &code
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = append(r.stopped, sc)
	if len(r.stopped) > maxStoppedPending {
		r.stopped = r.stopped[len(r.stopped)-maxStoppedPending:]
	}
}

// maxStoppedPerSample keeps one sample under the control server's message
// limit (1 MiB): each copy is at most about 64 KB of text. The rest go in the
// next samples.
const maxStoppedPerSample = 8

// TakeStopped returns up to maxStoppedPerSample of the stopped copies
// recorded since the last call.
func (r *Reconciler) TakeStopped() []proto.StoppedCopy {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := min(len(r.stopped), maxStoppedPerSample)
	s := r.stopped[:n:n]
	r.stopped = r.stopped[n:]
	return s
}

// tailLogger is a driver that can read only a copy's last lines (Docker's).
type tailLogger interface {
	LogsTail(ctx context.Context, id string, n int) (<-chan proto.LogLine, error)
}
