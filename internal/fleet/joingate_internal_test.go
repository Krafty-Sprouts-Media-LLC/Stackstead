// The join gate (#1138): failures are limited per address, and joins
// running at once are capped separately with their own words.
package fleet

import (
	"strings"
	"testing"
	"time"
)

func TestJoinGate_CountsOnlyFailuresAndCapsJoinsAtOnce(t *testing.T) {
	g := newJoinGate(time.Now)
	const a = "203.0.113.5"
	// Joins running at once: the cap, then a "busy" refusal that does not say failed.
	for i := range JoinsAtOnce {
		if why := g.begin(a); why != "" {
			t.Fatalf("join %d at once refused: %s", i+1, why)
		}
	}
	why := g.begin(a)
	if why == "" || strings.Contains(why, "failed") {
		t.Fatalf("join over the cap at once: %q, want a refusal that does not blame failures", why)
	}
	for range JoinsAtOnce {
		g.end(a, false) // all succeeded
	}
	// Successes counted for nothing: the failure limit is untouched.
	for i := range JoinAttempts {
		if why := g.begin(a); why != "" {
			t.Fatalf("join %d after successes refused: %s", i+1, why)
		}
		g.end(a, true)
	}
	if why := g.begin(a); !strings.Contains(why, "failed") {
		t.Fatalf("after %d failures: %q, want the failure limit", JoinAttempts, why)
	}
	// Another address is not affected.
	if why := g.begin("198.51.100.7"); why != "" {
		t.Fatalf("another address refused: %s", why)
	}
}
