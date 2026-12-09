// Tests for rolling a new helper version out in stages.
package fleet_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type rolloutWorld struct {
	helpers map[uuid.UUID]*fleet.HelperInfo
	sent    []uuid.UUID
}

func newWorld(n int) *rolloutWorld {
	w := &rolloutWorld{helpers: map[uuid.UUID]*fleet.HelperInfo{}}
	for range n {
		id := uuid.New()
		w.helpers[id] = &fleet.HelperInfo{ID: id, Version: "v0.1.0", Arch: "amd64", Level: 2}
	}
	return w
}

func (w *rolloutWorld) rollout() *fleet.Rollout {
	return &fleet.Rollout{
		Target: func() (string, map[string]string) { return "v0.2.0", map[string]string{"amd64": "abc"} },
		URL:    func(arch string) string { return "https://c.example:7443/downloads/agent/linux/" + arch },
		Helpers: func() []fleet.HelperInfo {
			var out []fleet.HelperInfo
			for _, h := range w.helpers {
				out = append(out, *h)
			}
			return out
		},
		Send: func(id uuid.UUID, u proto.Update) error { w.sent = append(w.sent, id); return nil },
	}
}

// upgrade pretends the helpers sent an update came back with the new version.
func (w *rolloutWorld) upgrade(r *fleet.Rollout) {
	for _, id := range w.sent {
		w.helpers[id].Version = "v0.2.0"
		r.Result(id, proto.UpdateResult{Version: "v0.2.0", OK: true})
	}
	w.sent = nil
}

func TestRollout_OneThenQuarter(t *testing.T) {
	w := newWorld(9)
	r := w.rollout()
	r.Step()
	if len(w.sent) != 1 {
		t.Fatalf("first step sent %d updates, want 1", len(w.sent))
	}
	r.Step() // still waiting for the first one
	if len(w.sent) != 1 {
		t.Fatalf("sent more before the first came back: %d", len(w.sent))
	}
	w.upgrade(r)
	r.Step()
	if len(w.sent) != 3 { // a quarter of 9, rounded up
		t.Fatalf("second step sent %d, want 3", len(w.sent))
	}
	w.upgrade(r)
	r.Step()
	w.upgrade(r)
	r.Step()
	w.upgrade(r)
	r.Step()
	for _, h := range w.helpers {
		if h.Version != "v0.2.0" {
			t.Fatalf("a helper was left behind: %+v", h)
		}
	}
	if s := r.Status(); s.Updated != 9 || s.Stopped {
		t.Fatalf("status = %+v", s)
	}
}

func TestRollout_StopsOnFailure(t *testing.T) {
	w := newWorld(5)
	r := w.rollout()
	r.Step()
	first := w.sent[0]
	r.Result(first, proto.UpdateResult{Version: "v0.2.0", OK: false, Message: "checksum mismatch"})
	// One failure stays with that server (#110): it is skipped, and the
	// next server is tried, so one helper cannot stop every update.
	w.sent = nil
	r.Step()
	if len(w.sent) != 1 || w.sent[0] == first || r.Status().Stopped {
		t.Fatalf("after one failure: sent %v, status %+v", w.sent, r.Status())
	}
	r.Result(w.sent[0], proto.UpdateResult{Version: "v0.2.0", OK: false, Message: "no space left"})
	w.sent = nil
	r.Step()
	if len(w.sent) != 0 || !r.Status().Stopped || !strings.Contains(r.Status().Reason, "2 servers could not update") {
		t.Fatalf("after a second failure: sent %d, status %+v", len(w.sent), r.Status())
	}
	r.Resume()
	r.Step()
	if len(w.sent) != 1 {
		t.Fatalf("after resuming, sent %d", len(w.sent))
	}
	// Paused: nothing goes out.
	r.Pause()
	w.sent = nil
	w.upgrade(r)
	r.Step()
	if len(w.sent) != 0 {
		t.Fatal("updates went out while paused")
	}
	// Old helpers that do not run apps (level below 2) are left alone.
	w2 := newWorld(1)
	for _, h := range w2.helpers {
		h.Level = 0
	}
	r2 := w2.rollout()
	r2.Step()
	if len(w2.sent) != 0 {
		t.Fatal("a Phase 1 helper was sent an update it cannot understand")
	}
}

