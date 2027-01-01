// Package alerts keeps one row per problem (a rule and what it is about) and
// says it through the notification outbox: once when it opens, at most once
// a day while it lasts (an alert that wakes people first after an hour), and
// once when it resolves, with how long it lasted.
// A snoozed alert stays open but says nothing; a muted rule raises nothing
// for that service or server.
package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/links"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// Severities, most urgent first.
const (
	Outage   = "outage"
	Action   = "action"
	Advisory = "advisory"
)

// Kinds of alert: one per rule.
const (
	KindSiteDown     = "site-down"
	KindErrors       = "errors"
	KindSlow         = "slow"
	KindCrashing     = "crashing"
	KindStopped      = "stopped"
	KindServerSilent = "server-silent"
	// KindDockerDown is a server whose Docker answers that it is not running
	// while its helper is heard (#1961).
	KindDockerDown    = "docker-down"
	KindDiskFilling   = "disk-filling"
	KindDiskFull      = "disk-full"
	KindDeployFailed  = "deploy-failed"
	KindRunFailed     = "run-failed"
	KindRunMissed     = "run-missed"
	KindCheckinMissed = "checkin-missed"
	KindCertExpiring  = "cert-expiring"
	KindBackupFailing = "backup-failing"
	KindBackupLate    = "backup-late"
	// KindBackupGroup is many parts of one server whose backups fail or are
	// skipped for one reason, as one alert about the server (#1951).
	KindBackupGroup    = "backup-group"
	KindStorageFull    = "storage-full"
	KindPlatformBackup = "platform-backup"
	// KindBackupKeyWaiting is a server whose backups have waited 10 minutes
	// for the backup key (#1629).
	KindBackupKeyWaiting = "backup-key-waiting"
	// Restore-test outcomes (Phase 8 rest).
	KindRestoreTestFailed  = "restore-test-failed"
	KindRestoreTestSkipped = "restore-test-skipped"
	KindRestoreTestNone    = "restore-test-none"
	KindControlOffline     = "control-offline"
	// KindControlUnreached is the gate shut for over 30 minutes (#564).
	KindControlUnreached = "control-unreached"
	// KindChecksOverCap is more uptime checks than are run (#570).
	KindChecksOverCap = "uptime-over-cap"
	KindAssistantCap  = "assistant-cap"
	// KindChannelFailing is a notification channel that cannot deliver.
	KindChannelFailing = "channel-failing"
	// KindUnreachable is a server visitors cannot reach on ports 80 and 443
	// (internal/reach).
	KindUnreachable = "unreachable"
	// KindSitesDown is every address checked on one server failing at once
	// (#298): one alert about the server, each site's own waiting under it.
	KindSitesDown = "sites-down"
	// KindWrongPort is an app part that listens on none of the port
	// visitors are sent to (issue 454).
	KindWrongPort = "wrong-port"
	// KindLimit is a limit a person set on an app's measure (Phase 8 rest).
	KindLimit = "limit"
	// KindDatabaseSignIn is an app that cannot sign in to its database as
	// its own user (Phase 9 database tools, internal/databases/users.go).
	KindDatabaseSignIn = "database-signin"
	// KindWALStopped is a database whose changes are not reaching its
	// storage, or whose changes the disk guard dropped to keep it up (Phase
	// 9 point-in-time): data at risk.
	KindWALStopped = "wal-stopped"

	// KindPartErrors: a part with no health check, which only runs, writes
	// errors minute after minute (#905).
	KindPartErrors = "part-errors"

	// KindMailStopped: a part with the workspace's mail switched on whose
	// last deploy no longer filled it, because it sets a mail variable
	// itself (#1286 review).
	KindMailStopped = notify.KindMailStopped

	// KindSecurityNotice is a security notice (#36) that gave up without
	// arriving: recorded once, already over, so someone sees it.
	KindSecurityNotice = "security-notice"

	// KindMoveChoose is a move whose quiet time on the old server ended
	// after the switch: the app runs on neither server until an owner
	// keeps the copy on the new server (#546, #1433 review).
	KindMoveChoose = "move-choose"
)

