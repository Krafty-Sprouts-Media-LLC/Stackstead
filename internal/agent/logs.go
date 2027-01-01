// The helper's side of live service output: while the control server asks,
// it follows every running copy of a service (picking up new copies every
// 10 s) and sends their lines in small batches. Each line is cut to
// proto.LogLineMax and a batch stays under proto.LogBatchMaxBytes encoded,
// so huge lines cannot build a message the control server refuses (#113).
package agent

import (
	"context"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// followScan is how often new copies are looked for.
var followScan = 10 * time.Second

// FollowLogs sends a service's output with send until the returned stop is called.
func (r *Reconciler) FollowLogs(ctx context.Context, serviceID string, send func(proto.LogLines) error) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	lines := make(chan proto.LogLine, 256)
	var mu sync.Mutex
	following := map[string]bool{}
	sent := map[string]time.Time{} // each copy's last line: one that comes back is read from there
	began := time.Now().Add(-15 * time.Minute)
	scan := func() {
		list, err := r.Driver.List(ctx, serviceID)
		if err != nil {
			return
		}
		for _, c := range list {
			// Only one that runs is followed: one still starting, or between
			// two crashes, is looked at again at the next scan (#2279).
			if c.State != "running" {
				continue
			}
			mu.Lock()
			seen, since := following[c.Name], began
			if at, ok := sent[c.Name]; ok {
				since = at.Add(time.Nanosecond)
			}
			following[c.Name] = true
			mu.Unlock()
			if seen {
				continue
			}
			ch, err := r.Driver.Logs(ctx, c.Name, since, true)
			if err != nil {
				mu.Lock()
				delete(following, c.Name)
				mu.Unlock()
				continue
			}
			go func(name string) {
				for l := range ch {
					select {
					case lines <- l:
					case <-ctx.Done():
						return
					}
					if !l.At.IsZero() {
						mu.Lock()
						sent[name] = l.At
						mu.Unlock()
					}
				}
				mu.Lock()
				delete(following, name) // it stopped; a new copy of that name is followed again
				mu.Unlock()
			}(c.Name)
		}
	}
	go func() {
		scan()
		tick := time.NewTicker(followScan)
		flush := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		defer flush.Stop()
		var batch []proto.LogLine
		size := 0
		// Room for the batch's own fields around its lines.
		budget := proto.LogBatchMaxBytes - 1024 - len(serviceID)
		flushNow := func() bool {
			if len(batch) == 0 {
				return true
			}
			err := send(proto.LogLines{ServiceID: serviceID, Lines: batch})
			batch, size = nil, 0
			return err == nil
		}
		for {
			select {
			case <-ctx.Done():
				return
			case l := <-lines:
				l = proto.CutLogLine(l)
				n := proto.LogLineSize(l) + 1 // and its comma
				if size+n > budget && !flushNow() {
					return
				}
				batch = append(batch, l)
				size += n
				if len(batch) < 100 {
					continue
				}
			case <-flush.C:
			case <-tick.C:
				scan()
				continue
			}
			if !flushNow() {
				return
			}
		}
	}()
	return cancel
}
