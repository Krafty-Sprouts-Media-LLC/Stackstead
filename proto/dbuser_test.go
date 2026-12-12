// Tests for the shared classifier of user-job errors.
package proto

import "testing"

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