// Kinds lists every kind, for checking input.
var Kinds = []string{KindSiteDown, KindErrors, KindSlow, KindCrashing, KindStopped, KindServerSilent, KindDockerDown, KindDiskFilling, KindDiskFull,
	KindDeployFailed, KindRunFailed, KindRunMissed, KindCheckinMissed, KindCertExpiring, KindBackupFailing, KindBackupLate, KindBackupGroup,
	KindStorageFull, KindPlatformBackup, KindControlOffline, KindControlUnreached, KindChecksOverCap, KindAssistantCap, KindChannelFailing, KindUnreachable, KindWrongPort,
	KindRestoreTestFailed, KindRestoreTestSkipped, KindRestoreTestNone, KindLimit, KindDatabaseSignIn, KindVisitorsStopped, KindWALStopped, KindPartErrors, KindMailStopped, KindSitesDown,
	KindOOMKill, KindServerOOM, KindServerMemoryShort, KindMemoryGrowing, KindSecurityNotice, KindMoveChoose, KindBackupKeyWaiting, KindDeployWaiting, KindAIRequest, KindDiskOutside}

// RemindAfter is how often an open alert is said again.
const RemindAfter = 24 * time.Hour

// dailyOnly are the kinds that never take the early reminder of a wake.
var dailyOnly = map[string]bool{KindBackupFailing: true, KindBackupLate: true, KindBackupGroup: true}

// WakeRemindFirst is when an alert that wakes people is first said again,
// if nobody has quieted it: an hour after it opened, then every RemindAfter.
const WakeRemindFirst = time.Hour

// reminderDue reports whether an open alert is to be said again now.
//
// Backup alerts are said again once a day at most, wake or not: a night's
// skipped backups is not an outage, and an hour's reminder is a second email
// for one cause (#1951).
func reminderDue(kind string, level notify.Level, opened time.Time, lastSent *time.Time, now time.Time) bool {
	if lastSent == nil {
		return true
	}
	if level == notify.Wake && !dailyOnly[kind] && !lastSent.After(opened) {
		return now.Sub(opened) >= WakeRemindFirst
	}
	return now.Sub(*lastSent) >= RemindAfter
}

// Alert is a problem as a rule sees it. WorkspaceID nil means the
// installation (its own channels). Link is a dashboard path.
type Alert struct {
	WorkspaceID *uuid.UUID
	Kind        string
	SubjectKind string // service, server, check, backup-storage, installation
	SubjectID   uuid.UUID
	Name        string // what it is about, as people know it
	Severity    string
	Title       string // a message's subject line
	What        string
	Matters     string
	Todo        string
	Detail      string
	Link        string
	// FullInDays is the days a Disk filling alert says are left; 0 for every other kind.
	FullInDays float64
	// Quiet opens the alert without saying it: it takes the place of alerts
	// that were already said (a group that folds parts' own alerts).
	Quiet bool
	// ServerID is the server a grouped backup alert is about; nil for every other kind.
	ServerID *uuid.UUID
	// id is the stored alert, set when it is being resolved.
	id uuid.UUID
	// Cause is why it happened, as far as Stackstead can tell; nil for
	// kinds that take none.
	Cause *Cause
}

// Engine opens, reminds and resolves alerts.
type Engine struct {
	Pool   *pgxpool.Pool
	Notify *notify.Deps
	Now    func() time.Time
	Logf   func(string, ...any)
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) logf(format string, args ...any) {
	if e.Logf != nil {
		e.Logf(format, args...)
	}
}

// message is an alert's text, with the dashboard address in front of its link.
func (e *Engine) message(title, what, matters, todo, detail, link string) notify.Message {
	m := notify.Message{Subject: title, What: what, Matters: matters, Todo: todo, Detail: detail}
	if link != "" {
		m.Link = e.Notify.Public() + link
	}
	return m
}

