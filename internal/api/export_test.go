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
