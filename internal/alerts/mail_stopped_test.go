// Tests for Mail stopped (#1286 review): a deploy after which a part with
// the switch on no longer gets the workspace's mail raises an alert on the
// part naming what blocks it, with Use on the app's Stackstead way page; a
// deploy that fills it again clears it.
package alerts_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestMailStoppedAlert(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	var stop *notify.MailStop
	state := notify.MailBlocked
	w.r.Mail = func(context.Context, uuid.UUID, uuid.UUID) (*notify.MailStop, notify.MailState, error) {
		return stop, state, nil
	}
	stop = &notify.MailStop{Lost: []string{"SMTP_HOST", "SMTP_PASS"}, Blockers: []string{"MAIL_SERVER"}}
	w.r.DeploySucceeded(ctx, w.ws, w.svc)
	if w.open(t, alerts.KindMailStopped) != 1 {
		t.Fatal("no alert")
	}
	var what, todo, link, action string
	if err := w.pool.QueryRow(ctx, `select what, todo, link, coalesce(cause_action->>'label', '') from alerts where kind = $1`, alerts.KindMailStopped).
		Scan(&what, &todo, &link, &action); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(what, "MAIL_SERVER") || !strings.Contains(what, "SMTP_HOST and SMTP_PASS") || !strings.Contains(todo, "Use") ||
		!strings.Contains(link, "/way") || action != "Use the workspace's mail" {
		t.Fatalf("what %q todo %q link %q action %q", what, todo, link, action)
	}
	// A later deploy still blocked: nothing new stopped, and it stays open.
	stop = nil
	w.r.DeploySucceeded(ctx, w.ws, w.svc)
	if w.open(t, alerts.KindMailStopped) != 1 {
		t.Fatal("cleared while still blocked")
	}
	state = notify.MailFilled
	w.r.DeploySucceeded(ctx, w.ws, w.svc)
	if w.open(t, alerts.KindMailStopped) != 0 {
		t.Fatal("filled again and still open")
	}
}

// With the switch off (or no key), it closes without "Mail filled again",
// which would be false (#1292 review).
func TestMailStoppedClosesQuietlyWhenOff(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	stop := &notify.MailStop{Lost: []string{"SMTP_HOST"}, Blockers: []string{"MAIL_SERVER"}}
	state := notify.MailBlocked
	w.r.Mail = func(context.Context, uuid.UUID, uuid.UUID) (*notify.MailStop, notify.MailState, error) {
		return stop, state, nil
	}
	w.r.DeploySucceeded(ctx, w.ws, w.svc)
	w.deliver(t)
	stop, state = nil, notify.MailOff
	w.r.DeploySucceeded(ctx, w.ws, w.svc)
	w.deliver(t)
	if w.open(t, alerts.KindMailStopped) != 0 {
		t.Fatal("still open with the switch off")
	}
	for _, s := range w.rec.subjects() {
		if strings.Contains(s, "filled again") {
			t.Fatalf("sent %v", w.rec.subjects())
		}
	}
}
