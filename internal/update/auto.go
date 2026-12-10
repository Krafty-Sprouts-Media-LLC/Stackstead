package update

// Automatic updates (design section 8): in the chosen hour and days, in the
// installation's time zone, an update on offer starts as if an admin had
// pressed Update. Never without a backup of Stackstead set, and never a
// version that was undone; that one waits for a person.

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
)

// autoActor starts automatic updates.
var autoActor = actions.Actor{Kind: actions.ActorSystem, Label: "Automatic update", InstanceAdmin: true}

// MaybeAuto starts the update on offer if automatic updates are on and now
// is in the window. It reports whether it started one and, when automatic
// updates are on but waiting for something a person must do, why.
func (s *Starter) MaybeAuto(ctx context.Context, now time.Time, hasBackup func(context.Context) (bool, error)) (bool, string) {
	st, err := s.Checker.State(ctx)
	if err != nil || !st.Auto || st.Offer == nil || st.Offer.Version == st.Undone {
		return false, ""
	}
	if ok, err := hasBackup(ctx); err != nil || !ok {
		return false, "Set up Stackstead's backup to update automatically."
	}
	var tz string
	if err := s.Checker.Pool.QueryRow(ctx, `select update_time_zone from instance where id = 1`).Scan(&tz); err != nil {
		return false, ""
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	local := now.In(loc)
	if local.Hour() != st.Hour || !slices.Contains(st.Days, int(local.Weekday())) {
		s.setAutoWaiting("")
		return false, ""
	}
	// The window is tried every few minutes, but only running deploys are
	// waited out: any other failure (a backup, a download) waits for the
	// next window rather than repeat itself.
	window := local.Format("2006-01-02T15")
	s.mu.Lock()
	spent := s.autoSpent == window
	s.mu.Unlock()
	if spent {
		return false, ""
	}
	if err := s.Start(ctx, autoActor, st.Offer.Version, false); err != nil {
		if errors.Is(err, ErrUpdateRunning) {
			return false, ""
		}
		var busy deploysRunning
		s.mu.Lock()
		if errors.As(err, &busy) {
			s.autoWaiting = "The automatic update is waiting: " + err.Error()
		} else {
			s.autoSpent = window
			s.autoWaiting = "The automatic update skipped this window: " + err.Error()
		}
		s.mu.Unlock()
		return false, err.Error()
	}
	// Started: the window is done, even if the switch is refused later.
	s.mu.Lock()
	s.autoSpent, s.autoWaiting = window, ""
	s.mu.Unlock()
	return true, ""
}

// AutoWaiting is why the automatic window, open now, has not started the
// update, for the update page (#1753); "" when nothing holds it.
func (s *Starter) AutoWaiting() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.autoWaiting
}

func (s *Starter) setAutoWaiting(why string) {
	s.mu.Lock()
	s.autoWaiting = why
	s.mu.Unlock()
}

// AutoEvery is how often the automatic window is tried while it is open,
// so a deploy running at its first try does not skip the whole window (#1753).
const AutoEvery = 5 * time.Minute

// RunAuto tries the automatic window every AutoEvery until ctx ends,
// saying each new reason it waits once.
func (s *Starter) RunAuto(ctx context.Context, hasBackup func(context.Context) (bool, error), logf func(string, ...any)) {
	t := time.NewTicker(AutoEvery)
	defer t.Stop()
	last := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		_, why := s.MaybeAuto(ctx, time.Now(), hasBackup)
		if why != "" && why != last && logf != nil {
			logf("automatic update: %s", why)
		}
		last = why
	}
}
