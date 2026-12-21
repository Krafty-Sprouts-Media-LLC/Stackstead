package backups

// Test hooks: the restore-test run is swapped for a slow fake.

import (
	"github.com/google/uuid"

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

// WorkspaceReadme and WALReadme are the bucket map's README texts (#1142).
func WorkspaceReadme(parts []MapPart) string {
	return workspaceReadme("W", parts[0].ServiceID, Storage{Name: "S", Bucket: "b", AccessKeyID: "AK"}, "s3:repo", parts, time.Unix(0, 0))
}
func WALReadme(p MapPart) string {
	return walDatabaseReadme("W", p.ServiceID, Storage{Name: "S", Bucket: "b", Endpoint: "e", AccessKeyID: "AK"}, p)
}

// SetAfterRecorded runs f once a succeeded run is recorded and found still
// there, before its details are added (#1179).
func (s *Scheduler) SetAfterRecorded(f func(Run)) { s.afterRecorded = f }

// Gone is gone, for the test that pins restic's words (#1217).
func Gone(err error) bool { return gone(err) }

// GoneReason is what a run whose point the storage no longer holds says.
const GoneReason = goneReason

// SetListBatch sets how many points one reconcile listing asks about; 0
// restores the default.
func SetListBatch(n int) {
	if n == 0 {
		n = defaultListBatch
	}
	listBatch = n
}

// EngineWord is how the bucket map names an engine.
func EngineWord(engine string) string { return engineWord(engine) }

// ErrorFirst is errorFirst, for the tests.
var ErrorFirst = errorFirst

// SetMovePoll sets how often a move looks at its backups.
func SetMovePoll(d time.Duration) { movePoll = d }

// HoldMove marks a move as one whose copy runs in this process.
func (d *Deps) HoldMove(id uuid.UUID) { d.moving.Store(id, true) }

// SetMoveRenew sets how often a move's lease is renewed.
func SetMoveRenew(d time.Duration) { moveRenewEvery = d }

// SetBeforeSwitch runs fn before a move's switch begins (nil: nothing).
func SetBeforeSwitch(fn func(ctx context.Context, id uuid.UUID)) {
	if fn == nil {
		beforeSwitch = nil
		return
	}
	beforeSwitch = func(ctx context.Context, _ *Deps, id uuid.UUID) { fn(ctx, id) }
}

// SetMoveRetry sets how long a switched move waits before it is tried again.
func SetMoveRetry(d time.Duration) { moveRetry = d }

// ChooseMove marks a switched move as waiting for a choice, as A's answer
// that "move end" ran there at byHand does.
func (d *Deps) ChooseMove(ctx context.Context, id uuid.UUID, byHand time.Time) bool {
	return d.chooseMove(ctx, id, &byHand, "")
}
func SetUpdatePoll(d time.Duration) { updatePoll = d }

// SlotLimit is slotLimit.
func SlotLimit(bytes int64) time.Duration { return slotLimit(bytes) }

// BaseRetryAfter is baseRetryAfter.
func BaseRetryAfter(fails int) time.Duration { return baseRetryAfter(fails) }

// SetSlotLimits shrinks the limits of a slot-taking job and how soon one is
// looked at, for a test.
func SetSlotLimits(min, unknown, grace, look time.Duration) (restore func()) {
	a, b, c, d := minSlotLimit.get(), unknownSlotLimit.get(), cancelGrace.get(), lostLook.get()
	set := func(w, x, y, z time.Duration) {
		minSlotLimit.set(w)
		unknownSlotLimit.set(x)
		cancelGrace.set(y)
		lostLook.set(z)
	}
	set(min, unknown, grace, look)
	return func() { set(a, b, c, d) }
}

// RemoveVolumes and RetryRemovals are removeVolumes and retryRemovals (#2055).
func (d *Deps) RemoveVolumes(ctx context.Context, ws, server uuid.UUID, vols []string) {
	d.removeVolumes(ctx, ws, server, vols)
}
func (d *Deps) RetryRemovals(ctx context.Context, now time.Time) error {
	return d.retryRemovals(ctx, now)
}
