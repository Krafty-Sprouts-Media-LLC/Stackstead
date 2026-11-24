// Tests for channel levels and channels that report their own failure: a
// channel gets only the levels it takes; setup failures pause it after
// three; passing failures retry quickly; a Wake me message undelivered for
// 15 minutes is reported; editing a paused channel resets it.
package notify_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// troubles records what Deps.Trouble and Deps.Fine were told.
type troubles struct {
	mu      sync.Mutex
	reasons []string
	fine    int
}

func (w *nworld) watchTrouble() *troubles {
	tr := &troubles{}
	w.d.Trouble = func(_ context.Context, _ notify.Channel, reason string) {
		tr.mu.Lock()
		defer tr.mu.Unlock()
		tr.reasons = append(tr.reasons, reason)
	}
	w.d.Fine = func(context.Context, notify.Channel) {
		tr.mu.Lock()
		defer tr.mu.Unlock()
		tr.fine++
	}
	return tr
}

func (tr *troubles) got() ([]string, int) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return append([]string(nil), tr.reasons...), tr.fine
}

func (w *nworld) queued(t *testing.T, id uuid.UUID) int {
	t.Helper()
	var n int
	if err := w.pool.QueryRow(context.Background(), `select count(*) from notification_outbox where channel_id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (w *nworld) setLevels(t *testing.T, id uuid.UUID, levels ...string) error {
	t.Helper()
	_, err := w.exec(t, "notify.channel.levels", map[string]any{"id": id, "levels": levels})
	return err
}

func TestNewChannelTakesWakeAndToday(t *testing.T) {
	w := newNWorld(t)
	c := w.channel(t, w.telegram(t))
	if len(c.Levels) != 2 || c.Levels[0] != notify.Wake || c.Levels[1] != notify.Today {
		t.Fatalf("levels = %v, want wake and today", c.Levels)
	}
}

func TestEnqueueByLevel(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	a, b := w.telegram(t), w.telegram(t)
	w.turnOn(t, a)
	w.turnOn(t, b)
	if err := w.setLevels(t, a, "wake"); err != nil {
		t.Fatal(err)
	}
	if err := w.d.Enqueue(ctx, w.pool, &w.ws, notify.Message{Subject: "today"}, notify.Today); err != nil {
		t.Fatal(err)
	}
	if w.queued(t, a) != 0 || w.queued(t, b) != 1 {
		t.Fatalf("today: A %d, B %d; want only B", w.queued(t, a), w.queued(t, b))
	}
	if err := w.d.Enqueue(ctx, w.pool, &w.ws, notify.Message{Subject: "keep"}, notify.Keep); err != nil {
		t.Fatal(err)
	}
	if w.queued(t, a) != 0 || w.queued(t, b) != 1 {
		t.Fatalf("keep: A %d, B %d; want neither", w.queued(t, a), w.queued(t, b))
	}
	if err := w.d.Enqueue(ctx, w.pool, &w.ws, notify.Message{Subject: "wake"}, notify.Wake); err != nil {
		t.Fatal(err)
	}
	if w.queued(t, a) != 1 || w.queued(t, b) != 2 {
		t.Fatalf("wake: A %d, B %d; want both", w.queued(t, a), w.queued(t, b))
	}
}

func TestLevelsChecked(t *testing.T) {
	w := newNWorld(t)
	id := w.telegram(t)
	if err := w.setLevels(t, id); err == nil || !strings.Contains(err.Error(), "at least one level") {
		t.Fatalf("no levels: %v", err)
	}
	if err := w.setLevels(t, id, "loud"); err == nil {
		t.Fatal("an unknown level was taken")
	}
	if err := w.setLevels(t, id, "keep", "wake", "keep"); err != nil {
		t.Fatal(err)
	}
	if c := w.channel(t, id); len(c.Levels) != 2 || c.Levels[0] != notify.Wake || c.Levels[1] != notify.Keep {
		t.Fatalf("levels = %v, want wake and keep", c.Levels)
	}
	out, err := w.exec(t, "notify.channel.save", map[string]any{"kind": "email", "name": "Mail", "host": "smtp.example.com", "port": "587",
		"tls": "starttls", "username": "a@example.com", "from": "a@example.com", "to": "b@example.com", "secret": "pw"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.setLevels(t, out["id"].(uuid.UUID), "wake", "keep"); err == nil || !strings.Contains(err.Error(), "Email never carries") {
		t.Fatalf("keep by email: %v", err)
	}
}

func TestSetupFailuresPause(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	tr := w.watchTrouble()
	id := w.telegram(t)
	w.turnOn(t, id)
	w.rec.err = &notify.SetupError{Reason: "Telegram does not know this chat"}
	for range 3 {
		if err := w.d.Enqueue(ctx, w.pool, &w.ws, notify.Message{Subject: "s"}, notify.Today); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		w.now = w.now.Add(3 * time.Hour)
		if err := w.d.Deliver(ctx); err != nil {
			t.Fatal(err)
		}
	}
	c := w.channel(t, id)
	if c.PausedAt == nil || c.Status() != "paused" {
		t.Fatalf("after 3 setup failures = %+v (%s), want paused", c, c.Status())
	}
	if reasons, _ := tr.got(); len(reasons) != 1 || reasons[0] != "Telegram does not know this chat" {
		t.Fatalf("trouble = %v, want once with the reason", reasons)
	}
	before := w.queued(t, id)
	if err := w.d.Enqueue(ctx, w.pool, &w.ws, notify.Message{Subject: "fourth"}, notify.Wake); err != nil {
		t.Fatal(err)
	}
	if w.queued(t, id) != before {
		t.Fatal("a paused channel was given a new message")
	}
	// A paused channel's waiting rows are not tried.
	w.rec.err = nil
	w.now = w.now.Add(3 * time.Hour)
	if err := w.d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if w.rec.count() != 0 {
		t.Fatalf("a paused channel sent %d messages", w.rec.count())
	}
}

func TestPassingFailuresRetryQuickly(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	id := w.telegram(t)
	w.turnOn(t, id)
	w.rec.err = errors.New("no answer")
	if err := w.d.Enqueue(ctx, w.pool, &w.ws, notify.Message{Subject: "s"}, notify.Today); err != nil {
		t.Fatal(err)
	}
	for i, want := range []time.Duration{time.Minute, time.Minute, 2 * time.Minute, 3 * time.Minute, 3 * time.Minute, 30 * time.Minute, 2 * time.Hour} {
		if err := w.d.Deliver(ctx); err != nil {
			t.Fatal(err)
		}
		var next time.Time
		if err := w.pool.QueryRow(ctx, `select next_at from notification_outbox where channel_id = $1`, id).Scan(&next); err != nil {
			t.Fatal(err)
		}
		if got := next.Sub(w.now); got != want {
			t.Fatalf("after try %d: next in %v, want %v", i+1, got, want)
		}
		w.now = next
	}
	if c := w.channel(t, id); c.PausedAt != nil {
		t.Fatal("passing failures paused the channel")
	}
}

func TestWakeUndeliveredFor15Minutes(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	tr := w.watchTrouble()
	wake, today := w.telegram(t), w.telegram(t)
	w.turnOn(t, wake)
	w.turnOn(t, today)
	if err := w.setLevels(t, today, "today"); err != nil {
		t.Fatal(err)
	}
	w.rec.err = errors.New("no answer")
	if err := w.d.Enqueue(ctx, w.pool, &w.ws, notify.Message{Subject: "down"}, notify.Wake); err != nil {
		t.Fatal(err)
	}
	if err := w.d.Enqueue(ctx, w.pool, &w.ws, notify.Message{Subject: "slow"}, notify.Today); err != nil {
		t.Fatal(err)
	}
	w.now = w.now.Add(14 * time.Minute)
	if err := w.d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if reasons, _ := tr.got(); len(reasons) != 0 {
		t.Fatalf("trouble after 14 minutes: %v", reasons)
	}
	for range 2 {
		w.now = w.now.Add(2 * time.Minute)
		if err := w.d.Deliver(ctx); err != nil {
			t.Fatal(err)
		}
	}
	reasons, _ := tr.got()
	if len(reasons) != 1 || !strings.Contains(reasons[0], "15 minutes") || !strings.Contains(reasons[0], "no answer") {
		t.Fatalf("trouble = %v, want once for the wake channel only", reasons)
	}
	// It delivers again: Fine is told, once.
	w.rec.err = nil
	w.now = w.now.Add(3 * time.Hour)
	if err := w.d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if _, fine := tr.got(); fine != 1 {
		t.Fatalf("fine = %d, want 1", fine)
	}
}

func TestEditingResetsAndAsksForATest(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	tr := w.watchTrouble()
	id := w.telegram(t)
	w.turnOn(t, id)
	if _, err := w.pool.Exec(ctx, `update notification_channels set paused_at = now(), setup_fails = 3, troubled_at = now() where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := w.exec(t, "notify.channel.save", map[string]any{"id": id, "kind": "telegram", "name": "Ops chat", "chatId": "-100999"}); err != nil {
		t.Fatal(err)
	}
	c := w.channel(t, id)
	if c.PausedAt != nil || c.On || c.Status() != "off" {
		t.Fatalf("after editing = %+v (%s), want off and not paused", c, c.Status())
	}
	w.turnOn(t, id)
	if _, fine := tr.got(); fine != 1 || w.channel(t, id).Status() != "on" {
		t.Fatalf("after a test: fine %d, %s", fine, w.channel(t, id).Status())
	}
}
