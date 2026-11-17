package notify

// What backups tell people (design, section 10): a service whose backup
// fails, one that is late, one that works again, and a storage nearly full.
// Each sends once when it starts and at most once a day while it lasts, so a
// failing backup that retries every hour does not fill an inbox. Every message
// is also kept in Activity, whether or not any channel is on.

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
)

// repeatAfter is how often a problem that lasts is said again.
const repeatAfter = 24 * time.Hour

// Backups implements backups.Notifier.
type Backups struct {
	D *Deps
}

func link(public string, ws uuid.UUID, path string) string {
	return public + "/w/" + ws.String() + path
}

func failingMsg(public string, ws, svc uuid.UUID, name, reason string) Message {
	return Message{
		Subject: "Backup failing: " + name,
		What:    "The backup of " + name + " failed.",
		Matters: "Until a backup succeeds, the newest restore point of " + name + " grows older, and more would be lost if you had to restore.",
		Todo:    "Open its backups to read the reason, put it right, then choose Back up now.",
		Detail:  reason,
		Link:    link(public, ws, "/services/"+svc.String()+"/backups"),
	}
}

func lateMsg(public string, ws, svc uuid.UUID, name string, lastOK *time.Time) Message {
	what := name + " has not been backed up yet."
	if lastOK != nil {
		what = "Nothing has been backed up for " + name + " since " + lastOK.UTC().Format("2 Jan 2006 15:04 UTC") + "."
	}
	return Message{
		Subject: "Backups late: " + name,
		What:    what,
		Matters: "If you had to restore now, everything since then would be lost.",
		Todo:    "Check that its server is online and its storage works, then choose Back up now.",
		Link:    link(public, ws, "/services/"+svc.String()+"/backups"),
	}
}

func recoveredMsg(public string, ws, svc uuid.UUID, name string) Message {
	return Message{
		Subject: "Backups working again: " + name,
		What:    "The backups of " + name + " work again.",
		Matters: "Its newest restore point is fresh, in every storage.",
		Todo:    "Nothing to do.",
		Link:    link(public, ws, "/services/"+svc.String()+"/backups"),
	}
}

func gb(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/(1<<30)) }

func fullMsg(public string, ws uuid.UUID, name string, used, limit int64) Message {
	return Message{
		Subject: "Storage nearly full: " + name,
		What:    fmt.Sprintf("The storage %s holds %s of its %s limit.", name, gb(used), gb(limit)),
		Matters: "When it is full, new backups to it fail.",
		Todo:    "Raise the limit with your provider and in Stackstead, or keep fewer restore points in the policies that use it.",
		Link:    link(public, ws, "/backups/storage"),
	}
}

// BackupMessages are every backups message for one service, for checking
// their wording.
func BackupMessages(public string, ws, svc uuid.UUID, name, reason string, lastOK *time.Time) []Message {
	return []Message{
		failingMsg(public, ws, svc, name, reason),
		lateMsg(public, ws, svc, name, lastOK),
		lateMsg(public, ws, svc, name, nil),
		recoveredMsg(public, ws, svc, name),
		fullMsg(public, ws, "B2 main", 19<<30, 20<<30),
	}
}

// once decides whether a lasting problem (subject) is said now: when it
// starts, then once a day. It records that it was.
func (b *Backups) once(ctx context.Context, subject string) bool {
	now := b.D.now()
	var since, last *time.Time
	_ = b.D.Pool.QueryRow(ctx, `select failing_since, last_sent_at from notification_state where subject = $1`, subject).Scan(&since, &last)
	if last != nil && now.Sub(*last) < repeatAfter {
		return false
	}
	if _, err := b.D.Pool.Exec(ctx, `insert into notification_state (subject, failing_since, last_sent_at) values ($1, $2, $2)
		on conflict (subject) do update set failing_since = coalesce(notification_state.failing_since, $2), last_sent_at = $2`, subject, now); err != nil {
		b.D.logf("notify: could not record %s: %v", subject, err)
		return false
	}
	return true
}

