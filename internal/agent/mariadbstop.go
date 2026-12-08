package agent

// A clean, full shutdown of a MariaDB database before its files are copied
// for a move to a newer line (#1510 item 4, the owner's choice (a) of
// 2026-12-08). A part held stopped by its pause is stopped by its server
// with a short grace, and a stop cut short leaves the files mid-write:
// copied, the new line would start on a crashed database, which MariaDB
// does not support across major versions. So, as MariaDB advises before a
// major upgrade, the helper sets innodb_fast_shutdown to 0, holds the part
// stopped (so no heal starts it again), stops it with a long grace, and
// proves from MariaDB's own log that it shut down completely. Only then
// does the control server pause it and copy its files.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// cleanStopWait bounds a full shutdown: it merges and purges what a fast
// one leaves, which can take minutes on a large database.
const cleanStopWait = 30 * time.Minute

// mariadbShutdownDone ends the line MariaDB's server writes last on a
// complete shutdown ("mariadbd: Shutdown complete"); InnoDB's earlier
// "Shutdown completed; log sequence number …" is not it (review of #1557).
const mariadbShutdownDone = "d: Shutdown complete"

// cleanStopMariaDB stops part cleanly and keeps it held stopped; it is why
// not, or "". On failure the hold is let go and the part runs again.
func (r *Reconciler) cleanStopMariaDB(ctx context.Context, m *proto.DBMoveJob) string {
	d, ok := r.Driver.(mysqlImportDriver)
	if !ok {
		return "This helper cannot reach into containers."
	}
	part := m.From.ServiceID
	name, err := r.runningContainer(ctx, part)
	if err != nil {
		return "The database is not running, so it could not be stopped cleanly."
	}
	if _, err := mysqlQuery(ctx, execIn(d, name), m.From.Engine, "SET GLOBAL innodb_fast_shutdown = 0"); err != nil {
		return "Could not ask MariaDB for a full shutdown: " + err.Error()
	}
	// The hold under the heal lock, as stopHeldForImport: a heal that read
	// the held list before it would start the part again after the stop.
	// The stop itself is outside the lock: it may take long, and every
	// other heal must not wait on it.
	r.heal.Lock()
	err = r.holdImportStopped(part)
	r.heal.Unlock()
	if err != nil {
		// Set in memory though not saved: let go, or no heal would look
		// after the part until the helper restarts.
		_ = r.releaseImportHold(part)
		return "Could not keep the database stopped: " + err.Error()
	}
	letGo := func() {
		_ = r.releaseImportHold(part)
		go func() { _ = r.Heal(context.WithoutCancel(ctx)) }()
	}
	since := time.Now()
	if err := r.stopOnPurpose(ctx, name, cleanStopWait); err != nil {
		letGo()
		return "Could not stop the database: " + err.Error() + ". Nothing was copied."
	}
	clean, err := r.loggedSince(ctx, name, since, mariadbShutdownDone)
	if err != nil || !clean {
		letGo()
		why := "its log does not say it shut down completely"
		if err != nil {
			why = "its log could not be read: " + err.Error()
		}
		return "MariaDB did not shut down cleanly (" + why + "), so its files were not copied: they may be mid-write. It runs again as it was."
	}
	return ""
}

// releaseMoveHold lets a part held for a clean stop run again: the control
// server's undo of a move that stopped it (#1510 item 4).
func (r *Reconciler) releaseMoveHold(ctx context.Context, part string) string {
	if err := r.releaseImportHold(part); err != nil {
		return "Could not let the database run again: " + err.Error()
	}
	// The heal in the background: it may pull images and outlast the
	// control server's wait, which would then say the release failed
	// (review of #1557).
	go func() {
		if err := r.Heal(context.WithoutCancel(ctx)); err != nil {
			r.Logf("starting a database again after its move was undone: %v", err)
		}
	}()
	return ""
}

// loggedSince says whether container name wrote a line holding words since.
func (r *Reconciler) loggedSince(ctx context.Context, name string, since time.Time, words string) (bool, error) {
	lctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	lines, err := r.Driver.Logs(lctx, name, since.Add(-time.Second), false)
	if err != nil {
		return false, err
	}
	found := false
	for l := range lines {
		found = found || strings.HasSuffix(strings.TrimSpace(l.Text), words)
	}
	if lctx.Err() != nil && !found {
		return false, errors.New("reading it took too long")
	}
	return found, nil
}