// alertMessage is an alert's message, with its cause's line and its
// cause's What to do when it has one.
func (e *Engine) alertMessage(a Alert) notify.Message {
	m := e.message(a.Title, a.What, a.Matters, a.todo(), a.Detail, a.Link)
	m.CauseLine = a.Cause.Line()
	return m
}

// appAlertPage is the address of alert id on its app's own Alerts page, where
// it can still be read after it ended (#2530); empty when it is about no app.
func appAlertPage(ctx context.Context, q db.Querier, a Alert, id uuid.UUID) string {
	if a.WorkspaceID == nil {
		return ""
	}
	svc := serviceOf(ctx, q, a)
	if svc == nil {
		return ""
	}
	var app uuid.UUID
	var env string
	if err := q.QueryRow(ctx, `select e.project_id, e.name from services s join environments e on e.id = s.environment_id
		where s.id = $1 and s.workspace_id = $2`, *svc, *a.WorkspaceID).Scan(&app, &env); err != nil {
		return ""
	}
	return "/w/" + a.WorkspaceID.String() + "/projects/" + app.String() + "/alerts?" + url.Values{"alert": {id.String()}, "env": {env}}.Encode()
}

// titled is an alert's title as a message's first line: with its app when it
// is about a part (#2514), as several apps may each have a part called web,
// and with the copy when that is not the app's production. What the title
// says already is not said again.
func titled(ctx context.Context, q db.Querier, a Alert) string {
	if a.SubjectKind != "service" || a.WorkspaceID == nil {
		return a.Title
	}
	apps, err := activity.Apps(ctx, q, *a.WorkspaceID, []activity.Row{{Entry: activity.Entry{TargetKind: "service", TargetID: a.SubjectID.String()}}})
	app := apps[0]
	if err != nil || app.Name == "" {
		return a.Title
	}
	var add []string
	if !says(a.Title, app.Name) {
		add = append(add, app.Name)
	}
	if app.Copy != "" && !says(a.Title, app.Copy) {
		add = append(add, app.Copy+" copy")
	}
	if len(add) == 0 {
		return a.Title
	}
	return a.Title + " (" + strings.Join(add, ", ") + ")"
}

