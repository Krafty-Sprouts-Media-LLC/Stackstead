package backups

// A server waiting for the backup key (#1629, "Saying it at once" in
// docs/superpowers/specs/2026-12-08-backup-key-from-kit-design.md). Its
// runs stay queued until it holds the key: the Backups page says so at
// once, with the way out, and after 10 minutes an alert opens. The alert
// closes once the server is given the key.

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
)

// keyWaitAfter is how long a server waits for the key before an alert opens.
const keyWaitAfter = 10 * time.Minute

// KeyWaitReason says why a server's backups wait for the key and what
// puts it right, naming the servers that hold it.
func KeyWaitReason(ctx context.Context, q db.Querier, ws uuid.UUID, now time.Time) (string, error) {
	var held, online string
	err := q.QueryRow(ctx, `select coalesce(string_agg(s.name, ' and ' order by s.name), ''),
			coalesce(string_agg(s.name, ' and ' order by s.name) filter (where s.last_seen_at > $2), '')
		from backup_key_wraps w join workspaces k on k.id = w.workspace_id and w.generation = k.backup_key_generation
		join servers s on s.id = w.server_id and s.removed_at is null
		where w.workspace_id = $1`, ws, now.Add(-fleet.OfflineAfter)).Scan(&held, &online)
	if err != nil {
		return "", err
	}
	return keyWaitWords(held, online), nil
}

func keyWaitWords(held, online string) string {
	switch {
	case online != "":
		return online + " holds the backup key and is online: it gives it within a minute."
	case held != "":
		return "No server that holds the backup key is online (" + held + " holds it). Give it from your recovery kit in Settings, Backups, or bring " + held + " online."
	default:
		return "No server holds the backup key. Give it from your recovery kit in Settings, Backups."
	}
}

// keyWaits opens an alert for each server whose backups have waited for
// the key for 10 minutes. It closes when the server is given the key
// (keyGiven, and the kit give).
func (s *Scheduler) keyWaits(ctx context.Context, now time.Time) error {
	if s.d.Notify == nil {
		return nil
	}
	type wait struct {
		ws, server uuid.UUID
		name       string
	}
	rows, err := s.d.Pool.Query(ctx, `select distinct r.workspace_id, r.server_id, s.name from backup_runs r
		join servers s on s.id = r.server_id and s.removed_at is null
		where r.status = 'queued' and r.queued_at < $1
			and not `+hasCurrentWrap("r.workspace_id", "r.server_id")+`
			and not `+keySwitching("r.workspace_id"), now.Add(-keyWaitAfter))
	if err != nil {
		return err
	}
	waits, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (wait, error) {
		var w wait
		return w, row.Scan(&w.ws, &w.server, &w.name)
	})
	if err != nil {
		return err
	}
	for _, w := range waits {
		reason, err := KeyWaitReason(ctx, s.d.Pool, w.ws, now)
		if err != nil {
			return err
		}
		s.d.Notify.KeyWaiting(ctx, w.ws, w.server, w.name, reason)
	}
	return nil
}

// keyGiven closes the waiting-for-the-key alert of each server given the
// key of the generation backups use now.
func (d *Deps) keyGiven(ctx context.Context, ws uuid.UUID, gen int, to []helperKey) {
	if d.Notify == nil {
		return
	}
	if cur, err := KeyGeneration(ctx, d.Pool, ws); err != nil || cur != gen {
		return
	}
	for _, h := range to {
		d.Notify.KeyGiven(ctx, ws, h.server)
	}
}
