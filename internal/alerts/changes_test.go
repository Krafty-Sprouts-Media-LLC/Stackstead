// Tests for what changed before a problem (design 2026-11-20-alert-cause,
// 7.6): the newest change in the 30 minutes before, named with who made it;
// deploys come from the deployments, however they started; staged edits and
// Stackstead's own entries are not changes.
package alerts_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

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

// deploy records a deploy of the service that went live at a time.
func (w *rworld) deploy(t *testing.T, at time.Time, trigger, by, sha, msg string) {
	t.Helper()
	ctx := context.Background()
	var env uuid.UUID
	_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.svc).Scan(&env)
	if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, started_by, commit_sha, commit_message, tag, finished_at)
		values ($1, $2, $3, $4, array[$4]::uuid[], $5, 'succeeded', $6, $7, $8, 'v2', $9)`, uuid.New(), w.ws, env, w.svc, trigger, by, sha, msg, at); err != nil {
		t.Fatal(err)
	}
}

func TestRecentChangeNamesDeploy(t *testing.T) {
	w := newRWorld(t)
	began := w.now
	w.deploy(t, began.Add(-4*time.Minute), "dashboard", "Adaeze", "8c41f0e2b", "Add image resizing")
	c, err := alerts.RecentChange(context.Background(), w.pool, w.ws, w.svc, began)
	if err != nil || c == nil {
		t.Fatalf("change = %v, %v", c, err)
	}
	if got := c.Sentence(began); got != `Began 4 minutes after Adaeze: Deployed "Add image resizing" (8c41f0e)` {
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

// A push deploy writes no Activity entry; it is still the change.
func TestPushDeployIsAChange(t *testing.T) {
	w := newRWorld(t)
	began := w.now
	w.deploy(t, began.Add(-2*time.Minute), "git", "", "a1b2c3d4", "Fix the cart")
	c, err := alerts.RecentChange(context.Background(), w.pool, w.ws, w.svc, began)
	if err != nil || c == nil {
		t.Fatalf("change = %v, %v", c, err)
	}
	if got := c.Sentence(began); got != `Began 2 minutes after GitHub: Deployed "Fix the cart" (a1b2c3d)` {
		t.Fatalf("sentence %q", got)
	}
}

// A variable set but not deployed has not reached the service: no change,
// so its name is never offered as a cause either.
func TestStagedVariableIsNotAChange(t *testing.T) {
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
	if c, err := alerts.RecentChange(ctx, w.pool, w.ws, w.svc, at.Add(2*time.Minute)); err != nil || c != nil {
		t.Fatalf("change = %+v, %v; want none for a staged variable", c, err)
	}
	// Deployed, it is the deploy that counts.
	w.deploy(t, at.Add(time.Minute), "dashboard", "Adaeze", "", "")
	c, _ := alerts.RecentChange(ctx, w.pool, w.ws, w.svc, at.Add(2*time.Minute))
	if c == nil || c.Action != "deploy.start" || strings.Contains(c.Sentence(at.Add(2*time.Minute)), "STRIPE_KEY") {
		t.Fatalf("change = %+v", c)
	}
}

func TestChangeOlderThan30MinutesIgnored(t *testing.T) {
	w := newRWorld(t)
	began := w.now
	w.deploy(t, began.Add(-31*time.Minute), "dashboard", "Adaeze", "", "")
	ctx := context.Background()
	if c, _ := alerts.RecentChange(ctx, w.pool, w.ws, w.svc, began); c != nil {
		t.Fatalf("change = %+v, want none past 30 minutes", c)
	}
	if changed, _ := alerts.ChangedWithin(ctx, w.pool, w.ws, w.svc, began, time.Hour); !changed {
		t.Fatal("a deploy 31 minutes before is within the hour")
	}
}

// Reading a change must not ask the pool for a second connection while the
// first is held open: with every connection held by a caller waiting for
// another, nothing moves again (#1352: the dev server stopped answering while
// several site-down alerts looked for their cause at once). A pool of one
// connection shows it with a single caller.
func TestRecentChangeNeedsOnlyOneConnection(t *testing.T) {
	w := newRWorld(t)
	cfg, err := pgxpool.ParseConfig(w.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	one, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	at := w.now.Add(-2 * time.Minute)
	w.entry(t, "person", "domain.add", "Adaeze", "Added the address shop.example.com", at)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := alerts.RecentChange(ctx, one, w.ws, w.svc, w.now)
	if err != nil || c == nil {
		t.Fatalf("change = %+v, %v (a wait for a second connection ends only when the time is up)", c, err)
	}
	if !strings.Contains(c.Link, "/projects/") {
		t.Fatalf("link = %q, want the service's page", c.Link)
	}
}

// #2282: an address that was removed is a change of the part it was on,
// although no table has it any more.
func TestRecentChangeNamesARemovedAddress(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	if err := activity.Insert(ctx, w.pool, activity.Entry{WorkspaceID: &w.ws, ActorKind: "person", ActorLabel: "Adaeze", Action: "domain.remove",
		TargetKind: "domain", TargetID: uuid.NewString(), Summary: "Removed shop.example.com from shop-web", Detail: map[string]any{"serviceId": w.svc}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `update activity set at = $1 where id = (select max(id) from activity)`, w.now.Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	c, err := alerts.RecentChange(ctx, w.pool, w.ws, w.svc, w.now)
	if err != nil || c == nil || c.What != "Removed shop.example.com from shop-web" {
		t.Fatalf("change = %+v, %v", c, err)
	}
}
