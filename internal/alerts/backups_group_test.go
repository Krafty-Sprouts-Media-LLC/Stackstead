// One cause, one alert (#1951): many parts of one server that fail or are
// skipped for one reason are one alert for the server and the reason, with
// one email; a part's own failure stays its own alert.
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

const busyReason = "Skipped: the server was busy or offline for over 2 hours, so this backup did not start."

// gworld is a server with apps, each with parts that have backup runs.
type gworld struct {
	*rworld
	storage uuid.UUID
	parts   map[string]uuid.UUID
}

func newGWorld(t *testing.T) *gworld {
	t.Helper()
	g := &gworld{rworld: newRWorld(t), storage: uuid.New(), parts: map[string]uuid.UUID{}}
	if _, err := g.pool.Exec(context.Background(), `insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed)
		values ($1, $2, 'B2', 'e', 'b', 'k', '\x00')`, g.storage, g.ws); err != nil {
		t.Fatal(err)
	}
	return g
}

// app adds an app on the server with the named parts; its parts are keyed "app/part".
func (g *gworld) app(t *testing.T, name string, parts ...string) {
	t.Helper()
	ctx := context.Background()
	proj, env := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into projects (id, workspace_id, name) values ($1, $2, $3)`, []any{proj, g.ws, name}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, g.ws, proj, g.server}},
	} {
		if _, err := g.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range parts {
		id := uuid.New()
		g.parts[name+"/"+p] = id
		if _, err := g.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, settings, status)
			values ($1, $2, $3, 'app', $4, 'nginx', '{}', 'running')`, id, g.ws, env, p); err != nil {
			t.Fatal(err)
		}
	}
}

// run records a finished run of a part.
func (g *gworld) run(t *testing.T, key, status, reason string) {
	t.Helper()
	if _, err := g.pool.Exec(context.Background(), `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, reason, queued_at, finished_at)
		values ($1, $2, $3, $4, $5, 'volumes', $6, $7, $8, $8)`, uuid.New(), g.ws, g.parts[key], g.storage, g.server, status, reason, g.now); err != nil {
		t.Fatal(err)
	}
}

func (g *gworld) open(t *testing.T, kind string) int {
	t.Helper()
	var n int
	_ = g.pool.QueryRow(context.Background(), `select count(*) from alerts where state = 'open' and kind = $1`, kind).Scan(&n)
	return n
}

func (g *gworld) skipNight(t *testing.T, b *alerts.Backups) {
	t.Helper()
	for key := range g.parts {
		g.run(t, key, "skipped", busyReason)
	}
	for key, id := range g.parts {
		b.FailingOnServer(context.Background(), g.ws, id, key[strings.Index(key, "/")+1:], busyReason)
	}
}

func TestSkippedNightIsOneAlertAndOneEmail(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web", "db")
	g.app(t, "blog", "web", "db", "redis")
	b := &alerts.Backups{E: g.e}
	g.skipNight(t, b)
	g.deliver(t)
	if g.open(t, alerts.KindBackupGroup) != 1 || g.open(t, alerts.KindBackupFailing) != 0 || g.openAlerts(t) != 1 {
		t.Fatalf("open: group %d, failing %d, all %d; want one group alert only", g.open(t, alerts.KindBackupGroup), g.open(t, alerts.KindBackupFailing), g.openAlerts(t))
	}
	if got := g.rec.subjects(); len(got) != 1 || !strings.Contains(got[0], "edge-01") || !strings.Contains(got[0], "2 apps (5 parts)") {
		t.Fatalf("emails = %v, want one naming the server, 2 apps and 5 parts", got)
	}
	var what string
	_ = g.pool.QueryRow(context.Background(), `select what from alerts where kind = $1`, alerts.KindBackupGroup).Scan(&what)
	for _, want := range []string{"store", "blog", "busy or offline"} {
		if !strings.Contains(what, want) {
			t.Fatalf("what = %q, want it to name %q", what, want)
		}
	}
	// The same night said again changes nothing, an hour later or a day later.
	g.now = g.now.Add(time.Hour)
	g.skipNight(t, b)
	g.deliver(t)
	if len(g.rec.sent) != 1 {
		t.Fatalf("emails after an hour = %v, want still one", g.rec.subjects())
	}
	g.now = g.now.Add(24 * time.Hour)
	g.skipNight(t, b)
	g.deliver(t)
	if len(g.rec.sent) != 2 {
		t.Fatalf("emails after a day = %v, want one reminder", g.rec.subjects())
	}
}

func TestGroupEndsWhenItsPartsBackUpAndStaysWhileOneFails(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web", "db")
	g.app(t, "blog", "web")
	b := &alerts.Backups{E: g.e}
	g.skipNight(t, b)
	g.deliver(t)
	g.now = g.now.Add(time.Hour)
	for _, key := range []string{"store/web", "store/db"} {
		g.run(t, key, "succeeded", "")
		b.Recovered(context.Background(), g.ws, g.parts[key], "")
	}
	var what string
	if err := g.pool.QueryRow(context.Background(), `select what from alerts where kind = $1 and state = 'open'`, alerts.KindBackupGroup).Scan(&what); err != nil {
		t.Fatalf("the group must stay open while blog/web still fails: %v", err)
	}
	if strings.Contains(what, "store") || !strings.Contains(what, "blog") {
		t.Fatalf("what = %q, want only blog still failing", what)
	}
	g.run(t, "blog/web", "succeeded", "")
	b.Recovered(context.Background(), g.ws, g.parts["blog/web"], "")
	g.deliver(t)
	if g.openAlerts(t) != 0 {
		t.Fatal("the group must resolve when every part backs up again")
	}
	if got := g.rec.subjects(); len(got) != 2 || !strings.Contains(got[1], "working again") {
		t.Fatalf("emails = %v, want the opening and one back", got)
	}
}

