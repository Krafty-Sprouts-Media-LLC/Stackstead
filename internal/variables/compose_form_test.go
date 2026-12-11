// Tests for ComposeToDeploy (#1691): a value as Compose reads it, written in
// the form the deploy reads.
package variables_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestComposeToDeploy(t *testing.T) {
	for _, c := range []struct {
		in, out  string
		refs, ok bool
	}{
		{"$SITE_URL", "${SITE_URL}", true, true},
		{"a-$A/$B", "a-${A}/${B}", true, true},
		{"${SITE_URL:-x}$$y", "${SITE_URL:-x}$y", true, true},
		{"pa$$word", "pa$word", false, true},
		{"$${KEEP}", "${KEEP}", false, true},
		{"$${KEEP}-${A}", "$${KEEP}-${A}", true, true},
		{"${A:-$B$$}", "${A:-${B}$}", true, true},
		{"cost$", "cost$", false, true},
		{"$$$A", "$$$A", true, false},
		{"$$${A}", "", true, false},
		{"${A:-$$$B}", "", true, false},
		{"$$$$", "$$", false, true},
		{"${A?err $$x}", "${A?err $$x}", true, true},
	} {
		out, refs, ok := variables.ComposeToDeploy(c.in)
		if ok != c.ok || (ok && (out != c.out || refs != c.refs)) {
			t.Errorf("ComposeToDeploy(%q) = %q, %v, %v; want %q, %v, %v", c.in, out, refs, ok, c.out, c.refs, c.ok)
		}
	}
}
