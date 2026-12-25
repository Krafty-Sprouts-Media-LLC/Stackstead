// A move's quiet time on the server the app leaves (#546, the design's
// "Quiet time"), held by this helper as a lease. Before it makes anything
// quiet the helper writes the lease to its state folder with the steps
// that undo it; each step is struck off as it is done. The control server
// renews the lease every 30 seconds; until it is disarmed, a lease not
// renewed for two minutes, or past its hard limit, ends by itself and the
// helper gives the writes back. Once disarmed it ends only on the control
// server's word, and once a commit is acknowledged it never undoes: it
// keeps the environment quiet until its parts are removed.
package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const (
	leaseFile = "move-lease.json"
	// endedFile keeps how the last lease ended, across restarts, for the
	// control server's next question.
	endedFile = "move-ended.json"
	// endedPastFile keeps the earlier ended moves, newest first (#1467).
	endedPastFile = "move-ended-past.json"
)

// LeaseTick is how often the helper renews the Redis pauses and looks at
// the lease (the design's 10 seconds).
var LeaseTick = 10 * time.Second

// The Redis pause, before and after the disarm.
const (
	pauseShort = 30 * time.Second
	pauseLong  = 10 * time.Minute
)

// The kinds of undo step.
const (
	undoSQL     = "sql"     // statements in one database, in a transaction
	undoSystem  = "system"  // ALTER SYSTEM and a reload, outside a transaction
	undoUnpause = "unpause" // CLIENT UNPAUSE
	undoStart   = "start"   // a stopped part may run again
)

// moveLease is what the helper keeps on disk for a move's quiet time.
type moveLease struct {
	MoveID string    `json:"moveId"`
	App    string    `json:"app,omitempty"`
	To     string    `json:"to,omitempty"`
	From   string    `json:"from,omitempty"`
	Armed  time.Time `json:"armed"`
	// Until is the hard limit; Renewed the control server's last renewal.
	Until   time.Time `json:"until"`
	Renewed time.Time `json:"renewed"`
	// Disarmed and Committed are when the control server said so; zero
	// until then. Committed is written before the commit is answered.
	Disarmed  time.Time `json:"disarmed,omitempty"`
	Committed time.Time `json:"committed,omitempty"`
	// Ending is why the undo started; the undo goes on until every step is
	// done.
	Ending string `json:"ending,omitempty"`
	// ByHand is when someone ran "move end" on this server.
	ByHand time.Time `json:"byHand,omitempty"`
	// Telegram are the owners' channels for the helper's own alert, and
	// Alone when it last sent it (movealone.go).
	Telegram []proto.MoveTelegram `json:"telegram,omitempty"`
	Alone    time.Time            `json:"alone,omitempty"`
	// Choosing is when the control server said the move waits for an
	// owner's choice in the dashboard (MoveQuietChoose).
	Choosing time.Time `json:"choosing,omitempty"`
	// Lapse is the first reason A stopped being quiet (a pause that ran
	// out, Redis restarted, a renewal that failed).
	Lapse string `json:"lapse,omitempty"`
	// LapseSaid is when a lapse after the commit was told (#1467 item 12).
	LapseSaid time.Time    `json:"lapseSaid,omitempty"`
	Services  []string     `json:"services,omitempty"`
	Stopped   []string     `json:"stopped,omitempty"`
	Redis     []leaseRedis `json:"redis,omitempty"`
	Undo      []undoStep   `json:"undo,omitempty"`
}

// leaseRedis is one paused Redis-like part.
type leaseRedis struct {
	ServiceID string `json:"serviceId"`
	RunID     string `json:"runId,omitempty"`
	// Sent is when the last pause was sent, Acked when Redis acknowledged
	// it, by the wall clock: the only clock that survives a restart.
	Sent  time.Time `json:"sent,omitempty"`
	Acked time.Time `json:"acked,omitempty"`
	// sent and acked are the same times with this run's monotonic clock.
	sent, acked time.Time
}

// undoStep is one way back, written before what it undoes is done.
type undoStep struct {
	Kind      string `json:"kind"`
	ServiceID string `json:"serviceId"`
	Owner     string `json:"owner,omitempty"`
	DB        string `json:"db,omitempty"`
	SQL       string `json:"sql,omitempty"`
	Done      bool   `json:"done,omitempty"`
}

