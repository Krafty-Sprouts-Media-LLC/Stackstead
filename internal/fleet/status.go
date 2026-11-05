// Server status from the last time its helper was heard from, with a
// plain-words sentence for the dashboard.
package fleet

import (
	"fmt"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
)

// OfflineAfter is how long without a message before a server shows as offline.
const OfflineAfter = 45 * time.Second

// Status is a server's connection state.
type Status string

// Server statuses.
const (
	StatusWaiting Status = "waiting" // joined but never connected
	StatusOnline  Status = "online"
	StatusOffline Status = "offline"
)

// StatusOf works out the status at time now.
func StatusOf(s servers.Server, now time.Time) Status {
	switch {
	case s.LastSeenAt == nil:
		return StatusWaiting
	case now.Sub(*s.LastSeenAt) <= OfflineAfter:
		return StatusOnline
	default:
		return StatusOffline
	}
}

// StatusSentence explains the status in plain words.
func StatusSentence(s servers.Server, now time.Time) string {
	switch StatusOf(s, now) {
	case StatusWaiting:
		return "Waiting for this server to call in. Run the join command on it."
	case StatusOnline:
		secs := int(now.Sub(*s.LastSeenAt).Round(time.Second) / time.Second)
		return fmt.Sprintf("Online. The helper checked in %d s ago.", secs)
	default:
		return fmt.Sprintf("Not reporting since %s (%s). Apps on it may still be running. Check that the server is on and can reach the control server.",
			s.LastSeenAt.Format("15:04"), ago(now.Sub(*s.LastSeenAt)))
	}
}

func ago(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d/time.Hour))
	default:
		return fmt.Sprintf("%d days", int(d/(24*time.Hour)))
	}
}
