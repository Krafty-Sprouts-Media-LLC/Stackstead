// What the helper adds to each 15-second sample about the services it runs:
// the copies that died since the last sample, and each service's use with its
// copies summed. A copy that dies is replaced within seconds, so a death is
// recorded when it happens rather than read from the state afterwards.
package agent

import (
	"context"
	"slices"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ContainerStats is one reading of a copy's use (see proto.ContainerStats).
type ContainerStats = proto.ContainerStats

// maxDeaths bounds the deaths kept while none are taken.
const maxDeaths = 1000

// ioMark is a copy's byte totals at one reading, to turn totals into rates.
type ioMark struct {
	at                  time.Time
	rx, tx, read, write uint64
}

// died records that a copy of service stopped on its own.
func (r *Reconciler) died(c proto.ContainerState, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deaths = append(r.deaths, proto.Death{ServiceID: c.ServiceID, Container: c.Name, At: at, ExitCode: c.ExitCode})
	if len(r.deaths) > maxDeaths {
		r.deaths = r.deaths[len(r.deaths)-maxDeaths:]
	}
}

// noteRestarts records a death for each restart Docker made since the last
// look at a running copy. The first look only sets the baseline.
func (r *Reconciler) noteRestarts(cs []proto.ContainerState, at time.Time) {
	r.mu.Lock()
	seen := map[string]bool{}
	var deaths []proto.ContainerState
	for _, c := range cs {
		seen[c.Name] = true
		prev, ok := r.restarts[c.Name]
		r.restarts[c.Name] = c.Restarts
		for i := prev; ok && i < c.Restarts; i++ {
			if r.evented[c.Name] > 0 { // already recorded from Docker's events
				r.evented[c.Name]--
				continue
			}
			deaths = append(deaths, c)
		}
	}
	for name := range r.restarts {
		if !seen[name] {
			delete(r.restarts, name)
		}
	}
	for name := range r.evented {
		if !seen[name] {
			delete(r.evented, name)
		}
	}
	r.mu.Unlock()
	for _, c := range deaths {
		r.died(c, at)
	}
}

// Exited records a copy that stopped, as Docker's events told it: with the
// exit code Docker saw and its out-of-memory flag. The restart Docker makes
// after it (or the helper's replacing it) is then not counted again.
func (r *Reconciler) Exited(e docker.Exit) {
	if e.ServiceID == "" {
		return
	}
	r.mu.Lock()
	if r.evented == nil {
		r.evented = map[string]int{}
	}
	r.evented[e.Container]++
	r.deaths = append(r.deaths, proto.Death{ServiceID: e.ServiceID, Container: e.Container, At: e.At, ExitCode: e.ExitCode, OOMKilled: e.OOMKilled})
	if len(r.deaths) > maxDeaths {
		r.deaths = r.deaths[len(r.deaths)-maxDeaths:]
	}
	r.mu.Unlock()
}

// takeEvented reports whether a death of the container was already read
// from Docker's events, and uses it up.
func (r *Reconciler) takeEvented(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.evented[name] > 0 {
		r.evented[name]--
		return true
	}
	return false
}

// TakeDeaths returns the deaths recorded since the last call.
func (r *Reconciler) TakeDeaths() []proto.Death {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.deaths
	r.deaths = nil
	return d
}

// Containers reads every running copy's use and sums it per service. Network
// and disk rates are measured since the previous call; the first call has none.
func (r *Reconciler) Containers(ctx context.Context) []proto.ContainerSample {
	all, err := r.Driver.List(ctx, "")
	if err != nil {
		return nil
	}
	now := r.Now()
	byService := map[string]*proto.ContainerSample{}
	var order []string
	marks := map[string]ioMark{}
	for _, c := range all {
		if c.State != "running" || c.ServiceID == "" || isProxy(c.ServiceID) || c.ServiceID == BuilderName {
			continue
		}
		st, err := r.Driver.Stats(ctx, c.Name)
		if err != nil {
			continue
		}
		s := byService[c.ServiceID]
		if s == nil {
			s = &proto.ContainerSample{ServiceID: c.ServiceID}
			byService[c.ServiceID] = s
			order = append(order, c.ServiceID)
		}
		s.CPUPct += st.CPUPct
		s.MemBytes += st.MemBytes
		s.MemLimitBytes += st.MemLimitBytes
		m := ioMark{at: now, rx: st.NetRxBytes, tx: st.NetTxBytes, read: st.DiskReadBytes, write: st.DiskWriteBytes}
		marks[c.Name] = m
		r.mu.Lock()
		prev, ok := r.io[c.Name]
		r.mu.Unlock()
		if secs := m.at.Sub(prev.at).Seconds(); ok && secs > 0 {
			s.NetRxBps += rate(prev.rx, m.rx, secs)
			s.NetTxBps += rate(prev.tx, m.tx, secs)
			s.DiskReadBps += rate(prev.read, m.read, secs)
			s.DiskWriteBps += rate(prev.write, m.write, secs)
		}
	}
	r.mu.Lock()
	r.io = marks
	r.mu.Unlock()
	slices.Sort(order)
	out := make([]proto.ContainerSample, 0, len(order))
	for _, id := range order {
		out = append(out, *byService[id])
	}
	return out
}

// rate is bytes a second between two totals; a total that fell (the copy
// restarted) gives no rate.
func rate(from, to uint64, secs float64) uint64 {
	if to < from {
		return 0
	}
	return uint64(float64(to-from) / secs)
}
