package moves_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
)

func TestLockSay(t *testing.T) {
	if got := (moves.Lock{App: "Shop", To: "apps-02"}).Say("Backups wait until the move ends."); got != "Shop is moving to apps-02. Backups wait until the move ends." {
		t.Fatalf("Say = %q", got)
	}
	// A server removed since: the sentence still reads.
	if got := (moves.Lock{App: "Shop"}).Say("x"); got != "Shop is moving to another server. x" {
		t.Fatalf("Say = %q", got)
	}
}

func TestNotMovingSQLNamesOpenStates(t *testing.T) {
	q := moves.NotMovingSQL("s.environment_id")
	for _, want := range []string{"mv.environment_id = s.environment_id", "'running'", "'switched'", "'choose'"} {
		if !strings.Contains(q, want) {
			t.Fatalf("%s lacks %s", q, want)
		}
	}
}
