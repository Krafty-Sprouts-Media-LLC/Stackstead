package alerts

// The gate: when the control server itself is cut off, every server looks
// silent and every site looks down from here. So while it cannot reach the
// internet, and while most of a workspace's servers went silent in the same
// minute, the rules that judge from here (Site down, Server not reporting,
// Stopped, Crashing) wait. A cut over 10 minutes is told once, afterwards,
// to the installation's channels.

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Gate timings.
const (
	// ReconnectGrace is how long the rules keep waiting after the control
	// server is back, so helpers have time to reconnect.
	ReconnectGrace = 2 * time.Minute
	// toldAfter is how long a cut lasts before it is told.
	toldAfter = 10 * time.Minute
	// silentAfter is how long without a report counts as silent for the gate.
	silentAfter = 90 * time.Second
	// massSilenceServers is the fewest servers a workspace needs before
	// "most went silent at once" is read as the control server's problem.
	massSilenceServers = 3
	// massSilenceHold is the longest a mass silence holds the rules while
	// the control server itself reaches the internet: past it, the servers
	// really are down and are told.
	massSilenceHold = 10 * time.Minute
	// recheckFresh is how long one look at the control server's reach is
	// reused by checks that ask again.
	recheckFresh = 10 * time.Second
)

// probeAddresses are two well-known addresses the control server should
// always reach.
// Their IPv6 addresses too, for a control server with no IPv4 (#564).
var probeAddresses = []string{"1.1.1.1:443", "8.8.8.8:443", "[2606:4700:4700::1111]:443", "[2001:4860:4860::8888]:443"}

// stuckAfter is how long the gate may stay shut before it says so: a
// network that blocks the probe addresses would otherwise pause the rules
// that judge from here for good, with nobody told (#564).
const stuckAfter = 30 * time.Minute

// ReachesInternet reports whether either well-known address answers.
func ReachesInternet(ctx context.Context) bool {
	for _, a := range probeAddresses {
		d := net.Dialer{Timeout: 5 * time.Second}
		if c, err := d.DialContext(ctx, "tcp", a); err == nil {
			_ = c.Close()
			return true
		}
	}
	return false
}

// Gate says when the rules that judge from the control server may act.
type Gate struct {
	Pool  *pgxpool.Pool
	E     *Engine
	Probe func(ctx context.Context) bool // nil: ReachesInternet
	Now   func() time.Time

	mu        sync.Mutex
	cutSince  time.Time // zero while connected
	backSince time.Time // when the last cut ended
	held      map[uuid.UUID]bool
	heldSince map[uuid.UUID]time.Time // when each workspace's mass silence began
	probedAt  time.Time               // the last look at the control server's reach
	probedOK  bool
	stuck     bool // the "can't confirm its connection" alert is open
	reached   bool // a look since the start found it connected
}

func (g *Gate) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// Tick checks the control server's reach and each workspace's servers. Run
// it every minute, before the rules.
func (g *Gate) Tick(ctx context.Context) {
	now := g.now()
	g.observe(ctx, g.probe(ctx), now)
	held := g.massSilence(ctx, now)
	g.mu.Lock()
	g.held = held
	g.mu.Unlock()
}

func (g *Gate) probe(ctx context.Context) bool {
	if g.Probe == nil {
		return ReachesInternet(ctx)
	}
	return g.Probe(ctx)
}

// observe records one look at the control server's reach, and tells a cut
// over toldAfter once it ends.
func (g *Gate) observe(ctx context.Context, ok bool, now time.Time) {
	g.mu.Lock()
	g.probedAt, g.probedOK = now, ok
	var told *time.Time
	var raiseStuck, clearStuck bool
	switch {
	case !ok && g.cutSince.IsZero():
		g.cutSince = now
	case !ok && !g.stuck && now.Sub(g.cutSince) > stuckAfter:
		g.stuck, raiseStuck = true, true
	case ok && !g.cutSince.IsZero():
		if now.Sub(g.cutSince) > toldAfter {
			began := g.cutSince
			told = &began
		}
		g.cutSince, g.backSince = time.Time{}, now
		clearStuck, g.stuck = g.stuck, false
	}
	if ok && !g.reached {
		// An alert an earlier run left open ends with the first good look
		// (#2283).
		g.reached, clearStuck = true, true
	}
	since := g.cutSince
	g.mu.Unlock()
	if g.E == nil {
		return
	}
	if raiseStuck {
		g.raiseStuck(ctx, since)
	}
	if clearStuck {
		if err := g.E.Clear(ctx, nil, KindControlUnreached, installation); err != nil {
			g.E.logf("alerts: could not end the unreached alert: %v", err)
		}
	}
	if told != nil {
		g.tell(ctx, *told, now)
	}
}

// Recheck looks at the control server's reach now (or reuses a look from
// the last 10 seconds) and reports whether it is connected. A check about
// to call something down asks first, so a cut that began since the last
// Tick does not read as every site down.
func (g *Gate) Recheck(ctx context.Context) bool {
	if g == nil {
		return true
	}
	now := g.now()
	g.mu.Lock()
	fresh := !g.probedAt.IsZero() && !now.Before(g.probedAt) && now.Sub(g.probedAt) < recheckFresh
	ok := g.probedOK
	g.mu.Unlock()
	if !fresh {
		ok = g.probe(ctx)
		g.observe(ctx, ok, now)
	}
	return ok
}

