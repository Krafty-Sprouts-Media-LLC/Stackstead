// Tests that the control-server guide says what turning off "Apps on this
// machine" refuses (#1462 item 8): not only new apps, but the maintenance
// deploys of apps already there. Key terms only, not whole sentences.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestControlServerGuideSaysMaintenanceDeploysAreRefusedToo(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "site", "src", "content", "docs", "install-control-server.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), "## Apps on the control server's own machine")
	if !ok {
		t.Fatal("install-control-server.md lost its section on apps on the control machine")
	}
	sec, _, _ := strings.Cut(rest, "\n## ")
	for _, want := range []string{"fresh variables", "limits", "roll back", "refused"} {
		if !strings.Contains(sec, want) {
			t.Errorf("the section does not mention %q", want)
		}
	}
}
