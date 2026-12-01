package variables

import (
	"slices"
	"testing"
)

// Compose's default and required forms (#745).
func TestExpandRefs_ComposeForms(t *testing.T) {
	vars := map[string]string{"SET": "s", "EMPTY": ""}
	cases := map[string]string{
		"${SET}":               "s",
		"${MISSING}":           "",
		"${MISSING:-server}":   "server",
		"${EMPTY:-server}":     "server",
		"${SET:-server}":       "s",
		"${MISSING-server}":    "server",
		"${EMPTY-server}":      "",
		"${SET:?set it}":       "s",
		"a-${MISSING:-}-b":     "a--b",
		"$${SET:-x} ${SET}":    "${SET:-x} s",
		"${MISSING:-x}/${SET}": "x/s",
	}
	for in, want := range cases {
		if got, _, _, _ := expandRefs(in, vars, "", nil); got != want {
			t.Errorf("expandRefs(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReferences(t *testing.T) {
	req, opt := References("${A} ${B:-x} ${C-y} ${D:?say} ${E?say} $${F}")
	if !slices.Equal(req, []string{"A", "D", "E"}) || !slices.Equal(opt, []string{"B", "C"}) {
		t.Fatalf("References = %v, %v", req, opt)
	}
}

// A value that refers to its own variable counts that variable as unset, so
// the default applies instead of the text coming back unchanged (#1086).
func TestExpandRefs_SelfReference(t *testing.T) {
	vars := map[string]string{"URL": "${URL:-http://localhost:3000}", "OTHER": "o"}
	got, used, _, _ := expandRefs(vars["URL"], vars, "URL", nil)
	if got != "http://localhost:3000" || len(used) != 0 {
		t.Fatalf("self reference = %q, %v", got, used)
	}
	if got, _, _, _ := expandRefs("${URL}/${OTHER}", vars, "URL", nil); got != "/o" {
		t.Fatalf("bare self reference = %q", got)
	}
}
