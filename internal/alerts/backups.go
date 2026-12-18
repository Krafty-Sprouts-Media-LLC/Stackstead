package alerts

// What backups tell people (Phase 4 design, section 10), now as alerts: a
// service whose backup fails, one that is late, a storage nearly full, and
// the control server's own backup. Each opens once, is reminded daily, and
// resolves when backups work again, so the bell and the Alerts page show
// them too. The words are Phase 4's.

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Backups implements backups.Notifier and the platform backup's notifier.
type Backups struct {
	E *Engine
}

// installation is the subject of the control server's own backup.
var installation = uuid.Nil

// servicePath is where a part's backups are: the Backups page with its app's
// line opened and the part chosen (an app has no Backups tab, and a database
// no page of its own, ruling 2026-11-24). A part that is gone links to Backups.
func servicePath(ctx context.Context, q db.Querier, ws, svc uuid.UUID) string {
	base := "/w/" + ws.String() + "/backups"
	var app uuid.UUID
	if err := q.QueryRow(ctx, `select e.project_id from services s join environments e on e.id = s.environment_id
		where s.id = $1 and s.workspace_id = $2`, svc, ws).Scan(&app); err != nil {
		return base
	}
	return base + "?" + url.Values{"app": {app.String()}, "part": {svc.String()}}.Encode()
}

// PartLabel names a part with its app, so two apps' parts of one name read
// apart: "redis in ingenuary" (#1940). A part named for its app ("shop" or
// "shop-web" of shop) is not named twice.
func PartLabel(part, app, slug string) string {
	p, a, s := strings.ToLower(part), strings.ToLower(app), strings.ToLower(slug)
	if app == "" || p == a || strings.HasPrefix(p, a+"-") ||
		// Its short name too: "shop-front-web" in "Shop Front" (#1967).
		s != "" && (p == s || strings.HasPrefix(p, s+"-")) {
		return part
	}
	return part + " in " + app
}

// label is name with its app beside it, when the part is known.
func (b *Backups) label(ctx context.Context, ws, svc uuid.UUID, name string) string {
	var app, slug string
	if err := b.E.Pool.QueryRow(ctx, `select p.name, coalesce(p.slug, '') from services s join environments e on e.id = s.environment_id
		join projects p on p.id = e.project_id where s.id = $1 and s.workspace_id = $2`, svc, ws).Scan(&app, &slug); err != nil {
		return name
	}
	return PartLabel(name, app, slug)
}

func failingAlert(ws, svc uuid.UUID, name, reason, link string) Alert {
	return Alert{WorkspaceID: &ws, Kind: KindBackupFailing, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Action,
		Title:   "Backup failing: " + name,
		What:    "The backup of " + name + " failed.",
		Matters: "Until a backup succeeds, the newest restore point of " + name + " grows older, and more would be lost if you had to restore.",
		Todo:    "Open its backups to read the reason, put it right, then choose Back up now.",
		Detail:  reason,
		Link:    link,
	}
}

func lateAlert(ws, svc uuid.UUID, name string, lastOK *time.Time, link string) Alert {
	what := name + " has not been backed up yet."
	if lastOK != nil {
		what = "Nothing has been backed up for " + name + " since " + lastOK.UTC().Format("2 Jan 2006 15:04 UTC") + "."
	}
	return Alert{WorkspaceID: &ws, Kind: KindBackupLate, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Action,
		Title:   "Backups late: " + name,
		What:    what,
		Matters: "If you had to restore now, everything since then would be lost.",
		Todo:    "Check that its server is online and its storage works, then choose Back up now.",
		Link:    link,
	}
}

func gb(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/(1<<30)) }

func fullAlert(ws, storage uuid.UUID, name string, used, limit int64) Alert {
	return Alert{WorkspaceID: &ws, Kind: KindStorageFull, SubjectKind: "backup-storage", SubjectID: storage, Name: name, Severity: Action,
		Title:   "Storage nearly full: " + name,
		What:    fmt.Sprintf("The storage %s holds %s of its %s limit.", name, gb(used), gb(limit)),
		Matters: "When it is full, new backups to it fail.",
		Todo:    "Raise the limit with your provider and in Stackstead, or keep fewer restore points in the policies that use it.",
		Link:    "/w/" + ws.String() + "/settings/backups",
	}
}

