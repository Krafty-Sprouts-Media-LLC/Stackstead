package investigate_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/investigate"
)

// A skip reason is said inside longer sentences too ("The last try: …"), and
// the app it names must be hidden there as well from a reader who cannot see it.
func TestHideReasonWhereverTheSkipIsSaid(t *testing.T) {
	held := "Skipped: b-web's database base backup had been running on main-01 since 03:00 UTC"
	hidden := "Skipped: another app's database base backup had been running on main-01 since 03:00 UTC"
	for _, c := range []struct{ in, want string }{
		{held, hidden},
		{"Nothing has been backed up recently. The last try: " + held, "Nothing has been backed up recently. The last try: " + hidden},
		{"The latest backup is not in every storage. " + held, "The latest backup is not in every storage. " + hidden},
		// Seen apps, the no-name form and failures stay as they are.
		{"Skipped: web's backup had been running on main-01 since 03:00 UTC", "Skipped: web's backup had been running on main-01 since 03:00 UTC"},
		{"Skipped: a removal of a database's old changes had been running on main-01 since 03:00 UTC", "Skipped: a removal of a database's old changes had been running on main-01 since 03:00 UTC"},
		{"pg_dump: b-web's role is missing", "pg_dump: b-web's role is missing"},
	} {
		if got := investigate.HideReason([]string{"web"}, c.in); got != c.want {
			t.Errorf("HideReason(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}
