package update

// Automatic updates (design section 8): in the chosen hour and days, in the
// installation's time zone, an update on offer starts as if an admin had
// pressed Update. Never without a backup of Stackstead set, and never a
// version that was undone; that one waits for a person.

import (
	"context"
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
		return false, ""
	}
	if err := s.Start(ctx, autoActor, st.Offer.Version, false); err != nil {
		return false, err.Error()
	}
	return true, ""
}
