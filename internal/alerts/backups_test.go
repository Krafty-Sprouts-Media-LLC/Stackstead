// Phase 4's backup notification tests, against the alerts that now carry
// them: the same words, once a day at most, the workspace's own channels
// only, the platform's own backup to the installation's channels.
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

func TestBackupsAdapterKeepsWording(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	b := &alerts.Backups{E: w.e}
	svc := uuid.New()
	for range 3 {
		b.Failing(ctx, w.ws, svc, "shop-web", "Access Denied.")
		w.now = w.now.Add(time.Hour)
	}
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Backup failing: shop-web" || w.rec.sent[0].Detail != "Access Denied." {
		t.Fatalf("the first day = %v", got)
	}
	w.now = w.now.Add(24 * time.Hour)
	b.Failing(ctx, w.ws, svc, "shop-web", "Access Denied.")
	w.deliver(t)
	if len(w.rec.sent) != 2 {
		t.Fatalf("messages the next day = %d, want 2", len(w.rec.sent))
	}
	b.Recovered(ctx, w.ws, svc, "shop-web")
	b.Recovered(ctx, w.ws, svc, "shop-web")
	w.deliver(t)
	if len(w.rec.sent) != 3 || !strings.Contains(w.rec.sent[2].Subject, "working again") {
		t.Fatalf("sent = %v", w.rec.subjects())
	}
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and summary like '%shop-web%'`, w.ws).Scan(&n)
	if n != 3 {
		t.Fatalf("activity entries = %d, want 3", n)
	}
}

func TestBackupsOtherWorkspacesChannelsGetNothing(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	(&alerts.Backups{E: w.e}).Failing(ctx, uuid.New(), uuid.New(), "x", "y")
	w.deliver(t)
	if len(w.rec.sent) != 0 {
		t.Fatal("another workspace's failure reached this workspace's channel")
	}
}

func TestBackupAlertsHaveNoEmDash(t *testing.T) {
	when := time.Date(2026, 11, 16, 3, 4, 0, 0, time.UTC)
	for _, a := range alerts.BackupAlerts(uuid.New(), uuid.New(), "shop-web", "Access Denied.", &when) {
		title, what, matters, todo := alerts.Recovery(a.Kind, a.Name, 3*time.Hour)
		for _, s := range []string{a.Title, a.What, a.Matters, a.Todo, a.Detail, title, what, matters, todo} {
			if strings.Contains(s, "—") {
				t.Fatalf("em dash in %q", s)
			}
		}
		if a.What == "" || a.Matters == "" || a.Todo == "" || a.Link == "" {
			t.Fatalf("a field is empty: %+v", a)
		}
	}
}

func TestPlatformBackupGoesToInstallationChannels(t *testing.T) {
	w := newWorld(t) // the workspace's channel hears nothing about the platform
	ctx := context.Background()
	w.channel(t, nil)
	b := &alerts.Backups{E: w.e}
	b.PlatformFailing(ctx, "Access Denied.")
	b.PlatformFailing(ctx, "Access Denied.")
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || !strings.Contains(got[0], "Stackstead") {
		t.Fatalf("sent = %v", got)
	}
	w.now = w.now.Add(time.Hour)
	b.PlatformRecovered(ctx)
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 2 || !strings.Contains(got[1], "working again") {
		t.Fatalf("sent after recovery = %v", got)
	}
}
