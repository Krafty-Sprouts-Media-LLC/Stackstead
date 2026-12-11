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
	dep := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, tag, trigger, status, reason)
		select $1, workspace_id, environment_id, id, array[id], 'v1', 'dashboard', 'waiting', 'The backup failed. Deploy without one?' from services where id = $2`, dep, w.svc); err != nil {
		t.Fatal(err)
	}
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
	if title != "A deploy of Shop is waiting for you" || !strings.Contains(what, "The backup failed. Deploy without one?") ||
		!strings.Contains(todo, "automatic update") || !strings.Contains(link, "/deployments/") {
		t.Fatalf("words: %q / %q / %q / %q", title, what, todo, link)
	}
	if _, err := w.pool.Exec(ctx, `update deployments set status = 'running', reason = null where id = $1`, dep); err != nil {
		t.Fatal(err)
	}
	w.tick(t, time.Minute)
	if w.open(t, alerts.KindDeployWaiting) != 0 {
		t.Fatal("still open once the deploy went on")
	}
}
