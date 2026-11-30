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

// FollowLogs sends a service's output with send until the returned stop is called.
func (r *Reconciler) FollowLogs(ctx context.Context, serviceID string, send func(proto.LogLines) error) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	lines := make(chan proto.LogLine, 256)
	var mu sync.Mutex
	following := map[string]bool{}
	since := time.Now().Add(-15 * time.Minute)
	scan := func() {
		list, err := r.Driver.List(ctx, serviceID)
		if err != nil {
			return
		}
		for _, c := range list {
			mu.Lock()
			seen := following[c.Name]
			following[c.Name] = true
			mu.Unlock()
			if seen || c.State != "running" {
				continue
			}
			ch, err := r.Driver.Logs(ctx, c.Name, since, true)
			if err != nil {
				continue
			}
			go func(name string) {
				for l := range ch {
					select {
					case lines <- l:
					case <-ctx.Done():
						return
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
		tick := time.NewTicker(10 * time.Second)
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
