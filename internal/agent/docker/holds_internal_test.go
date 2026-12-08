// Tests for which containers count as holding a volume (#1442 item 7).
package docker

import (
	"testing"

	"github.com/moby/moby/api/types/container"
)

// A container holds a volume's files in use while it is running, restarting
// (Docker starts it again by itself) or paused (its processes are frozen,
// not gone). One that is created, exited, dead or being removed is listed
// as a holder but does not hold the files in use. An import or a move
// copies only files nothing holds in use.
func TestHoldsFilesInUse(t *testing.T) {
	for state, want := range map[container.ContainerState]bool{
		container.StateRunning:    true,
		container.StateRestarting: true,
		container.StatePaused:     true,
		container.StateCreated:    false,
		container.StateExited:     false,
		container.StateDead:       false,
		container.StateRemoving:   false,
	} {
		if got := holdsFilesInUse(state); got != want {
			t.Errorf("%s: holds the files in use = %v, want %v", state, got, want)
		}
	}
}
