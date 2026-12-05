package docker

// How a copy ended, from Docker's own events (design 2026-11-20, the cause
// on every alert, 7.7): a "die" event carries the exit code as Docker saw
// it, and an "oom" event just before it marks the out-of-memory kill. Read
// after Docker has started a copy again, both may already be reset.

import (
	"context"
	"strconv"
	"time"

	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"
)

// Exit is one copy that stopped, as Docker reported it.
type Exit struct {
	Container string // the container's name
	ID        string // the container's id
	ServiceID string
	// Job is which of Stackstead's own jobs it was (LabelJob), "" for none.
	Job       string
	OneOff    bool
	At        time.Time
	ExitCode  int
	OOMKilled bool
}

// OOM is Docker saying a process in a Stackstead container was killed for
// memory (its "oom" event). The container may carry on.
type OOM struct {
	ID        string
	Container string
	ServiceID string
	Job       string
	At        time.Time
}

// ExitTracker turns Docker's events into exits. Its zero value is ready.
type ExitTracker struct{ oom map[string]time.Time }

// oomPairs is how close an oom event must come before a die to mark it.
const oomPairs = 10 * time.Second

// Event reads one event; it returns an exit for a die event.
func (t *ExitTracker) Event(m events.Message) (Exit, bool) {
	if m.Type != events.ContainerEventType {
		return Exit{}, false
	}
	switch m.Action {
	case events.ActionOOM:
		if t.oom == nil {
			t.oom = map[string]time.Time{}
		}
		t.oom[m.Actor.ID] = eventTime(m)
		return Exit{}, false
	case events.ActionDie:
		code, _ := strconv.Atoi(m.Actor.Attributes["exitCode"])
		e := Exit{Container: m.Actor.Attributes["name"], ID: m.Actor.ID, ServiceID: m.Actor.Attributes[LabelService],
			Job: m.Actor.Attributes[LabelJob], OneOff: m.Actor.Attributes[LabelOneOff] == "true",
			At: eventTime(m), ExitCode: code}
		// The kernel kills one process for memory; only an oom just before
		// this die explains it (a child killed days ago does not).
		if at, ok := t.oom[m.Actor.ID]; ok && e.At.Sub(at) <= oomPairs && e.At.Sub(at) >= -oomPairs {
			e.OOMKilled = true
		}
		delete(t.oom, m.Actor.ID)
		return e, true
	}
	return Exit{}, false
}

// FollowExits calls onExit for every Stackstead container that stops, and
// onOOM (when set) for every out-of-memory kill in one, before the exit it
// may cause, until ctx ends; after an error it waits 5 seconds and follows
// again.
func (d *Driver) FollowExits(ctx context.Context, onExit func(Exit), onOOM func(OOM), logf func(string, ...any)) {
	for ctx.Err() == nil {
		var t ExitTracker
		res := d.c.Events(ctx, client.EventsListOptions{Filters: make(client.Filters).
			Add("type", string(events.ContainerEventType)).
			Add("event", string(events.ActionDie), string(events.ActionOOM)).
			Add("label", LabelManaged+"=true")})
	read:
		for {
			select {
			case <-ctx.Done():
				return
			case m := <-res.Messages:
				if m.Type == events.ContainerEventType && m.Action == events.ActionOOM {
					d.noteOOM(m.Actor.ID, eventTime(m))
					if onOOM != nil {
						onOOM(OOM{ID: m.Actor.ID, Container: m.Actor.Attributes["name"], ServiceID: m.Actor.Attributes[LabelService],
							Job: m.Actor.Attributes[LabelJob], At: eventTime(m)})
					}
				}
				if e, ok := t.Event(m); ok {
					onExit(e)
				}
			case err := <-res.Err:
				if err != nil && ctx.Err() == nil && logf != nil {
					logf("helper: following Docker's events: %v", err)
				}
				break read
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
}

// eventTime is when Docker says an event happened.
func eventTime(m events.Message) time.Time {
	if m.TimeNano != 0 {
		return time.Unix(0, m.TimeNano)
	}
	return time.Unix(m.Time, 0)
}
