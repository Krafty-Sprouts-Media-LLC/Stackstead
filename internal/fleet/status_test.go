package fleet_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
)

// #1953: a short silence is "reconnecting", not Offline. Offline is for a real outage.
func TestStatusOf_AShortSilenceIsNotOffline(t *testing.T) {
	now := time.Date(2026, 12, 16, 16, 30, 0, 0, time.UTC)
	for since, want := range map[time.Duration]fleet.Status{
		5 * time.Second:                  fleet.StatusOnline,
		fleet.OfflineAfter:               fleet.StatusOnline,
		fleet.OfflineAfter + time.Second: fleet.StatusReconnecting,
		90 * time.Second:                 fleet.StatusReconnecting,
		fleet.OutageAfter:                fleet.StatusReconnecting,
		fleet.OutageAfter + time.Second:  fleet.StatusOffline,
		time.Hour:                        fleet.StatusOffline,
	} {
		seen := now.Add(-since)
		if got := fleet.StatusOf(servers.Server{LastSeenAt: &seen}, now); got != want {
			t.Errorf("silent for %v: status = %s, want %s", since, got, want)
		}
	}
	if got := fleet.StatusOf(servers.Server{}, now); got != fleet.StatusWaiting {
		t.Errorf("never seen = %s", got)
	}
}

// The red Offline must not come later than the alert would be needed, and a blip must be shorter
// than the alert's wait: the page says Offline before the 5 minutes the alert waits.
func TestOutageAfter_IsShorterThanTheAlertWait(t *testing.T) {
	if fleet.OutageAfter <= fleet.OfflineAfter || fleet.OutageAfter >= 5*time.Minute {
		t.Fatalf("OutageAfter = %v, want between %v and 5 minutes", fleet.OutageAfter, fleet.OfflineAfter)
	}
}

func TestStatusSentence_ReconnectingIsCalm(t *testing.T) {
	now := time.Date(2026, 12, 16, 16, 27, 10, 0, time.UTC)
	seen := time.Date(2026, 12, 16, 16, 26, 0, 0, time.UTC)
	got := fleet.StatusSentence(servers.Server{LastSeenAt: &seen}, now)
	for _, want := range []string{"Not reporting for a moment", "16:26 UTC", "(1 minute ago)", "keep running"} {
		if !strings.Contains(got, want) {
			t.Errorf("sentence = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "Check that the server is on") {
		t.Errorf("a blip is told to check the server: %q", got)
	}
	// A refusal from before the last report is old news: a blip keeps the calm sentence.
	old := &fleet.Refusal{At: seen.Add(-time.Minute), Why: "x", Do: "y"}
	if g := fleet.StatusSentenceWith(servers.Server{LastSeenAt: &seen}, now, old); g != got {
		t.Errorf("with an old refusal during a blip: %q", g)
	}
	// One after it is not a blip (#1953): the helper was turned away, and the sentence says why.
	ref := &fleet.Refusal{At: seen.Add(10 * time.Second), Why: "its code is used up", Do: "Make a new one."}
	if g := fleet.StatusSentenceWith(servers.Server{LastSeenAt: &seen}, now, ref); !strings.Contains(g, "turned its helper's connection away") || !strings.Contains(g, ref.Why) {
		t.Errorf("with a refusal after the last report: %q", g)
	}
}

// #1953: "since" and "last reported" round the same way: 70 s is 1 minute, 50 s is 1 minute, and
// under 45 s is "less than a minute", as the dashboard's own "just now".
func TestStatusSentence_RoundsLikeTheDashboard(t *testing.T) {
	now := time.Date(2026, 12, 16, 16, 30, 0, 0, time.UTC)
	for since, want := range map[time.Duration]string{
		50 * time.Second:  "(1 minute ago)",
		70 * time.Second:  "(1 minute ago)",
		100 * time.Second: "(2 minutes ago)",
	} {
		seen := now.Add(-since)
		if got := fleet.StatusSentence(servers.Server{LastSeenAt: &seen}, now); !strings.Contains(got, want) {
			t.Errorf("%v: %q, want %s", since, got, want)
		}
	}
	seen := now.Add(-46 * time.Second)
	if got := fleet.StatusSentence(servers.Server{LastSeenAt: &seen}, now); strings.Contains(got, "less than") {
		t.Errorf("46 s said as %q", got)
	}
}
