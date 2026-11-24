// Tests for quiet hours: the window crosses midnight and the nights clocks
// change; Tell me today waits for its end and Wake me does not; what waited
// goes out as one morning message per recipient; and a problem that opened
// and ended in the night sends nothing at all.
package notify_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestQuietWindowAcrossMidnightAndDST(t *testing.T) {
	london, _ := time.LoadLocation("Europe/London")
	z := notify.Quiet{On: true, From: "23:00", Until: "07:00", Zone: "Europe/London"}
	for _, day := range []time.Time{
		time.Date(2026, 11, 18, 0, 0, 0, 0, london), // an ordinary night
		time.Date(2026, 3, 29, 0, 0, 0, 0, london),  // clocks go forward at 01:00
		time.Date(2026, 10, 25, 0, 0, 0, 0, london), // clocks go back at 02:00
	} {
		two := time.Date(day.Year(), day.Month(), day.Day(), 2, 0, 0, 0, london)
		end, ok := z.HeldUntil(two)
		want := time.Date(day.Year(), day.Month(), day.Day(), 7, 0, 0, 0, london)
		if !ok || !end.Equal(want) {
			t.Errorf("%s 02:00: held until %v (%v), want %v", day.Format("2 Jan"), end, ok, want)
		}
		// 23:30 the evening before is held to 07:00 the next morning.
		eve := time.Date(day.Year(), day.Month(), day.Day()-1, 23, 30, 0, 0, london)
		if end, ok := z.HeldUntil(eve); !ok || !end.Equal(want) {
			t.Errorf("%s 23:30 the evening before: held until %v (%v), want %v", day.Format("2 Jan"), end, ok, want)
		}
		if _, ok := z.HeldUntil(time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, london)); ok {
			t.Errorf("%s 12:00 was held", day.Format("2 Jan"))
		}
	}
	z.On = false
	if _, ok := z.HeldUntil(time.Date(2026, 11, 18, 2, 0, 0, 0, london)); ok {
		t.Fatal("quiet hours that are off held a message")
	}
	// Within one day.
	day := notify.Quiet{On: true, From: "13:00", Until: "15:00", Zone: "UTC"}
	if end, ok := day.HeldUntil(time.Date(2026, 11, 18, 14, 0, 0, 0, time.UTC)); !ok || end.Hour() != 15 {
		t.Fatalf("14:00 in 13:00 to 15:00: %v %v", end, ok)
	}
	if _, ok := day.HeldUntil(time.Date(2026, 11, 18, 16, 0, 0, 0, time.UTC)); ok {
		t.Fatal("16:00 was held by 13:00 to 15:00")
	}
}

func TestQuietNext(t *testing.T) {
	z := notify.Quiet{On: true, From: "23:00", Until: "07:00", Zone: "UTC"}
	if quiet, at := z.Next(time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)); quiet || at.Hour() != 23 || at.Day() != 18 {
		t.Fatalf("noon: quiet %v, changes %v; want not quiet, starts 23:00", quiet, at)
	}
	if quiet, at := z.Next(time.Date(2026, 11, 18, 23, 30, 0, 0, time.UTC)); !quiet || at.Hour() != 7 || at.Day() != 19 {
		t.Fatalf("23:30: quiet %v, changes %v; want quiet until 07:00", quiet, at)
	}
}

// qworld is a workspace with one Telegram channel on and quiet hours
// 23:00 to 07:00 UTC, at 02:00.
func newQWorld(t *testing.T) (*nworld, uuid.UUID) {
	t.Helper()
	w := newNWorld(t)
	id := w.telegram(t)
	w.turnOn(t, id)
	if _, err := w.exec(t, "notify.quiet.set", map[string]any{"on": true, "from": "23:00", "until": "07:00", "zone": "UTC"}); err != nil {
		t.Fatal(err)
	}
	w.now = time.Date(2026, 11, 18, 2, 0, 0, 0, time.UTC)
	return w, id
}

// alertAt opens an alert, at a time, for messages to belong to.
func (w *nworld) alertAt(t *testing.T, title string, opened time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := w.pool.Exec(context.Background(), `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo)
		values ($1, $2, 'slow', 'service', $3, 'shop', 'action', $4, $5, 'w', 'm', 'd')`, id, w.ws, uuid.New(), opened, title); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *nworld) say(t *testing.T, alert uuid.UUID, role, subject string, l notify.Level) {
	t.Helper()
	if err := w.d.EnqueueFor(context.Background(), w.pool, &w.ws, notify.Message{Subject: subject, Link: "https://control.example.com/" + subject}, alert, role, notify.Route{Level: l}); err != nil {
		t.Fatal(err)
	}
}

