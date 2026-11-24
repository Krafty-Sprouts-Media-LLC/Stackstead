// Tests for a channel that cannot deliver: its alert wakes, goes through
// every other channel and never the failing one, and clears when it
// delivers again.
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestTroubleSkipsTheFailingChannel(t *testing.T) {
	w := newWorld(t) // has a Telegram channel "Ops", on, using w.rec
	ctx := context.Background()
	mail := &recorder{err: &notify.SetupError{Reason: "the mail server refused the login: check the username and password"}}
	w.d.Senders["email"] = mail
	w.d.Trouble, w.d.Fine = w.e.ChannelTrouble, w.e.ChannelFine
	email := uuid.New()
	if _, err := w.pool.Exec(ctx, `insert into notification_channels (id, workspace_id, kind, name, config, is_on) values ($1, $2, 'email', 'Mail', '{"others": "ops@example.com"}', true)`,
		email, w.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into notification_mail (id, workspace_id, host, port, tls, from_addr) values ($1, $2, 'smtp.example.com', 587, 'starttls', 'a@example.com')`,
		uuid.New(), w.ws); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := w.e.Raise(ctx, w.alert(uuid.New(), "shop-web")); err != nil {
			t.Fatal(err)
		}
	}
	for range 4 {
		w.deliver(t)
		w.now = w.now.Add(3 * time.Hour)
	}
	var paused bool
	_ = w.pool.QueryRow(ctx, `select paused_at is not null from notification_channels where id = $1`, email).Scan(&paused)
	if !paused {
		t.Fatal("email was not paused after 3 setup failures")
	}
	var level string
	var toEmail int
	_ = w.pool.QueryRow(ctx, `select a.severity from alerts a where a.kind = 'channel-failing' and a.state = 'open'`).Scan(&level)
	_ = w.pool.QueryRow(ctx, `select count(*) from notification_outbox o join alerts a on a.id = o.alert_id
		where a.kind = 'channel-failing' and o.channel_id = $1`, email).Scan(&toEmail)
	if level != alerts.Outage || toEmail != 0 {
		t.Fatalf("channel-failing alert: severity %q, rows to email %d; want an outage and none to email", level, toEmail)
	}
	var told bool
	for _, s := range w.rec.subjects() {
		if s == "Not delivering: Mail" {
			told = true
		}
	}
	if !told {
		t.Fatalf("Telegram got %v, want Not delivering: Mail", w.rec.subjects())
	}
	for _, m := range w.rec.sent {
		if m.Subject == "Not delivering: Mail" && !strings.Contains(m.What, "refused the login") {
			t.Fatalf("what = %q, want the reason", m.What)
		}
	}
	// Put right and tested: the alert clears.
	mail.err = nil
	w.e.ChannelFine(ctx, notify.Channel{ID: email, WorkspaceID: &w.ws, Name: "Mail"})
	var open int
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts where kind = 'channel-failing' and state = 'open'`).Scan(&open)
	if open != 0 {
		t.Fatalf("%d channel alerts open after the channel was put right", open)
	}
}