// leaseEnded is how the last lease ended.
type leaseEnded struct {
	MoveID string    `json:"moveId"`
	Why    string    `json:"why"`
	ByHand time.Time `json:"byHand,omitempty"`
	// Armed is when the quiet time that ended was started: which one it was.
	Armed time.Time `json:"armed,omitzero"`
}

// leaseView is what others read of the lease without waiting for it.
type leaseView struct {
	state    proto.MoveLeaseState
	app, to  string
	services map[string]bool
}

func (l *moveLease) disarmed() bool  { return !l.Disarmed.IsZero() }
func (l *moveLease) committed() bool { return !l.Committed.IsZero() }

// loadLease reads the lease kept on disk, as the helper starts. Its
// stopped parts stay stopped from the first heal on.
func (r *Reconciler) loadLease() error {
	var l moveLease
	if err := loadJSON(filepath.Join(r.StateDir, leaseFile), &l); err != nil {
		if !errors.Is(err, errDamaged) {
			return err
		}
		// Never a reason the helper cannot start: what is stopped stays
		// stopped until the move is over (movedamaged.go, #1397 item 2).
		r.damageLease(leaseFile, err)
		l = moveLease{}
	}
	if err := loadJSON(filepath.Join(r.StateDir, endedFile), &r.ended); err != nil {
		if !errors.Is(err, errDamaged) {
			return err
		}
		// Forgetting it could answer a late undo of a committed move as
		// given back: the same safe side as a damaged lease.
		r.damageLease(endedFile, err)
		r.ended = leaseEnded{}
	}
	r.damagedStill()
	// The older ones only answer late questions: a damaged file is
	// logged and started again, never a reason the helper cannot start.
	if err := loadJSON(filepath.Join(r.StateDir, endedPastFile), &r.endedPast); err != nil {
		r.Logf("could not read the earlier ended moves, so they are forgotten: %v", err)
		r.endedPast = nil
	}
	if l.MoveID != "" && l.MoveID == r.ended.MoveID && !r.ended.Armed.IsZero() && l.Armed.Equal(r.ended.Armed) {
		// It ended, and the helper stopped before its file went (#1525). The
		// same move's quiet time, started again since, has its own Armed.
		if err := os.Remove(filepath.Join(r.StateDir, leaseFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
			r.Logf("could not remove the ended quiet time from disk: %v", err)
		}
		l = moveLease{}
	}
	if l.MoveID == "" {
		r.noteLease()
		return nil
	}
	r.lease = &l
	r.noteLease()
	return nil
}

// saveLease writes the lease to disk.
func (r *Reconciler) saveLease() error {
	if err := saveJSON(r.StateDir, leaseFile, r.lease); err != nil {
		return fmt.Errorf("could not keep the quiet time on disk: %w", err)
	}
	r.noteLease()
	return nil
}

// dropLease ends the lease: its file goes, and why it ended is kept for
// the control server's next question.
func (r *Reconciler) dropLease(why string) {
	// Kept first: a crash between the two leaves a lease whose end is known,
	// which loadLease drops, never an end nobody knows (#1525).
	if err := r.setEnded(leaseEnded{MoveID: r.lease.MoveID, Why: why, ByHand: r.lease.ByHand, Armed: r.lease.Armed}); err != nil {
		r.Logf("could not keep how the quiet time ended: %v", err)
	}
	if err := os.Remove(filepath.Join(r.StateDir, leaseFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		r.Logf("could not remove the ended quiet time from disk: %v", err)
	}
	r.lease = nil
	r.noteLease()
	r.clearMotd()
}

// endedPastKeep is how many earlier ended moves the helper remembers.
const endedPastKeep = 20

// setEnded keeps e as how the last lease ended. The one it replaces, of
// another move, goes to the earlier ones, so a late question about it
// (an undo or commit retried after a second move ended here) still gets
// the true answer (#1467 item 6). Under leaseMu.
func (r *Reconciler) setEnded(e leaseEnded) error {
	// Memory first, whatever the disk says: a save that fails (a full
	// disk) must not also make this run forget a commit (review of #1524).
	var pastErr error
	if prev := r.ended; prev.MoveID != "" && prev.MoveID != e.MoveID {
		past := []leaseEnded{prev}
		for _, p := range r.endedPast {
			if p.MoveID != prev.MoveID && p.MoveID != e.MoveID && len(past) < endedPastKeep {
				past = append(past, p)
			}
		}
		r.endedPast = past
		pastErr = saveJSON(r.StateDir, endedPastFile, past)
	}
	r.ended = e
	return errors.Join(saveJSON(r.StateDir, endedFile, e), pastErr)
}

// endedFor is how move id's quiet time ended here, if it did.
func (r *Reconciler) endedFor(id string) (leaseEnded, bool) {
	if id == "" {
		return leaseEnded{}, false
	}
	if r.ended.MoveID == id {
		return r.ended, true
	}
	for _, p := range r.endedPast {
		if p.MoveID == id {
			return p, true
		}
	}
	return leaseEnded{}, false
}

// noteLease refreshes what others read: the state for the hello, the
// parts under the lease, and the parts kept stopped.
func (r *Reconciler) noteLease() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.quiet = map[string]bool{}
	for id := range r.damagedHeld {
		r.quiet[id] = true
	}
	l := r.lease
	if l == nil {
		r.leaseView = nil
		if e := r.ended; e.MoveID != "" {
			r.leaseView = &leaseView{state: proto.MoveLeaseState{MoveID: e.MoveID, Ended: true, Why: e.Why, ByHand: timePtr(e.ByHand)}}
		}
		return
	}
	v := &leaseView{app: l.App, to: l.To, services: map[string]bool{}, state: proto.MoveLeaseState{
		MoveID: l.MoveID, Disarmed: l.disarmed(), Committed: l.committed(), Ending: l.Ending != "", Why: l.Ending, Lapse: l.Lapse,
		ByHand: timePtr(l.ByHand)}}
	for _, id := range l.Services {
		v.services[id] = true
	}
	r.leaseView = v
	started := map[string]bool{}
	for _, st := range l.Undo {
		if st.Kind == undoStart && st.Done {
			started[st.ServiceID] = true
		}
	}
	for _, id := range l.Stopped {
		if !started[id] {
			r.quiet[id] = true
		}
	}
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// LeaseState is the lease the helper holds, or how the last one ended,
// for its hello; nil when it never held one.
func (r *Reconciler) LeaseState() *proto.MoveLeaseState {
	r.mu.Lock()
	defer r.mu.Unlock()
	var s proto.MoveLeaseState
	if r.leaseView != nil {
		s = r.leaseView.state
	} else if r.leaseDamaged == "" {
		return nil
	}
	s.Damaged = r.leaseDamaged // said to the control server too (#1527 item 3)
	return &s
}

// underLease names the app and where it moves when the service is a part
// under a move's quiet time.
func (r *Reconciler) underLease(serviceID string) (app, to string, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.leaseDamaged != "" {
		// Which app moved is not known: every database stays as it is
		// until a person ends it (review of #1526).
		return "An app on this server", "another server", true
	}
	v := r.leaseView
	if v == nil || !v.services[serviceID] {
		return "", "", false
	}
	return cmpOr(v.app, "The app"), cmpOr(v.to, "another server"), true
}

// KeepLease renews the pauses and watches the lease until ctx ends.
func (r *Reconciler) KeepLease(ctx context.Context) {
	for {
		r.leaseTick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(LeaseTick):
		}
	}
}

// leaseTick is one look at the lease.
func (r *Reconciler) leaseTick(ctx context.Context) {
	defer r.healIfUndone(ctx) // after the unlock below: defers run last first
	r.leaseMu.Lock()
	defer r.leaseMu.Unlock()
	l := r.lease
	if l == nil {
		return
	}
	ex, _ := r.Driver.(ContainerExec)
	switch {
	case l.Ending != "":
		_ = r.undoLease(ctx, ex) // it says what is left; the next tick tries again
		return
	case l.committed():
		r.renewPauses(ctx, ex, pauseLong)
		r.lapsedAfterCommit(ctx, l)
		if r.partsGone(ctx, l) {
			r.Logf("The parts that moved to %s are removed; the quiet time on this server ends.", l.To)
			r.dropLease("committed")
			if !l.LapseSaid.IsZero() {
				r.writeMotd(lapseWords(l)) // the note stays for whoever logs in next (#1467 item 12)
			}
			return
		}
	case l.disarmed():
		r.renewPauses(ctx, ex, pauseLong)
		r.alone(ctx, l)
	default:
		if why := r.runOut(l); why != "" {
			l.Ending = why
			r.Logf("%s", why)
			_ = r.saveLease()
			_ = r.undoLease(ctx, ex)
			return
		}
		r.renewPauses(ctx, ex, pauseShort)
	}
	if err := r.saveLease(); err != nil {
		r.Logf("%v", err)
	}
}

// runOut says why an armed lease has ended by itself, or "".
func (r *Reconciler) runOut(l *moveLease) string {
	now := r.Now()
	switch {
	case now.After(l.Until):
		return "The quiet time ran past its limit, so it ended by itself."
	case now.Sub(l.Renewed) > proto.MoveLeaseLate:
		return "Stackstead stopped renewing the quiet time, so it ended by itself."
	}
	return ""
}

// partsGone reports whether every part under the lease has left the
// desired state and the server.
func (r *Reconciler) partsGone(ctx context.Context, l *moveLease) bool {
	r.mu.Lock()
	ids := map[string]bool{}
	for _, s := range r.desired.Services {
		ids[s.ID] = true
	}
	r.mu.Unlock()
	for _, id := range l.Services {
		if ids[id] {
			return false
		}
		if cs, err := r.Driver.List(ctx, id); err != nil || len(cs) > 0 {
			return false
		}
	}
	return true
}

// quietWords is whether A is quiet under l, and why not.
func (r *Reconciler) quietWords(l *moveLease) (bool, string) {
	switch {
	case l.Ending != "":
		return false, l.Ending
	case l.Lapse != "":
		return false, l.Lapse
	case !l.disarmed():
		if why := r.runOut(l); why != "" {
			return false, why
		}
	}
	return true, ""
}

// moveQuiet runs a JobMoveQuiet.
func (r *Reconciler) moveQuiet(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true, MoveQuiet: &proto.MoveQuietResult{}}
	fail := func(msg string) proto.JobResult {
		res.OK, res.Message = false, msg
		return res
	}
	q := j.MoveQuiet
	if q == nil || q.MoveID == "" {
		return fail("The job names no move.")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	defer r.healIfUndone(ctx) // after the unlock below: defers run last first
	r.leaseMu.Lock()
	defer r.leaseMu.Unlock()
	l := r.lease
	if q.Op == proto.MoveQuietArm {
		return r.armLease(ctx, ex, q, res, fail)
	}
	if l == nil || l.MoveID != q.MoveID {
		if l != nil {
			if e, ok := r.endedFor(q.MoveID); ok && e.Why == "committed" && (q.Op == proto.MoveQuietUndo || q.Op == proto.MoveQuietCommit) {
				// This move committed before the other began: an undo is
				// refused and a repeated commit taken, as with no lease
				// (review of #1524).
				res.MoveQuiet.Committed = true
				if q.Op == proto.MoveQuietUndo {
					return fail("This move was committed: the app runs on the other server now, so nothing here is given back.")
				}
				return res
			}
			if q.Op == proto.MoveQuietUndo {
				// One quiet time at a time: this move's ended before the
				// other's began, so nothing of it is left to give back.
				res.MoveQuiet.Undone = true
				return res
			}
			return fail("This server holds the quiet time of another move.")
		}
		if done, out := r.damagedAnswer(q, res, fail); done {
			return out
		}
		why := "This server holds no quiet time for this move, so writes may have reached it."
		ended, wasHere := r.endedFor(q.MoveID)
		if wasHere && ended.Why != "" {
			why = ended.Why
		}
		if wasHere && !ended.ByHand.IsZero() {
			res.MoveQuiet.EndedByHand = timePtr(ended.ByHand)
		}
		switch q.Op {
		case proto.MoveQuietUndo:
			if wasHere && ended.Why == "committed" {
				// The move committed and its parts here are gone: there is
				// nothing to give back, and saying so would be wrong (#1397).
				res.MoveQuiet.Committed = true
				return fail("This move was committed: the app runs on the other server now, so nothing here is given back.")
			}
			// Nothing to undo, but the move is over here: an arm for it
			// that comes after (sent before the undo, answered after) is
			// refused, so A is never left quiet for a move that ended
			// (#1429 review).
			if !wasHere {
				if err := r.setEnded(leaseEnded{MoveID: q.MoveID, Why: cmpOr(q.Why, "Stackstead ended the quiet time.")}); err != nil {
					return fail("Could not keep that the move ended: " + err.Error())
				}
				r.noteLease() // the next hello says it too (#1525)
			}
			res.MoveQuiet.Undone = true
			return res
		case proto.MoveQuietChoose:
			return res // nothing held here, so nothing to tell
		case proto.MoveQuietCommit:
			if wasHere && ended.Why == "committed" {
				res.MoveQuiet.Committed = true
				return res
			}
			// Said on the refusal too: the control server reads it as
			// "writes may have reached this server".
			res.MoveQuiet.NotQuiet = why
			return fail(why)
		}
		res.MoveQuiet.NotQuiet = why
		return res
	}
	out := res.MoveQuiet
	out.Disarmed, out.Committed = l.disarmed(), l.committed()
	switch q.Op {
	case proto.MoveQuietRenew:
		if out.Quiet, out.NotQuiet = r.quietWords(l); out.Quiet {
			l.Renewed = r.Now()
			if err := r.saveLease(); err != nil {
				return fail(err.Error())
			}
		}
	case proto.MoveQuietStill:
		out.Quiet, out.NotQuiet = r.quietWords(l)
		out.Redis = r.pauseAges(ctx, ex, l, true)
	case proto.MoveQuietDisarm:
		if l.disarmed() {
			out.Quiet, out.NotQuiet = r.quietWords(l)
			out.Redis = r.pauseAges(ctx, ex, l, false)
			break
		}
		if out.Quiet, out.NotQuiet = r.quietWords(l); !out.Quiet {
			break
		}
		// The long pause first, so a disarmed A never waits on a short one.
		r.renewPauses(ctx, ex, pauseLong)
		if out.Quiet, out.NotQuiet = r.quietWords(l); !out.Quiet {
			_ = r.saveLease()
			break
		}
		l.Disarmed = r.Now()
		if err := r.saveLease(); err != nil {
			l.Disarmed = time.Time{}
			return fail(err.Error())
		}
		out.Disarmed = true
		out.Redis = r.pauseAges(ctx, ex, l, false)
	case proto.MoveQuietCommit:
		switch {
		case l.committed():
		case l.Ending != "":
			out.NotQuiet = "The quiet time here is ending (" + l.Ending + ")."
			return fail("The quiet time here is ending (" + l.Ending + "), so the move cannot be committed.")
		case l.Lapse != "":
			// A Redis pause lapsed (a restart, a pause that failed): writes
			// got through, so the move must not commit (#1433 review 2).
			out.NotQuiet = l.Lapse
			return fail("The quiet time here lapsed (" + strings.TrimSuffix(l.Lapse, ".") + "), so the move cannot be committed.")
		case !l.disarmed():
			return fail("The quiet time here was not disarmed, so the move cannot be committed.")
		default:
			// Redis is looked at once more, right before the commit (#1467
			// item 11): a restart inside the last renewal tick would
			// otherwise be committed over, its writes on A lost.
			r.renewPauses(ctx, ex, pauseLong)
			if l.Lapse != "" {
				_ = r.saveLease()
				out.NotQuiet = l.Lapse
				return fail("The quiet time here lapsed (" + strings.TrimSuffix(l.Lapse, ".") + "), so the move cannot be committed.")
			}
			// Written before it is answered: from here the helper never undoes.
			l.Committed = r.Now()
			if err := r.saveLease(); err != nil {
				l.Committed = time.Time{}
				return fail(err.Error())
			}
		}
		out.Committed, out.Quiet = true, true
	case proto.MoveQuietChoose:
		if l.Choosing.IsZero() {
			l.Choosing = r.Now()
			l.Alone = time.Time{} // its next alert has the new words
			if err := r.saveLease(); err != nil {
				l.Choosing = time.Time{}
				return fail(err.Error())
			}
		}
	case proto.MoveQuietUndo:
		if l.committed() {
			return fail(cmpOr(l.App, "The app") + " has moved to " + cmpOr(l.To, "another server") +
				"; its quiet time here ends when this server removes the old parts.")
		}
		if l.Ending == "" {
			l.Ending = cmpOr(q.Why, "Stackstead ended the quiet time.")
			if err := r.saveLease(); err != nil {
				return fail(err.Error())
			}
		}
		out.Undone = r.undoLease(ctx, ex) == nil
	default:
		return fail("Unknown quiet time step: " + q.Op + ".")
	}
	return res
}

// armLease writes the lease, then makes the environment quiet. Whatever
// fails is undone before the answer.
func (r *Reconciler) armLease(ctx context.Context, ex ContainerExec, q *proto.MoveQuietJob, res proto.JobResult, fail func(string) proto.JobResult) proto.JobResult {
	if why := r.damagedWhy(); why != "" && r.lease == nil {
		return fail(why)
	}
	if e, ok := r.endedFor(q.MoveID); ok && r.lease == nil {
		// This move's quiet time already ended here: it is never begun
		// again (an arm answered after the undo, or after another move).
		return fail("This move's quiet time already ended here: " + cmpOr(e.Why, "it was ended."))
	}
	if l := r.lease; l != nil {
		if l.MoveID != q.MoveID {
			return fail("Another move's quiet time is under way on this server.")
		}
		res.MoveQuiet.Quiet, res.MoveQuiet.NotQuiet = r.quietWords(l)
		res.MoveQuiet.Disarmed, res.MoveQuiet.Committed = l.disarmed(), l.committed()
		return res
	}
	limit := time.Duration(q.ForMs) * time.Millisecond
	if limit <= 0 || limit > proto.MoveLeaseMax {
		return fail("The quiet time's limit must be more than nothing and at most 30 minutes.")
	}
	for _, p := range q.Postgres {
		if err := checkLeasePG(p); err != "" {
			return fail(err)
		}
	}
	now := r.Now()
	for _, tg := range q.Telegram {
		if !telegramTokenRe.MatchString(tg.Token) || !telegramChatRe.MatchString(tg.ChatID) {
			return fail("A Telegram channel's bot token or chat is not one Telegram gives.")
		}
	}
	l := &moveLease{MoveID: q.MoveID, App: q.App, To: q.To, From: q.From, Telegram: q.Telegram, Armed: now, Until: now.Add(limit), Renewed: now}
	add := func(id string) {
		if id != "" && !slices.Contains(l.Services, id) {
			l.Services = append(l.Services, id)
		}
	}
	for _, id := range q.Services {
		add(id)
	}
	for _, p := range q.Postgres {
		add(p.Database.ServiceID)
	}
	for _, d := range q.Redis {
		add(d.ServiceID)
	}
	for _, id := range q.Stop {
		add(id)
	}
	r.lease = l
	if err := r.saveLease(); err != nil {
		r.lease = nil
		r.noteLease()
		return fail(err.Error())
	}
	back := func(msg string) proto.JobResult {
		l.Ending = "The quiet time could not begin: " + msg
		_ = r.saveLease()
		if err := r.undoLease(ctx, ex); err != nil {
			msg += " Giving the writes back is not finished yet; the helper goes on trying: " + err.Error()
		}
		return fail(msg)
	}
	var owned []proto.MoveOwned
	for _, p := range q.Postgres {
		o, err := r.quietPG(ctx, ex, l, p)
		if err != nil {
			return back(err.Error())
		}
		owned = append(owned, o...)
	}
	if len(owned) > 0 {
		res = back("A part's own user owns something in the database, so its writes could not be stopped. Give it to the data role first.")
		res.MoveQuiet = &proto.MoveQuietResult{Owned: owned}
		return res
	}
	for _, d := range q.Redis {
		l.Redis = append(l.Redis, leaseRedis{ServiceID: d.ServiceID})
		l.Undo = append(l.Undo, undoStep{Kind: undoUnpause, ServiceID: d.ServiceID})
		if err := r.saveLease(); err != nil {
			return back(err.Error())
		}
		if err := r.pauseOne(ctx, ex, l, len(l.Redis)-1, pauseShort); err != nil {
			return back(err.Error())
		}
	}
	if l.Lapse != "" {
		return back(l.Lapse)
	}
	for _, id := range q.Stop {
		l.Stopped = append(l.Stopped, id)
		l.Undo = append(l.Undo, undoStep{Kind: undoStart, ServiceID: id})
		if err := r.saveLease(); err != nil {
			return back(err.Error())
		}
		if err := r.stopForQuiet(ctx, id); err != nil {
			return back(err.Error())
		}
	}
	res.MoveQuiet.Quiet = true
	return res
}

// stopForQuiet stops a part's running copies; the lease keeps it stopped.
// The lease already names the part (noteLease), and the stop holds the
// heal lock, as a restart does: a heal that copied the quiet parts before
// the lease named this one would otherwise find the stopped copy and start
// a new one, which every later heal leaves running as quiet.
func (r *Reconciler) stopForQuiet(ctx context.Context, id string) error {
	r.heal.Lock()
	defer r.heal.Unlock()
	grace := 30 * time.Second
	r.mu.Lock()
	for _, s := range r.desired.Services {
		if s.ID == id && s.StopGrace > 0 {
			grace = s.StopGrace
		}
	}
	r.mu.Unlock()
	cs, err := r.Driver.List(ctx, id)
	if err != nil {
		return fmt.Errorf("could not see the part's copies: %w", err)
	}
	for _, c := range cs {
		if c.State == "running" || c.State == "restarting" {
			if err := r.stopOnPurpose(ctx, c.Name, grace); err != nil {
				return fmt.Errorf("%s did not stop: %w", c.Name, err)
			}
		}
	}
	return nil
}

// undoLease runs the undo steps left, striking each off as it is done.
// When all are done the lease ends. Called with leaseMu held.
func (r *Reconciler) undoLease(ctx context.Context, ex ContainerExec) error {
	l := r.lease
	if l == nil {
		return nil
	}
	if l.committed() {
		return errors.New("the move committed, so the quiet time is never undone")
	}
	var errs []error
	started := false
	for i := range l.Undo {
		st := &l.Undo[i]
		if st.Done {
			continue
		}
		if err := r.undoOne(ctx, ex, st); err != nil {
			errs = append(errs, err)
			continue
		}
		st.Done = true
		started = started || st.Kind == undoStart
		if err := r.saveLease(); err != nil {
			errs = append(errs, err)
		}
	}
	if started {
		// Healed once leaseMu is let go (healIfUndone): a heal may take
		// long, and no lease step may wait on it (#1397 item 4).
		r.healAfterUndo = true
	}
	if len(errs) > 0 {
		err := errors.Join(errs...)
		r.Logf("Giving the writes back after a move's quiet time is not finished; trying again: %v", err)
		return err
	}
	r.Logf("The quiet time of the move to %s ended and every write was given back (%s)", cmpOr(l.To, "another server"), l.Ending)
	r.dropLease(l.Ending)
	return nil
}

// undoOne runs one undo step.
func (r *Reconciler) undoOne(ctx context.Context, ex ContainerExec, st *undoStep) error {
	switch st.Kind {
	case undoStart:
		return nil // the lease no longer names it once struck off
	case undoUnpause:
		_, err := r.redisCLI(ctx, ex, st.ServiceID, "CLIENT UNPAUSE")
		if errors.Is(err, errNotRunning) {
			return nil // a pause ends with its Redis
		}
		return err
	case undoSQL, undoSystem:
		if ex == nil {
			return errors.New("this helper cannot reach into containers")
		}
		name, err := r.runningContainer(ctx, st.ServiceID)
		if err != nil {
			if r.goneForGood(ctx, st.ServiceID) {
				return nil
			}
			return fmt.Errorf("the database is not running, so its writes can't be given back yet")
		}
		return leasePSQL(ctx, execIn(ex, name), st.Owner, st.DB, st.SQL, st.Kind == undoSQL, nil)
	}
	return fmt.Errorf("unknown undo step %q", st.Kind)
}

// goneForGood reports whether a part is neither wanted nor on the server:
// what was done in it went with it.
func (r *Reconciler) goneForGood(ctx context.Context, id string) bool {
	r.mu.Lock()
	for _, s := range r.desired.Services {
		if s.ID == id {
			r.mu.Unlock()
			return false
		}
	}
	r.mu.Unlock()
	cs, err := r.Driver.List(ctx, id)
	return err == nil && len(cs) == 0
}

var errNotRunning = errors.New("not running")

// redisCLI runs one command in a Redis-like part's running container.
func (r *Reconciler) redisCLI(ctx context.Context, ex ContainerExec, id, args string) (string, error) {
	if ex == nil {
		return "", errors.New("this helper cannot reach into containers")
	}
	name, err := r.runningContainer(ctx, id)
	if err != nil {
		return "", errNotRunning
	}
	var out strings.Builder
	if _, err := ex.ExecIn(ctx, name, []string{"sh", "-c", redisAuth + proto.RedisCLIShell + " " + args}, nil, &out); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

// redisRunID reads run_id from INFO server.
func redisRunID(info string) string {
	for _, l := range strings.Split(info, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "run_id:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// renewPauses pauses every Redis-like part again for d. After a commit,
// parts the desired state no longer has are left: they are being removed.
func (r *Reconciler) renewPauses(ctx context.Context, ex ContainerExec, d time.Duration) {
	l := r.lease
	var wanted map[string]bool
	if l.committed() {
		wanted = map[string]bool{}
		r.mu.Lock()
		for _, s := range r.desired.Services {
			wanted[s.ID] = true
		}
		r.mu.Unlock()
	}
	for i := range l.Redis {
		if wanted != nil && !wanted[l.Redis[i].ServiceID] {
			continue
		}
		if err := r.pauseOne(ctx, ex, l, i, d); err != nil {
			r.Logf("Renewing a move's Redis pause: %v", err)
		}
	}
}

// pauseOne pauses one Redis-like part for d and checks that no pause
// lapsed since the one before. A lapse is kept with the lease.
func (r *Reconciler) pauseOne(ctx context.Context, ex ContainerExec, l *moveLease, i int, d time.Duration) error {
	rd := &l.Redis[i]
	lapse := func(why string) {
		if l.Lapse == "" {
			l.Lapse = why
		}
	}
	sent := r.Now()
	out, err := r.redisCLI(ctx, ex, rd.ServiceID, "CLIENT PAUSE "+strconv.FormatInt(d.Milliseconds(), 10)+" WRITE")
	acked := r.Now()
	if err == nil && out != "OK" {
		err = errors.New(out)
	}
	if err != nil {
		err = fmt.Errorf("could not pause writes on %s: %w", rd.ServiceID, err)
		lapse("A pause of writes failed: " + err.Error())
		return err
	}
	info, err := r.redisCLI(ctx, ex, rd.ServiceID, "INFO server")
	if err != nil {
		err = fmt.Errorf("could not read %s's run_id: %w", rd.ServiceID, err)
		lapse("A pause of writes could not be checked: " + err.Error())
		return err
	}
	run := redisRunID(info)
	switch {
	case run == "":
		lapse("Redis did not say its run_id, so a restart could not be ruled out.")
	case rd.RunID == "":
		rd.RunID = run
	case run != rd.RunID:
		lapse("Redis restarted during the quiet time, so its pause of writes ended.")
	}
	// The gap is from the moment the last pause was sent to the moment
	// this one was acknowledged; across a restart, by the wall clock.
	var gap time.Duration
	switch {
	case !rd.sent.IsZero():
		gap = acked.Sub(rd.sent)
	case !rd.Sent.IsZero():
		gap = acked.Sub(rd.Sent)
	}
	if gap > proto.MovePauseGap {
		lapse(fmt.Sprintf("The pause of writes lapsed: %d seconds passed between two renewals.", int(gap.Seconds())))
	}
	rd.sent, rd.acked, rd.Sent, rd.Acked = sent, acked, sent, acked
	return nil
}

// pauseAges answers each Redis-like part's run_id and the age of its last
// pause by this helper's clock; read reads run_id afresh.
func (r *Reconciler) pauseAges(ctx context.Context, ex ContainerExec, l *moveLease, read bool) []proto.MoveQuietRedis {
	var out []proto.MoveQuietRedis
	now := r.Now()
	for _, rd := range l.Redis {
		a := proto.MoveQuietRedis{ServiceID: rd.ServiceID, ArmRunID: rd.RunID, RunID: rd.RunID}
		acked := rd.acked
		if acked.IsZero() {
			acked = rd.Acked
		}
		a.AgeMs = now.Sub(acked).Milliseconds()
		if read {
			a.RunID = ""
			if info, err := r.redisCLI(ctx, ex, rd.ServiceID, "INFO server"); err == nil {
				a.RunID = redisRunID(info)
			}
		}
		out = append(out, a)
	}
	return out
}

// healIfUndone heals once, after leaseMu is let go, when an undo started
// parts again (undoLease).
func (r *Reconciler) healIfUndone(ctx context.Context) {
	r.leaseMu.Lock()
	need := r.healAfterUndo
	r.healAfterUndo = false
	r.leaseMu.Unlock()
	if !need {
		return
	}
	if err := r.Heal(context.WithoutCancel(ctx)); err != nil {
		r.Logf("Starting the parts again after the quiet time: %v", err)
	}
}

// MoveHold says why the helper keeps its version now: while a move holds
// this server, or its record is damaged, only this version is sure to know
// it, keep its parts quiet and answer "move end" (#1408 item 6). Empty when
// no move holds it.
func (r *Reconciler) MoveHold() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.leaseDamaged == "" && (r.leaseView == nil || r.leaseView.state.Ended) {
		return ""
	}
	return "A move holds this server, so the helper keeps its version until the move ends."
}