// Each update sent is recorded, so an alert about the server can say it
// began after its helper was updated.
func TestHelperUpdateWritesActivity(t *testing.T) {
	w := newWorld(3)
	r := w.rollout()
	type rec struct {
		id      uuid.UUID
		version string
	}
	var got []rec
	r.Record = func(id uuid.UUID, version string) { got = append(got, rec{id, version}) }
	r.Step()
	if len(got) != 0 {
		t.Fatalf("recorded %+v before the helper answered", got)
	}
	// A held server is not updated, however often it is sent the update (#1601).
	r.Result(w.sent[0], proto.UpdateResult{Version: "v0.2.0", Held: true, Message: "A move holds this server."})
	if len(got) != 0 {
		t.Fatalf("recorded %+v for a held server", got)
	}
	w.sent = nil
	r.Step()
	r.Result(w.sent[0], proto.UpdateResult{Version: "v0.2.0", OK: true, Message: "updated; restarting"})
	if len(got) != 1 || got[0].id != w.sent[0] || got[0].version != "v0.2.0" {
		t.Fatalf("recorded %+v for sent %v", got, w.sent)
	}
}

// A helper that never moved to the control server's new address is sent its
// update through the address it already uses (issue 882).
func TestRollout_UpdateUsesTheAddressTheHelperConnectedOn(t *testing.T) {
	sentTo := func(host string) string {
		var url string
		id := uuid.New()
		r := &fleet.Rollout{
			Target: func() (string, map[string]string) { return "v0.2.0", map[string]string{"amd64": "abc"} },
			URL:    func(arch string) string { return "https://panel.example.com:7443/downloads/agent/linux/" + arch },
			URLOn: func(host, arch string) string {
				if host == "old.example.net" {
					return "https://old.example.net:7443/downloads/agent/linux/" + arch
				}
				return ""
			},
			Helpers: func() []fleet.HelperInfo {
				return []fleet.HelperInfo{{ID: id, Version: "v0.1.0", Arch: "amd64", Level: 2, Host: host}}
			},
			Send: func(_ uuid.UUID, u proto.Update) error { url = u.URL; return nil },
		}
		r.Step()
		return url
	}
	if got := sentTo("old.example.net"); got != "https://old.example.net:7443/downloads/agent/linux/amd64" {
		t.Fatalf("a helper on the old address was sent %q", got)
	}
	if got := sentTo("panel.example.com"); got != "https://panel.example.com:7443/downloads/agent/linux/amd64" {
		t.Fatalf("a helper on the new address was sent %q", got)
	}
	if got := sentTo(""); got != "https://panel.example.com:7443/downloads/agent/linux/amd64" {
		t.Fatalf("a helper connected by IP was sent %q", got)
	}
}

// #110: only a helper that was sent an update can report on it.
func TestRollout_IgnoresReportsFromHelpersNotUpdating(t *testing.T) {
	w := newWorld(9)
	r := w.rollout()
	stranger := uuid.New()
	for i := 0; i < 3; i++ {
		r.Result(stranger, proto.UpdateResult{Version: "v0.2.0", OK: false, Message: "fake"})
	}
	r.Result(stranger, proto.UpdateResult{Version: "v0.2.0", OK: true})
	r.Step()
	if s := r.Status(); s.Stopped || len(w.sent) != 1 {
		t.Fatalf("a stranger's reports changed the rollout: sent %d, %+v", len(w.sent), s)
	}
	// A server not waiting for an update cannot report either.
	var idle uuid.UUID
	for id := range w.helpers {
		if id != w.sent[0] {
			idle = id
			break
		}
	}
	r.Result(idle, proto.UpdateResult{Version: "v0.2.0", OK: false, Message: "fake"})
	r.Result(idle, proto.UpdateResult{Version: "v0.2.0", OK: false, Message: "fake"})
	if r.Status().Stopped {
		t.Fatal("a server that was sent nothing stopped the rollout")
	}
}

