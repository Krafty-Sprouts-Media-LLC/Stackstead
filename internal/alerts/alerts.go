// Package alerts keeps one row per problem (a rule and what it is about) and
// says it through the notification outbox: once when it opens, at most once
// a day while it lasts, and once when it resolves, with how long it lasted.
// A snoozed alert stays open but says nothing; a muted rule raises nothing
// for that service or server.
package alerts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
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
	KindSiteDown       = "site-down"
	KindErrors         = "errors"
	KindSlow           = "slow"
	KindCrashing       = "crashing"
	KindStopped        = "stopped"
	KindServerSilent   = "server-silent"
	KindDiskFilling    = "disk-filling"
	KindDiskFull       = "disk-full"
	KindDeployFailed   = "deploy-failed"
	KindRunFailed      = "run-failed"
	KindRunMissed      = "run-missed"
	KindCheckinMissed  = "checkin-missed"
	KindCertExpiring   = "cert-expiring"
	KindBackupFailing  = "backup-failing"
	KindBackupLate     = "backup-late"
	KindStorageFull    = "storage-full"
	KindPlatformBackup = "platform-backup"
	KindControlOffline = "control-offline"
	KindAssistantCap   = "assistant-cap"
)

// Kinds lists every kind, for checking input.
var Kinds = []string{KindSiteDown, KindErrors, KindSlow, KindCrashing, KindStopped, KindServerSilent, KindDiskFilling, KindDiskFull,
	KindDeployFailed, KindRunFailed, KindRunMissed, KindCheckinMissed, KindCertExpiring, KindBackupFailing, KindBackupLate,
	KindStorageFull, KindPlatformBackup, KindControlOffline, KindAssistantCap}

// RemindAfter is how often an open alert is said again.
const RemindAfter = 24 * time.Hour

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
	now := e.now()
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id uuid.UUID
	var lastSent, snoozedUntil *time.Time
	var tillResolved bool
	err = tx.QueryRow(ctx, `select id, last_sent_at, snoozed_until, snoozed_till_resolved from alerts
		where workspace_id is not distinct from $1 and kind = $2 and subject_id = $3 and state = 'open' for update`,
		a.WorkspaceID, a.Kind, a.SubjectID).Scan(&id, &lastSent, &snoozedUntil, &tillResolved)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		id = uuid.Must(uuid.NewV7())
		tag, err := tx.Exec(ctx, `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, last_sent_at,
			title, what, matters, todo, detail, link)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $8, $9, $10, $11, $12, $13, $14)
			on conflict ((coalesce(workspace_id, '00000000-0000-0000-0000-000000000000'::uuid)), kind, subject_id) where state = 'open' do nothing`,
			id, a.WorkspaceID, a.Kind, a.SubjectKind, a.SubjectID, a.Name, a.Severity, now, a.Title, a.What, a.Matters, a.Todo, a.Detail, a.Link)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // another raise opened it at the same moment
		}
		if err := e.say(ctx, tx, a.WorkspaceID, id, "opened", "alert.opened", a); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if _, err := tx.Exec(ctx, `update alerts set name = $2, severity = $3, title = $4, what = $5, matters = $6, todo = $7, detail = $8, link = $9
			where id = $1`, id, a.Name, a.Severity, a.Title, a.What, a.Matters, a.Todo, a.Detail, a.Link); err != nil {
			return err
		}
		snoozed := tillResolved || snoozedUntil != nil && now.Before(*snoozedUntil)
		if !snoozed && (lastSent == nil || now.Sub(*lastSent) >= RemindAfter) {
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

// say queues an alert's message for its channels and keeps it in Activity.
func (e *Engine) say(ctx context.Context, tx pgx.Tx, ws *uuid.UUID, id uuid.UUID, role, action string, a Alert) error {
	m := e.message(a.Title, a.What, a.Matters, a.Todo, a.Detail, a.Link)
	if err := e.Notify.EnqueueFor(ctx, tx, ws, m, id, role); err != nil {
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
	var tillResolved bool
	err = tx.QueryRow(ctx, `select id, subject_kind, name, link, opened_at, snoozed_until, snoozed_till_resolved from alerts
		where workspace_id is not distinct from $1 and kind = $2 and subject_id = $3 and state = 'open' for update`,
		ws, kind, subject).Scan(&id, &a.SubjectKind, &a.Name, &a.Link, &opened, &snoozedUntil, &tillResolved)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update alerts set state = 'resolved', resolved_at = $2 where id = $1`, id, now); err != nil {
		return err
	}
	a.WorkspaceID, a.Kind, a.SubjectID = ws, kind, subject
	a.Title, a.What, a.Matters, a.Todo = Recovery(kind, a.Name, now.Sub(opened))
	if tillResolved || snoozedUntil != nil && now.Before(*snoozedUntil) {
		return tx.Commit(ctx)
	}
	if err := e.say(ctx, tx, ws, id, "resolved", "alert.resolved", a); err != nil {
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
	m := e.message(a.Title, a.What, a.Matters, a.Todo, a.Detail, a.Link)
	if err := e.Notify.Enqueue(ctx, tx, a.WorkspaceID, m); err != nil {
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
