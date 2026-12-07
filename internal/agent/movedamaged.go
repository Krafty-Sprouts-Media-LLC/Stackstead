package agent

// A damaged move lease (#1397 item 2, #1408 item 5). The lease file is
// written whole and flushed (saveJSON), but a disk fault can still leave
// it unreadable. The helper used to refuse to start then, so no app on the
// server healed. Now it starts, and, because the lease held what keeps the
// move safe, it stays on the safe side:
//
//   - the file is moved aside (move-lease.json.bad) for whoever looks;
//   - every app part not running at the first heal stays stopped, as the
//     move may have stopped it;
//   - no move arms or commits here, and every question about a move is
//     answered with why;
//   - the control server's undo starts the held parts again, but is still
//     refused: the database changes the move made (users' rights, the
//     read-only default) were only in the damaged file, so they cannot be
//     given back by the helper, and saying "given back" would be untrue;
//   - "stackstead-agent move end", typed by a person on the server, clears
//     the damaged record once they have checked the databases.

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// damagedLeaseFile is where a lease file that cannot be read is moved.
const damagedLeaseFile = leaseFile + ".bad"

// damagedEndWords is said when the control server ends a move held by a
// damaged lease: the held parts run again, the rest needs a person.
const damagedEndWords = "The app's stopped parts run again on this server. The move's other changes here " +
	"(database users' rights, the read-only default) were in the damaged record, so they could not be given back: " +
	"check that the app can write to its databases, then run 'stackstead-agent move end' on this server."

// damageLease records that the lease on disk could not be read, as the
// helper starts.
func (r *Reconciler) damageLease(err error) {
	path := filepath.Join(r.StateDir, leaseFile)
	if rerr := os.Rename(path, filepath.Join(r.StateDir, damagedLeaseFile)); rerr != nil {
		r.Logf("could not move the damaged move record aside: %v", rerr)
	} else {
		syncDir(r.StateDir)
	}
	why := "The record of a move's quiet time on this server could not be read (" + err.Error() + "). " +
		"To keep the app's data safe, its stopped parts stay stopped and no move starts or commits here. " +
		"When the move is over, run 'stackstead-agent move end' on this server."
	r.mu.Lock()
	r.leaseDamaged = why
	r.damagedHeld = nil
	r.mu.Unlock()
	r.Logf("%s", why) // the login message waits for the first heal, once MotdPath is set
}

// damagedWhy is why the lease is damaged, or "".
func (r *Reconciler) damagedWhy() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.leaseDamaged
}

// holdDamaged, at the first heal after a damaged lease, holds every app
// part that is not running, before anything is started. Scheduled jobs
// and parts with no copies are left out: they never run between runs. A
// Docker that cannot list leaves nothing decided: the heal fails and the
// next one looks again. Under the heal lock.
func (r *Reconciler) holdDamaged(ctx context.Context) error {
	r.mu.Lock()
	need := r.leaseDamaged != "" && r.damagedHeld == nil
	d := r.desired
	r.mu.Unlock()
	if !need {
		return nil
	}
	held := map[string]bool{}
	for _, s := range d.Services {
		if s.Schedule != "" || s.Replicas <= 0 {
			continue
		}
		cs, err := r.Driver.List(ctx, s.ID)
		if err != nil {
			return errors.New("could not list the containers to keep a damaged move's parts stopped: " + err.Error())
		}
		running := false
		for _, c := range cs {
			running = running || c.State == "running"
		}
		if !running {
			held[s.ID] = true
		}
	}
	r.mu.Lock()
	why := r.leaseDamaged
	if why != "" && r.damagedHeld == nil {
		r.damagedHeld = held
	}
	r.mu.Unlock()
	r.noteLease()
	if why != "" {
		r.writeMotd(why)
	}
	if len(held) > 0 {
		r.Logf("kept %d stopped part(s) stopped for the damaged move record", len(held))
	}
	return nil
}

// damagedAnswer answers a move question while the lease is damaged and
// none is held; done is false when the normal answer stands (no damage,
// or the move's end is known here). Under leaseMu.
func (r *Reconciler) damagedAnswer(q *proto.MoveQuietJob, res proto.JobResult, fail func(string) proto.JobResult) (bool, proto.JobResult) {
	w := r.damagedWhy()
	if w == "" {
		return false, res
	}
	if _, ok := r.endedFor(q.MoveID); ok {
		return false, res
	}
	if q.Op == proto.MoveQuietUndo {
		// The control server ended the move: what was held runs again,
		// but the answer stays a refusal (see the top of this file).
		r.mu.Lock()
		r.damagedHeld = map[string]bool{}
		r.mu.Unlock()
		r.noteLease()
		w = damagedEndWords
	}
	res.MoveQuiet.NotQuiet = w // the same answer fail sends
	return true, fail(w)
}

// endDamaged is "move end" for a damaged record: the person typing it has
// been told to check the databases. Under leaseMu.
func (r *Reconciler) endDamaged() endAnswer {
	r.mu.Lock()
	r.leaseDamaged, r.damagedHeld = "", nil
	r.mu.Unlock()
	r.noteLease()
	r.clearMotd()
	bad := filepath.Join(r.StateDir, damagedLeaseFile)
	if err := os.Rename(bad, bad+"-ended-"+r.Now().UTC().Format("20060102T150405")); err != nil && !errors.Is(err, os.ErrNotExist) {
		r.Logf("could not set the damaged move record aside: %v", err)
	}
	return endAnswer{OK: true, Message: "The damaged move record is cleared: this server's parts run again, and moves can start here again."}
}
