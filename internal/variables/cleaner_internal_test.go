package variables

import (
	"strings"
	"testing"
)

// The control log's 8-character rule holds for a Redis password inside a
// longer value too (#1259 review): "requirepass the" passes the length check
// as a whole, but must not blur "the" across the instance's log.
func TestLongEnoughDropsShortRequirepass(t *testing.T) {
	values := longEnough([]string{
		"requirepass the",
		"port 6379\nrequirepass " + strings.Repeat("k", 12) + "\n",
		"short",
	}, InstanceMinSecret)
	clean := CleanerOf(values)
	if got := clean("the deploy began"); got != "the deploy began" {
		t.Fatalf("a short requirepass blurred a word: %q", got)
	}
	if got := clean("auth " + strings.Repeat("k", 12)); strings.Contains(got, "kkkk") {
		t.Fatalf("a long requirepass was not hidden: %q", got)
	}
	if got := clean("a short word"); got != "a short word" {
		t.Fatalf("a short value was kept: %q", got)
	}
}
