package deploys

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// A promote's deployments, like an app deploy's, run what is waited for
// first; in a loop they keep their order (#881).
func TestKeysInWaitOrder(t *testing.T) {
	web, installer, g := uuid.New(), uuid.New(), uuid.New()
	dests := []services.Service{
		{ID: web, Name: "web", Settings: services.Settings{WaitFor: []string{"installer"}}},
		{ID: installer, Name: "installer", GroupID: &g},
	}
	if got := keysInWaitOrder([]uuid.UUID{web, g}, dests); !slices.Equal(got, []uuid.UUID{g, web}) {
		t.Fatalf("order %v, want the installer's group, then web", got)
	}
	dests[1].Settings.WaitFor = []string{"web"}
	if got := keysInWaitOrder([]uuid.UUID{web, g}, dests); !slices.Equal(got, []uuid.UUID{web, g}) {
		t.Fatalf("order %v, want it kept in a loop", got)
	}
}
