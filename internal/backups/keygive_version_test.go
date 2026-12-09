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

// The waiting words name who holds the key and the way out.
func TestKeyWaitWords(t *testing.T) {
	if got := keyWaitWords("web-01", "web-01"); got != "web-01 holds the backup key and is online: it gives it within a minute." {
		t.Error(got)
	}
	if got := keyWaitWords("test001", ""); got != "No server that holds the backup key is online (test001 holds it). Give it from your recovery kit in Settings, Backups, or bring test001 online." {
		t.Error(got)
	}
	if got := keyWaitWords("", ""); got != "No server holds the backup key. Give it from your recovery kit in Settings, Backups." {
		t.Error(got)
	}
}