func (w *nworld) resolve(t *testing.T, alert uuid.UUID, at time.Time) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `update alerts set state = 'resolved', resolved_at = $2 where id = $1`, alert, at); err != nil {
		t.Fatal(err)
	}
}

func (w *nworld) deliverAt(t *testing.T, at time.Time) {
	t.Helper()
	w.now = at
	if err := w.d.Deliver(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestTodayHeldWakeNot(t *testing.T) {
	w, _ := newQWorld(t)
	w.say(t, w.alertAt(t, "Slow: shop", w.now), "opened", "Slow: shop", notify.Today)
	w.say(t, w.alertAt(t, "Down: shop", w.now), "opened", "Down: shop", notify.Wake)
	w.deliverAt(t, w.now)
	if w.rec.count() != 1 || w.rec.sent[0].Subject != "Down: shop" {
		t.Fatalf("at 02:00 sent %v, want only the wake one", w.rec.sent)
	}
	var next time.Time
	var morning bool
	_ = w.pool.QueryRow(context.Background(), `select next_at, morning from notification_outbox where level = 'today'`).Scan(&next, &morning)
	if !morning || next.UTC().Hour() != 7 {
		t.Fatalf("today row: next %v, morning %v; want 07:00 and the morning message", next, morning)
	}
}

func TestMorningMessageOnePerRecipient(t *testing.T) {
	w, _ := newQWorld(t)
	evening := time.Date(2026, 11, 17, 18, 10, 0, 0, time.UTC)
	// Slow since 18:10 yesterday, sent then; back at 03:02.
	slow := w.alertAt(t, "Slow: shop", evening)
	w.now = evening
	w.say(t, slow, "opened", "Slow: shop", notify.Today)
	w.deliverAt(t, evening.Add(time.Minute))
	w.rec.sent = nil
	w.now = time.Date(2026, 11, 18, 3, 2, 0, 0, time.UTC)
	w.resolve(t, slow, w.now)
	w.say(t, slow, "resolved", "Back: shop", notify.Today)
	// Two that started in the night and are still going on.
	w.now = time.Date(2026, 11, 18, 4, 0, 0, 0, time.UTC)
	w.say(t, w.alertAt(t, "Deploy failed: api", w.now), "opened", "Deploy failed: api", notify.Today)
	w.say(t, w.alertAt(t, "Run failed: cron", w.now), "opened", "Run failed: cron", notify.Today)
	w.deliverAt(t, time.Date(2026, 11, 18, 6, 59, 0, 0, time.UTC))
	if w.rec.count() != 0 {
		t.Fatalf("sent %d before 07:00", w.rec.count())
	}
	w.deliverAt(t, time.Date(2026, 11, 18, 7, 0, 0, 0, time.UTC))
	if w.rec.count() != 1 {
		t.Fatalf("sent %d at 07:00, want one morning message", w.rec.count())
	}
	m := w.rec.sent[0]
	for _, want := range []string{"Deploy failed: api: https://control.example.com/Deploy failed: api", "Run failed: cron", "Slow: shop since 18:10, back at 03:02"} {
		if !strings.Contains(m.What, want) {
			t.Errorf("morning message lacks %q:\n%s", want, m.What)
		}
	}
	if m.Subject != "Overnight: 2 problems still going on" {
		t.Fatalf("subject = %q", m.Subject)
	}
	var unsent int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from notification_outbox where sent_at is null and dropped_at is null`).Scan(&unsent)
	if unsent != 0 {
		t.Fatalf("%d rows left unsent", unsent)
	}
}

func TestOpenedAndEndedOvernightSendsNothing(t *testing.T) {
	w, _ := newQWorld(t)
	w.now = time.Date(2026, 11, 18, 1, 0, 0, 0, time.UTC)
	a := w.alertAt(t, "Slow: shop", w.now)
	w.say(t, a, "opened", "Slow: shop", notify.Today)
	w.now = time.Date(2026, 11, 18, 2, 0, 0, 0, time.UTC)
	w.resolve(t, a, w.now)
	w.say(t, a, "resolved", "Back: shop", notify.Today)
	w.deliverAt(t, time.Date(2026, 11, 18, 7, 0, 0, 0, time.UTC))
	if w.rec.count() != 0 {
		t.Fatalf("sent %v, want nothing", w.rec.sent)
	}
}

func TestQuietHoursChecked(t *testing.T) {
	w := newNWorld(t)
	for _, in := range []map[string]any{
		{"on": true, "from": "23:00", "until": "07:00", "zone": "Mars/Olympus"},
		{"on": true, "from": "25:00", "until": "07:00", "zone": "UTC"},
		{"on": true, "from": "07:00", "until": "07:00", "zone": "UTC"},
	} {
		if _, err := w.exec(t, "notify.quiet.set", in); err == nil {
			t.Errorf("%v was taken", in)
		}
	}
}
