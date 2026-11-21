package apps

import "context"

// fromCompose proposes the parts a Compose file holds; false when the file
// cannot be used and the Dockerfiles decide instead. (Task 2.)
func fromCompose(_ context.Context, _ *Proposal, _ files, _ []byte, _ func(string) []byte) bool {
	return false
}

// composeOnly names the variables a Compose file uses only for itself.
func composeOnly(_ []byte) map[string]bool { return nil }
