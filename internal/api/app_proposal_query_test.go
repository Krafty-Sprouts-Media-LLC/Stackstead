// Tests for reading the proposal query: the Compose file a person picked
// is passed on to the read (#1127).
package api

import (
	"net/url"
	"testing"
)

// #1127: Add an app can read another Compose file than the one picked; the
// proposal's query names it, and it reaches the read.
func TestProposalQueryNamesTheComposeFile(t *testing.T) {
	q, _ := url.ParseQuery("installationId=1&repoId=2&composeFile=deploy%2Fcompose.prod.yaml")
	inst, repo, file, ok := proposalQuery(q)
	if !ok || inst != 1 || repo != 2 || file != "deploy/compose.prod.yaml" {
		t.Fatalf("%d %d %q %v", inst, repo, file, ok)
	}
	if _, _, file, ok := proposalQuery(url.Values{"installationId": {"1"}, "repoId": {"2"}}); !ok || file != "" {
		t.Fatalf("none named: %q %v", file, ok)
	}
	if _, _, _, ok := proposalQuery(url.Values{"repoId": {"2"}}); ok {
		t.Fatal("no installation was taken")
	}
}
