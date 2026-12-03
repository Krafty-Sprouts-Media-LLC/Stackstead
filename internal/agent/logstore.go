// The service output each helper keeps on its own server, so it can be
// searched later. The keeping itself is internal/logkeep's (shared with the
// control server's own log, #880); here the helper follows every running
// copy into it.
package agent

import (
	"context"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// LogRoot is where services' output is kept on a server.
const LogRoot = "/var/lib/stackstead/logs"

// LogKeep is how long kept output stays.
const LogKeep = logkeep.Keep

// LogStore keeps service output in day files (internal/logkeep).
type LogStore = logkeep.Store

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
