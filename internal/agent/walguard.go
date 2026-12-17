package agent

// How each database's sending is doing, and the disk guard (Phase 9
// point-in-time, task 3; design 5.2 and 5.5).
//
// The helper notes every send: the newest file the storage confirmed, and
// when it was finished (every second up to then can be gone back to), and
// the last failure. It reports this, with what waits in the spool, in
// Actual every 30 seconds.
//
// Keeping the database up wins (owner, 2026-11-26). While sending has
// stopped, changes wait in the database's spool on the server's own disk.
// When 2 GB wait in its spool, or the disk is 90% full and its oldest
// waiting change has waited over 5 minutes, the helper removes its spooled
// files unsent and the database stays up. pg_wal does not grow while
// sending is down (PostgreSQL still copies into the spool), so it is not
// counted: it is reported on its own, with what PostgreSQL says about
// copying (pg_stat_archiver and the .ready files), and the control server
// raises an alert when copying fails or pg_wal grows. It then sends
// nothing more to that generation: the control server starts the next one,
// with a base backup at once, and sending goes on there. The drop is kept
// on disk so a restart cannot lose it.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// guardHeldFull is the disk use from which even a held spool with no place
// gives up its changes: a big load during a release must not fill the disk
// and take every database on the server down (#1942).
const guardHeldFull = 0.97

// restartSaidFor is how long a restart is said to the control server, long
// enough for one out of reach for a while to still record it (#1942).
const restartSaidFor = 30 * time.Minute

// The disk guard's limits.
const (
	GuardWaitingBytes = 2 << 30
	GuardDiskFull     = 0.90
	GuardWaitedFor    = 5 * time.Minute
	pgStateEvery      = time.Minute
	guardFile         = "walguard.json"
)

// walSend is what the helper knows about one spool's sending.
type walSend struct {
	// Prefix is the place the sends below went to: a new place starts
	// afresh, so one generation never claims another's seconds.
	Prefix       string    `json:"-"`
	LastSentAt   time.Time `json:"lastSentAt,omitzero"`
	LastSentFile string    `json:"lastSentFile,omitempty"`
	LastOKAt     time.Time `json:"lastOkAt,omitzero"`
	LastError    string    `json:"lastError,omitempty"`
	LastErrorAt  time.Time `json:"lastErrorAt,omitzero"`
	// After a drop: when, how many files, and the place they were missing
	// from. Nothing more is sent there.
	DroppedAt     time.Time `json:"droppedAt,omitzero"`
	Dropped       int       `json:"dropped,omitempty"`
	DroppedPrefix string    `json:"droppedPrefix,omitempty"`
	// Place is the last place this spool was told to send to, and UnlistedAt
	// when its timeline stopped being listed: both kept across restarts, so
	// an old timeline's gap names its own place and its grace counts from
	// when it was unlisted (#1002).
	Place      string    `json:"place,omitempty"`
	UnlistedAt time.Time `json:"unlistedAt,omitzero"`
	// GoneAt is when its spool folder was first found missing: a key with no
	// folder, no drop and no listing for a week is forgotten (#1024).
	GoneAt time.Time `json:"goneAt,omitzero"`

	pg   PGArchive
	pgAt time.Time
	// reboundAt is when the guard last restarted the database to bind its
	// spool folder again (#1750).
	reboundAt time.Time
	// RestartedAt is when that repair restarted the database (#1939): kept
	// across a helper restart, so it is still said once (#1942), and said
	// to the control server for the app's activity, and the copy trouble PostgreSQL
	// still shows is not reported for repairGrace after it.
	RestartedAt time.Time `json:"restartedAt,omitzero"`
	// repairingAt is when the repair began, before the restart: a report sent
	// while the restart is under way gets the same grace (#1942). The repair
	// that finds the folder reachable after making it again has no restart,
	// and has this grace alone.
	repairingAt time.Time
}

// repairGrace is how long after the guard restarted a database to bind its
// spool folder again that what PostgreSQL still shows of the failed copies
// (failing, files waiting) is left unreported: the files go out within
// seconds, and an alert for a problem the repair has just cleared asks the
// owner to do what was done (#1939). A copy still failing after it is said.
const repairGrace = 5 * time.Minute

