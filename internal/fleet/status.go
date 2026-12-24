// Server status from the last time its helper was heard from, with a
// plain-words sentence for the dashboard.
package fleet

import (
	"fmt"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
)

// OfflineAfter is how long without a message before a server stops counting as
// online: from then it shows "reconnecting", not yet offline (#1953).
const OfflineAfter = 45 * time.Second

// OutageAfter is how long without a message before a server shows as offline. A
// shorter silence is a network blip or a busy helper, and says "reconnecting";
// the red Offline is for a real outage (#1953). It stays under the 5 minutes the
// Not reporting alert waits, so the page never says Offline later than the alert.
const OutageAfter = 3 * time.Minute

// Status is a server's connection state.
type Status string

// Server statuses.
const (
	StatusWaiting Status = "waiting" // joined but never connected
	StatusOnline  Status = "online"
	// StatusReconnecting is a silence too long for online and too short for an
	// outage: the helper's reports paused for a moment (#1953).
	StatusReconnecting Status = "reconnecting"
	StatusOffline      Status = "offline"
)

// StatusOf works out the status at time now.
func StatusOf(s servers.Server, now time.Time) Status {
	switch {
	case s.LastSeenAt == nil:
		return StatusWaiting
	case now.Sub(*s.LastSeenAt) <= OfflineAfter:
		return StatusOnline
	case now.Sub(*s.LastSeenAt) <= OutageAfter:
		return StatusReconnecting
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
	case StatusReconnecting:
		return fmt.Sprintf("Not reporting for a moment: last heard from at %s (%s ago). This is usually a short pause on the network. Apps on it keep running, and the helper is trying to reconnect.",
			utcClock(*s.LastSeenAt), ago(now.Sub(*s.LastSeenAt)))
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
	// A refusal after the last report is not a blip: the helper was turned away, and the
	// sentence says why even before the Offline threshold.
	st := StatusOf(s, now)
	if ref == nil || st == StatusOnline || st == StatusReconnecting && (s.LastSeenAt == nil || !ref.At.After(*s.LastSeenAt)) {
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

// ago says a time since in words: never "0 min" (#26). Rounded to the nearest unit and "less than
// a minute" under 45 s, as the dashboard says it, so a sentence and a "Last reported" beside it
// never differ by one (#1953).
func ago(d time.Duration) string {
	plural := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	round := func(unit time.Duration) int { return max(1, int((d+unit/2)/unit)) }
	// The unit is chosen on the rounded figure, so 59m40s is "1 hour" and
	// never "60 minutes" (#2002).
	switch {
	case d < 45*time.Second:
		return "less than a minute"
	case round(time.Minute) < 60:
		return plural(round(time.Minute), "minute", "minutes")
	case round(time.Hour) < 48:
		return plural(round(time.Hour), "hour", "hours")
	default:
		return plural(round(24*time.Hour), "day", "days")
	}
}
