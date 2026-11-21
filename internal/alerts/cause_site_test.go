// Tests for the cause of a site failing, slow or down, and of a server that
// stopped reporting (design 2026-11-20-alert-cause, 7.3 and 7.5).
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

func (w *rworld) siteDown(c *alerts.Cause) alerts.Alert {
	return alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindSiteDown, SubjectKind: "check", SubjectID: w.svc, Name: "shop.example",
		Severity: alerts.Outage, Title: "Site down: shop.example", What: "shop.example did not answer.", Cause: c}
}

func (w *rworld) serverSilent(t *testing.T) {
	t.Helper()
	w.tick(t, time.Minute)
	if _, err := w.pool.Exec(context.Background(), `update servers set last_seen_at = $2 where id = $1`, w.server, w.now.Add(-10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	w.step(t)
	if w.open(t, alerts.KindServerSilent) != 1 {
		t.Fatal("the server's alert did not open")
	}
}

func TestSiteCauseServerSilentHolds(t *testing.T) {
	w := newRWorld(t)
	w.serverSilent(t)
	w.deliver(t)
	before := len(w.rec.subjects())
	c := w.r.SiteCause(context.Background(), w.ws, w.svc, w.server, alerts.KindSiteDown, w.now, "shop.example")
	if c == nil || c.Strength != alerts.Known || c.CausedBy == nil || !strings.Contains(c.Text, "edge-01") {
		t.Fatalf("cause %+v", c)
	}
	if err := w.e.Raise(context.Background(), w.siteDown(c)); err != nil {
		t.Fatal(err)
	}
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != before {
		t.Fatalf("sent %v: a site down after its server's alert was sent on its own", got[before:])
	}
}

func TestSiteDownBeforeServerAlertIsSent(t *testing.T) {
	w := newRWorld(t)
	c := w.r.SiteCause(context.Background(), w.ws, w.svc, w.server, alerts.KindSiteDown, w.now, "shop.example")
	_ = w.e.Raise(context.Background(), w.siteDown(c))
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Site down: shop.example" {
		t.Fatalf("sent %v", got)
	}
}

func TestSiteCauseServiceCrashing(t *testing.T) {
	w := newRWorld(t)
	_ = w.e.Raise(context.Background(), alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindCrashing, SubjectKind: "service", SubjectID: w.svc,
		Name: "shop-web", Severity: alerts.Outage, Title: "Crashing: shop-web", What: "Copies of shop-web stopped 3 times."})
	c := w.r.SiteCause(context.Background(), w.ws, w.svc, w.server, alerts.KindErrors, w.now, "")
	if c == nil || c.Strength != alerts.Known || c.CausedBy == nil || c.Text != "shop-web is not running: its copies keep crashing." {
		t.Fatalf("cause %+v", c)
	}
}

func TestSiteCauseCertExpired(t *testing.T) {
	w := newRWorld(t)
	if _, err := w.pool.Exec(context.Background(), `insert into certificates (id, workspace_id, hosts, not_after) values ($1, $2, '{shop.example}', $3)`,
		uuid.New(), w.ws, w.now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	c := w.r.SiteCause(context.Background(), w.ws, w.svc, w.server, alerts.KindSiteDown, w.now, "shop.example")
	if c == nil || c.Strength != alerts.Known || !strings.Contains(c.Text, "certificate") || !strings.Contains(c.Text, "expired") {
		t.Fatalf("cause %+v", c)
	}
}

func TestSlowAtLimitLikely(t *testing.T) {
	w := newRWorld(t)
	for i := range 10 {
		w.memory(t, w.now.Add(-time.Duration(i)*time.Minute), 1000<<20, gb)
	}
	c := w.r.SiteCause(context.Background(), w.ws, w.svc, w.server, alerts.KindSlow, w.now.Add(-10*time.Minute), "")
	if c == nil || c.Strength != alerts.Likely || c.Text != "It is at its limits: memory at 98% of its 1 GB limit." {
		t.Fatalf("cause %+v", c)
	}
}

func TestSiteCauseErrorLinesNone(t *testing.T) {
	w := newRWorld(t)
	if _, err := w.pool.Exec(context.Background(), `insert into log_counts (service_id, minute, errors) values ($1, $2, 90), ($1, $3, 50)`,
		w.svc, w.now.Add(-2*time.Minute).Truncate(time.Minute), w.now.Add(-time.Minute).Truncate(time.Minute)); err != nil {
		t.Fatal(err)
	}
	c := w.r.SiteCause(context.Background(), w.ws, w.svc, w.server, alerts.KindErrors, w.now.Add(-5*time.Minute), "")
	if c == nil || c.Strength != alerts.NoClear || !strings.Contains(facts(c), "Its logs have 140 error lines since") {
		t.Fatalf("cause %+v facts %q", c, facts(c))
	}
}

func TestServerCauseHelperUpdate(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	_ = activity.Insert(ctx, w.pool, activity.Entry{WorkspaceID: &w.ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "helper.update",
		TargetKind: "server", TargetID: w.server.String(), Summary: "Updated the helper on edge-01 to v0.4.0."})
	_, _ = w.pool.Exec(ctx, `update activity set at = $1 where action = 'helper.update'`, w.now.Add(-2*time.Minute))
	c := w.r.ServerCause(ctx, w.ws, w.server, w.now)
	if c == nil || c.Strength != alerts.Likely || !strings.Contains(c.Text, "Began 2 minutes after its helper was updated") {
		t.Fatalf("cause %+v", c)
	}
	if none := w.r.ServerCause(ctx, w.ws, w.server, w.now.Add(time.Hour)); none == nil || none.Strength != alerts.NoClear {
		t.Fatalf("an hour later: %+v", none)
	}
}

func TestServerAlertNamesItsDownServices(t *testing.T) {
	w := newRWorld(t)
	_ = w.e.Raise(context.Background(), alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindSiteDown, SubjectKind: "service", SubjectID: w.svc,
		Name: "shop-web", Severity: alerts.Outage, Title: "Errors: shop-web", What: "x"})
	w.serverSilent(t)
	var what string
	_ = w.pool.QueryRow(context.Background(), `select what from alerts where kind = 'server-silent'`).Scan(&what)
	if !strings.Contains(what, "shop-web is down with it.") {
		t.Fatalf("what %q", what)
	}
}
