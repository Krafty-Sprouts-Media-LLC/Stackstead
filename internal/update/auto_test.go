// Tests for automatic updates: only in the chosen hour and days, only when
// a backup of Stackstead is set, never a version that was undone, and off
// until turned on.
package update_test

import (
	"context"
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
