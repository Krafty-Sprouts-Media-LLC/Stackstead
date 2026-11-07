// Tests for the Docker Engine check: a server whose Docker Engine is older
// than the current release is marked, with how to upgrade it (#92).
package servers_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
)

func TestDockerBehind(t *testing.T) {
	for _, tc := range []struct {
		have, current string
		behind        bool
	}{
		{"29.7.2", "29.9.3", true},
		{"29.9.3", "29.9.3", false},
		{"29.10.0", "29.9.3", false},
		{"28.5.1", "29.0.0", true},
		{"29.9.2", "29.9.10", true},
		{"", "29.9.3", false},            // not reported: say nothing
		{"29.9.3-rc.1", "29.9.3", false}, // unreadable parts are left alone
		{"weird", "29.9.3", false},
	} {
		if got := servers.DockerBehindOf(tc.have, tc.current); got != tc.behind {
			t.Errorf("DockerBehindOf(%q, %q) = %v, want %v", tc.have, tc.current, got, tc.behind)
		}
	}
	if servers.DockerCurrent == "" {
		t.Fatal("DockerCurrent is not set")
	}
}
