// The sign-in proof's reading of what the database answers (#1093): since
// #740 every session of an app's user acts as the data role, so the answer
// to current_user is the data role and the proof must look at session_user.
package agent

import "testing"

func TestProofAnswerAccepted(t *testing.T) {
	cases := []struct {
		name, out string
		want      bool
	}{
		{"user acts as the data role", "telema_web telema_data", true},
		{"user acts as itself", "telema_web telema_web", true},
		{"user acts as the owner", "telema_web telema", true},
		{"signed in as someone else", "other telema_data", false},
		{"a superuser", "telema_web postgres", false},
		{"nothing answered", "", false},
		{"one word only", "telema_web", false},
	}
	for _, c := range cases {
		if got := proofAnswerOK(c.out, "telema_web", "telema"); got != c.want {
			t.Errorf("%s: proofAnswerOK(%q) = %v, want %v", c.name, c.out, got, c.want)
		}
	}
}