// PGArchive is what PostgreSQL says about copying its changes into the
// spool: pg_wal's size, the WAL files waiting to be copied (.ready) and the
// oldest one's age, and whether the last copy failed.
type PGArchive struct {
	WALBytes    int64
	Ready       int
	OldestReady time.Duration
	Failing     bool
	// SpoolDir is the folder archive_command copies into, as the running
	// PostgreSQL has it, and SpoolMissing is set when that folder is not
	// there inside its container (#1750).
	SpoolDir     string
	SpoolMissing bool
}

// send is the record of spool key k, made when missing. Call with spoolMu.
func (r *Reconciler) send(k string) *walSend {
	if r.sends == nil {
		r.sends = r.loadGuard()
	}
	w := r.sends[k]
	if w == nil {
		w = &walSend{}
		r.sends[k] = w
	}
	return w
}

// noteSend records one send of spool k to prefix: the file and when it was
// finished, or the error.
func (r *Reconciler) noteSend(k, prefix, file string, finished time.Time, err error) {
	r.spoolMu.Lock()
	defer r.spoolMu.Unlock()
	w := r.send(k)
	now := r.now()
	if w.Prefix != prefix {
		w.Prefix, w.LastSentAt, w.LastSentFile, w.LastOKAt, w.LastError, w.LastErrorAt = prefix, time.Time{}, "", time.Time{}, "", time.Time{}
	}
	if err != nil {
		w.LastError, w.LastErrorAt = lastLine(err.Error()), now
		return
	}
	w.LastError, w.LastErrorAt = "", time.Time{}
	w.LastOKAt, w.LastSentFile = now, file
	if finished.IsZero() || finished.After(now) {
		finished = now
	}
	if finished.After(w.LastSentAt) {
		w.LastSentAt = finished
	}
}

// sendHeld reports whether spool k sends nothing to prefix: the disk guard
// dropped changes that place was waiting for.
func (r *Reconciler) sendHeld(k, prefix string) bool {
	r.spoolMu.Lock()
	defer r.spoolMu.Unlock()
	w := r.send(k)
	return !w.DroppedAt.IsZero() && w.DroppedPrefix == prefix
}

