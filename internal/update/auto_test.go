// Tests for automatic updates: only in the chosen hour and days, only when
// a backup of Stackstead is set, never a version that was undone, and off
// until turned on.
package update_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// inWindow is Monday 2026-11-23 at 03:20 UTC, the default window's hour.
var inWindow = time.Date(2026, 11, 23, 3, 20, 0, 0, time.UTC)

func (w *startWorld) auto(t *testing.T, on bool, hour int, days []int) {
	t.Helper()
	if err := w.exec(t, admin, "platform.set_updates", map[string]any{"channel": "", "auto": on, "hour": hour, "days": days}); err != nil {
		t.Fatal(err)
	}
}

func hasBackup(b bool) func(context.Context) (bool, error) {
	return func(context.Context) (bool, error) { return b, nil }
}

func TestAutoInWindowStarts(t *testing.T) {
	w := newStartWorld(t)
	w.auto(t, true, 3, []int{1})
	started, why := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true))
	if !started || why != "" || w.request(t) == nil || w.request(t)["startedBy"] != "Automatic update" {
		t.Fatalf("started %v, why %q, request %v", started, why, w.request(t))
	}
}

func TestAutoOutsideWindowWaits(t *testing.T) {
	w := newStartWorld(t)
	w.auto(t, true, 3, []int{2}) // Tuesdays only
	if started, _ := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true)); started {
		t.Fatal("started on a Monday")
	}
	w.auto(t, true, 4, []int{1})
	if started, _ := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true)); started {
		t.Fatal("started at 03:20 for the 04:00 window")
	}
}

func TestAutoWindowInTheInstallationTimeZone(t *testing.T) {
	w := newStartWorld(t)
	w.auto(t, true, 5, []int{1})
	if _, err := w.pool.Exec(context.Background(), `update instance set update_time_zone = 'Europe/Helsinki' where id = 1`); err != nil {
		t.Fatal(err)
	}
	// 03:20 UTC is 05:20 in Helsinki in November.
	if started, why := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true)); !started {
		t.Fatalf("not started in the Helsinki window: %q", why)
	}
}

func TestAutoSkipsUndoneVersion(t *testing.T) {
	w := newStartWorld(t)
	w.auto(t, true, 3, []int{1})
	if _, err := w.pool.Exec(context.Background(), `update instance set update_undone = 'v0.3.0-rc.2' where id = 1`); err != nil {
		t.Fatal(err)
	}
	if started, _ := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true)); started {
		t.Fatal("an undone version was tried again by itself")
	}
}

func TestAutoNeedsBackupSet(t *testing.T) {
	w := newStartWorld(t)
	w.auto(t, true, 3, []int{1})
	started, why := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(false))
	if started || why != "Set up Stackstead's backup to update automatically." {
		t.Fatalf("started %v, why %q", started, why)
	}
}

func TestAutoOffByDefault(t *testing.T) {
	w := newStartWorld(t)
	if started, _ := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true)); started {
		t.Fatal("started with automatic updates off")
	}
}

// The window tries again once the deploys end, not an hour later, and says
// on the update page why it waits meanwhile (#1753).
func TestAutoTriesAgainInTheWindowAndSaysWhy(t *testing.T) {
	w := newStartWorld(t)
	w.auto(t, true, 3, []int{1})
	busy := 1
	w.s.Deploying = func(context.Context) (int, error) { return busy, nil }
	if started, why := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true)); started || why == "" {
		t.Fatalf("started %v, why %q; want it to wait for the deploy", started, why)
	}
	if got := w.s.AutoWaiting(); got == "" {
		t.Fatal("the update page is not told why the window waits")
	}
	busy = 0
	if started, why := w.s.MaybeAuto(context.Background(), inWindow.Add(5*time.Minute), hasBackup(true)); !started {
		t.Fatalf("did not start once the deploy ended: %q", why)
	}
	if got := w.s.AutoWaiting(); got != "" {
		t.Fatalf("still says it waits: %q", got)
	}
}

// Outside the window there is nothing to say: an earlier window's reason
// does not linger.
func TestAutoWaitingClearsOutsideTheWindow(t *testing.T) {
	w := newStartWorld(t)
	w.auto(t, true, 3, []int{1})
	w.s.Deploying = func(context.Context) (int, error) { return 1, nil }
	w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true))
	w.s.MaybeAuto(context.Background(), inWindow.Add(time.Hour), hasBackup(true))
	if got := w.s.AutoWaiting(); got != "" {
		t.Fatalf("says %q outside the window", got)
	}
}

// Only running deploys are waited out within the window: a backup that
// failed is not tried again every few minutes, which would back up or
// download over and over (#1753).
func TestAutoDoesNotRetryAFailedBackupInTheWindow(t *testing.T) {
	w := newStartWorld(t)
	w.auto(t, true, 3, []int{1})
	w.backErr = errors.New("disk full")
	if started, why := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true)); started || why == "" {
		t.Fatalf("started %v, why %q", started, why)
	}
	w.backErr = nil
	if started, _ := w.s.MaybeAuto(context.Background(), inWindow.Add(5*time.Minute), hasBackup(true)); started {
		t.Fatal("tried again within the window after a failed backup")
	}
	if w.backups != 1 {
		t.Fatalf("backed up %d times, want 1", w.backups)
	}
	if w.s.AutoWaiting() == "" {
		t.Fatal("no longer says why it waits")
	}
}

// A deploy that starts during the download and backup stops the update, but
// the window is not tried again: that would download and back up again
// (review of #1753).
func TestAutoDoesNotRedoTheWorkAfterALateDeploy(t *testing.T) {
	w := newStartWorld(t)
	w.auto(t, true, 3, []int{1})
	busy := 0
	w.s.Deploying = func(context.Context) (int, error) { return busy, nil }
	backup := w.s.Backup
	w.s.Backup = func(ctx context.Context) error { busy = 1; return backup(ctx) }
	if started, _ := w.s.MaybeAuto(context.Background(), inWindow, hasBackup(true)); started {
		t.Fatal("started with a deploy running")
	}
	busy = 0
	w.s.Backup = backup
	if started, _ := w.s.MaybeAuto(context.Background(), inWindow.Add(20*time.Minute), hasBackup(true)); started {
		t.Fatal("tried again in the same window after downloading and backing up")
	}
	if w.backups != 1 {
		t.Fatalf("backed up %d times, want 1", w.backups)
	}
	if got := w.s.AutoWaiting(); !strings.HasPrefix(got, "The automatic update skipped this window: ") {
		t.Fatalf("says %q", got)
	}
}
