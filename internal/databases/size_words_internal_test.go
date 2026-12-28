package databases

import "testing"

// A size keeps its tenth: 1.5 GB is not "2 GB" (#2439).
func TestSizeWords(t *testing.T) {
	for n, want := range map[int64]string{
		300 << 20:             "300 MB",
		1 << 30:               "1 GB",
		1<<30 + 1<<29:         "1.5 GB",
		10 << 30:              "10 GB",
		2<<30 + (1<<30)/100*4: "2 GB",
	} {
		if got := sizeWords(n); got != want {
			t.Errorf("sizeWords(%d) = %q, want %q", n, got, want)
		}
	}
}
