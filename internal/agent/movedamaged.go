package agent

// A damaged move record (#1397 item 2, #1408 item 5). The lease file and
// the file of how the last move ended are written whole and flushed
// (saveJSON), but a disk fault can still leave one unreadable. The helper
// used to refuse to start then, so no app on the server healed. Now it
// starts, and, because those files held what keeps a move safe, it stays
// on the safe side until a person clears it:
//
//   - the file is moved aside (name.bad), and that file is the mark: every
//     start finds it again, so a restart never drops the safe side;
//   - every app part not running at the first heal stays stopped, as the
//     move may have stopped it;
//   - no move arms or commits here, and every question about a move whose
//     end is not known here, undo included, is refused with why. The helper
//     cannot tell whether the move committed, so an undo gives nothing
//     back: the control server can ask for an undo of a move the helper
//     committed (a lost commit answer), and starting the parts then would
//     let the app take writes on both servers (security review of #1526);
//   - "stackstead-agent move end", typed by a person on the server, clears
//     it once they have checked the app on both servers.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// damagedLeaseFile is where a lease file that cannot be read is moved.
const damagedLeaseFile = leaseFile + ".bad"

// damagedEndedFile is where an ended file that cannot be read is moved.
const damagedEndedFile = endedFile + ".bad"

// damagedWords is why moves wait here, for every answer and the login
// message.
func damagedWords(detail string) string {
	return "The record of a move on this server could not be read (" + detail + "), so the helper cannot tell " +
		"whether that move committed. To keep the app's data safe, its stopped parts stay stopped, nothing is given back, " +
		"and no move starts or commits here. Database users and changes wait too, for every app on this server. Check the app on both servers; when the move is over, run " +
		"'stackstead-agent move end' on this server."
}

// damageLease records that file (leaseFile or endedFile) could not be
// read, as the helper starts, and moves it aside as the mark.
func (r *Reconciler) damageLease(file string, err error) {
	path := filepath.Join(r.StateDir, file)
	if rerr := os.Rename(path, path+".bad"); rerr != nil {
		// Left where it is, it is found damaged again at the next start.
		r.Logf("could not move the damaged move record aside: %v", rerr)
	} else {
		syncDir(r.StateDir)
	}
	r.setDamaged(damagedWords(err.Error()))
}

// damagedStill finds a mark left by an earlier start that no person has
// cleared yet.
func (r *Reconciler) damagedStill() {
	var e leaseEnded
	if err := loadJSON(filepath.Join(r.StateDir, damagedEndedMark), &e); err == nil {
		r.damagedEnded = e.ByHand
	} else {
		// Unreadable: still said, from the time the file was written.
		if fi, serr := os.Stat(filepath.Join(r.StateDir, damagedEndedMark)); serr == nil {
			r.damagedEnded = fi.ModTime()
		}
	}
	if r.damagedWhy() != "" {
		return
	}
	for _, f := range []string{damagedLeaseFile, damagedEndedFile} {
		if _, err := os.Stat(filepath.Join(r.StateDir, f)); err == nil {
			r.setDamaged(damagedWords(f + " was found earlier and is not cleared yet"))
			return
		}
	}
}

func (r *Reconciler) setDamaged(why string) {
	r.mu.Lock()
	r.leaseDamaged = why
	r.damagedHeld = nil
	r.mu.Unlock()
	// Logged and put in the login message at the first heal (holdDamaged),
	// once the log and MotdPath are set.
}

// damagedWhy is why the record is damaged, or "".
func (r *Reconciler) damagedWhy() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.leaseDamaged
}

// holdDamaged, at the first heal after a damaged record, holds every part
// a move can have stopped (one with volumes that is not a managed
// database: quietArm's rule) that is not running, before anything is
// started. Previews, databases and parts mid-deploy are left to heal: a
// move never stops them. A Docker that cannot list leaves nothing decided:
// the heal fails and the next one looks again. Under the heal lock.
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
		if s.Schedule != "" || s.Replicas <= 0 || len(s.Volumes) == 0 || s.ManagedDatabase {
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
	// r.quiet directly, not noteLease: that wants leaseMu, which is taken
	// before the heal lock, never after.
	r.mu.Lock()
	why := r.leaseDamaged
	if why != "" && r.damagedHeld == nil {
		r.damagedHeld = held
		if r.quiet == nil {
			r.quiet = map[string]bool{}
		}
		for id := range held {
			r.quiet[id] = true
		}
	}
	r.mu.Unlock()
	if why != "" {
		// Logged here: as the helper starts, its log is not set up yet.
		r.Logf("%s", why)
		r.Logf("kept %d stopped part(s) stopped for the damaged move record", len(held))
		r.writeMotd(why)
	}
	return nil
}

