package fleet

import (
	"testing"
	"time"
)

// The unit follows the rounded figure: never "60 minutes" or "48 hours"
// (#2002).
func TestAgoChoosesTheUnitAfterRounding(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want string
	}{
		{44 * time.Second, "less than a minute"},
		{45 * time.Second, "1 minute"},
		{59*time.Minute + 29*time.Second, "59 minutes"},
		{59*time.Minute + 30*time.Second, "1 hour"},
		{47*time.Hour + 29*time.Minute, "47 hours"},
		{47*time.Hour + 30*time.Minute, "2 days"},
		{72 * time.Hour, "3 days"},
	} {
		if got := ago(c.d); got != c.want {
			t.Errorf("ago(%s) = %q, want %q", c.d, got, c.want)
		}
	}
}
