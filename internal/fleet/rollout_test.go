// Tests for rolling a new helper version out in stages.
package fleet_test

import (
	"testing"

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
	failed := w.sent[0]
	r.Result(failed, proto.UpdateResult{Version: "v0.2.0", OK: false, Message: "checksum mismatch"})
	w.sent = nil
	r.Step()
	if len(w.sent) != 0 || !r.Status().Stopped || r.Status().Reason == "" {
		t.Fatalf("after a failure: sent %d, status %+v", len(w.sent), r.Status())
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