// say queues a message and keeps it in Activity.
func (b *Backups) say(ctx context.Context, ws *uuid.UUID, action, targetKind, target string, m Message) {
	if err := b.D.Enqueue(ctx, b.D.Pool, ws, m); err != nil {
		b.D.logf("notify: could not queue %q: %v", m.Subject, err)
	}
	summary := m.What
	if m.Detail != "" {
		summary += " " + m.Detail
	}
	if err := activity.Insert(ctx, b.D.Pool, activity.Entry{WorkspaceID: ws, ActorKind: "system", ActorLabel: "Backups",
		Action: action, TargetKind: targetKind, TargetID: target, Summary: summary}); err != nil {
		b.D.logf("notify: could not keep %q in Activity: %v", m.Subject, err)
	}
}

func serviceSubject(svc uuid.UUID) string { return "backup:service:" + svc.String() }
func lateSubject(svc uuid.UUID) string    { return "backup-late:service:" + svc.String() }

// Failing reports a failed backup: when it starts, then once a day.
func (b *Backups) Failing(ctx context.Context, ws, svc uuid.UUID, name, reason string) {
	if b.once(ctx, serviceSubject(svc)) {
		b.say(ctx, &ws, "backup.failing", "service", svc.String(), failingMsg(b.D.public(), ws, svc, name, reason))
	}
}

// Late reports a service with nothing backed up recently.
func (b *Backups) Late(ctx context.Context, ws, svc uuid.UUID, name string, lastOK *time.Time) {
	if b.once(ctx, lateSubject(svc)) {
		b.say(ctx, &ws, "backup.late", "service", svc.String(), lateMsg(b.D.public(), ws, svc, name, lastOK))
	}
}

// Recovered reports backups working again, once, when they had failed or
// were late.
func (b *Backups) Recovered(ctx context.Context, ws, svc uuid.UUID, name string) {
	tag, err := b.D.Pool.Exec(ctx, `delete from notification_state where subject = any($1)`, []string{serviceSubject(svc), lateSubject(svc)})
	if err != nil || tag.RowsAffected() == 0 {
		return
	}
	b.say(ctx, &ws, "backup.recovered", "service", svc.String(), recoveredMsg(b.D.public(), ws, svc, name))
}

// StorageNearlyFull reports a storage at 95% of its limit, once a day.
func (b *Backups) StorageNearlyFull(ctx context.Context, ws, storage uuid.UUID, name string, used, limit int64) {
	if b.once(ctx, "backup-storage:"+storage.String()) {
		b.say(ctx, &ws, "backup.storage-full", "backup-storage", storage.String(), fullMsg(b.D.public(), ws, name, used, limit))
	}
}

// platformSubject is the platform's own backup, in notification_state.
const platformSubject = "backup:platform"

// PlatformFailing reports the platform's own backup failing, to the
// installation's channels: when it starts, then once a day.
func (b *Backups) PlatformFailing(ctx context.Context, reason string) {
	if !b.once(ctx, platformSubject) {
		return
	}
	b.say(ctx, nil, "backup.platform-failing", "installation", "platform-backup", Message{
		Subject: "Backup failing: Stackstead itself",
		What:    "The control server's own backup failed.",
		Matters: "If this server were lost now, rebuilding it would lose everything since the last good backup: projects, settings and history.",
		Todo:    "Open Settings, This installation, to read the reason, put it right, and check the next hourly backup.",
		Detail:  reason,
		Link:    b.D.public() + "/",
	})
}

// PlatformRecovered reports the platform's own backup working again, once.
func (b *Backups) PlatformRecovered(ctx context.Context) {
	tag, err := b.D.Pool.Exec(ctx, `delete from notification_state where subject = $1`, platformSubject)
	if err != nil || tag.RowsAffected() == 0 {
		return
	}
	b.say(ctx, nil, "backup.platform-recovered", "installation", "platform-backup", Message{
		Subject: "Backups working again: Stackstead itself",
		What:    "The control server's own backup works again.",
		Matters: "Its newest restore point is fresh.",
		Todo:    "Nothing to do.",
		Link:    b.D.public() + "/",
	})
}
