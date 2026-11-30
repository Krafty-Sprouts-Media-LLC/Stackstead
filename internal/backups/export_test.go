package backups

// Test hooks: the restore-test run is swapped for a slow fake.

import (
	"context"
	"time"
)

// SetRunTest swaps what the scheduler runs for one part's restore test.
func (s *Scheduler) SetRunTest(f func(context.Context, PartRef) (TestResult, error)) { s.runTest = f }

// SetMomentPoll sets how often naming a moment looks for its send.
func SetMomentPoll(d time.Duration) { momentPoll = d }

// CheckNonePassed runs the 35-day restore-test look at the given time.
func (s *Scheduler) CheckNonePassed(ctx context.Context, now time.Time) error {
	return s.checkNonePassed(ctx, now)
}
