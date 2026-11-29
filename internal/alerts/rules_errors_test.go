// Tests for a part with no health check that writes errors all the time
// (#905): a worker has no port and no check, so it showed green while every
// queue failed. It is told when its errors go on, with a link to them, and
// it ends when they stop. A part with a real health check is left to it.
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

// errorsEveryMinute records n error lines a minute for the last minutes minutes.
func (w *rworld) errorsEveryMinute(t *testing.T, minutes, n int) {
	t.Helper()
	for i := range minutes {
		if _, err := w.pool.Exec(context.Background(), `insert into log_counts (service_id, minute, errors, warns) values ($1, $2, $3, 0)
			on conflict (service_id, minute) do update set errors = excluded.errors`, w.svc, w.now.Add(-time.Duration(i)*time.Minute).Truncate(time.Minute), n); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPartErrorsRaisedForAPartWithNoHealthCheck(t *testing.T) {
	w := newRWorld(t)
	if _, err := w.pool.Exec(context.Background(), `update services set live_settings = '{"replicas":1}', name = 'telema-worker' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	w.errorsEveryMinute(t, 15, 30)
	w.tick(t, time.Minute)
	if w.open(t, alerts.KindPartErrors) != 1 {
		t.Fatal("no alert for a part with no health check that writes errors every minute")
	}
	var severity, link, what string
	_ = w.pool.QueryRow(context.Background(), `select severity, link, what from alerts where kind = $1 and state = 'open'`, alerts.KindPartErrors).Scan(&severity, &link, &what)
	if severity != alerts.Advisory || !strings.Contains(link, "level=error") || !strings.Contains(what, "no health check") {
		t.Fatalf("alert = %s %q %q", severity, link, what)
	}
	// The errors stop: it ends.
	w.tick(t, 20*time.Minute)
	if w.open(t, alerts.KindPartErrors) != 0 {
		t.Fatal("still open after the errors stopped")
	}
}

func TestPartErrorsIgnoresABriefBurstAndAPartWithACheck(t *testing.T) {
	w := newRWorld(t)
	if _, err := w.pool.Exec(context.Background(), `update services set live_settings = '{"replicas":1}' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	w.errorsEveryMinute(t, 2, 500) // a burst of two minutes
	w.tick(t, time.Minute)
	if w.ever(t, alerts.KindPartErrors) != 0 {
		t.Fatal("told about a brief burst")
	}
	// A part with a command check is judged by the check, not by this.
	if _, err := w.pool.Exec(context.Background(), `update services set live_settings = '{"replicas":1,"health":{"kind":"exec"}}' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	w.errorsEveryMinute(t, 15, 30)
	w.tick(t, time.Minute)
	if w.ever(t, alerts.KindPartErrors) != 0 {
		t.Fatal("told about a part that has a health check")
	}
}

// The alert ends when the part is no longer watched: stopped, or given a
// schedule. Until now it stayed open and the part stayed amber (#931).
func TestPartErrorsEndsWhenThePartIsStoppedOrScheduled(t *testing.T) {
	for name, change := range map[string]string{
		"stopped":   `update services set status = 'stopped' where id = $1`,
		"scheduled": `update services set live_settings = '{"replicas":1,"schedule":"0 * * * *"}' where id = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			w := newRWorld(t)
			if _, err := w.pool.Exec(context.Background(), `update services set live_settings = '{"replicas":1}', name = 'telema-worker' where id = $1`, w.svc); err != nil {
				t.Fatal(err)
			}
			w.errorsEveryMinute(t, 15, 30)
			w.tick(t, time.Minute)
			if w.open(t, alerts.KindPartErrors) != 1 {
				t.Fatal("no alert to start with")
			}
			if _, err := w.pool.Exec(context.Background(), change, w.svc); err != nil {
				t.Fatal(err)
			}
			w.tick(t, time.Minute)
			if w.open(t, alerts.KindPartErrors) != 0 {
				t.Fatal("the alert stayed open for a part that is no longer watched")
			}
		})
	}
}