// says reports whether text has name as words of its own: "shop-web" does
// not say "shop".
func says(text, name string) bool {
	inWord := func(r rune) bool { return r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	for at := 0; ; {
		i := strings.Index(text[at:], name)
		if i < 0 {
			return false
		}
		before, _ := utf8.DecodeLastRuneInString(text[:at+i])
		after, _ := utf8.DecodeRuneInString(text[at+i+len(name):])
		if !inWord(before) && !inWord(after) {
			return true
		}
		at += i + len(name)
	}
}

// todo is What to do: the cause's when it has one.
func (a Alert) todo() string {
	if a.Cause != nil && a.Cause.Todo != "" {
		return a.Cause.Todo
	}
	return a.Todo
}

// causeColumns are the stored form of a cause.
func (a Alert) causeColumns() (strength, text, short string, facts []byte, action []byte, causedBy *uuid.UUID) {
	facts = []byte("[]")
	c := a.Cause
	if c == nil {
		return
	}
	if len(c.Facts) > 0 {
		f := c.Facts
		if len(f) > 3 {
			f = f[:3]
		}
		facts, _ = json.Marshal(f)
	}
	if c.Action != nil {
		action, _ = json.Marshal(c.Action)
	}
	return c.Strength, c.Text, c.Short, facts, action, c.CausedBy
}

// explainedBy checks the alert a cause points to: it must be open, not
// this alert, and not held by this alert (a loop). It returns that alert's
// name, and whether this alert should be held back: only for a known cause.
func (e *Engine) explainedBy(ctx context.Context, tx pgx.Tx, self uuid.UUID, c *Cause) (name string, ok, hold bool) {
	if c == nil || c.CausedBy == nil || *c.CausedBy == self {
		return "", false, false
	}
	var by *uuid.UUID
	err := tx.QueryRow(ctx, `select name, caused_by from alerts where id = $1 and state = 'open'`, *c.CausedBy).Scan(&name, &by)
	if err != nil || (by != nil && *by == self) {
		return "", false, false
	}
	return name, true, c.Strength == Known
}

// Muted reports whether a rule is turned off for a service or server.
func Muted(ctx context.Context, q db.Querier, ws *uuid.UUID, kind string, subject uuid.UUID) bool {
	if ws == nil {
		return false
	}
	var n int
	_ = q.QueryRow(ctx, `select count(*) from alert_mutes where workspace_id = $1 and kind = $2 and subject_id = $3`, *ws, kind, subject).Scan(&n)
	return n > 0
}

// Raise opens a's alert, or, if it is open, keeps its words current and
// reminds people once a day unless it is snoozed. A muted rule does nothing.
func (e *Engine) Raise(ctx context.Context, a Alert) error {
	if Muted(ctx, e.Pool, a.WorkspaceID, a.Kind, a.SubjectID) {
		return nil
	}
	// Links are written with ids; people get them with names (issue 453).
	a.Link = links.Named(ctx, e.Pool, a.Link)
	if a.Cause != nil && a.Cause.Action != nil {
		action := *a.Cause.Action
		action.Link = links.Named(ctx, e.Pool, action.Link)
		a.Cause.Action = &action
	}
	now := e.now()
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id uuid.UUID
	var lastSent, snoozedUntil *time.Time
	var opened time.Time
	var tillResolved, wasHeld bool
	err = tx.QueryRow(ctx, `select id, opened_at, last_sent_at, snoozed_until, snoozed_till_resolved, held from alerts
		where workspace_id is not distinct from $1 and kind = $2 and subject_id = $3 and state = 'open' for update`,
		a.WorkspaceID, a.Kind, a.SubjectID).Scan(&id, &opened, &lastSent, &snoozedUntil, &tillResolved, &wasHeld)
	if errors.Is(err, pgx.ErrNoRows) {
		id = uuid.Must(uuid.NewV7())
	} else if err != nil {
		return err
	}
	byName, byOK, hold := e.explainedBy(ctx, tx, id, a.Cause)
	if a.Cause != nil && !byOK {
		a.Cause.CausedBy = nil // gone, itself, or a loop: kept without it
	}
	strength, text, short, facts, action, causedBy := a.causeColumns()
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		tag, err := tx.Exec(ctx, `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, last_sent_at,
			title, what, matters, todo, detail, link, cause_strength, cause_text, cause_short, cause_facts, cause_todo, cause_action, caused_by, held, full_in_days, server_id)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, nullif($23::float8, 0), $24)
			on conflict ((coalesce(workspace_id, '00000000-0000-0000-0000-000000000000'::uuid)), kind, subject_id) where state = 'open' do nothing`,
			id, a.WorkspaceID, a.Kind, a.SubjectKind, a.SubjectID, a.Name, a.Severity, now, a.Title, a.What, a.Matters, a.todo(), a.Detail, a.Link,
			strength, text, short, facts, todoOf(a.Cause), action, causedBy, hold, a.FullInDays, a.ServerID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // another raise opened it at the same moment
		}
		if hold {
			if err := e.held(ctx, tx, id, byName, a); err != nil {
				return err
			}
			break
		}
		if a.Quiet {
			if err := e.recorded(ctx, tx, id, "alert.opened", a); err != nil {
				return err
			}
			break
		}
		if err := e.say(ctx, tx, a.WorkspaceID, id, "opened", "alert.opened", a); err != nil {
			return err
		}
	default:
		if _, err := tx.Exec(ctx, `update alerts set name = $2, severity = $3, title = $4, what = $5, matters = $6, todo = $7, detail = $8, link = $9,
			cause_strength = $10, cause_text = $11, cause_short = $12, cause_facts = $13, cause_todo = $14, cause_action = $15, caused_by = $16, held = $17, full_in_days = nullif($18::float8, 0), server_id = coalesce($19, server_id)
			where id = $1`, id, a.Name, a.Severity, a.Title, a.What, a.Matters, a.todo(), a.Detail, a.Link,
			strength, text, short, facts, todoOf(a.Cause), action, causedBy, hold && wasHeld, a.FullInDays, a.ServerID); err != nil {
			return err
		}
		switch {
		case wasHeld && hold:
			return tx.Commit(ctx) // still covered by its cause
		case wasHeld:
			// Its cause no longer holds it: said now, as newly opened, unless
			// someone quieted it meanwhile.
			if tillResolved || snoozedUntil != nil && now.Before(*snoozedUntil) {
				return tx.Commit(ctx)
			}
			if _, err := tx.Exec(ctx, `update alerts set last_sent_at = $2 where id = $1`, id, now); err != nil {
				return err
			}
			if err := e.say(ctx, tx, a.WorkspaceID, id, "opened", "alert.opened", a); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}
		snoozed := tillResolved || snoozedUntil != nil && now.Before(*snoozedUntil)
		if !snoozed && reminderDue(a.Kind, e.route(ctx, tx, a).Level, opened, lastSent, now) {
			if _, err := tx.Exec(ctx, `update alerts set last_sent_at = $2 where id = $1`, id, now); err != nil {
				return err
			}
			if err := e.say(ctx, tx, a.WorkspaceID, id, "reminder", "alert.reminded", a); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// say queues an alert's message where its route sends it, and keeps it in
// Activity.
func (e *Engine) say(ctx context.Context, tx pgx.Tx, ws *uuid.UUID, id uuid.UUID, role, action string, a Alert) error {
	m := e.alertMessage(a)
	m.Subject = titled(ctx, tx, a)
	if page := appAlertPage(ctx, tx, a, id); page != "" {
		m.Link = e.Notify.Public() + page
	}
	if err := e.Notify.EnqueueFor(ctx, tx, ws, m, id, role, e.route(ctx, tx, a)); err != nil {
		return err
	}
	summary := a.What
	if a.Detail != "" {
		summary += " " + a.Detail
	}
	return activity.Insert(ctx, tx, activity.Entry{WorkspaceID: ws, ActorKind: "system", ActorLabel: "Alerts", Action: action,
		TargetKind: a.SubjectKind, TargetID: a.SubjectID.String(), Summary: summary, Detail: map[string]any{"alert": id, "kind": a.Kind}})
}

// Clear resolves the open alert of a rule for a subject, if there is one,
// and says it is back and how long it lasted (unless it is snoozed).
func (e *Engine) Clear(ctx context.Context, ws *uuid.UUID, kind string, subject uuid.UUID) error {
	return e.clear(ctx, ws, kind, subject, "", "", nil)
}

// ClearQuietWhen ends the open alert of a rule for a subject, if ok says it
// still should, without a "back" message to anyone: what it says in
// Activity is why it ended. For an alert whose problem did not go away but
// stopped being one to tell (#1958).
func (e *Engine) ClearQuietWhen(ctx context.Context, ws *uuid.UUID, kind string, subject uuid.UUID, why string, ok func(context.Context, db.Querier) bool) error {
	return e.clear(ctx, ws, kind, subject, "", why, ok)
}

// ClearWhen is Clear, but only if ok, asked inside the same transaction that
// holds the alert, says it still should end.
func (e *Engine) ClearWhen(ctx context.Context, ws *uuid.UUID, kind string, subject uuid.UUID, ok func(context.Context, db.Querier) bool) error {
	return e.clear(ctx, ws, kind, subject, "", "", ok)
}

// ClearInto resolves the open alert of a rule for a subject without a word
// to anyone, because another alert now says it: into is that alert's title.
func (e *Engine) ClearInto(ctx context.Context, ws *uuid.UUID, kind string, subject uuid.UUID, into string) error {
	return e.clear(ctx, ws, kind, subject, into, "", nil)
}

func (e *Engine) clear(ctx context.Context, ws *uuid.UUID, kind string, subject uuid.UUID, into, why string, ok func(context.Context, db.Querier) bool) error {
	now := e.now()
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var a Alert
	var id uuid.UUID
	var opened time.Time
	var snoozedUntil *time.Time
	var tillResolved, held bool
	// The severity is kept so "it is back" goes at the problem's level.
	err = tx.QueryRow(ctx, `select id, subject_kind, name, severity, link, opened_at, snoozed_until, snoozed_till_resolved, held from alerts
		where workspace_id is not distinct from $1 and kind = $2 and subject_id = $3 and state = 'open' for update`,
		ws, kind, subject).Scan(&id, &a.SubjectKind, &a.Name, &a.Severity, &a.Link, &opened, &snoozedUntil, &tillResolved, &held)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if ok != nil && !ok(ctx, tx) {
		return nil
	}
	if _, err := tx.Exec(ctx, `update alerts set state = 'resolved', resolved_at = $2 where id = $1`, id, now); err != nil {
		return err
	}
	a.WorkspaceID, a.Kind, a.SubjectID, a.id = ws, kind, subject, id
	a.Title, a.What, a.Matters, a.Todo = Recovery(kind, a.Name, now.Sub(opened))
	// Snoozed, or held and never sent: no "back" message, but Activity
	// still records that it ended.
	quiet := held || tillResolved || snoozedUntil != nil && now.Before(*snoozedUntil)
	if into != "" {
		a.What = "Now part of " + into + "."
		quiet = true
	}
	if why != "" {
		a.What, quiet = why, true
	}
	if !quiet {
		if err := e.say(ctx, tx, ws, id, "resolved", "alert.resolved", a); err != nil {
			return err
		}
	} else if err := activity.Insert(ctx, tx, activity.Entry{WorkspaceID: ws, ActorKind: "system", ActorLabel: "Alerts", Action: "alert.resolved",
		TargetKind: a.SubjectKind, TargetID: subject.String(), Summary: a.What, Detail: map[string]any{"alert": id, "kind": kind}}); err != nil {
		return err
	}
	// The alerts it was holding back are said now, after its own "back".
	if err := e.release(ctx, tx, id, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Notice records a problem that is already over, and says it once whatever
// state its alert is in (the control server's own lost connection, told when
// it can send again).
func (e *Engine) Notice(ctx context.Context, a Alert, began time.Time) error {
	now := e.now()
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id := uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, state, opened_at, last_sent_at,
		resolved_at, title, what, matters, todo, detail, link)
		values ($1, $2, $3, $4, $5, $6, $7, 'resolved', $8, $9, $9, $10, $11, $12, $13, $14, $15)`,
		id, a.WorkspaceID, a.Kind, a.SubjectKind, a.SubjectID, a.Name, a.Severity, began, now, a.Title, a.What, a.Matters, a.Todo, a.Detail, a.Link); err != nil {
		return err
	}
	m := e.message(titled(ctx, tx, a), a.What, a.Matters, a.Todo, a.Detail, a.Link)
	if err := e.Notify.Enqueue(ctx, tx, a.WorkspaceID, m, e.route(ctx, tx, a).Level); err != nil {
		return err
	}
	if err := activity.Insert(ctx, tx, activity.Entry{WorkspaceID: a.WorkspaceID, ActorKind: "system", ActorLabel: "Alerts", Action: "alert.notice",
		TargetKind: a.SubjectKind, TargetID: a.SubjectID.String(), Summary: a.What}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Lasted says a duration in words: "12 minutes", "3 hours", "2 days".
func Lasted(d time.Duration) string {
	plural := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	switch {
	case d < time.Minute:
		return "less than a minute"
	case d < 2*time.Hour:
		return plural(int(d/time.Minute), "minute")
	case d < 48*time.Hour:
		return plural(int(d/time.Hour), "hour")
	}
	return plural(int(d/(24*time.Hour)), "day")
}

// todoOf is a cause's own What to do, stored apart so the screen can show it.
func todoOf(c *Cause) string {
	if c == nil {
		return ""
	}
	return c.Todo
}

// recorded keeps an alert that opened without being said in Activity.
func (e *Engine) recorded(ctx context.Context, tx pgx.Tx, id uuid.UUID, action string, a Alert) error {
	return activity.Insert(ctx, tx, activity.Entry{WorkspaceID: a.WorkspaceID, ActorKind: "system", ActorLabel: "Alerts", Action: action,
		TargetKind: a.SubjectKind, TargetID: a.SubjectID.String(), Summary: a.What, Detail: map[string]any{"alert": id, "kind": a.Kind}})
}

// held records that an alert's messages wait for the alert that explains it.
func (e *Engine) held(ctx context.Context, tx pgx.Tx, id uuid.UUID, byName string, a Alert) error {
	return activity.Insert(ctx, tx, activity.Entry{WorkspaceID: a.WorkspaceID, ActorKind: "system", ActorLabel: "Alerts", Action: "alert.held",
		TargetKind: a.SubjectKind, TargetID: a.SubjectID.String(),
		Summary: "Not sent: covered by " + byName + "'s alert. " + a.What, Detail: map[string]any{"alert": id, "kind": a.Kind}})
}

// oneShot are the kinds a rule raises once, not on every look: a held one
// is sent when its cause ends, as nothing will raise it again.
var oneShot = map[string]bool{KindRunFailed: true, KindDeployFailed: true}

// release is what happens to the alerts an ended alert explained. They no
// longer point at it. One that was sent stays as it is: nothing is said
// again. One that was held waits for its rule's next look, which sends it
// with a cause worked out afresh (or holds it under a nearer cause, or
// ends it quietly); a held one-off alert, which no rule looks at again, is
// sent now unless it was quieted.
func (e *Engine) release(ctx context.Context, tx pgx.Tx, ended uuid.UUID, now time.Time) error {
	rows, err := tx.Query(ctx, `update alerts set caused_by = null where caused_by = $1 and state = 'open'
		returning id, held, snoozed_till_resolved or coalesce(snoozed_until > $2, false), workspace_id, kind, subject_kind, subject_id,
			name, severity, title, what, matters, todo, detail, link, cause_strength, cause_text`, ended, now)
	if err != nil {
		return err
	}
	type was struct {
		id uuid.UUID
		a  Alert
	}
	var send []was
	for rows.Next() {
		var x was
		var held, quiet bool
		var strength, text string
		if err := rows.Scan(&x.id, &held, &quiet, &x.a.WorkspaceID, &x.a.Kind, &x.a.SubjectKind, &x.a.SubjectID, &x.a.Name, &x.a.Severity,
			&x.a.Title, &x.a.What, &x.a.Matters, &x.a.Todo, &x.a.Detail, &x.a.Link, &strength, &text); err != nil {
			rows.Close()
			return err
		}
		if held && oneShot[x.a.Kind] && !quiet {
			x.a.Cause = &Cause{Strength: strength, Text: text}
			send = append(send, x)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range send {
		if _, err := tx.Exec(ctx, `update alerts set held = false, last_sent_at = $2 where id = $1`, x.id, now); err != nil {
			return err
		}
		if err := e.say(ctx, tx, x.a.WorkspaceID, x.id, "opened", "alert.opened", x.a); err != nil {
			return err
		}
	}
	return nil
}
