package alerts_test

// A deploy left waiting for a choice (#1760): after an hour it says so,
// naming its app and question, since it also keeps the control server's
// automatic update from running; it ends once the deploy goes on or ends.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

func TestDeployWaitingSaysSoAfterAnHour(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	dep := w.waitingDeploy(t, "The backup failed. Deploy without one?")
	w.tick(t, time.Minute) // first seen waiting
	w.tick(t, 30*time.Minute)
	if w.open(t, alerts.KindDeployWaiting) != 0 {
		t.Fatal("raised after 30 minutes")
	}
	w.tick(t, 31*time.Minute)
	if w.open(t, alerts.KindDeployWaiting) != 1 {
		t.Fatal("not raised after an hour")
	}
	var title, what, todo, link string
	if err := w.pool.QueryRow(ctx, `select title, what, todo, link from alerts where kind = $1 and state = 'open'`, alerts.KindDeployWaiting).
		Scan(&title, &what, &todo, &link); err != nil {
		t.Fatal(err)
	}
	if title != "A deploy of shop-web is waiting for you" || !strings.Contains(what, "The backup failed. Deploy without one?") ||
		!strings.Contains(todo, "automatic update") || !strings.HasSuffix(link, "/deployments/"+dep.String()) {
		t.Fatalf("words: %q / %q / %q / %q", title, what, todo, link)
	}
	if _, err := w.pool.Exec(ctx, `update deployments set status = 'running', reason = null where id = $1`, dep); err != nil {
		t.Fatal(err)
	}
	w.tick(t, time.Minute)
	if w.open(t, alerts.KindDeployWaiting) != 0 {
		t.Fatal("still open once the deploy went on")
	}
	if title, what, matters, _ := alerts.Recovery(alerts.KindDeployWaiting, "shop-web", time.Hour); title != "No longer waiting: shop-web" ||
		!strings.Contains(what, "went on or ended") || !strings.Contains(matters, "Once that deploy has ended") {
		t.Fatalf("recovery: %q / %q / %q", title, what, matters)
	}
}

// A deploy stopped while it waits ends its alert.
func TestDeployWaitingEndsWhenStopped(t *testing.T) {
	w := newRWorld(t)
	dep := w.waitingDeploy(t, "Deploy without a backup?")
	w.tick(t, time.Minute)
	w.tick(t, 61*time.Minute)
	if w.open(t, alerts.KindDeployWaiting) != 1 {
		t.Fatal("not raised after an hour")
	}
	if _, err := w.pool.Exec(context.Background(), `update deployments set status = 'cancelled' where id = $1`, dep); err != nil {
		t.Fatal(err)
	}
	w.tick(t, time.Minute)
	if w.open(t, alerts.KindDeployWaiting) != 0 {
		t.Fatal("still open once the deploy was stopped")
	}
}

// A new question in the same deploy starts its hour anew.
func TestDeployWaitingNewQuestionStartsAnew(t *testing.T) {
	w := newRWorld(t)
	dep := w.waitingDeploy(t, "First question?")
	w.tick(t, time.Minute)
	w.tick(t, 50*time.Minute)
	if _, err := w.pool.Exec(context.Background(), `update deployments set reason = 'Second question?' where id = $1`, dep); err != nil {
		t.Fatal(err)
	}
	w.tick(t, 20*time.Minute)
	if w.open(t, alerts.KindDeployWaiting) != 0 {
		t.Fatal("raised 20 minutes after a new question")
	}
}

func (w *rworld) waitingDeploy(t *testing.T, question string) uuid.UUID {
	t.Helper()
	dep := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, tag, trigger, status, reason)
		select $1, workspace_id, environment_id, id, array[id], 'v1', 'dashboard', 'waiting', $3 from services where id = $2`, dep, w.svc, question); err != nil {
		t.Fatal(err)
	}
	return dep
}