func TestOwnReasonStaysPerPart(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web", "db")
	b := &alerts.Backups{E: g.e}
	g.run(t, "store/web", "failed", "Access Denied.")
	g.run(t, "store/db", "failed", "the dump ran out of disk")
	b.Failing(context.Background(), g.ws, g.parts["store/web"], "web", "Access Denied.")
	b.Failing(context.Background(), g.ws, g.parts["store/db"], "db", "the dump ran out of disk")
	if g.open(t, alerts.KindBackupFailing) != 2 || g.open(t, alerts.KindBackupGroup) != 0 {
		t.Fatalf("failing %d, group %d; two reasons are two alerts", g.open(t, alerts.KindBackupFailing), g.open(t, alerts.KindBackupGroup))
	}
}

// A second part failing for the reason of a first folds both into one alert;
// the first's own alert ends without a "working again" email.
func TestSecondPartWithSameReasonGroupsAndFoldsTheFirst(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web")
	g.app(t, "blog", "web")
	b := &alerts.Backups{E: g.e}
	g.run(t, "store/web", "failed", "Access Denied.")
	b.Failing(context.Background(), g.ws, g.parts["store/web"], "web", "Access Denied.")
	g.run(t, "blog/web", "failed", "Access Denied.")
	b.Failing(context.Background(), g.ws, g.parts["blog/web"], "web", "Access Denied.")
	g.deliver(t)
	if g.open(t, alerts.KindBackupFailing) != 0 || g.open(t, alerts.KindBackupGroup) != 1 {
		t.Fatalf("failing %d, group %d; want the two folded into one", g.open(t, alerts.KindBackupFailing), g.open(t, alerts.KindBackupGroup))
	}
	for _, s := range g.rec.subjects() {
		if strings.Contains(s, "working again") {
			t.Fatalf("folding must not say the backups work again: %v", g.rec.subjects())
		}
	}
	// The first part's email had not gone out when its alert ended, so only the group's does.
	if got := g.rec.subjects(); len(got) != 1 || !strings.Contains(got[0], "Backups failing on edge-01") {
		t.Fatalf("emails = %v, want the group's only", got)
	}
}

func TestLateIsNotSeparateWhenFailingCoversIt(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web", "db")
	g.app(t, "blog", "web")
	b := &alerts.Backups{E: g.e}
	g.skipNight(t, b)
	g.deliver(t)
	g.now = g.now.Add(26 * time.Hour)
	for key, id := range g.parts {
		b.Late(context.Background(), g.ws, id, key, nil)
	}
	g.deliver(t)
	if g.open(t, alerts.KindBackupLate) != 0 || len(g.rec.sent) != 1 {
		t.Fatalf("late %d, emails %v; the group already covers every part", g.open(t, alerts.KindBackupLate), g.rec.subjects())
	}
	// A part with a per-part failing alert of its own is covered too.
	g2 := newGWorld(t)
	g2.app(t, "store", "web")
	b2 := &alerts.Backups{E: g2.e}
	g2.run(t, "store/web", "failed", "Access Denied.")
	b2.Failing(context.Background(), g2.ws, g2.parts["store/web"], "web", "Access Denied.")
	b2.Late(context.Background(), g2.ws, g2.parts["store/web"], "web", nil)
	if g2.open(t, alerts.KindBackupLate) != 0 {
		t.Fatal("late must not alert beside the part's own failing alert")
	}
	// A part nothing covers is late as before.
	g2.app(t, "blog", "web")
	b2.Late(context.Background(), g2.ws, g2.parts["blog/web"], "web", nil)
	if g2.open(t, alerts.KindBackupLate) != 1 {
		t.Fatal("a part nothing covers must still alert as late")
	}
}

// The per-part alerts open before the update fold into one alert with no
// message, so an upgrade sends no burst.
func TestOpenPerPartAlertsFoldQuietlyOnUpgrade(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web", "db")
	g.app(t, "blog", "web")
	ctx := context.Background()
	for key, id := range g.parts {
		g.run(t, key, "failed", "Access Denied.")
		a := alerts.BackupAlerts(g.ws, id, key, "Access Denied.", nil)[0]
		if err := g.e.Raise(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	g.deliver(t)
	before := len(g.rec.sent)
	if before != 3 || g.open(t, alerts.KindBackupFailing) != 3 {
		t.Fatalf("setup: sent %d, open %d", before, g.open(t, alerts.KindBackupFailing))
	}
	b := &alerts.Backups{E: g.e}
	b.KeyWaitsAre(ctx, nil)
	b.KeyWaitsAre(ctx, nil)
	g.deliver(t)
	if g.open(t, alerts.KindBackupFailing) != 0 || g.open(t, alerts.KindBackupGroup) != 1 || len(g.rec.sent) != before {
		t.Fatalf("failing %d, group %d, emails %d (was %d); want one group alert and no new email",
			g.open(t, alerts.KindBackupFailing), g.open(t, alerts.KindBackupGroup), len(g.rec.sent), before)
	}
}
