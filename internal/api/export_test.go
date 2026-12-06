// Test hooks into the api package.
package api

import "time"

// SetAssistantPing changes how often a quiet answer stream gets a comment,
// and returns a function that restores it.
func SetAssistantPing(d time.Duration) func() {
	old := assistantPing
	assistantPing = d
	return func() { assistantPing = old }
}

// SetHookWaits changes how long a large webhook delivery waits for a place
// and how long any delivery's body may take, and returns a restore function.
func SetHookWaits(place, read time.Duration) func() {
	oldPlace, oldRead := bigHookWait, hookReadWait
	bigHookWait, hookReadWait = place, read
	return func() { bigHookWait, hookReadWait = oldPlace, oldRead }
}

// ForgetCleaners drops built log cleaners, so a test does not reuse one a
// test before it built for a database at the same address.
func ForgetCleaners() {
	cleaners.mu.Lock()
	defer cleaners.mu.Unlock()
	clear(cleaners.byOf)
}

// HookPlacesInUse is how many large-delivery places are held now.
func HookPlacesInUse() int {
	bigHooks.mu.Lock()
	defer bigHooks.mu.Unlock()
	return bigHooks.inUse
}

// SetSnapshotHold changes how long Stop waits for a snapshot with no
// answer, and returns a restore function.
func SetSnapshotHold(d time.Duration) func() {
	old := snapshotHold
	snapshotHold = d
	return func() { snapshotHold = old }
}
