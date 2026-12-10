// Tests that a deploy fills in a reference nested in a default or other
// value as Compose and the import (services.Interpolate) read it (#1688),
// and that References lists the names such a value refers to.
package variables_test

import (
	"slices"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// fillsAsImport fills value in as a deploy does and as the import reads it,
// and fails unless both give want.
func fillsAsImport(t *testing.T, value string, vars map[string]string, want string) {
	t.Helper()
	got, _, _, _ := variables.ExpandRefs(value, vars, "", nil)
	if got != want {
		t.Errorf("deploy fills %q with %v as %q, want %q", value, vars, got, want)
	}
	imp := services.Interpolate(value, func(n string) (string, bool) { v, ok := vars[n]; return v, ok }).Value
	if imp != got {
		t.Errorf("deploy fills %q with %v as %q, the import reads %q", value, vars, got, imp)
	}
}

// The table in #1688: a reference in a default.
func TestExpandRefs_IssueTable(t *testing.T) {
	addr := "https://web.203-0-113-7.sslip.io"
	fillsAsImport(t, "${TEME_URL:-${PUBLIC_URL}}", map[string]string{"PUBLIC_URL": addr}, addr)
	fillsAsImport(t, "${TEME_URL:-${PUBLIC_URL}}", map[string]string{"PUBLIC_URL": addr, "TEME_URL": "https://blog.example.com"}, "https://blog.example.com")
	fillsAsImport(t, "${PUBLIC_URL}", map[string]string{"PUBLIC_URL": addr}, addr)
}

// ${A:-${B}} with A unset, empty and set; deeper nesting; :+ and +.
func TestExpandRefs_Nested(t *testing.T) {
	for _, c := range []struct {
		value string
		vars  map[string]string
		want  string
	}{
		{"${A:-${B}}", map[string]string{"B": "b"}, "b"},
		{"${A:-${B}}", map[string]string{"A": "", "B": "b"}, "b"},
		{"${A:-${B}}", map[string]string{"A": "a", "B": "b"}, "a"},
		{"${A-${B}}", map[string]string{"A": "", "B": "b"}, ""},
		{"${A-${B}}", map[string]string{"B": "b"}, "b"},
		{"${A:-${B:-x}}", nil, "x"},
		{"${A:-${B:-x}}", map[string]string{"B": "b"}, "b"},
		{"${A:-${B:-${C:-deep}}}", nil, "deep"},
		{"x${A:-${B:-y}}z/${C}", map[string]string{"C": "c"}, "xyz/c"},
		{"${A:+${B}}", map[string]string{"A": "a", "B": "b"}, "b"},
		{"${A:+${B}}", map[string]string{"A": "", "B": "b"}, ""},
		{"${A:+${B}}", map[string]string{"B": "b"}, ""},
		{"${A+x}", map[string]string{"A": ""}, "x"},
		{"${A+x}", nil, ""},
		{"${A:?say}", map[string]string{"A": "a"}, "a"},
		{"${A?say}", map[string]string{"A": ""}, ""},
		{"${A:-a}}", nil, "a}"},
		{"${A:-{x}}", nil, "{x}"},
	} {
		fillsAsImport(t, c.value, c.vars, c.want)
	}
}

// $${A} stays the text ${A}; a ${ that is never closed is left as written,
// never half filled.
func TestExpandRefs_LiteralAndUnclosed(t *testing.T) {
	vars := map[string]string{"A": "a", "B": "b"}
	fillsAsImport(t, "$${A}", vars, "${A}")
	fillsAsImport(t, "$${A:-${B}}", vars, "${A:-b}")
	fillsAsImport(t, "${A:-${B}", vars, "${A:-${B}")
	fillsAsImport(t, "x ${A", vars, "x ${A")
	fillsAsImport(t, "${A} ${B", vars, "a ${B")
}

// The deploy reads only ${...}: a bare $NAME and a $$ that is not $${ are
// kept as typed, as before, so no value a person typed changes (a password
// or a shell line with $ in it).
func TestExpandRefs_DollarKeptAsTyped(t *testing.T) {
	vars := map[string]string{"A": "a"}
	for in, want := range map[string]string{
		"$A ${A}":    "$A a",
		"pa$$word":   "pa$$word",
		"$$A-${A}":   "$$A-a",
		"$":          "$",
		"${A}$":      "a$",
		"$$$${A}":    "$$${A}",
		"${A:-$$}":   "a",
		"${B:-$$x}":  "$$x",
		"${1}":       "${1}",
		"${A B}":     "${A B}",
		"${A:x}":     "${A:x}",
		"${}":        "${}",
		"${A:-${1}}": "a",
	} {
		if got, _, _, _ := variables.ExpandRefs(in, vars, "", nil); got != want {
			t.Errorf("ExpandRefs(%q) = %q, want %q", in, got, want)
		}
	}
}

// unfilled and bare see a reference nested in a default that is used.
func TestExpandRefs_NestedRequired(t *testing.T) {
	_, used, unfilled, bare := variables.ExpandRefs("${A:-${B:?say}}", map[string]string{}, "", nil)
	if !unfilled || !bare {
		t.Errorf("${A:-${B:?say}} with nothing set: unfilled %v, bare %v; want both", unfilled, bare)
	}
	if !slices.Contains(used, "A") || !slices.Contains(used, "B") {
		t.Errorf("used = %v, want A and B", used)
	}
	if _, _, unfilled, _ := variables.ExpandRefs("${A:-${B:?say}}", map[string]string{"A": "a"}, "", nil); unfilled {
		t.Error("${A:-${B:?say}} with A set counts as unfilled")
	}
}

// References lists a name nested in a default as optional, and every Compose
// form, with no stray names from a cut-off default.
func TestReferences_Nested(t *testing.T) {
	for _, c := range []struct {
		value         string
		required, opt []string
	}{
		{"${TEME_URL:-${PUBLIC_URL}}", nil, []string{"TEME_URL", "PUBLIC_URL"}},
		{"${A:-${B:-x}}", nil, []string{"A", "B"}},
		{"${A:+${B}}", nil, []string{"A", "B"}},
		{"${A+x}", nil, []string{"A"}},
		{"${A:?say ${B}}", []string{"A"}, nil},
		{"$${A} ${B}", []string{"B"}, nil},
		{"${A:-${B}", nil, nil},
		{"$A", nil, nil},
	} {
		req, opt := variables.References(c.value)
		if !slices.Equal(req, c.required) || !slices.Equal(opt, c.opt) {
			t.Errorf("References(%q) = %v, %v; want %v, %v", c.value, req, opt, c.required, c.opt)
		}
	}
}
