// Tests that the time a rate-limited check says it will try again is UTC and says so, whatever zone
// the control server's clock is in (#1806).
package registry

import (
	"testing"
	"time"
)

func TestSlowDownReasonIsUTC(t *testing.T) {
	wat := time.FixedZone("WAT", 3600)
	at := time.Date(2026, 12, 11, 6, 3, 0, 0, wat)
	if got, want := slowDownReason(at), "registry asked us to slow down; next check at 05:03 UTC"; got != want {
		t.Fatalf("reason = %q, want %q", got, want)
	}
}
