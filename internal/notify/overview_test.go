// Tests for where an outage goes right now, in one sentence, and the words
// for quiet hours.
package notify_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestOverviewSentence(t *testing.T) {
	w := newPWorld(t) // email on; owner and admin hear everything
	ctx := context.Background()
	id, err := w.exec(t, "notify.channel.save", map[string]any{"kind": "telegram", "name": "Krafty ops", "chatId": "-100123", "secret": "1:T"})
	if err != nil {
		t.Fatal(err)
	}
	w.turnOn(t, id["id"].(uuid.UUID))
	if _, err := w.as(t, "admin", "notify.choice.set", map[string]any{"choice": "none"}); err != nil {
		t.Fatal(err)
	}
	o, err := notify.Overview(ctx, w.pool, &w.ws)
	if err != nil {
		t.Fatal(err)
	}
	if want := "An outage reaches Krafty ops on Telegram and email to owner@example.com, at any hour."; o.Sentence != want || o.Nobody {
		t.Fatalf("sentence = %q (nobody %v), want %q", o.Sentence, o.Nobody, want)
	}
}

func TestOverviewReachesNobody(t *testing.T) {
	w := newNWorld(t)
	o, err := notify.Overview(context.Background(), w.pool, &w.ws)
	if err != nil {
		t.Fatal(err)
	}
	if !o.Nobody || o.Sentence != "An outage reaches nobody: no channel is on and email is not set up." {
		t.Fatalf("overview = %+v", o)
	}
	// A channel that does not take Wake me does not count.
	id := w.telegram(t)
	w.turnOn(t, id)
	if err := w.setLevels(t, id, "today"); err != nil {
		t.Fatal(err)
	}
	o, _ = notify.Overview(context.Background(), w.pool, &w.ws)
	if !o.Nobody || !strings.Contains(o.Sentence, "no channel that is on takes it") {
		t.Fatalf("overview with a today-only channel = %+v", o)
	}
}

func TestQuietState(t *testing.T) {
	z := notify.Quiet{On: true, From: "23:00", Until: "07:00", Zone: "UTC"}
	if s := notify.QuietState(z, time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)).Says; s != "Not quiet now. It starts at 23:00." {
		t.Fatalf("noon: %q", s)
	}
	if s := notify.QuietState(z, time.Date(2026, 11, 18, 2, 0, 0, 0, time.UTC)).Says; s != "Quiet now until 07:00." {
		t.Fatalf("02:00: %q", s)
	}
	z.On = false
	if s := notify.QuietState(z, time.Now()); s.Now || s.Next != nil {
		t.Fatalf("off: %+v", s)
	}
}
