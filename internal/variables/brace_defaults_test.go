// Tests that a default holding plain braces (a JSON default) is read as
// Compose reads it, with no stray } left on the value (#1697).
package variables_test

import (
	"testing"

	"github.com/compose-spec/compose-go/v2/template"
)

// asCompose fails unless the deploy and the import fill value in as
// compose-go's template.Substitute does.
func asCompose(t *testing.T, value string, vars map[string]string) {
	t.Helper()
	want, err := template.Substitute(value, func(n string) (string, bool) { v, ok := vars[n]; return v, ok })
	if err != nil {
		t.Fatalf("compose: %q: %v", value, err)
	}
	fillsAsImport(t, value, vars, want)
}

func TestBraceDefaultsAsCompose(t *testing.T) {
	a := map[string]string{"A": "a"}
	for _, c := range []struct {
		value string
		vars  map[string]string
	}{
		// The table in #1697.
		{"${A:-{x}}", a},
		{"${X:-a{b}c}", nil},
		{`${CFG:-{"k":1}}`, map[string]string{"CFG": `{"k":2}`}},
		{"${A:-$${B}}", a},
		// More of the same shape.
		{"${A:-{x}}", nil},
		{`${CFG:-{"k":1}}`, nil},
		{`${CFG:-{"a":{"b":1}}}`, nil},
		{`${CFG:-{"a":{"b":1}}}`, map[string]string{"CFG": "set"}},
		{`pre-${CFG:-{"k":[1,2]}}-post`, nil},
		{"${A:-{x}}${B:-{y}}", map[string]string{"B": "b"}},
		{"${A:-${B:-{z}}}", nil},
		{"${A:+{on}}", a},
	} {
		asCompose(t, c.value, c.vars)
	}
}
