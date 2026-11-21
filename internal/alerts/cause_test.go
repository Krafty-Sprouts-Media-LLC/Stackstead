// Tests for an alert's cause (design 2026-11-20-alert-cause): it is stored
// and goes into the message as one line; a known cause pointing to another
// open alert holds this one back until that one ends; a likely cause never
// does; and a cause never points back at itself.
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

func (w *world) texts() []string {
	w.rec.mu.Lock()
	defer w.rec.mu.Unlock()
	var out []string
	for _, m := range w.rec.sent {
		out = append(out, m.Subject+"\n"+m.Text())
	}
	return out
}

func oom() *alerts.Cause {
	at := time.Date(2026, 11, 18, 9, 52, 0, 0, time.UTC)
	return &alerts.Cause{Strength: alerts.Known, Text: "It ran out of memory (1 GB limit).", Short: "out of memory",
		Todo: "Give it more memory in its settings.", Facts: []alerts.Fact{{At: &at, Text: "Stopped by Docker for memory (exit 137)"}},
		Action: &alerts.CauseAction{Label: "Change its memory", Link: "/w/x/services/s/resources"}}
}

func TestCauseStoredAndInMessage(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	svc := uuid.New()
	a := w.alert(svc, "booking-api")
	a.Cause = oom()
	if err := w.e.Raise(ctx, a); err != nil {
		t.Fatal(err)
	}
	w.deliver(t)
	got := w.texts()
	if len(got) != 1 || !strings.Contains(got[0], "booking-api has no running copy.\n\nCause: It ran out of memory (1 GB limit).") ||
		!strings.Contains(got[0], "What to do: Give it more memory in its settings.") {
		t.Fatalf("sent %q", got)
	}
	var short, strength, todo string
	var facts int
	_ = w.pool.QueryRow(ctx, `select cause_short, cause_strength, todo, jsonb_array_length(cause_facts) from alerts where subject_id = $1`, svc).
		Scan(&short, &strength, &todo, &facts)
	if short != "out of memory" || strength != "known" || todo != "Give it more memory in its settings." || facts != 1 {
		t.Fatalf("stored %q %q %q %d", short, strength, todo, facts)
	}
}

func TestNoClearCauseSendsNoCauseLine(t *testing.T) {
	w := newWorld(t)
	a := w.alert(uuid.New(), "newsletter")
	a.Cause = &alerts.Cause{Strength: alerts.NoClear, Text: "Nothing Stackstead checks explains it.", Short: "no clear cause"}
	_ = w.e.Raise(context.Background(), a)
	w.deliver(t)
	if got := w.texts(); len(got) != 1 || strings.Contains(got[0], "Cause") || strings.Contains(got[0], "Nothing Stackstead checks") {
		t.Fatalf("sent %q", got)
	}
}

// server raises edge-01's silent alert and returns its id.
func (w *world) server(t *testing.T) (uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	srv := uuid.New()
	if err := w.e.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindServerSilent, SubjectKind: "server", SubjectID: srv, Name: "edge-01",
		Severity: alerts.Outage, Title: "Not reporting: edge-01", What: "edge-01 has not reported for 5 minutes."}); err != nil {
		t.Fatal(err)
	}
	id, ok := alerts.OpenID(ctx, w.pool, &w.ws, alerts.KindServerSilent, srv)
	if !ok {
		t.Fatal("no open server alert")
	}
	return srv, id
}

func byServer(id uuid.UUID, strength string) *alerts.Cause {
	return &alerts.Cause{Strength: strength, Text: "Its server, edge-01, stopped reporting.", Short: "edge-01 stopped reporting", CausedBy: &id}
}

func TestKnownCauseHoldsAlert(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	srv, sid := w.server(t)
	svc := uuid.New()
	a := w.alert(svc, "booking-api")
	a.Cause = byServer(sid, alerts.Known)
	if err := w.e.Raise(ctx, a); err != nil {
		t.Fatal(err)
	}
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Not reporting: edge-01" {
		t.Fatalf("sent %v, want the server's alert only", got)
	}
	var held int
	_ = w.pool.QueryRow(ctx, `select count(*) from activity where action = 'alert.held' and summary like 'Not sent: covered by edge-01''s alert%'`).Scan(&held)
	if held != 1 {
		t.Fatalf("%d held entries", held)
	}
	// edge-01 is back. booking-api's alert waits for its rule to look again
	// (with a cause worked out afresh); it still has no copy, so it is sent.
	w.now = w.now.Add(10 * time.Minute)
	if err := w.e.Clear(ctx, &w.ws, alerts.KindServerSilent, srv); err != nil {
		t.Fatal(err)
	}
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 2 {
		t.Fatalf("sent %v at the server's recovery, want only its back message", got)
	}
	again := w.alert(svc, "booking-api")
	again.Cause = &alerts.Cause{Strength: alerts.NoClear, Text: "Nothing Stackstead checks explains it.", Short: "no clear cause"}
	if err := w.e.Raise(ctx, again); err != nil {
		t.Fatal(err)
	}
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 3 || !strings.HasPrefix(got[2], "Stopped: booking-api") {
		t.Fatalf("sent %v, want the held alert when its rule looked again", got)
	}
	var stillHeld bool
	_ = w.pool.QueryRow(ctx, `select held from alerts where subject_id = $1`, svc).Scan(&stillHeld)
	if stillHeld {
		t.Fatal("the released alert is still marked held")
	}
}

func TestLikelyCauseNeverHolds(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	_, sid := w.server(t)
	a := w.alert(uuid.New(), "booking-api")
	a.Cause = byServer(sid, alerts.Likely)
	_ = w.e.Raise(ctx, a)
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 2 {
		t.Fatalf("sent %v, want both", got)
	}
}