func platformAlert(reason string) Alert {
	return Alert{Kind: KindPlatformBackup, SubjectKind: "installation", SubjectID: installation, Name: "Stackstead itself", Severity: Action,
		Title:   "Backup failing: Stackstead itself",
		What:    "The control server's own backup failed.",
		Matters: "If this server were lost now, rebuilding it would lose everything since the last good backup: projects, settings and history.",
		Todo:    "Open Settings, This installation, to read the reason, put it right, and check the next hourly backup.",
		Detail:  reason,
		Link:    "/",
	}
}

// BackupAlerts are every backups alert for one service, for checking their
// wording.
func BackupAlerts(ws, svc uuid.UUID, name, reason string, lastOK *time.Time) []Alert {
	link := "/w/" + ws.String() + "/backups"
	return []Alert{
		failingAlert(ws, svc, name, reason, link),
		lateAlert(ws, svc, name, lastOK, link),
		lateAlert(ws, svc, name, nil, link),
		fullAlert(ws, uuid.New(), "B2 main", 19<<30, 20<<30),
		platformAlert(reason),
	}
}

func (b *Backups) raise(ctx context.Context, a Alert) {
	if err := b.E.Raise(ctx, a); err != nil {
		b.E.logf("alerts: could not raise %q: %v", a.Title, err)
	}
}

func (b *Backups) clear(ctx context.Context, ws *uuid.UUID, kind string, subject uuid.UUID) {
	if err := b.E.Clear(ctx, ws, kind, subject); err != nil {
		b.E.logf("alerts: could not resolve %s: %v", kind, err)
	}
}

// Failing reports a failed backup.
// Parts of one server that fail for one reason are one alert (#1951).
func (b *Backups) Failing(ctx context.Context, ws, svc uuid.UUID, name, reason string) {
	if b.group(ctx, ws, svc, reason, false, false, nil) {
		return
	}
	name = b.label(ctx, ws, svc, name)
	b.raise(ctx, failingAlert(ws, svc, name, reason, servicePath(ctx, b.E.Pool, ws, svc)))
}

// Late reports a service with nothing backed up recently.
// A part whose failing alert, its own or its server's, already says so is not
// reported late besides it (#1951).
func (b *Backups) Late(ctx context.Context, ws, svc uuid.UUID, name string, lastOK *time.Time) {
	if b.covered(ctx, ws, svc) {
		if err := b.E.ClearInto(ctx, &ws, KindBackupLate, svc, "the alert for its failing backups"); err != nil {
			b.E.logf("alerts: could not fold a late backup: %v", err)
		}
		return
	}
	name = b.label(ctx, ws, svc, name)
	b.raise(ctx, lateAlert(ws, svc, name, lastOK, servicePath(ctx, b.E.Pool, ws, svc)))
}

// Recovered resolves a service's failing and late alerts.
func (b *Backups) Recovered(ctx context.Context, ws, svc uuid.UUID, _ string) {
	b.clear(ctx, &ws, KindBackupFailing, svc)
	b.clear(ctx, &ws, KindBackupLate, svc)
	b.regroup(ctx, ws, svc)
}

// StorageNearlyFull reports a storage at 95% of its limit.
func (b *Backups) StorageNearlyFull(ctx context.Context, ws, storage uuid.UUID, name string, used, limit int64) {
	b.raise(ctx, fullAlert(ws, storage, name, used, limit))
}

// StorageHasRoom resolves a storage's nearly-full alert.
func (b *Backups) StorageHasRoom(ctx context.Context, ws, storage uuid.UUID) {
	b.clear(ctx, &ws, KindStorageFull, storage)
}

// PlatformFailing reports the control server's own backup failing, to the
// installation's channels.
func (b *Backups) PlatformFailing(ctx context.Context, reason string) {
	b.raise(ctx, platformAlert(reason))
}

// PlatformRecovered resolves the control server's own backup alert.
func (b *Backups) PlatformRecovered(ctx context.Context) {
	b.clear(ctx, nil, KindPlatformBackup, installation)
}

// RestoreTestFailedAlert is a failed restore-test alert, for wording and
// cause-line checks.
func RestoreTestFailedAlert(ws, svc uuid.UUID, name, reason string) Alert {
	return testFailedAlert(ws, svc, name, reason, "/w/"+ws.String()+"/backups")
}

