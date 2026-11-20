// Tests for what changed before a problem (design 2026-11-20-alert-cause,
// 7.6): the newest change in the 30 minutes before, named with who made it;
// Stackstead's own entries are not changes; a variable's value never shows.
package alerts_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// entry records an Activity line against the service at a time.
func (w *rworld) entry(t *testing.T, kind, action, label, summary string, at time.Time) {
	t.Helper()
	ctx := context.Background()
	if err := activity.Insert(ctx, w.pool, activity.Entry{WorkspaceID: &w.ws, ActorKind: kind, ActorLabel: label, Action: action,
		TargetKind: "service", TargetID: w.svc.String(), Summary: summary}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `update activity set at = $1 where id = (select max(id) from activity)`, at); err != nil {
		t.Fatal(err)
	}
}

// deploy records a deploy of the service at a time.
func (w *rworld) deploy(t *testing.T, at time.Time, summary string) {
	t.Helper()
	ctx := context.Background()
	id := uuid.New()
	var env uuid.UUID
	_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.svc).Scan(&env)
	if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger) values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard')`,
		id, w.ws, env, w.svc); err != nil {
		t.Fatal(err)
	}
	if err := activity.Insert(ctx, w.pool, activity.Entry{WorkspaceID: &w.ws, ActorKind: "person", ActorLabel: "Adaeze", Action: "deploy.start",
		TargetKind: "deployment", TargetID: id.String(), Summary: summary}); err != nil {
		t.Fatal(err)
	}
	_, _ = w.pool.Exec(ctx, `update activity set at = $1 where id = (select max(id) from activity)`, at)
}

func TestRecentChangeNamesDeploy(t *testing.T) {
	w := newRWorld(t)
	began := w.now
	w.deploy(t, began.Add(-4*time.Minute), `Deployed shop-web: "Add image resizing" (8c41f0e)`)
	c, err := alerts.RecentChange(context.Background(), w.pool, w.ws, w.svc, began)
	if err != nil || c == nil {
		t.Fatalf("change = %v, %v", c, err)
	}
	if got := c.Sentence(began); got != `Began 4 minutes after Adaeze: Deployed shop-web: "Add image resizing" (8c41f0e)` {
		t.Fatalf("sentence %q", got)
	}
	if !strings.Contains(c.Link, "/deployments/") {
		t.Fatalf("link %q", c.Link)
	}
}

func TestOwnEntriesAreNotChanges(t *testing.T) {
	w := newRWorld(t)
	began := w.now
	w.entry(t, "system", "alert.opened", "Alerts", "Stopped: shop-web", began.Add(-3*time.Minute))
	w.entry(t, "system", "checkin.ping", "Check-ins", "Checked in", began.Add(-5*time.Minute))
	w.entry(t, "system", "job.run", "Schedule", "Ran the nightly job", began.Add(-10*time.Minute))
	w.entry(t, "system", "backup.run", "Backups", "Backed up shop-web", began.Add(-20*time.Minute))
	w.entry(t, "person", "variable.reveal", "Adaeze", "Revealed secret API_KEY", began.Add(-6*time.Minute))
	ctx := context.Background()
	if c, _ := alerts.RecentChange(ctx, w.pool, w.ws, w.svc, began); c != nil {
		t.Fatalf("change = %+v, want none", c)
	}
	if changed, _ := alerts.ChangedWithin(ctx, w.pool, w.ws, w.svc, began, time.Hour); changed {
		t.Fatal("Stackstead's own entries counted as a change")
	}
}

func TestChangeNamesNoValue(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	variables.RegisterActions(w.reg, box)
	var env uuid.UUID
	_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.svc).Scan(&env)
	raw, _ := json.Marshal(map[string]any{"environmentId": env, "serviceId": w.svc, "name": "STRIPE_KEY", "value": "sk_live_X", "secret": true})
	if _, err := w.reg.Execute(ctx, "variable.set", actions.Call{Actor: actions.Actor{Kind: actions.ActorPerson, Label: "Adaeze", Role: tenancy.RoleDeveloper},
		WorkspaceID: w.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	var at time.Time
	_ = w.pool.QueryRow(ctx, `select max(at) from activity where action = 'variable.set'`).Scan(&at)
	c, err := alerts.RecentChange(ctx, w.pool, w.ws, w.svc, at.Add(2*time.Minute))
	if err != nil || c == nil {
		t.Fatalf("change = %v, %v", c, err)
	}
	s := c.Sentence(at.Add(2 * time.Minute))
	if !strings.Contains(s, "STRIPE_KEY") || strings.Contains(s, "sk_live_X") {
		t.Fatalf("sentence %q", s)
	}
}

func TestChangeOlderThan30MinutesIgnored(t *testing.T) {
	w := newRWorld(t)
	began := w.now
	w.deploy(t, began.Add(-31*time.Minute), "Deployed shop-web")
	ctx := context.Background()
	if c, _ := alerts.RecentChange(ctx, w.pool, w.ws, w.svc, began); c != nil {
		t.Fatalf("change = %+v, want none past 30 minutes", c)
	}
	if changed, _ := alerts.ChangedWithin(ctx, w.pool, w.ws, w.svc, began, time.Hour); !changed {
		t.Fatal("a deploy 31 minutes before is within the hour")
	}
}