func TestHeldAlertEndingFirstSendsNothing(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	srv, sid := w.server(t)
	svc := uuid.New()
	a := w.alert(svc, "booking-api")
	a.Cause = byServer(sid, alerts.Known)
	_ = w.e.Raise(ctx, a)
	w.now = w.now.Add(time.Minute)
	_ = w.e.Clear(ctx, &w.ws, alerts.KindStopped, svc)
	_ = w.e.Clear(ctx, &w.ws, alerts.KindServerSilent, srv)
	w.deliver(t)
	for _, s := range w.rec.subjects() {
		if strings.Contains(s, "booking-api") {
			t.Fatalf("sent %v: the held alert sent something", w.rec.subjects())
		}
	}
}

// A held alert that ends sends nothing, but Activity records it ended.
func TestHeldAlertEndingIsInActivity(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	_, sid := w.server(t)
	svc := uuid.New()
	a := w.alert(svc, "booking-api")
	a.Cause = byServer(sid, alerts.Known)
	_ = w.e.Raise(ctx, a)
	w.now = w.now.Add(time.Minute)
	_ = w.e.Clear(ctx, &w.ws, alerts.KindStopped, svc)
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from activity where action = 'alert.resolved' and target_id = $1`, svc.String()).Scan(&n)
	if n != 1 {
		t.Fatalf("alert.resolved entries for the held alert = %d, want 1", n)
	}
}

func TestCausedByNeverLoops(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	_, sid := w.server(t)
	svc := uuid.New()
	a := w.alert(svc, "booking-api")
	a.Cause = byServer(sid, alerts.Known)
	_ = w.e.Raise(ctx, a)
	held, _ := alerts.OpenID(ctx, w.pool, &w.ws, alerts.KindStopped, svc)
	// The server's alert raised again, pointing at the alert it holds: refused.
	again := alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindServerSilent, SubjectKind: "server", SubjectID: uuid.Nil, Name: "edge-01",
		Severity: alerts.Outage, Title: "Not reporting: edge-01", What: "edge-01 has not reported."}
	_ = w.pool.QueryRow(ctx, `select subject_id from alerts where id = $1`, sid).Scan(&again.SubjectID)
	again.Cause = &alerts.Cause{Strength: alerts.Known, Text: "x", Short: "x", CausedBy: &held}
	if err := w.e.Raise(ctx, again); err != nil {
		t.Fatal(err)
	}
	// And an alert pointing at itself.
	self := w.alert(uuid.New(), "shop-web")
	_ = w.e.Raise(ctx, self)
	selfID, _ := alerts.OpenID(ctx, w.pool, &w.ws, alerts.KindStopped, self.SubjectID)
	self.Cause = &alerts.Cause{Strength: alerts.Known, Text: "x", Short: "x", CausedBy: &selfID}
	_ = w.e.Raise(ctx, self)
	var loops int
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts where caused_by = id or (id = $1 and caused_by is not null) or (id = $2 and held)`, sid, selfID).Scan(&loops)
	if loops != 0 {
		t.Fatalf("%d alerts point back at themselves or what they hold", loops)
	}
}

// An alert that was sent and only pointed at its cause is not sent again
// when that cause ends (final review C2).
func TestNeverHeldNotResentWhenCauseEnds(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	svc := uuid.New()
	_ = w.e.Raise(ctx, w.alert(svc, "booking-api")) // sent before the server's alert
	srv, sid := w.server(t)
	a := w.alert(svc, "booking-api")
	a.Cause = byServer(sid, alerts.Known)
	_ = w.e.Raise(ctx, a)
	w.now = w.now.Add(10 * time.Minute)
	_ = w.e.Clear(ctx, &w.ws, alerts.KindServerSilent, srv)
	w.deliver(t)
	n := 0
	for _, s := range w.rec.subjects() {
		if strings.HasPrefix(s, "Stopped: booking-api") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("sent %v: booking-api's alert went out %d times", w.rec.subjects(), n)
	}
}

// A held alert quieted by someone stays quiet when its cause ends (I4).
func TestReleasedWhileQuietSendsNothing(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	srv, sid := w.server(t)
	svc := uuid.New()
	a := w.alert(svc, "booking-api")
	a.Cause = byServer(sid, alerts.Known)
	_ = w.e.Raise(ctx, a)
	_, _ = w.pool.Exec(ctx, `update alerts set snoozed_till_resolved = true where subject_id = $1`, svc)
	_ = w.e.Clear(ctx, &w.ws, alerts.KindServerSilent, srv)
	_ = w.e.Raise(ctx, w.alert(svc, "booking-api"))
	w.deliver(t)
	for _, s := range w.rec.subjects() {
		if strings.HasPrefix(s, "Stopped: booking-api") {
			t.Fatalf("sent %v: a quiet alert was sent", w.rec.subjects())
		}
	}
}

// A one-off alert (a failed run is raised once) is sent when its cause
// ends, as nothing raises it again.
func TestHeldRunFailedSentWhenCauseEnds(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	srv, sid := w.server(t)
	svc := uuid.New()
	a := alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindRunFailed, SubjectKind: "service", SubjectID: svc, Name: "nightly",
		Severity: alerts.Action, Title: "Scheduled run failed: nightly", What: "The run failed.", Cause: byServer(sid, alerts.Known)}
	_ = w.e.Raise(ctx, a)
	w.deliver(t) // the server's alert goes out; the run's is held
	_ = w.e.Clear(ctx, &w.ws, alerts.KindServerSilent, srv)
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 3 || got[2] != "Scheduled run failed: nightly" {
		t.Fatalf("sent %v", got)
	}
}
