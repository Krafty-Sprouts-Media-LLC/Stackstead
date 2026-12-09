// Rolling a new helper version out: one server first; once it is back with
// the new version, up to a quarter of the servers at a time. A server whose
// update fails is skipped; a second failure stops the rollout until an
// instance admin resumes it. Only a helper that was sent an update can
// report on it (#110). Helpers that cannot run
// apps (Phase 1 helpers) are left for their owners to reinstall.
package fleet

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// HelperInfo is a connected helper, as the rollout sees it.
type HelperInfo struct {
	ID      uuid.UUID
	Version string
	Arch    string
	Level   int
	// Host is the name the helper connected to (empty when it connected by IP).
	Host string
}

// RolloutStatus is how a rollout is going.
type RolloutStatus struct {
	Target  string `json:"target"`
	Updated int    `json:"updated"`
	Total   int    `json:"total"`
	Waiting int    `json:"waiting"`
	Stopped bool   `json:"stopped"`
	Paused  bool   `json:"paused"`
	Reason  string `json:"reason,omitempty"`
	// Failed is how many servers could not update (skipped until a resume);
	// LastFailure says why the last one could not.
	Failed      int    `json:"failed,omitempty"`
	LastFailure string `json:"lastFailure,omitempty"`
	// Held is how many servers keep their version while a move holds them
	// (#1601): they are tried again later, and are neither waiting nor failed.
	Held int `json:"held,omitempty"`
}

// Rollout decides which helpers get the new version, and when.
type Rollout struct {
	Target func() (version string, sums map[string]string) // per architecture
	URL    func(arch string) string
	// URLOn, when set, gives the download address on the host a helper is
	// connected to, or "" to use URL. A helper that never moved to a new
	// control address keeps downloading through the one it uses (issue 882).
	URLOn   func(host, arch string) string
	Helpers func() []HelperInfo
	Send    func(id uuid.UUID, u proto.Update) error
	Now     func() time.Time
	// Record, when set, writes each update a helper put in place to the
	// server's Activity, so an alert about the server can say it began
	// after the update.
	Record func(id uuid.UUID, version string)

	mu          sync.Mutex
	pending     map[uuid.UUID]time.Time // sent, not back yet
	proven      bool                    // the first one came back with the new version
	failed      map[uuid.UUID]string    // could not update, skipped until a resume
	held        map[uuid.UUID]time.Time // kept its version for now (a move), tried again after HeldRetry
	lastFailure string
	stopped     string
	paused      bool
}

// UpdateWait is how long a helper has to come back with the new version.
const UpdateWait = 5 * time.Minute

// HeldRetry is how long a server that kept its version for a move waits
// before it is sent the update again (#1601).
const HeldRetry = 10 * time.Minute

// StopAfterFailures is how many servers may fail to update before the
// rollout stops: one is that server's problem (or a helper lying about it),
// more is likely the new version's.
const StopAfterFailures = 2

func (r *Rollout) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// Step sends the next updates, if it is time.
func (r *Rollout) Step() {
	version, sums := r.Target()
	if version == "" || version == "dev" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pending == nil {
		r.pending = map[uuid.UUID]time.Time{}
	}
	if r.stopped != "" || r.paused {
		return
	}
	helpers := r.Helpers()
	for _, h := range helpers {
		if _, ok := r.pending[h.ID]; ok && h.Version == version {
			r.proven = true // back with the new version: the only proof (#110)
			delete(r.pending, h.ID)
		}
	}
	// A server not back in time is one failure, connected or not: one that
	// stays silent or goes away for good cannot hold every update (#1080).
	for id, sent := range r.pending {
		if r.now().Sub(sent) > UpdateWait {
			delete(r.pending, id)
			r.fail(id, "did not come back with "+version+" within 5 minutes")
		}
	}
	if r.stopped != "" {
		return
	}
	var behind []HelperInfo
	for _, h := range helpers {
		if h.Version == version {
			continue
		}
		if _, ok := r.failed[h.ID]; ok {
			continue
		}
		if _, ok := r.pending[h.ID]; ok {
			continue
		}
		if t, ok := r.held[h.ID]; ok && r.now().Sub(t) < HeldRetry {
			continue
		}
		if h.Level >= proto.ProtocolLevel && sums[h.Arch] != "" {
			behind = append(behind, h)
		}
	}
	if len(r.pending) > 0 {
		return // wait for the ones on their way
	}
	batch := 1
	if r.proven {
		batch = max(1, (len(helpers)+3)/4)
	}
	for _, h := range behind[:min(batch, len(behind))] {
		url := ""
		if r.URLOn != nil && h.Host != "" {
			url = r.URLOn(h.Host, h.Arch)
		}
		if url == "" {
			url = r.URL(h.Arch)
		}
		if err := r.Send(h.ID, proto.Update{Version: version, URL: url, SHA256: sums[h.Arch]}); err != nil {
			continue
		}
		r.pending[h.ID] = r.now()
	}
}

