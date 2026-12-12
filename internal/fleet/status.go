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
			utcClock(*s.LastSeenAt), ago(now.Sub(*s.LastSeenAt)))
	}
}

// StatusSentenceWith is StatusSentence for a server whose helper's last
// connection was turned away by the helper port (#1138): while it is not
// reporting, the sentence says when, why, and what to do, in place of the
// usual advice to check the server. ref nil is StatusSentence.
func StatusSentenceWith(s servers.Server, now time.Time, ref *Refusal) string {
	if ref == nil || StatusOf(s, now) == StatusOnline {
		return StatusSentence(s, now)
	}
	first := "Waiting for this server to call in."
	if s.LastSeenAt != nil {
		first = fmt.Sprintf("Not reporting since %s (%s).", utcClock(*s.LastSeenAt), ago(now.Sub(*s.LastSeenAt)))
	}
	return fmt.Sprintf("%s The control server turned its helper's connection away at %s: %s. Apps on it may still be running. %s",
		first, utcClock(ref.At), ref.Why, ref.Do)
}

// utcClock is a time of day in UTC, said as UTC. The sentences are read far from the control
// server, and a database hands times back in the server's own zone, so a bare clock would be
// in a zone nobody is told (#1806). The dashboard shows it in the viewer's own time.
func utcClock(t time.Time) string { return t.UTC().Format("15:04") + " UTC" }

// ago says a time since in words: never "0 min" (#26).
func ago(d time.Duration) string {
	plural := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	switch {
	case d < time.Minute:
		return "less than a minute"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute", "minutes")
	case d < 48*time.Hour:
		return plural(int(d/time.Hour), "hour", "hours")
	default:
		return plural(int(d/(24*time.Hour)), "day", "days")
	}
}
