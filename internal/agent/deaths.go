// What the helper adds to each 15-second sample about the services it runs:
// the copies that died since the last sample, and each service's use with its
// copies summed. A copy that dies is replaced within seconds, so a death is
// recorded when it happens rather than read from the state afterwards.
package agent

import (
	"context"
	"slices"
	"sync"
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

// exitInfo is how a copy last ended, as Docker's events told it.
type exitInfo struct {
	code int
	oom  bool
	at   time.Time
}

// exitFresh is how long an event's exit stays the explanation of a death
// found afterwards (a restart count rising, a copy found stopped).
const exitFresh = 2 * time.Minute

// died records that a copy of service stopped on its own, with the exit
// code and out-of-memory flag from Docker's events when they came just
// before; otherwise the code Docker still shows, which a copy Docker
// already restarted no longer has (stopped is false: it is running again).
func (r *Reconciler) died(c proto.ContainerState, at time.Time, stopped bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := proto.Death{ServiceID: c.ServiceID, Container: c.Name, At: at, ExitCode: c.ExitCode, ExitUnknown: !stopped}
	es := slices.DeleteFunc(r.exits[c.Name], func(e exitInfo) bool { return at.Sub(e.at) >= exitFresh || e.at.Sub(at) >= exitFresh })
	if len(es) > 0 {
		// A restart takes the oldest exit no death took yet, so several in a
		// row each keep their own time; a copy found stopped, the last.
		e, rest := es[0], es[1:]
		if stopped {
			e, rest = es[len(es)-1], nil
		}
		d.ExitCode, d.OOMKilled, d.At, d.ExitUnknown = e.code, e.oom, e.at, false
		es = rest
	}
	if len(es) > 0 {
		r.exits[c.Name] = es
	} else {
		delete(r.exits, c.Name)
	}
	r.deaths = append(r.deaths, d)
	if len(r.deaths) > maxDeaths {
		r.deaths = r.deaths[len(r.deaths)-maxDeaths:]
	}
}

// stopOnPurpose stops a copy Stackstead itself means to stop (a deploy's
// clean-up or switch, a restore). The copy is marked first, so that if it is
// found stopped before it is removed, it is not counted as a crash (#1052).
func (r *Reconciler) stopOnPurpose(ctx context.Context, name string, grace time.Duration) error {
	r.mu.Lock()
	if r.ownStops == nil {
		r.ownStops = map[string]bool{}
	}
	r.ownStops[name] = true
	r.mu.Unlock()
	return r.Driver.Stop(ctx, name, grace)
}

// takeOwnStop says whether Stackstead stopped the copy on purpose, and
// forgets the mark.
func (r *Reconciler) takeOwnStop(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	ok := r.ownStops[name]
	delete(r.ownStops, name)
	return ok
}

// noteRestarts records a death for each restart Docker made since the last
// look at a running copy. The first look at a copy made before this helper
// started only sets the baseline: the helper before it reported those. One
// made since counts from its start, so a copy that crashes several times in
// its first seconds is not missed (#2461).
func (r *Reconciler) noteRestarts(cs []proto.ContainerState, at time.Time) {
	r.mu.Lock()
	seen := map[string]bool{}
	var deaths []proto.ContainerState
	for _, c := range cs {
		seen[c.Name] = true
		prev, ok := r.restarts[c.Name]
		if !ok && c.CreatedAt.After(r.began) {
			ok = true
		}
		r.restarts[c.Name] = c.Restarts
		for i := prev; ok && i < c.Restarts; i++ {
			deaths = append(deaths, c)
		}
	}
	for name := range r.restarts {
		if !seen[name] {
			delete(r.restarts, name)
		}
	}
	r.mu.Unlock()
	for i, c := range deaths {
		// Stored by part, copy and time: two found at one look are not one.
		r.died(c, at.Add(time.Duration(i)*time.Millisecond), false)
	}
}

// Exited keeps how a copy ended, as Docker's events told it: the exit code
// Docker saw and its out-of-memory flag. It records no death by itself: a
// copy the helper or a run stopped on purpose also ends. A death found the
// usual way just after (a restart, a copy found stopped) takes it.
func (r *Reconciler) Exited(e docker.Exit) {
	if e.ServiceID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.exits == nil {
		r.exits = map[string][]exitInfo{}
	}
	for name, xs := range r.exits { // forget what no death took
		if xs = slices.DeleteFunc(xs, func(x exitInfo) bool { return e.At.Sub(x.at) > exitFresh }); len(xs) > 0 {
			r.exits[name] = xs
		} else {
			delete(r.exits, name)
		}
	}
	r.exits[e.Container] = append(r.exits[e.Container], exitInfo{code: e.ExitCode, oom: e.OOMKilled, at: e.At})
}

// TakeDeaths returns the deaths recorded since the last call.
func (r *Reconciler) TakeDeaths() []proto.Death {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.deaths
	r.deaths = nil
	return d
}

// StatsAtOnce is how many copies are read side by side: Docker takes a second
// or two for each, so one by one a full server took over a minute (#2464).
const StatsAtOnce = 8

// reading is one copy's use, or why it could not be read.
type reading struct {
	st  proto.ContainerStats
	err error
}

// readAll reads every running copy of a service, StatsAtOnce at a time.
func (r *Reconciler) readAll(ctx context.Context, all []proto.ContainerState) map[string]reading {
	out := map[string]reading{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, StatsAtOnce)
	for _, c := range all {
		if c.State != "running" || c.ServiceID == "" {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			st, err := r.Driver.Stats(ctx, c.Name)
			mu.Lock()
			out[c.Name] = reading{st, err}
			mu.Unlock()
		})
	}
	wg.Wait()
	return out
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
	running := 0
	var own []proto.OwnPart // the proxy's and the builder's, for OwnUse (#781)
	read := r.readAll(ctx, all)
	for _, c := range all {
		if c.State == "running" {
			running++
		}
		if c.State != "running" || c.ServiceID == "" {
			continue
		}
		st, err := read[c.Name].st, read[c.Name].err
		if err != nil {
			// Not read: its interval's peak is still a measured peak of this run; it is
			// sent as a final rather than lost, and the next interval starts fresh.
			if p := r.OOM.TakePeak(c.Name, c.StartedAt); p > 0 {
				r.addFinals([]proto.PeakFinal{{ServiceID: c.ServiceID, Name: c.Name, StartedAt: c.StartedAt, PeakBytes: p}})
			}
			continue
		}
		if isProxy(c.ServiceID) || c.ServiceID == BuilderName {
			name := "proxy"
			if c.ServiceID == BuilderName {
				name = "builder"
			}
			if st.MemBytes >= 0 {
				own = append(own, proto.OwnPart{Name: name, MemBytes: uint64(st.MemBytes)})
			}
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
		if st.MemBytes >= 0 && !c.StartedAt.IsZero() {
			// Its highest working set since the last sample, where the watch could read it (#1795).
			s.Copies = append(s.Copies, proto.CopyMem{Name: c.Name, StartedAt: c.StartedAt, MemBytes: st.MemBytes, MemLimitBytes: st.MemLimitBytes,
				PeakBytes: r.OOM.TakePeak(c.Name, c.StartedAt)})
		}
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
	r.addFinals(r.OOM.TakeFinals()) // runs that ended since the last sample (#1795)
	r.mu.Lock()
	r.io = marks
	r.ownContainers = own
	r.copies = running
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

// addFinals keeps the last peaks of runs that ended until the next sample sends them.
func (r *Reconciler) addFinals(fs []proto.PeakFinal) {
	if len(fs) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finals = append(r.finals, fs...)
	if len(r.finals) > 200 {
		r.finals = r.finals[len(r.finals)-200:]
	}
}

// PeakFinals returns the last peaks of runs that ended since the last call (#1795).
func (r *Reconciler) PeakFinals() []proto.PeakFinal {
	r.mu.Lock()
	defer r.mu.Unlock()
	f := r.finals
	r.finals = nil
	return f
}