func (r *Reconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// spoolWaiting is what waits in a spool folder: how many files, their size,
// and when the oldest was spooled.
func spoolWaiting(dir string) (n int, size int64, oldest time.Time) {
	for _, f := range spooledFiles(dir) {
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		n++
		size += st.Size()
		if oldest.IsZero() || st.ModTime().Before(oldest) {
			oldest = st.ModTime()
		}
	}
	return n, size, oldest
}

// WALStates is how each database's sending is doing, for Actual.
func (r *Reconciler) WALStates() []proto.WALState {
	spools := r.snapshotSpools()
	keys := make([]string, 0, len(spools))
	for k := range spools {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var out []proto.WALState
	for _, k := range keys {
		s := spools[k]
		if s.off {
			continue
		}
		id, tl, _ := strings.Cut(k, string(filepath.Separator))
		st := proto.WALState{ServiceID: id, Timeline: tl}
		switch {
		case s.archive != nil:
			st.Prefix = s.archive.Prefix
		case s.oldTL:
			// An old timeline (#995) is said under its own place only: with no
			// place the control server would put its counts and error on the
			// open generation, the database's current history.
			if s.was == "" {
				continue
			}
			st.Prefix = s.was
		case s.err != nil:
			st.LastError = s.err.Error()
		}
		var oldest time.Time
		st.Waiting, st.WaitingBytes, oldest = spoolWaiting(s.dir)
		if st.Waiting > 0 {
			st.OldestWaitingSecs = max(int64(r.now().Sub(oldest)/time.Second), 0)
		}
		r.spoolMu.Lock()
		w := r.send(k)
		if w.Prefix == st.Prefix && st.Prefix != "" {
			st.LastSentAt, st.LastSentFile, st.LastOKAt = w.LastSentAt, w.LastSentFile, w.LastOKAt
			if w.LastError != "" {
				st.LastError, st.LastErrorAt = w.LastError, w.LastErrorAt
			}
		}
		st.DroppedAt, st.Dropped, st.DroppedPrefix = w.DroppedAt, w.Dropped, w.DroppedPrefix
		st.PGWALBytes, st.ArchiveReady, st.ArchiveFailing = w.pg.WALBytes, w.pg.Ready, w.pg.Failing
		st.ArchiveOldestSecs = int64(w.pg.OldestReady / time.Second)
		// The restart is said only while its grace lasts, enough for the
		// control server to record it once: after, it would be repeated with
		// every report and cost a query each (#1942).
		if !w.RestartedAt.IsZero() && r.now().Sub(w.RestartedAt) < restartSaidFor {
			st.RestartedAt = w.RestartedAt
		}
		if at := laterOf(w.RestartedAt, w.repairingAt); !at.IsZero() && r.now().Sub(at) < repairGrace {
			st.ArchiveReady, st.ArchiveFailing, st.ArchiveOldestSecs = 0, false, 0
		}
		r.spoolMu.Unlock()
		out = append(out, st)
	}
	// A drop of a timeline no longer spooled (an old one, #995) is still
	// said for a week, so the control server learns of the gap.
	now := r.now()
	r.spoolMu.Lock()
	if r.sends == nil {
		r.sends = r.loadGuard()
	}
	var gone []string
	changed := false
	for k, w := range r.sends {
		if _, ok := spools[k]; ok {
			if !w.GoneAt.IsZero() {
				w.GoneAt, changed = time.Time{}, true
			}
			continue
		}
		if !w.DroppedAt.IsZero() && now.Sub(w.DroppedAt) < guardKeepFor {
			gone = append(gone, k)
		}
		// No folder, no recent drop, no listing for a week: forgotten, so
		// the record does not grow with every timeline ever listed (#1024).
		// Only once a desired state set the spools since this start (before
		// that every key looks missing), and never while its folder is on
		// disk: an old timeline still holding changes keeps its place.
		if !r.spoolsSet {
			continue
		}
		if r.spoolFolderExists(k) {
			if !w.GoneAt.IsZero() {
				w.GoneAt, changed = time.Time{}, true
			}
			continue
		}
		if w.GoneAt.IsZero() {
			w.GoneAt, changed = now, true
		} else if now.Sub(w.GoneAt) >= guardKeepFor && (w.DroppedAt.IsZero() || now.Sub(w.DroppedAt) >= guardKeepFor) &&
			(w.UnlistedAt.IsZero() || now.Sub(w.UnlistedAt) >= guardKeepFor) {
			delete(r.sends, k)
			changed = true
		}
	}
	if changed {
		r.saveGuardLocked()
	}
	slices.Sort(gone)
	for _, k := range gone {
		w := r.sends[k]
		id, tl, _ := strings.Cut(k, string(filepath.Separator))
		// Said under its own place, never none (that would land on the open
		// generation). A drop made with no place is said as "-" with its
		// timeline: the control server puts it on that timeline's generation
		// and keeps no counts from it (#1024).
		out = append(out, proto.WALState{ServiceID: id, Timeline: tl, Prefix: w.DroppedPrefix,
			DroppedAt: w.DroppedAt, Dropped: w.Dropped, DroppedPrefix: w.DroppedPrefix})
	}
	r.spoolMu.Unlock()
	return out
}

// spoolFolderExists reports whether spool key k's folder is on disk.
func (r *Reconciler) spoolFolderExists(k string) bool {
	_, err := os.Stat(filepath.Join(r.spoolRoot(), k))
	return err == nil
}

// guardKeepFor is how long a gone timeline's drop is said, and how long the
// guard's record keeps a timeline with no folder.
const guardKeepFor = 7 * 24 * time.Hour

// GuardSpools keeps each database up when its changes cannot be sent: past
// the limits, its spooled files are removed unsent.
func (r *Reconciler) GuardSpools(ctx context.Context) {
	spools := r.snapshotSpools()
	var full float64
	if used, err := r.diskUsed(); err == nil {
		full = used
	}
	now := r.now()
	for k, s := range spools {
		if s.off {
			continue
		}
		id, _, _ := strings.Cut(k, string(filepath.Separator))
		// What PostgreSQL says is read even with nothing spooled: a copy
		// that fails leaves the spool empty.
		r.pgState(ctx, k, id, now)
		r.rebind(ctx, k, id, now)
		n, size, oldest := spoolWaiting(s.dir)
		if n == 0 {
			continue
		}
		// A database a deploy holds, with no place yet, is on its way to its
		// first generation: a drop with no place ("-") could end that
		// generation before it began (#1942). The switch gives it a place.
		if s.archive == nil && s.was == "" && full < guardHeldFull && r.held(id) {
			continue
		}
		waited := now.Sub(oldest) > GuardWaitedFor
		if size < GuardWaitingBytes && (full < GuardDiskFull || !waited) {
			continue
		}
		dropped := 0
		for _, f := range spooledFiles(s.dir) {
			if os.Remove(f) == nil {
				dropped++
			}
		}
		r.spoolMu.Lock()
		w := r.send(k)
		w.DroppedAt, w.Dropped = now, dropped
		if p := s.dropPrefix(k); p != "-" {
			w.DroppedPrefix = p
		} else if w.DroppedPrefix == "" {
			w.DroppedPrefix = "-" // nowhere yet: a later place still starts afresh
		}
		r.saveGuardLocked()
		r.spoolMu.Unlock()
		if r.Logf != nil {
			r.Logf("To keep database %s running, %d of its changes were removed unsent (%d MB waited; disk %.0f%% full).",
				id, dropped, size>>20, full*100)
		}
	}
}

// pgState asks PostgreSQL how copying its changes goes, at most once a
// minute per spool.
func (r *Reconciler) pgState(ctx context.Context, k, id string, now time.Time) {
	r.spoolMu.Lock()
	w := r.send(k)
	if !w.pgAt.IsZero() && now.Sub(w.pgAt) < pgStateEvery {
		r.spoolMu.Unlock()
		return
	}
	w.pgAt = now
	r.spoolMu.Unlock()
	ask := r.PGArchive
	if ask == nil {
		ask = r.askPGArchive
	}
	st, err := ask(ctx, id)
	if err != nil {
		return // kept as last read
	}
	r.spoolMu.Lock()
	w.pg = st
	r.spoolMu.Unlock()
}

// pgArchiveScript prints pg_wal's size, how many WAL files wait to be
// copied and the oldest one's age in seconds (both on the container's own
// clock), whether the last copy failed ("t", "f", or "-" when PostgreSQL
// could not be asked), and the folder archive_command copies into, with
// "y:" when it is there inside the container and "n:" when it is not.
const pgArchiveScript = `D="${PGDATA:-/var/lib/postgresql/data}"
w=$(du -sb "$D/pg_wal" | cut -f1)
n=0; old=0; now=$(date +%s)
for f in "$D"/pg_wal/archive_status/*.ready; do
  [ -e "$f" ] || continue
  n=$((n+1)); a=$((now-$(stat -c %Y "$f"))); [ "$a" -gt "$old" ] && old=$a
done
f=$(psql -X -U "${POSTGRES_USER:-postgres}" -d postgres -tAc "select coalesce(last_failed_time > coalesce(last_archived_time, '-infinity'), false) from pg_stat_archiver" 2>/dev/null || true)
a=$(psql -X -U "${POSTGRES_USER:-postgres}" -d postgres -tAc "show archive_command" 2>/dev/null || true)
s=$(printf '%s' "$a" | sed -n 's#^cp -p %p \(/[^ ]*\)/\.%f\.part.*#\1#p')
if [ -n "$s" ]; then if [ -d "$s" ]; then s="y:$s"; else s="n:$s"; fi; fi
echo "$w $n $old ${f:--} $s"`

// askPGArchive asks inside the database's running container, over its own
// socket, which needs no password.
func (r *Reconciler) askPGArchive(ctx context.Context, id string) (PGArchive, error) {
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return PGArchive{}, errors.New("this helper cannot reach into containers")
	}
	name, err := r.runningContainer(ctx, id)
	if err != nil {
		return PGArchive{}, err
	}
	var out bytes.Buffer
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := ex.ExecIn(cctx, name, []string{"sh", "-c", pgArchiveScript}, nil, &out); err != nil {
		return PGArchive{}, err
	}
	return parsePGArchive(out.String())
}

// parsePGArchive reads pgArchiveScript's line.
func parsePGArchive(out string) (PGArchive, error) {
	f := strings.Fields(out)
	if len(f) < 3 {
		return PGArchive{}, errors.New("PostgreSQL's pg_wal could not be read")
	}
	var st PGArchive
	var err error
	if st.WALBytes, err = strconv.ParseInt(f[0], 10, 64); err != nil {
		return PGArchive{}, err
	}
	if st.Ready, err = strconv.Atoi(f[1]); err != nil {
		return PGArchive{}, err
	}
	secs, err := strconv.ParseInt(f[2], 10, 64)
	if err != nil {
		return PGArchive{}, err
	}
	st.OldestReady = time.Duration(max(secs, 0)) * time.Second
	st.Failing = len(f) > 3 && f[3] == "t"
	if len(f) > 4 {
		seen, dir, ok := strings.Cut(f[4], ":")
		if ok && strings.HasPrefix(dir, "/") {
			st.SpoolDir, st.SpoolMissing = dir, seen == "n"
		}
	}
	return st, nil
}

// diskUsed is how full the disk the spool is on is, 0 to 1.
func (r *Reconciler) diskUsed() (float64, error) {
	if r.WALDiskUsed != nil {
		return r.WALDiskUsed()
	}
	return diskFull(r.spoolRoot())
}

// loadGuard reads the drops kept on disk.
func (r *Reconciler) loadGuard() map[string]*walSend {
	out := map[string]*walSend{}
	if r.StateDir == "" {
		return out
	}
	b, err := os.ReadFile(filepath.Join(r.StateDir, guardFile))
	if err != nil {
		return out
	}
	var kept map[string]*walSend
	if json.Unmarshal(b, &kept) == nil {
		for k, w := range kept {
			if w != nil && (!w.DroppedAt.IsZero() || w.Place != "" || !w.UnlistedAt.IsZero() || !w.RestartedAt.IsZero()) {
				out[k] = &walSend{DroppedAt: w.DroppedAt, Dropped: w.Dropped, DroppedPrefix: w.DroppedPrefix, Place: w.Place, UnlistedAt: w.UnlistedAt, GoneAt: w.GoneAt, RestartedAt: w.RestartedAt}
			}
		}
	}
	return out
}

// saveGuardLocked keeps the drops on disk. Call with spoolMu.
func (r *Reconciler) saveGuardLocked() {
	if r.StateDir == "" {
		return
	}
	kept := map[string]*walSend{}
	for k, w := range r.sends {
		if !w.DroppedAt.IsZero() || w.Place != "" || !w.UnlistedAt.IsZero() || !w.RestartedAt.IsZero() {
			kept[k] = &walSend{DroppedAt: w.DroppedAt, Dropped: w.Dropped, DroppedPrefix: w.DroppedPrefix, Place: w.Place, UnlistedAt: w.UnlistedAt, GoneAt: w.GoneAt, RestartedAt: w.RestartedAt}
		}
	}
	b, _ := json.Marshal(kept)
	if err := writeSynced(filepath.Join(r.StateDir, guardFile), b, 0o600); err != nil && r.Logf != nil {
		r.Logf("Could not keep the disk guard's record: %v", err)
	}
}

// notePlace records the place a listed spool sends to, and that its
// timeline is listed, kept across restarts (#1002).
func (r *Reconciler) notePlace(key, prefix string) {
	r.spoolMu.Lock()
	defer r.spoolMu.Unlock()
	w := r.send(key)
	if w.Place == prefix && w.UnlistedAt.IsZero() {
		return
	}
	w.Place, w.UnlistedAt, w.GoneAt = prefix, time.Time{}, time.Time{}
	r.saveGuardLocked()
}

// unlisted notes when key's timeline was first seen unlisted and returns
// that time and the last place it sent to, kept across restarts (#1002).
func (r *Reconciler) unlisted(key string, now time.Time) (since time.Time, place string) {
	r.spoolMu.Lock()
	defer r.spoolMu.Unlock()
	w := r.send(key)
	if w.UnlistedAt.IsZero() {
		w.UnlistedAt = now
		r.saveGuardLocked()
	}
	return w.UnlistedAt, w.Place
}

// listedAgain clears when key's timeline was unlisted, keeping its place:
// a timeline listed again gets the whole grace if it is unlisted later.
func (r *Reconciler) listedAgain(key string) {
	r.spoolMu.Lock()
	defer r.spoolMu.Unlock()
	w := r.send(key)
	if w.UnlistedAt.IsZero() {
		return
	}
	w.UnlistedAt, w.GoneAt = time.Time{}, time.Time{}
	r.saveGuardLocked()
}

// laterOf is the later of two times (the zero time is the earliest).
func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// rebindEvery is how long the guard waits before restarting a database
// again to bind its spool folder.
const rebindEvery = time.Hour

// rebind repairs a database that cannot copy its changes because its spool
// folder is gone from inside its container (#1750): the folder is made
// again on the server, and if PostgreSQL still cannot reach it (its
// container holds the folder that was removed), the database is restarted
// once, so it binds the folder that is there now. A copy that fails with
// the folder in place is left alone.
func (r *Reconciler) rebind(ctx context.Context, k, id string, now time.Time) {
	r.spoolMu.Lock()
	w := r.send(k)
	st, last := w.pg, w.reboundAt
	r.spoolMu.Unlock()
	if !st.Failing || !st.SpoolMissing || (!last.IsZero() && now.Sub(last) < rebindEvery) {
		return
	}
	tl, ok := strings.CutPrefix(st.SpoolDir, proto.WALSpoolDir+"/")
	if !ok || !proto.ValidTimeline(tl) || strings.ContainsAny(id, `/\.`) {
		return
	}
	root := r.spoolRoot()
	if err := MakeSpoolDir(filepath.Join(root, id)); err != nil {
		return
	}
	if err := MakeSpoolDir(filepath.Join(root, id, tl)); err != nil {
		return
	}
	// The repair has begun: what PostgreSQL still shows of the failed copies
	// is not reported from now, through the restart and the grace after it.
	r.spoolMu.Lock()
	w.repairingAt = now
	r.spoolMu.Unlock()
	ask := r.PGArchive
	if ask == nil {
		ask = r.askPGArchive
	}
	again, err := ask(ctx, id)
	r.spoolMu.Lock()
	w.reboundAt = now // whatever follows, not again within the hour
	if err == nil {
		w.pg = again
	}
	r.spoolMu.Unlock()
	if err != nil || !again.SpoolMissing {
		// Restarted only on PostgreSQL's own word that the folder is
		// still missing; a slow or unclear answer is not enough.
		if err == nil && r.Logf != nil {
			r.Logf("Database %s could not reach its spool folder; it was made again, and its changes are copied again.", id)
		}
		return
	}
	name, err := r.runningContainer(ctx, id)
	if err != nil {
		return
	}
	if err := r.Driver.Restart(ctx, name, 2*time.Minute); err != nil {
		if r.Logf != nil {
			r.Logf("Database %s cannot reach its spool folder, and restarting it to bind the folder again failed: %v", id, err)
		}
		return
	}
	r.spoolMu.Lock()
	w.RestartedAt = now
	r.saveGuardLocked()
	r.spoolMu.Unlock()
	if r.Logf != nil {
		r.Logf("Database %s could not reach its spool folder (it was removed under it), so it was restarted to bind the folder again; its waiting changes are copied now.", id)
	}
}
