// Tests for reading how a copy ended from Docker's events: an oom event
// marks the die that follows it, and the exit code comes from the die.
package docker_test

import (
	"testing"
	"time"

	"github.com/moby/moby/api/types/events"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
)

func ev(action events.Action, id string, attrs map[string]string) events.Message {
	attrs["stackstead.service"] = "svc-1"
	attrs["name"] = "ss-web-1"
	return events.Message{Type: events.ContainerEventType, Action: action, Actor: events.Actor{ID: id, Attributes: attrs},
		TimeNano: time.Date(2026, 11, 20, 17, 52, 0, 0, time.UTC).UnixNano()}
}

func TestExitTrackerPairsOOMWithDie(t *testing.T) {
	var tr docker.ExitTracker
	if _, ok := tr.Event(ev(events.ActionOOM, "c1", map[string]string{})); ok {
		t.Fatal("an oom event alone is not an exit")
	}
	e, ok := tr.Event(ev(events.ActionDie, "c1", map[string]string{"exitCode": "137"}))
	if !ok || e.ExitCode != 137 || !e.OOMKilled || e.Container != "ss-web-1" || e.ServiceID != "svc-1" || e.At.IsZero() {
		t.Fatalf("exit = %+v %v", e, ok)
	}
	// The flag is used once: the next die of the same container is plain.
	e, _ = tr.Event(ev(events.ActionDie, "c1", map[string]string{"exitCode": "1"}))
	if e.OOMKilled || e.ExitCode != 1 {
		t.Fatalf("second exit = %+v", e)
	}
}

// An oom event long before a die is not that die's cause (final review I5):
// a child killed on Monday does not explain an exit on Thursday.
func TestExitTrackerOOMOnlyJustBefore(t *testing.T) {
	var tr docker.ExitTracker
	oom := ev(events.ActionOOM, "c1", map[string]string{})
	die := ev(events.ActionDie, "c1", map[string]string{"exitCode": "1"})
	die.TimeNano = oom.TimeNano + int64(time.Hour)
	tr.Event(oom)
	if e, _ := tr.Event(die); e.OOMKilled {
		t.Fatalf("exit = %+v, flagged by an oom an hour before", e)
	}
}

// A job's exit says which job and its id, for the out-of-memory watch (#306).
func TestExitTrackerNamesTheJob(t *testing.T) {
	var tr docker.ExitTracker
	tr.Event(ev(events.ActionOOM, "j1", map[string]string{}))
	e, ok := tr.Event(ev(events.ActionDie, "j1", map[string]string{"exitCode": "137", "stackstead.job": "backup", "stackstead.oneoff": "true"}))
	if !ok || e.ID != "j1" || e.Job != "backup" || !e.OneOff || !e.OOMKilled {
		t.Fatalf("exit = %+v", e)
	}
}