// #110: the first stage counts as done only when its server is back with the
// new version, not when a helper says so.
func TestRollout_FirstStageProvenByTheServerComingBack(t *testing.T) {
	w := newWorld(9)
	r := w.rollout()
	r.Step()
	trial := w.sent[0]
	w.sent = nil
	r.Step()
	if len(w.sent) != 0 {
		t.Fatalf("moved on before the first server came back: %d", len(w.sent))
	}
	w.helpers[trial].Version = "v0.2.0" // back, with no report at all
	r.Step()
	if len(w.sent) != 3 {
		t.Fatalf("second stage sent %d, want 3", len(w.sent))
	}
}

func TestRollout_ReasonIsCleaned(t *testing.T) {
	w := newWorld(3)
	r := w.rollout()
	for i := 0; i < 2; i++ {
		w.sent = nil
		r.Step()
		r.Result(w.sent[0], proto.UpdateResult{Version: "v0.2.0", OK: false, Message: "bad\x1b[31m\nline " + strings.Repeat("x", 500)})
	}
	reason := r.Status().Reason
	if strings.ContainsAny(reason, "\x1b\n") || len(reason) > 300 {
		t.Fatalf("reason not cleaned (%d bytes): %q", len(reason), reason)
	}
}

// #1080 review: a server that does not come back in time is one failure, not
// a stop: one helper cannot stop updates for everyone by staying silent, or
// by going away for good.
func TestRollout_SilentOrGoneServerIsOneFailure(t *testing.T) {
	for _, gone := range []bool{false, true} {
		w := newWorld(5)
		r := w.rollout()
		now := time.Now()
		r.Now = func() time.Time { return now }
		r.Step()
		trial := w.sent[0]
		if gone {
			delete(w.helpers, trial) // disconnected, never seen again
		}
		now = now.Add(fleet.UpdateWait + time.Second)
		w.sent = nil
		r.Step()
		s := r.Status()
		if s.Stopped || len(w.sent) != 1 || w.sent[0] == trial || s.Failed != 1 || !strings.Contains(s.LastFailure, "within 5 minutes") {
			t.Fatalf("gone=%v: sent %v, status %+v", gone, w.sent, s)
		}
	}
}

// #1080 review: a single failure shows in the status.
func TestRollout_StatusShowsFailures(t *testing.T) {
	w := newWorld(3)
	r := w.rollout()
	r.Step()
	r.Result(w.sent[0], proto.UpdateResult{Version: "v0.2.0", OK: false, Message: "disk full"})
	if s := r.Status(); s.Failed != 1 || s.LastFailure != "disk full" || s.Stopped {
		t.Fatalf("status = %+v", s)
	}
}

// TestRollout_HeldServerIsTriedAgainLater: a server that keeps its version
// because a move holds it is not a failure: the rollout goes on without it
// and sends it the update again after HeldRetry (#1601).
func TestRollout_HeldServerIsTriedAgainLater(t *testing.T) {
	w := newWorld(3)
	now := time.Now()
	r := w.rollout()
	r.Now = func() time.Time { return now }
	held := func() uuid.UUID {
		r.Step()
		if len(w.sent) != 1 {
			t.Fatalf("sent %d updates, want 1", len(w.sent))
		}
		id := w.sent[0]
		w.sent = nil
		r.Result(id, proto.UpdateResult{Version: "v0.2.0", Message: "A move holds this server.", Held: true})
		return id
	}
	a, b := held(), held()
	if a == b {
		t.Fatal("the held server was sent the update again at once")
	}
	if s := r.Status(); s.Stopped || s.Failed != 0 {
		t.Fatalf("two held servers stopped the rollout: %+v", s)
	}
	// Status says how many a move holds, so Updated < Total is explained (#1607).
	if s := r.Status(); s.Held != 2 || s.Waiting != 0 {
		t.Fatalf("status = %+v, want 2 held and none waiting", s)
	}
	r.Step()
	for _, id := range w.sent {
		if id == a || id == b {
			t.Fatal("a held server was sent the update before HeldRetry")
		}
	}
	w.upgrade(r)
	now = now.Add(fleet.HeldRetry + time.Second)
	r.Step()
	if len(w.sent) == 0 {
		t.Fatal("the held servers were never tried again")
	}
}
