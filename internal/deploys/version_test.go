// #728: a part learns the commit it runs, and its build gets it too.
package deploys_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

func TestVersion(t *testing.T) {
	if got := deploys.Version("1a2b3c4d", "v2"); got != "1a2b3c4d" {
		t.Fatalf("built from a commit = %q", got)
	}
	if got := deploys.Version("", "v2.3.1"); got != "v2.3.1" {
		t.Fatalf("from an image = %q", got)
	}
}

func TestBuildArgsAddsTheCommit(t *testing.T) {
	got := deploys.BuildArgs(map[string]string{"NODE_ENV": "production"}, "1a2b3c4d")
	if got["STACKSTEAD_COMMIT"] != "1a2b3c4d" || got["NODE_ENV"] != "production" {
		t.Fatalf("args = %v", got)
	}
	if got := deploys.BuildArgs(map[string]string{"STACKSTEAD_COMMIT": "mine"}, "1a2b3c4d"); got["STACKSTEAD_COMMIT"] != "mine" {
		t.Fatalf("the part's own STACKSTEAD_COMMIT lost: %v", got)
	}
}
