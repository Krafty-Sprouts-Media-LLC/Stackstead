// Tests that a typed value with a nested default is filled in when the names
// it needs are known, not every name in a default (#1702).
package variables_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestFillsNestedDefault(t *testing.T) {
	for _, c := range []struct {
		value string
		known []string
		want  bool
	}{
		// The form the Compose guide shows.
		{"${SITE_URL:-${PUBLIC_URL}}", []string{"PUBLIC_URL"}, true},
		{"${SITE_URL:-${PUBLIC_URL}}", []string{"SITE_URL", "PUBLIC_URL"}, true},
		{"${SITE_URL:-${PUBLIC_URL}}", []string{"SITE_URL"}, true},
		{"${SITE_URL:-${PUBLIC_URL}}", nil, false},
		{"${SITE_URL-${PUBLIC_URL}}", []string{"PUBLIC_URL"}, true},
		{"${A:-${B:-${PUBLIC_URL}}}", []string{"PUBLIC_URL"}, true},
		{"${A:-${B:-${C}}}", nil, false},
		// A script's own default, with no name in it, stays as typed.
		{"${HOME:-/root}", nil, false},
		{"${HOME}", nil, false},
		{"${PUBLIC_URL}/api", []string{"PUBLIC_URL"}, true},
		// The other value of :+ is used when the name is set.
		{"${A:+${B}}", []string{"A"}, false},
		{"${A:+${B}}", []string{"A", "B"}, true},
		{"${A:+x}", nil, false},
		// Every reference counts.
		{"${PUBLIC_URL}${HOME}", []string{"PUBLIC_URL"}, false},
	} {
		known := map[string]bool{}
		for _, k := range c.known {
			known[k] = true
		}
		if got := variables.Fills(c.value, false, func(n string) bool { return known[n] }); got != c.want {
			t.Errorf("Fills(%q) with %v known = %v, want %v", c.value, c.known, got, c.want)
		}
	}
}
