// Tests that the Activity line of a named moment gives its time in UTC, whatever zone the database's
// driver hands it back in (#1806).
package backups

import (
	"testing"
	"time"
)

func TestMomentNamedSummaryIsUTC(t *testing.T) {
	wat := time.FixedZone("WAT", 3600)
	at := time.Date(2026, 12, 11, 6, 3, 2, 0, wat)
	got := momentNamedSummary("before the sale", "shop-db", at)
	if want := "Named the moment “before the sale” of shop-db, at 11 Dec 05:03:02 UTC"; got != want {
		t.Fatalf("summary = %q, want %q", got, want)
	}
}
