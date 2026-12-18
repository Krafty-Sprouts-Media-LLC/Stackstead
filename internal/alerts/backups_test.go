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
	// A failing backup is data at risk, so it wakes: said again an hour
	// after it opened (not within the hour), then once a day.
	for range 3 {
		b.Failing(ctx, w.ws, svc, "shop-web", "Access Denied.")
		w.now = w.now.Add(20 * time.Minute)
	}
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Backup failing: shop-web" || w.rec.sent[0].Detail != "Access Denied." {
		t.Fatalf("the first hour = %v", got)
	}
	w.now = w.now.Add(24 * time.Hour)
	b.Failing(ctx, w.ws, svc, "shop-web", "Access Denied.")
	w.deliver(t)
	if len(w.rec.sent) != 2 {
		t.Fatalf("messages after the first hour = %d, want 2", len(w.rec.sent))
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

// A part's backups are on the Backups page, its app's line opened with the
// part chosen: an app has no Backups tab, and a database no page of its own
// (ruling 2026-11-24).
func TestBackupAlertLinksToItsAppsLineOnBackups(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	(&alerts.Backups{E: w.e}).Failing(ctx, w.ws, w.svc, "shop-web", "Access Denied.")
	var link string
	if err := w.pool.QueryRow(ctx, `select link from alerts where workspace_id = $1 and subject_id = $2`, w.ws, w.svc).Scan(&link); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(link, "/backups?") || !strings.Contains(link, "app=") || !strings.Contains(link, "part=shop-web") ||
		strings.Contains(link, "/apps/") || strings.Contains(link, "/databases/") {
		t.Fatalf("link = %q", link)
	}
}

func TestChangesNotSentAlert(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	b := &alerts.Backups{E: w.e}
	svc := uuid.New()
	words := "orders-db stopped sending its changes, 12 minutes ago. You can still go back to any second up to 14:20 UTC, but not after."
	b.WALStopped(ctx, w.ws, svc, "orders-db", words, "The storage refused the upload: access denied.")
	b.WALStopped(ctx, w.ws, svc, "orders-db", words, "The storage refused the upload: access denied.")
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Changes not sent: orders-db" || !strings.Contains(w.rec.sent[0].What, words) {
		t.Fatalf("sent = %v", got)
	}
	// It ends when its changes are sent again; said once.
	b.WALSending(ctx, w.ws, svc)
	b.WALSending(ctx, w.ws, svc)
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 2 || !strings.Contains(got[1], "Changes sent again: orders-db") {
		t.Fatalf("sent = %v", got)
	}
	// The disk guard's drop says what was given up, with its own title.
	guard := "To keep orders-db running, Stackstead stopped keeping its changes at 15:42 UTC. You can go back to any second up to 14:20 UTC, but not after, until sending works again."
	b.WALDropped(ctx, w.ws, svc, "orders-db", guard)
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 3 || got[2] != "Changes no longer kept: orders-db" || !strings.Contains(w.rec.sent[2].What, guard) {
		t.Fatalf("sent = %v", got)
	}
	// Sending again ends it too.
	b.WALSending(ctx, w.ws, svc)
	w.deliver(t)
	if len(w.rec.sent) != 4 {
		t.Fatalf("sent = %v", w.rec.subjects())
	}
}

// #1629 (#1648 review): one call owns the waiting-for-the-key alerts. Each
// look names the servers waiting now; every other open one closes, however
// its server stopped waiting, and the one still waiting stays open.
func TestKeyWaitsAreClosesEveryServerNoLongerWaiting(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	b := &alerts.Backups{E: w.e}
	stillWaits, given := uuid.New(), uuid.New()
	b.KeyWaiting(ctx, w.ws, stillWaits, "serverla", "No server holds the backup key.")
	b.KeyWaiting(ctx, w.ws, given, "web-02", "No server holds the backup key.")
	b.KeyWaitsAre(ctx, map[uuid.UUID]bool{stillWaits: true})
	state := func(server uuid.UUID) string {
		var s string
		_ = w.pool.QueryRow(ctx, `select state from alerts where kind = $1 and subject_id = $2 order by opened_at desc limit 1`,
			alerts.KindBackupKeyWaiting, server).Scan(&s)
		return s
	}
	if state(stillWaits) != "open" || state(given) == "open" {
		t.Fatalf("still waiting: %s, given the key: %s", state(stillWaits), state(given))
	}
	b.KeyWaitsAre(ctx, map[uuid.UUID]bool{})
	if state(stillWaits) == "open" {
		t.Fatal("an alert stayed open with no server waiting")
	}
}

// Two apps can have a part of one name: the alert says which app (#1940).
func TestBackupAlertsNameTheApp(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	b := &alerts.Backups{E: w.e}
	b.TestFailed(ctx, w.ws, w.svc, "redis", "The copy had no keys.")
	var title, what, todo string
	if err := w.pool.QueryRow(ctx, `select title, what, todo from alerts where workspace_id = $1 and kind = $2 and subject_id = $3`,
		w.ws, alerts.KindRestoreTestFailed, w.svc).Scan(&title, &what, &todo); err != nil {
		t.Fatal(err)
	}
	if title != "Restore test failed: redis in Shop" || !strings.Contains(what, "redis in Shop") {
		t.Fatalf("title %q, what %q; want the app named beside the part", title, what)
	}
	if !strings.Contains(todo, "top of the part's page") {
		t.Fatalf("todo %q does not say where the reason is", todo)
	}
}

func TestPartLabel(t *testing.T) {
	for _, c := range []struct{ part, app, slug, want string }{
		{"redis", "ingenuary", "ingenuary", "redis in ingenuary"},
		{"shop-web", "Shop", "shop", "shop-web"},
		{"Shop", "shop", "shop", "Shop"},
		{"redis", "re", "re", "redis in re"},
		{"shopfront", "shop", "shop", "shopfront in shop"},
		{"redis", "", "", "redis"},
		// #1967: an app named in words is matched by its slug too.
		{"shop-front-web", "Shop Front", "shop-front", "shop-front-web"},
		{"shop-front", "Shop Front", "shop-front", "shop-front"},
	} {
		if got := alerts.PartLabel(c.part, c.app, c.slug); got != c.want {
			t.Errorf("PartLabel(%q, %q, %q) = %q; want %q", c.part, c.app, c.slug, got, c.want)
		}
	}
}
