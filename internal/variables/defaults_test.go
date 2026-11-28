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
		if got, _ := expandRefs(in, vars); got != want {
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