// damagedAnswer refuses a move question while the record is damaged and
// no lease is held; done is false when the normal answer stands (no
// damage, or the move's end is known here). Under leaseMu.
func (r *Reconciler) damagedAnswer(q *proto.MoveQuietJob, res proto.JobResult, fail func(string) proto.JobResult) (bool, proto.JobResult) {
	if e, ok := r.endedFor(q.MoveID); ok {
		if q.Op == proto.MoveQuietUndo && strings.HasPrefix(e.Why, damagedEndedPrefix) {
			// Asked again: the same answer, never "given back".
			res.MoveQuiet.EndedByHand = timePtr(e.ByHand)
			return true, fail(e.Why)
		}
		return false, res
	}
	w := r.damagedWhy()
	if w == "" {
		if q.Op != proto.MoveQuietUndo || r.damagedEnded.IsZero() {
			return false, res
		}
		// After "move end" on a damaged record, an undo of a move not
		// known here is never "given back": the database rights the move
		// took were not (review of #1526). The control server records it
		// as ended by hand, with that said.
		// Kept as this move's end, so an arm sent before this undo and
		// answered after it is refused (the #1429 guard).
		words := damagedEndedWords(r.damagedEnded)
		if err := r.setEnded(leaseEnded{MoveID: q.MoveID, Why: words, ByHand: r.damagedEnded}); err != nil {
			r.Logf("could not keep that the move ended: %v", err)
		}
		res.MoveQuiet.EndedByHand = timePtr(r.damagedEnded)
		return true, fail(words)
	}
	res.MoveQuiet.NotQuiet = w // the same answer fail sends
	return true, fail(w)
}

// damagedEndedMark keeps when "move end" cleared a damaged record.
const damagedEndedMark = "move-damaged-ended.json"

// damagedEndedPrefix starts damagedEndedWords, so a kept end says which
// kind it was.
const damagedEndedPrefix = "The quiet time here was ended by hand at "

func damagedEndedWords(at time.Time) string {
	return damagedEndedPrefix + at.UTC().Format("2006-01-02 15:04 UTC") +
		", after the move's record on this server was damaged. Stackstead could not give back the database rights the move took."
}

// endDamaged is "move end" for a damaged record: the person typing it has
// been told to check the app on both servers. Under leaseMu.
func (r *Reconciler) endDamaged() endAnswer {
	// The mark first: if it cannot be kept (a full disk), the damaged
	// files stay where every start finds them (review of #1526).
	at := r.Now()
	if err := saveJSON(r.StateDir, damagedEndedMark, leaseEnded{Why: "ended by hand after a damaged record", ByHand: at}); err != nil {
		return endAnswer{Message: "Could not keep that the damaged record was ended, so it stays: " + err.Error()}
	}
	stamp := "-ended-" + at.UTC().Format("20060102T150405")
	for _, f := range []string{damagedLeaseFile, damagedEndedFile, leaseFile, endedFile} {
		path := filepath.Join(r.StateDir, f)
		if f == leaseFile || f == endedFile {
			// Still in place only when it could not be moved aside: set
			// aside now only if it is still unreadable.
			var v any
			if err := loadJSON(path, &v); !errors.Is(err, errDamaged) {
				continue
			}
		}
		if err := os.Rename(path, path+stamp); err != nil && !errors.Is(err, os.ErrNotExist) {
			return endAnswer{Message: "Could not set the damaged move record aside, so it stays: " + err.Error()}
		}
	}
	syncDir(r.StateDir)
	r.damagedEnded = at
	r.mu.Lock()
	r.leaseDamaged, r.damagedHeld = "", nil
	r.mu.Unlock()
	r.noteLease()
	r.clearMotd()
	return endAnswer{OK: true, Message: "The damaged move record is cleared: this server's parts run again, and moves can start here again."}
}
