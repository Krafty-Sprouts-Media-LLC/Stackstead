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
// the first's own alert ends without a "working again" email. The first part's
// email had already gone out, so the owner gets that one and the group's.
func TestSecondPartWithSameReasonGroupsAndFoldsTheFirst(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web")
	g.app(t, "blog", "web")
	b := &alerts.Backups{E: g.e}
	g.run(t, "store/web", "failed", "Access Denied.")
	b.Failing(context.Background(), g.ws, g.parts["store/web"], "web", "Access Denied.")
	g.deliver(t)
	g.run(t, "blog/web", "failed", "Access Denied.")
	b.Failing(context.Background(), g.ws, g.parts["blog/web"], "web", "Access Denied.")
	g.deliver(t)
	if g.open(t, alerts.KindBackupFailing) != 0 || g.open(t, alerts.KindBackupGroup) != 1 {
		t.Fatalf("failing %d, group %d; want the two folded into one", g.open(t, alerts.KindBackupFailing), g.open(t, alerts.KindBackupGroup))
	}
	got := g.rec.subjects()
	if len(got) != 2 || got[0] != "Backup failing: web in store" || !strings.Contains(got[1], "Backups failing on edge-01") {
		t.Fatalf("emails = %v, want the first part's, then the group's, and no \"working again\"", got)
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

// The rules' sweep ends alerts whose subject is gone; a group's subject is not
// a server, so it must stay, and no part may then turn up late.
func TestRulesSweepKeepsTheGroup(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web", "db")
	g.app(t, "blog", "web")
	b := &alerts.Backups{E: g.e}
	g.skipNight(t, b)
	g.deliver(t)
	g.tick(t, time.Minute)
	g.tick(t, 30*time.Second)
	g.now = g.now.Add(26 * time.Hour)
	g.seen(t)
	for key, id := range g.parts {
		b.Late(context.Background(), g.ws, id, key, nil)
	}
	g.step(t)
	g.deliver(t)
	if g.open(t, alerts.KindBackupGroup) != 1 || g.open(t, alerts.KindBackupLate) != 0 {
		t.Fatalf("group %d, late %d; the sweep must leave the group open", g.open(t, alerts.KindBackupGroup), g.open(t, alerts.KindBackupLate))
	}
	if len(g.rec.sent) != 1 {
		t.Fatalf("emails = %v, want only the group's opening", g.rec.subjects())
	}
	// A group whose server is gone is swept.
	if _, err := g.pool.Exec(context.Background(), `update servers set removed_at = $2 where id = $1`, g.server, g.now); err != nil {
		t.Fatal(err)
	}
	g.step(t)
	if g.open(t, alerts.KindBackupGroup) != 0 {
		t.Fatal("a group about a removed server must end")
	}
}

// "Only what is mine" people hear a group for the apps they were added to.
func TestGroupIsMineForTheAppsItHolds(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web")
	g.app(t, "blog", "web")
	ctx := context.Background()
	mine, other := uuid.New(), uuid.New()
	for i, u := range []uuid.UUID{mine, other} {
		if _, err := g.pool.Exec(ctx, `insert into users (id, email, password_hash) values ($1, $2, 'x')`, u, u.String()+"@example.com"); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := g.pool.Exec(ctx, `insert into project_people (project_id, user_id)
		select p.id, $2 from projects p where p.workspace_id = $1 and p.name = 'store'`, g.ws, mine); err != nil {
		t.Fatal(err)
	}
	b := &alerts.Backups{E: g.e}
	g.skipNight(t, b)
	var id uuid.UUID
	var name string
	var srv uuid.UUID
	if err := g.pool.QueryRow(ctx, `select subject_id, server_id, name from alerts where kind = $1`, alerts.KindBackupGroup).Scan(&id, &srv, &name); err != nil {
		t.Fatal(err)
	}
	_ = name
	r := g.e.RouteOf(ctx, g.pool, alerts.Alert{WorkspaceID: &g.ws, Kind: alerts.KindBackupGroup, SubjectKind: "server", SubjectID: id, ServerID: &srv,
		Severity: alerts.Action, Detail: busyReason})
	if len(r.Mine) != 1 || r.Mine[0] != mine {
		t.Fatalf("mine = %v, want only the person added to store", r.Mine)
	}
}

func TestGroupWordsNameNoAppForSomeoneWhoSeesNone(t *testing.T) {
	ms := []alerts.GroupMember{{AppName: "store", Name: "web"}, {AppName: "store", Name: "db"}}
	title, what, _ := alerts.GroupWords("biokpo", busyReason, ms, 3)
	if !strings.Contains(title, "1 app (2 parts)") || !strings.Contains(what, "store") {
		t.Fatalf("title %q, what %q", title, what)
	}
	title, what, todo := alerts.GroupWords("biokpo", busyReason, nil, 3)
	for _, s := range []string{title, what, todo} {
		if strings.Contains(s, "store") || strings.Contains(s, "(") {
			t.Fatalf("%q names an app or its parts", s)
		}
	}
	if title != "Backups skipped on biokpo for 3 parts" {
		t.Fatalf("title = %q", title)
	}
}

func TestMutedPartsLeaveTheGroup(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web", "db")
	ctx := context.Background()
	b := &alerts.Backups{E: g.e}
	mute := func(key string) {
		if _, err := g.pool.Exec(ctx, `insert into alert_mutes (workspace_id, kind, subject_id) values ($1, 'backup-failing', $2)`, g.ws, g.parts[key]); err != nil {
			t.Fatal(err)
		}
	}
	mute("store/db")
	g.skipNight(t, b)
	var what string
	if err := g.pool.QueryRow(ctx, `select what from alerts where kind = $1`, alerts.KindBackupGroup).Scan(&what); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(what, "1 part") || strings.Contains(what, "db") {
		t.Fatalf("what = %q, want the muted part left out", what)
	}
	mute("store/web")
	if _, err := g.pool.Exec(ctx, `update alerts set state = 'resolved' where kind = $1`, alerts.KindBackupGroup); err != nil {
		t.Fatal(err)
	}
	g.skipNight(t, b)
	if g.open(t, alerts.KindBackupGroup) != 0 {
		t.Fatal("with every part muted there is no group")
	}
}

func TestFoldKeepsAPartWithItsOwnReason(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web", "db")
	g.app(t, "blog", "web")
	ctx := context.Background()
	b := &alerts.Backups{E: g.e}
	// store/db fails on its own; the other two share a reason.
	g.run(t, "store/db", "failed", "the dump ran out of disk")
	b.Failing(ctx, g.ws, g.parts["store/db"], "db", "the dump ran out of disk")
	g.run(t, "store/web", "failed", "Access Denied.")
	b.Failing(ctx, g.ws, g.parts["store/web"], "web", "Access Denied.")
	g.run(t, "blog/web", "failed", "Access Denied.")
	b.Failing(ctx, g.ws, g.parts["blog/web"], "web", "Access Denied.")
	if g.open(t, alerts.KindBackupGroup) != 1 || g.open(t, alerts.KindBackupFailing) != 1 {
		t.Fatalf("group %d, failing %d; the part with its own reason keeps its alert", g.open(t, alerts.KindBackupGroup), g.open(t, alerts.KindBackupFailing))
	}
}

// A part deleted from under a group leaves it; with none left it ends.
func TestEachLookEndsAGroupWithNoPartsLeft(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web")
	g.app(t, "blog", "web")
	ctx := context.Background()
	b := &alerts.Backups{E: g.e}
	g.skipNight(t, b)
	if _, err := g.pool.Exec(ctx, `delete from services where id = $1`, g.parts["store/web"]); err != nil {
		t.Fatal(err)
	}
	b.KeyWaitsAre(ctx, nil)
	var what string
	if err := g.pool.QueryRow(ctx, `select what from alerts where kind = $1 and state = 'open'`, alerts.KindBackupGroup).Scan(&what); err != nil || strings.Contains(what, "store") {
		t.Fatalf("what = %q, err %v; want the deleted part gone", what, err)
	}
	if _, err := g.pool.Exec(ctx, `delete from services where id = $1`, g.parts["blog/web"]); err != nil {
		t.Fatal(err)
	}
	g.deliver(t)
	before := len(g.rec.sent)
	b.KeyWaitsAre(ctx, nil)
	if g.open(t, alerts.KindBackupGroup) != 0 {
		t.Fatal("a group with no parts left must end")
	}
	// Its parts were removed, not backed up: no "working again" (#1958).
	g.deliver(t)
	if len(g.rec.sent) != before {
		t.Fatalf("emails after it ended: %v; want none", g.rec.subjects()[before:])
	}
}

// Skips for a missing key are the story of the server's key alert: the group
// says nothing while it stands.
func TestNoKeyGroupIsHeldUnderTheKeyAlert(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web", "db")
	ctx := context.Background()
	b := &alerts.Backups{E: g.e}
	b.KeyWaiting(ctx, g.ws, g.server, "edge-01", "Give it the key.")
	g.deliver(t)
	noKey := "Skipped: this server has not been given the backup key yet. A server that holds it must be online to share it."
	for key, id := range g.parts {
		g.run(t, key, "skipped", noKey)
		b.FailingOnServer(ctx, g.ws, id, key, noKey)
	}
	g.deliver(t)
	if len(g.rec.sent) != 1 || g.open(t, alerts.KindBackupGroup) != 1 {
		t.Fatalf("emails = %v, group %d; want the key alert's only", g.rec.subjects(), g.open(t, alerts.KindBackupGroup))
	}
}

// Whoever was sent a group as theirs hears when it ends.
func TestEndedGroupIsMineForWhoWasSentIt(t *testing.T) {
	g := newGWorld(t)
	g.app(t, "store", "web")
	g.app(t, "blog", "web")
	ctx := context.Background()
	b := &alerts.Backups{E: g.e}
	g.skipNight(t, b)
	var id, srv, ch uuid.UUID
	if err := g.pool.QueryRow(ctx, `select id, server_id from alerts where kind = $1`, alerts.KindBackupGroup).Scan(&id, &srv); err != nil {
		t.Fatal(err)
	}
	_ = g.pool.QueryRow(ctx, `select id from notification_channels limit 1`).Scan(&ch)
	mine, other := uuid.New(), uuid.New()
	for _, u := range []uuid.UUID{mine, other} {
		if _, err := g.pool.Exec(ctx, `insert into users (id, email, password_hash) values ($1, $2, 'x')`, u, u.String()+"@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	for u, m := range map[uuid.UUID]bool{mine: true, other: false} {
		if _, err := g.pool.Exec(ctx, `insert into notification_outbox (id, channel_id, message, alert_id, user_id, mine) values (gen_random_uuid(), $1, '{}', $2, $3, $4)`, ch, id, u, m); err != nil {
			t.Fatal(err)
		}
	}
	r := g.e.RouteOf(ctx, g.pool, alerts.Alert{WorkspaceID: &g.ws, Kind: alerts.KindBackupGroup, Severity: alerts.Action}.Stored(id))
	if len(r.Mine) != 1 || r.Mine[0] != mine {
		t.Fatalf("mine = %v, want only who was sent it as theirs", r.Mine)
	}
}

func TestGroupWordsOfAnEndedGroupNameNothing(t *testing.T) {
	title, what, _ := alerts.GroupWords("biokpo", busyReason, nil, 0)
	if title != "Backups skipped on biokpo" || strings.Contains(what, "(") || strings.Contains(what, "part") || strings.Contains(what, "app") {
		t.Fatalf("title %q, what %q", title, what)
	}
}
