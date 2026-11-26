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
// stopped, changes wait on the server's own disk. When 2 GB of a database's
// changes wait (its spool and its pg_wal together), or the disk is 90% full
// and its oldest waiting change has waited over 5 minutes, the helper
// removes its spooled files unsent and the database stays up. It then sends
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
	"syscall"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// The disk guard's limits.
const (
	GuardWaitingBytes = 2 << 30
	GuardDiskFull     = 0.90
	GuardWaitedFor    = 5 * time.Minute
	pgWALEvery        = time.Minute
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

	pgWAL   int64
	pgWALAt time.Time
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
// and when the oldest was finished.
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
		if s.archive != nil {
			st.Prefix = s.archive.Prefix
		} else if s.err != nil {
			st.LastError = s.err.Error()
		}
		st.Waiting, st.WaitingBytes, st.OldestWaitingAt = spoolWaiting(s.dir)
		r.spoolMu.Lock()
		w := r.send(k)
		if w.Prefix == st.Prefix && st.Prefix != "" {
			st.LastSentAt, st.LastSentFile, st.LastOKAt = w.LastSentAt, w.LastSentFile, w.LastOKAt
			if w.LastError != "" {
				st.LastError, st.LastErrorAt = w.LastError, w.LastErrorAt
			}
		}
		st.DroppedAt, st.Dropped, st.DroppedPrefix = w.DroppedAt, w.Dropped, w.DroppedPrefix
		st.PGWALBytes = w.pgWAL
		r.spoolMu.Unlock()
		out = append(out, st)
	}
	return out
}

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
		n, size, oldest := spoolWaiting(s.dir)
		if n == 0 {
			continue
		}
		id, _, _ := strings.Cut(k, string(filepath.Separator))
		pgWAL := r.pgWAL(ctx, k, id, now)
		waited := now.Sub(oldest) > GuardWaitedFor
		if size+pgWAL < GuardWaitingBytes && (full < GuardDiskFull || !waited) {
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
		if s.archive != nil {
			w.DroppedPrefix = s.archive.Prefix
		} else if w.DroppedPrefix == "" {
			w.DroppedPrefix = "-" // nowhere yet: a later place still starts afresh
		}
		r.saveGuardLocked()
		r.spoolMu.Unlock()
		if r.Logf != nil {
			r.Logf("To keep database %s running, %d of its changes were removed unsent (%d MB waited; disk %.0f%% full).",
				id, dropped, (size+pgWAL)>>20, full*100)
		}
	}
}

// pgWAL is the size of a database's pg_wal, asked at most once a minute.
func (r *Reconciler) pgWAL(ctx context.Context, k, id string, now time.Time) int64 {
	r.spoolMu.Lock()
	w := r.send(k)
	if now.Sub(w.pgWALAt) < pgWALEvery {
		n := w.pgWAL
		r.spoolMu.Unlock()
		return n
	}
	w.pgWALAt = now
	r.spoolMu.Unlock()
	ask := r.PGWALBytes
	if ask == nil {
		ask = r.askPGWAL
	}
	n, err := ask(ctx, id)
	if err != nil {
		n = 0
	}
	r.spoolMu.Lock()
	w.pgWAL = n
	r.spoolMu.Unlock()
	return n
}

// askPGWAL measures pg_wal inside the database's running container, which
// needs no sign-in.
func (r *Reconciler) askPGWAL(ctx context.Context, id string) (int64, error) {
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return 0, errors.New("this helper cannot reach into containers")
	}
	name, err := r.runningContainer(ctx, id)
	if err != nil {
		return 0, err
	}
	var out bytes.Buffer
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := ex.ExecIn(cctx, name, []string{"sh", "-c", `du -sb "${PGDATA:-/var/lib/postgresql/data}/pg_wal" | cut -f1`}, nil, &out); err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(out.String()), 10, 64)
}

// diskUsed is how full the disk the spool is on is, 0 to 1.
func (r *Reconciler) diskUsed() (float64, error) {
	if r.WALDiskUsed != nil {
		return r.WALDiskUsed()
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(r.spoolRoot(), &st); err != nil {
		return 0, err
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	if total == 0 {
		return 0, nil
	}
	return 1 - float64(st.Bavail)*float64(st.Bsize)/total, nil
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
			if w != nil && !w.DroppedAt.IsZero() {
				out[k] = &walSend{DroppedAt: w.DroppedAt, Dropped: w.Dropped, DroppedPrefix: w.DroppedPrefix}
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
		if !w.DroppedAt.IsZero() {
			kept[k] = &walSend{DroppedAt: w.DroppedAt, Dropped: w.Dropped, DroppedPrefix: w.DroppedPrefix}
		}
	}
	b, _ := json.Marshal(kept)
	if err := writeSynced(filepath.Join(r.StateDir, guardFile), b, 0o600); err != nil && r.Logf != nil {
		r.Logf("Could not keep the disk guard's record: %v", err)
	}
}
