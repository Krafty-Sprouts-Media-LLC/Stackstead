// Tests that a time in an Activity line is UTC and says so, whatever zone the control server's
// clock is in: the database hands times back in the server's own zone (#1806).
package deploys

import (
	"testing"
	"time"
)

func TestUTCWhenIsUTCOnANonUTCClock(t *testing.T) {
	wat := time.FixedZone("WAT", 3600)
	at := time.Date(2026, 12, 11, 0, 30, 0, 0, wat)
	if got, want := utcWhen(at), "10 Dec 23:30 UTC"; got != want {
		t.Fatalf("utcWhen = %q, want %q", got, want)
	}
}
