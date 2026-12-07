package backups

// The backup before a MariaDB or MySQL database's update within its line
// (#96, decision 0020 section 5; review of #1489). PostgreSQL gets a
// snapshot before its update; these engines get their normal backup, the
// dump with its counts, through every storage of their policy, and the
// update waits for it.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

// TriggerUpdate is the trigger of the backup taken before a database's
// update. It is a normal backup: its policy's retention runs.
const TriggerUpdate = "update"

// updatePoll is how often the update looks at its backup; a test shortens it.
var updatePoll = 2 * time.Second

// BackupBeforeUpdate backs up the database service now and waits until
// every run ends. deploys.ErrNoBackupPolicy says there was nothing to take
// it with; any other error says why it did not succeed.
func (d *Deps) BackupBeforeUpdate(ctx context.Context, ws, service uuid.UUID) error {
	s := &Scheduler{d: d}
	list, err := s.attachments(ctx, &ws, &service)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return deploys.ErrNoBackupPolicy
	}
	a := list[0]
	if a.stopped {
		return errors.New(a.name + " is stopped, so there is nothing running to back up")
	}
	parts := a.wanted()
	if len(parts) == 0 || len(a.policy.StorageIDs) == 0 {
		return deploys.ErrNoBackupPolicy
	}
	// A backup of the same part already queued or running may have begun
	// before now, so it is waited for, and then this one is queued, as a
	// move does.
	var runs []uuid.UUID
	for _, part := range parts {
		for _, st := range a.policy.StorageIDs {
			for {
				r := Run{WorkspaceID: ws, ServiceID: service, StorageID: st, ServerID: a.server, Part: part,
					Trigger: TriggerUpdate, QueuedAt: d.now()}
				created, err := QueueRun(ctx, d.Pool, &r)
				if err != nil {
					return err
				}
				if created {
					runs = append(runs, r.ID)
					break
				}
				d.kickScheduler()
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(updatePoll):
				}
			}
		}
	}
	d.kickScheduler()
	done := map[uuid.UUID]bool{}
	for {
		for _, id := range runs {
			if done[id] {
				continue
			}
			r, err := scanRun(d.Pool.QueryRow(ctx, `select `+runCols+` from backup_runs where id = $1`, id))
			if errors.Is(err, pgx.ErrNoRows) {
				return errors.New("the backup was removed before it finished")
			}
			if err != nil {
				return err
			}
			switch r.Status {
			case RunSucceeded:
				done[id] = true
			case RunFailed, RunSkipped:
				reason := r.Reason
				if reason == "" {
					reason = "it did not say why"
				}
				return fmt.Errorf("the backup %s: %s", r.Status, reason)
			}
		}
		if len(done) == len(runs) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(updatePoll):
		}
	}
}