func testFailedAlert(ws, svc uuid.UUID, name, reason, link string) Alert {
	return Alert{WorkspaceID: &ws, Kind: KindRestoreTestFailed, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Action,
		Title:   "Restore test failed: " + name,
		What:    "A restore test of " + name + " failed.",
		Matters: "Until a restore test passes, you cannot be sure the newest backup of " + name + " can be brought back.",
		Todo:    "Open its backups: the failed restore test and its reason are at the top of the part's page. Put it right, then wait for the next restore test or choose Back up now.",
		Detail:  reason,
		Link:    link,
		Cause:   &Cause{Strength: Known, Text: reason, Short: reason},
	}
}

func testSkippedAlert(ws, svc uuid.UUID, name, reason, link string) Alert {
	what := "Restore test for " + name + " skipped: " + reason
	if !strings.HasSuffix(what, ".") {
		what += "."
	}
	todo := "Free space on its server, or wait for the next run."
	if i := strings.LastIndex(reason, "Free space on "); i >= 0 {
		todo = strings.TrimSuffix(reason[i:], ".") + "."
	}
	return Alert{WorkspaceID: &ws, Kind: KindRestoreTestSkipped, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Advisory,
		Title:   "Restore test skipped: " + name,
		What:    what,
		Matters: "The backup was not checked this run. The next run tries again.",
		Todo:    todo,
		Link:    link,
		Cause:   &Cause{Strength: Known, Text: reason, Short: reason},
	}
}

func testNoneAlert(ws, svc uuid.UUID, name, link string) Alert {
	return Alert{WorkspaceID: &ws, Kind: KindRestoreTestNone, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Action,
		Title:   "No restore test passed: " + name,
		What:    "No restore test of " + name + " has passed in 35 days.",
		Matters: "A backup never tested recently is a hope. You may not know if the newest copy opens.",
		Todo:    "Check that restore tests are on in Settings, Backups, and that the part's server has room.",
		Link:    link,
		Cause:   &Cause{Strength: Known, Text: "No restore test has passed in 35 days.", Short: "no pass in 35 days"},
	}
}

// TestFailed reports a restore test that failed.
func (b *Backups) TestFailed(ctx context.Context, ws, svc uuid.UUID, name, reason string) {
	name = b.label(ctx, ws, svc, name)
	b.raise(ctx, testFailedAlert(ws, svc, name, reason, servicePath(ctx, b.E.Pool, ws, svc)))
}

// TestSkipped reports a restore test that was skipped (not enough disk, or a
// person's restore was already running).
func (b *Backups) TestSkipped(ctx context.Context, ws, svc uuid.UUID, name, reason string) {
	name = b.label(ctx, ws, svc, name)
	b.raise(ctx, testSkippedAlert(ws, svc, name, reason, servicePath(ctx, b.E.Pool, ws, svc)))
}

// TestRecovered resolves a service's failed and skipped restore-test alerts.
func (b *Backups) TestRecovered(ctx context.Context, ws, svc uuid.UUID) {
	b.clear(ctx, &ws, KindRestoreTestFailed, svc)
	b.clear(ctx, &ws, KindRestoreTestSkipped, svc)
	b.clear(ctx, &ws, KindRestoreTestNone, svc)
}

// TestNone reports that no restore test has passed in 35 days.
func (b *Backups) TestNone(ctx context.Context, ws, svc uuid.UUID, name string) {
	name = b.label(ctx, ws, svc, name)
	b.raise(ctx, testNoneAlert(ws, svc, name, servicePath(ctx, b.E.Pool, ws, svc)))
}

// TestNoneClear resolves the 35-day none alert after a pass.
func (b *Backups) TestNoneClear(ctx context.Context, ws, svc uuid.UUID) {
	b.clear(ctx, &ws, KindRestoreTestNone, svc)
}

// walAlert is a database whose changes are not sent: what says why, and
// how far it can still go back.
func walAlert(ws, svc uuid.UUID, name, words, detail, link string, dropped bool) Alert {
	a := Alert{WorkspaceID: &ws, Kind: KindWALStopped, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Action,
		Title:   "Changes not sent: " + name,
		What:    words,
		Matters: "Until its changes reach its storage again, going back to a second after that is not possible, and more would be lost if you had to restore.",
		Todo:    "Check that its storage works and the server can reach it. Its changes are sent again as soon as it can.",
		Detail:  detail,
		Link:    link,
	}
	if dropped {
		a.Title = "Changes no longer kept: " + name
		a.Matters = "The database kept running, but the changes since then were not kept, so going back to a second after that is not possible."
		a.Todo = "Check that its storage works and the server can reach it. Keeping its changes starts again with a new base backup as soon as it can."
	}
	return a
}

