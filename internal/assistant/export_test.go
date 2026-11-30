// Test hooks into the assistant package.
package assistant

import "time"

// SetGenerationRetryDelay shortens the wait between looks for a stopped
// OpenRouter call's cost, and returns a function that restores it.
func SetGenerationRetryDelay(d time.Duration) func() {
	old := generationRetryDelay
	generationRetryDelay = d
	return func() { generationRetryDelay = old }
}
