// Tests for the only way a value read from Dokploy enters a command on the
// Dokploy server: names and paths are checked, and every value is quoted.
package agent_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
)

func TestSafeNameRefusesShell(t *testing.T) {
	for _, ok := range []string{"web-x1", "shop_db.2", "a"} {
		if err := agent.SafeName(ok); err != nil {
			t.Errorf("SafeName(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"x; rm -rf /", "$(id)", "../x", "", "-rf", "a b", "a\nb", "`id`"} {
		if agent.SafeName(bad) == nil {
			t.Errorf("SafeName(%q) accepted", bad)
		}
	}
}

func TestSafePathStaysUnderRoot(t *testing.T) {
	const root = "/var/lib/docker/volumes/"
	for _, ok := range []string{"/var/lib/docker/volumes/web/_data", "/var/lib/docker/volumes/a b/_data"} {
		if err := agent.SafePath(ok, root); err != nil {
			t.Errorf("SafePath(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"/var/lib/docker/volumes/../../../etc", "/etc/passwd", "var/lib/docker/volumes/x", "/var/lib/docker/volumes/x\n", "/var/lib/docker/volumes"} {
		if agent.SafePath(bad, root) == nil {
			t.Errorf("SafePath(%q) accepted", bad)
		}
	}
	if agent.ShellQuote("it's") != `'it'\''s'` {
		t.Fatalf("quote = %s", agent.ShellQuote("it's"))
	}
}