// Result takes a helper's report on its update. Only a helper waiting for
// an update is heard (#110); a success proves nothing until the server is
// back with the new version (Step sees that).
func (r *Rollout) Result(id uuid.UUID, res proto.UpdateResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.pending[id]; !ok {
		return
	}
	if res.OK {
		// Recorded once the helper has the new version in place, not when
		// it is sent: a held server is sent it again and again (#1601).
		if r.Record != nil {
			r.Record(id, res.Version)
		}
		return
	}
	delete(r.pending, id)
	if res.Held {
		// Not the version's fault: the server is tried again later (#1601).
		if r.held == nil {
			r.held = map[uuid.UUID]time.Time{}
		}
		r.held[id] = r.now()
		return
	}
	r.fail(id, cleanReason(res.Message))
}

// fail skips a server that could not update, and stops the rollout at
// StopAfterFailures. Called with r.mu held.
func (r *Rollout) fail(id uuid.UUID, why string) {
	if r.failed == nil {
		r.failed = map[uuid.UUID]string{}
	}
	r.failed[id] = why
	r.lastFailure = why
	if len(r.failed) >= StopAfterFailures {
		r.stopped = fmt.Sprintf("%d servers could not update; the last: %s", len(r.failed), why)
	}
}

// cleanReason keeps a helper's message to one short line of printable text:
// it is shown to instance admins.
func cleanReason(s string) string {
	s = strings.Map(func(c rune) rune {
		if unicode.IsPrint(c) {
			return c
		}
		return ' '
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "no reason given"
	}
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "…"
	}
	return s
}

// Pause and Resume let an instance admin hold the rollout (Resume also
// clears a stop after a failure).
func (r *Rollout) Pause() { r.mu.Lock(); r.paused = true; r.mu.Unlock() }

// Resume continues a paused or stopped rollout.
func (r *Rollout) Resume() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.paused, r.stopped = false, ""
	r.pending = map[uuid.UUID]time.Time{}
	r.failed, r.lastFailure, r.held = nil, "", nil
}

// Status says how the rollout is going.
func (r *Rollout) Status() RolloutStatus {
	version, _ := r.Target()
	r.mu.Lock()
	defer r.mu.Unlock()
	s := RolloutStatus{Target: version, Stopped: r.stopped != "", Paused: r.paused, Reason: r.stopped, Waiting: len(r.pending),
		Failed: len(r.failed), LastFailure: r.lastFailure}
	for _, h := range r.Helpers() {
		s.Total++
		if h.Version == version {
			s.Updated++
		} else if _, ok := r.held[h.ID]; ok {
			s.Held++
		}
	}
	return s
}

// Run steps the rollout every 30 seconds until stop is closed.
func (r *Rollout) Run(stop <-chan struct{}) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		r.Step()
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

// RegisterRolloutActions adds fleet.update.pause and fleet.update.resume,
// for instance admins.
func RegisterRolloutActions(reg *actions.Registry, r *Rollout) {
	for _, a := range []struct {
		name, summary string
		run           func()
	}{
		{"fleet.update.pause", "Paused helper updates", r.Pause},
		{"fleet.update.resume", "Resumed helper updates", r.Resume},
	} {
		a := a
		reg.Register(actions.Definition{
			Name: a.name, Risk: actions.RiskMedium, InstanceLevel: true,
			Run: func(context.Context, pgx.Tx, actions.Call) (actions.Result, error) {
				return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{Summary: a.summary, TargetKind: "instance"},
					AfterCommit: a.run}, nil
			},
		})
	}
}

// RecordUpdates is a Rollout.Record that writes "Updated the helper to
// v0.4.0" to the server's Activity (design 2026-11-20-alert-cause, 7.6).
func RecordUpdates(pool *pgxpool.Pool, logf func(string, ...any)) func(uuid.UUID, string) {
	return func(id uuid.UUID, version string) {
		// Called under the rollout's lock: a slow database must not hold it.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var ws *uuid.UUID
		var name string
		if err := pool.QueryRow(ctx, `select workspace_id, name from servers where id = $1`, id).Scan(&ws, &name); err != nil {
			return
		}
		if err := activity.Insert(ctx, pool, activity.Entry{WorkspaceID: ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "helper.update",
			TargetKind: "server", TargetID: id.String(), Summary: "Updated the helper on " + name + " to " + version + "."}); err != nil && logf != nil {
			logf("fleet: could not record a helper update: %v", err)
		}
	}
}
