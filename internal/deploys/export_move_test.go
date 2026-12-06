package deploys

import "time"

// SetMoveWaitEvery makes a deploy held by a move look again sooner, for a
// test; the returned func puts it back.
func SetMoveWaitEvery(d time.Duration) func() {
	was := moveWaitEvery.Swap(int64(d))
	return func() { moveWaitEvery.Store(was) }
}