// raiseStuck opens an alert while the control server has not reached the
// probe addresses for stuckAfter: either it is cut off (the alert waits to
// be sent), or its network blocks those addresses and the rules that judge
// from here are paused until it doesn't.
func (g *Gate) raiseStuck(ctx context.Context, since time.Time) {
	a := Alert{Kind: KindControlUnreached, SubjectKind: "installation", SubjectID: installation, Name: "Stackstead's control server", Severity: Outage,
		Title:   "Stackstead's control server can't confirm its connection",
		What:    "Since " + since.UTC().Format("2 Jan 15:04 UTC") + " it has not reached 1.1.1.1 or 8.8.8.8 (or their IPv6 addresses) on port 443.",
		Matters: "Until it does, the alerts that judge from here wait: Site down, check-ins, Server not reporting, Stopped and Crashing are paused, so they are never wrong because of the control server's own network.",
		Todo:    "If the control server is online, its network blocks those addresses: allow outbound port 443 to 1.1.1.1, 8.8.8.8, 2606:4700:4700::1111 and 2001:4860:4860::8888.",
		Link:    "/",
	}
	if err := g.E.Raise(ctx, a); err != nil {
		g.E.logf("alerts: could not raise the unreached alert: %v", err)
	}
}

// tell says once that the control server was cut off from began to back.
func (g *Gate) tell(ctx context.Context, began, back time.Time) {
	a := Alert{Kind: KindControlOffline, SubjectKind: "installation", SubjectID: installation, Name: "Stackstead's control server", Severity: Outage,
		Title: "Stackstead's control server lost its connection",
		What: "The control server could not reach the internet for " + Lasted(back.Sub(began)) + ", from " +
			began.UTC().Format("2 Jan 15:04") + " to " + back.UTC().Format("15:04 UTC") + ".",
		Matters: "While it was cut off it could not check your sites or send messages. Alerts that judge from here waited, so they would not be wrong.",
		Todo:    "Nothing to do now. If it happens often, check the control server's network.",
		Link:    "/",
	}
	if err := g.E.Notice(ctx, a, began); err != nil {
		g.E.logf("alerts: could not tell the lost connection: %v", err)
	}
}

// massSilence finds the workspaces where more than half of the servers
// (with at least massSilenceServers) went silent within the same minute.
func (g *Gate) massSilence(ctx context.Context, now time.Time) map[uuid.UUID]bool {
	held := map[uuid.UUID]bool{}
	if g.Pool == nil {
		return held
	}
	rows, err := g.Pool.Query(ctx, `select workspace_id, last_seen_at from servers
		where removed_at is null and last_seen_at is not null order by workspace_id, last_seen_at`)
	if err != nil {
		return held
	}
	defer rows.Close()
	seen := map[uuid.UUID][]time.Time{}
	for rows.Next() {
		var ws uuid.UUID
		var at time.Time
		if rows.Scan(&ws, &at) == nil {
			seen[ws] = append(seen[ws], at)
		}
	}
	for ws, times := range seen {
		if len(times) < massSilenceServers {
			continue
		}
		var silent []time.Time
		for _, at := range times {
			if now.Sub(at) > silentAfter {
				silent = append(silent, at)
			}
		}
		// The most silent servers whose last reports fall within one minute.
		best := 0
		for i := range silent {
			n := 0
			for j := range silent {
				if d := silent[j].Sub(silent[i]); d >= 0 && d <= time.Minute {
					n++
				}
			}
			best = max(best, n)
		}
		if best*2 > len(times) {
			held[ws] = true
		}
	}
	// A mass silence holds for at most massSilenceHold while the control
	// server itself is connected; then the servers are told as down.
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.heldSince == nil {
		g.heldSince = map[uuid.UUID]time.Time{}
	}
	for ws := range g.heldSince {
		if !held[ws] {
			delete(g.heldSince, ws)
		}
	}
	for ws := range held {
		since, ok := g.heldSince[ws]
		if !ok {
			g.heldSince[ws] = now
			continue
		}
		if g.cutSince.IsZero() && now.Sub(since) > massSilenceHold {
			delete(held, ws)
		}
	}
	return held
}

// Open reports whether the rules that judge from the control server may act
// for a workspace now: it is connected, has been for ReconnectGrace, and the
// workspace's servers did not mostly go silent at once.
func (g *Gate) Open(ws uuid.UUID) bool {
	if g == nil {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.cutSince.IsZero() {
		return false
	}
	if !g.backSince.IsZero() && g.now().Sub(g.backSince) < ReconnectGrace {
		return false
	}
	return !g.held[ws]
}

// Connected reports whether the control server reaches the internet now.
func (g *Gate) Connected() bool {
	if g == nil {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cutSince.IsZero()
}
