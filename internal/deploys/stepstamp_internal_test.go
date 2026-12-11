// Tests that a step line's clock is UTC whatever zone the control server's clock is in (#1792).
package deploys

import (
	"testing"
	"time"
)

func TestStepStampIsUTC(t *testing.T) {
	wat := time.FixedZone("WAT", 3600)
	at := time.Date(2026, 12, 11, 6, 3, 2, 0, wat)
	if got := stepStamp(at); got != "05:03:02" {
		t.Fatalf("stamp = %q, want 05:03:02", got)
	}
}
