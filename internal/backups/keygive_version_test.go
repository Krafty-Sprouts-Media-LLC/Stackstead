package backups

import "testing"

// A 1.11.3 release candidate opens only, like the release; 1.11.2 does not.
func TestHelperOpensOnly(t *testing.T) {
	for v, want := range map[string]bool{
		"1.11.3": true, "v1.11.3": true, "1.11.3-rc.1": true, "1.12.0": true, "dev": true,
		"1.11.2": false, "1.11.2-rc.3": false, "": false, "junk": false,
	} {
		if got := helperOpensOnly(v); got != want {
			t.Errorf("helperOpensOnly(%q) = %v, want %v", v, got, want)
		}
	}
}
