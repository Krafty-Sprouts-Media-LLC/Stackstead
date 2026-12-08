package backups_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1527 item 1: when A answers an undo and refuses it, its reason is said,
// never "did not answer"; a committed move says so.
func TestMoveUndoRefusedSaysAsReason(t *testing.T) {
	for _, c := range []struct {
		name      string
		committed bool
		words     string
	}{
		{"damaged record", false, "refused to end the quiet time: This server's move record is damaged"},
		{"committed", true, "says the move was committed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := newMoveWorld(t)
			m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
				if j.MoveQuiet == nil {
					return proto.JobResult{}, false
				}
				switch j.MoveQuiet.Op {
				case proto.MoveQuietDisarm:
					return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: &proto.MoveQuietResult{NotQuiet: "the lease ran out at 03:20"}}, true
				case proto.MoveQuietUndo:
					return proto.JobResult{ID: j.ID, OK: false, Message: "This server's move record is damaged.",
						MoveQuiet: &proto.MoveQuietResult{Committed: c.committed, NotQuiet: "This server's move record is damaged."}}, true
				}
				return proto.JobResult{}, false
			})
			id := m.start(t)
			m.letSwitch()
			got := m.waitEnd(t, id, false)
			if got.state != "failed" || !strings.Contains(got.err, c.words) || strings.Contains(got.err, "did not answer") {
				t.Fatalf("move = %+v", got)
			}
		})
	}
}

// #1527 item 2: a renewal A refuses because it is not quiet for this move
// puts the move back at once, with A's reason, instead of copying on.
func TestMoveRenewRefusedNotQuietPutsBack(t *testing.T) {
	m := newMoveWorld(t)
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet == nil || j.MoveQuiet.Op != proto.MoveQuietRenew {
			return proto.JobResult{}, false
		}
		why := "This server's move record is damaged, so it can't say it was quiet."
		return proto.JobResult{ID: j.ID, OK: false, Message: why, MoveQuiet: &proto.MoveQuietResult{NotQuiet: why}}, true
	})
	id := m.start(t)
	got := m.waitEnd(t, id, false)
	if got.state != "failed" || !strings.Contains(got.err, "move record is damaged") {
		t.Fatalf("move = %+v", got)
	}
	if s := m.serverOf(t); s != m.server {
		t.Fatal("the environment left A")
	}
}
