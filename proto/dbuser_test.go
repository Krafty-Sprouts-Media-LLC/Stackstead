// Tests for the shared classifier of user-job errors.
package proto

import (
	"strings"
	"testing"
)

// The shared classifier of user-job errors: which proof errors tested
// nothing, and which Ensure errors mean it could not run at all (#1882, #1883).
func TestDBUserErrorClasses(t *testing.T) {
	for msg, want := range map[string]bool{
		DBUserAppNotOnServer:                      true,
		DBUserDatabaseNotOnServer:                 true,
		DBUserAppNoNetwork:                        true,
		DBUserCouldNotTry + " docker exec failed": true,
		"password authentication failed":          false,
		"It signed in, but as app.":               false,
		"":                                        false,
	} {
		if got := DBUserProofUntested(msg); got != want {
			t.Errorf("DBUserProofUntested(%q) = %v, want %v", msg, got, want)
		}
	}
	for msg, want := range map[string]bool{
		DBUserNotRunning + ", so its users cannot be changed now.": true,
		DBUserNoContainers: true,
		"web is moving; its database users are left as they are until the move ends.": true,
		"could not set the password": false,
		"":                           false,
	} {
		if got := DBUserEnsureCouldNotRun(msg); got != want {
			t.Errorf("DBUserEnsureCouldNotRun(%q) = %v, want %v", msg, got, want)
		}
	}
}

// The prefixes go into a SQL like. The caller escapes wildcards, but none
// is expected in the helper's wording: the test fails if one is added, so
// the escaping is looked at again.
func TestDBUserProofUntestedPrefixesHaveNoLikeWildcards(t *testing.T) {
	for _, p := range DBUserProofUntestedPrefixes() {
		if strings.ContainsAny(p, `%_\`) {
			t.Errorf("prefix %q holds a LIKE wildcard", p)
		}
	}
}
