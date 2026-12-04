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
	clean := cleanerOf(values, InstanceMinSecret)
	if got := clean("the deploy began"); got != "the deploy began" {
		t.Fatalf("a short requirepass blurred a word: %q", got)
	}
	if got := clean("auth " + strings.Repeat("k", 12)); strings.Contains(got, "kkkk") {
		t.Fatalf("a long requirepass was not hidden: %q", got)
	}
	if got := clean("a short word"); got != "a short word" {
		t.Fatalf("a short value was kept: %q", got)
	}
	// The whole value stays hidden, and nothing that was never a secret
	// becomes one (review of #1259's fix).
	conf := "requirepass ab\nmasterauth " + strings.Repeat("m", 20)
	clean = cleanerOf(longEnough([]string{conf, "requirepass cd\nappendonly yes"}, InstanceMinSecret), InstanceMinSecret)
	if got := clean("config: " + conf); strings.Contains(got, "mmmm") {
		t.Fatalf("the whole config was not hidden: %q", got)
	}
	if got := clean("set\nappendonly yes"); got != "set\nappendonly yes" {
		t.Fatalf("a part of a config became a secret: %q", got)
	}
}