// WALStopped reports a database whose changes stopped reaching its storage.
func (b *Backups) WALStopped(ctx context.Context, ws, svc uuid.UUID, name, words, reason string) {
	b.raise(ctx, walAlert(ws, svc, name, words, reason, servicePath(ctx, b.E.Pool, ws, svc), false))
}

// WALDropped reports that the disk guard dropped a database's changes to
// keep it up.
func (b *Backups) WALDropped(ctx context.Context, ws, svc uuid.UUID, name, words string) {
	b.raise(ctx, walAlert(ws, svc, name, words, "", servicePath(ctx, b.E.Pool, ws, svc), true))
}

// WALNotCopied reports a database whose PostgreSQL cannot copy its changes
// out to be sent, or whose pg_wal folder grows: its disk fills while it
// lasts. It is the same alert as the others for that database, with its
// own words.
func (b *Backups) WALNotCopied(ctx context.Context, ws, svc uuid.UUID, name, words, reason string) {
	a := walAlert(ws, svc, name, words, reason, servicePath(ctx, b.E.Pool, ws, svc), false)
	a.Title = "Changes piling up in PostgreSQL: " + name
	a.Matters = "PostgreSQL keeps every change it has not let go of in its own pg_wal folder. That fills the database's disk, and when it is full the database stops."
	a.Todo = "If its spool folder went missing, the helper makes it again and restarts the database once to reach it; if this stays open, restart the database from its page, and check the server's free disk. Ask why to read PostgreSQL's own words."
	b.raise(ctx, a)
}

// WALSending resolves a database's changes-not-sent alert.
func (b *Backups) WALSending(ctx context.Context, ws, svc uuid.UUID) {
	b.clear(ctx, &ws, KindWALStopped, svc)
}

// KeyWaitingAlert is the alert for a server whose backups wait for the
// backup key (#1629), for checking its wording.
func KeyWaitingAlert(ws, server uuid.UUID, name, reason string) Alert {
	return Alert{WorkspaceID: &ws, Kind: KindBackupKeyWaiting, SubjectKind: "server", SubjectID: server, Name: name, Severity: Action,
		Title:   "Waiting for the backup key: " + name,
		What:    "Nothing on " + name + " has been backed up for 10 minutes: it has not been given the backup key.",
		Matters: "Until " + name + " holds the key, none of its apps are backed up, and restore points grow older.",
		Todo:    reason,
		Link:    "/w/" + ws.String() + "/settings/backups",
		Cause:   &Cause{Strength: Known, Text: reason, Short: name + " has no backup key"},
	}
}

// KeyWaiting reports a server waiting 10 minutes for the backup key.
func (b *Backups) KeyWaiting(ctx context.Context, ws, server uuid.UUID, name, reason string) {
	b.raise(ctx, KeyWaitingAlert(ws, server, name, reason))
}

// KeyWaitsAre resolves the waiting-for-the-key alert of every server not
// in waiting: given the key since (shared, from the kit, a new key or a key
// change), skipped, removed, or with nothing queued any more. One owner
// for the alert, so it never stays open by itself (#1648 review).
func (b *Backups) KeyWaitsAre(ctx context.Context, waiting map[uuid.UUID]bool) {
	// Also, once per look, parts' own failing alerts opened before grouping
	// existed (or by two parts at once) gather into their group (#1951).
	b.foldOpen(ctx)
	b.checkGroups(ctx)
	rows, err := b.E.Pool.Query(ctx, `select workspace_id, subject_id from alerts where kind = $1 and state = 'open'`, KindBackupKeyWaiting)
	if err != nil {
		b.E.logf("alerts: could not read the waiting-for-the-key alerts: %v", err)
		return
	}
	type open struct{ ws, server uuid.UUID }
	var list []open
	for rows.Next() {
		var o open
		if rows.Scan(&o.ws, &o.server) == nil {
			list = append(list, o)
		}
	}
	rows.Close()
	for _, o := range list {
		if !waiting[o.server] {
			b.clear(ctx, &o.ws, KindBackupKeyWaiting, o.server)
		}
	}
}
