// Sending a PostgreSQL database's changes off the server as they happen
// (Phase 9 point-in-time, design 5.1). PostgreSQL's archive_command only
// copies each WAL file into the database's spool folder (proto.ArchiveFlags);
// the helper, outside the container, sends each spooled file with WAL-G and
// removes it only once WAL-G says the storage has it (owner's decision,
// 2026-11-26).
//
// So no storage secret and no WAL-G key is ever inside a database's
// container: an app that holds the database's superuser can read nothing
// that opens the storage. The key is derived in memory from the workspace
// backup key (which reaches the helper only wrapped to its own key pair),
// and it and the storage's secret go to WAL-G in its environment only. They
// are not in the DesiredService, the container, Docker's config, the
// control server, a file or a test copy.
//
// Nothing is dropped silently: a file that cannot be sent stays in the
// spool and is tried again. Only a database no backup policy covers has its
// spooled files removed unsent.
package agent

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// DefaultWALSpoolRoot is where each database's spool folder is on the
// server. The database with id X gets DefaultWALSpoolRoot/X as
// proto.WALSpoolDir, and timeline T spools into DefaultWALSpoolRoot/X/T.
const DefaultWALSpoolRoot = "/var/lib/stackstead/walspool"

// WALGKeySize is a libsodium secretbox key's size.
const WALGKeySize = 32

// WALGKey derives a database's WAL-G key from the workspace backup key, in
// memory. Each database has its own, so one database's key opens nothing of
// another's.
func WALGKey(workspaceKey []byte, serviceID string) ([]byte, error) {
	if len(workspaceKey) == 0 {
		return nil, errors.New("no backup key")
	}
	return hkdf.Key(sha256.New, workspaceKey, nil, "stackstead wal-g v1 "+serviceID, WALGKeySize)
}

// WALGEnv is the environment WAL-G runs with to send one database's files:
// where to (the storage and the prefix), the storage's keys and the
// database's key. WALG.Push and WALG.Run write all but PATH and HOME to a
// settings file for the one run (#251); a one-off gets them in its secret file.
func WALGEnv(key []byte, storage proto.Repo, prefix, home string) ([]string, error) {
	if len(key) != WALGKeySize {
		return nil, fmt.Errorf("the WAL-G key must be %d bytes", WALGKeySize)
	}
	endpoint, s3prefix, err := walgS3(storage, prefix)
	if err != nil {
		return nil, err
	}
	region := storage.Region
	if region == "" {
		region = "us-east-1"
	}
	vars := [][2]string{
		{"PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"},
		{"HOME", home},
		{"WALG_S3_PREFIX", s3prefix},
		{"AWS_ENDPOINT", endpoint},
		{"AWS_REGION", region},
		{"AWS_S3_FORCE_PATH_STYLE", "true"},
		{"AWS_ACCESS_KEY_ID", storage.AccessKeyID},
		{"AWS_SECRET_ACCESS_KEY", storage.SecretKey},
		{"WALG_LIBSODIUM_KEY", hex.EncodeToString(key)},
		{"WALG_LIBSODIUM_KEY_TRANSFORM", "hex"},
		// A file already sent is never replaced by a different one.
		{"WALG_PREVENT_WAL_OVERWRITE", "true"},
		// One file at a time, and no looking for others beside it: the
		// spool is not a pg_wal folder.
		{"WALG_UPLOAD_CONCURRENCY", "1"},
	}
	env := make([]string, 0, len(vars))
	for _, kv := range vars {
		env = append(env, kv[0]+"="+kv[1])
	}
	return env, nil
}

// walgS3 turns a backup storage's restic address
// (s3:https://endpoint/bucket/base/stackstead/<workspace>) and a WAL prefix
// (stackstead/wal/<database>/<timeline>) into WAL-G's endpoint and
// s3://bucket/base/stackstead/wal/<database>/<timeline>.
func walgS3(storage proto.Repo, prefix string) (endpoint, s3prefix string, err error) {
	prefix = strings.Trim(prefix, "/")
	if prefix == "" || strings.Contains(prefix, "..") {
		return "", "", errors.New("no WAL prefix")
	}
	u, err := neturl.Parse(strings.TrimPrefix(storage.URL, "s3:"))
	if err != nil || !strings.HasPrefix(storage.URL, "s3:") || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", "", errors.New("the storage's address is not an S3 address")
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	// bucket, [base...], stackstead, <workspace>
	if len(segs) < 3 || segs[len(segs)-2] != "stackstead" || segs[0] == "" {
		return "", "", errors.New("the storage's address is not a Stackstead backup address")
	}
	parts := append([]string{segs[0]}, segs[1:len(segs)-2]...)
	parts = append(parts, prefix)
	return u.Scheme + "://" + u.Host, "s3://" + path.Join(parts...), nil
}

// spool is what the helper knows about one timeline's spool folder.
type spool struct {
	dir string
	// off: no backup policy covers the database; spooled files are removed.
	off bool
	// archive is where to send, when it could be read; err says why not.
	archive *proto.Archive
	err     error
	// was is where a spool kept without a place last sent to, and oldTL
	// marks an old timeline's: a drop from it names that place, never the
	// open generation (#995).
	was   string
	oldTL bool
}

// dropPrefix is the place a drop from s is said to be missing from: its
// place; else where it last was; else "-": no place known, which the
// control server puts on the newest generation of the timeline the drop was
// on, so an old timeline's gap never ends the current history (#1024).
func (s *spool) dropPrefix(key string) string {
	switch {
	case s.archive != nil:
		return s.archive.Prefix
	case s.was != "":
		return s.was
	}
	return "-"
}

// spoolRoot holds every database's spool folder on the server.
func (r *Reconciler) spoolRoot() string {
	if r.WALSpoolRoot == "" {
		return DefaultWALSpoolRoot
	}
	return r.WALSpoolRoot
}

// MakeSpoolDir is docker.MakeSpoolDir.
var MakeSpoolDir = docker.MakeSpoolDir

// writeArchives makes each sending database's spool folders, one per
// timeline listed, before any copy is started, and notes where each sends.
// What is no longer listed is removed: the folder of a database that was
// removed, moved or stopped sending, and a timeline no longer listed.
// heldAtCopy is the databases a deploy held when the caller copied d: one
// held then keeps its folder even if the switch has ended the hold since (#1942).
func (r *Reconciler) writeArchives(ctx context.Context, d proto.Desired, heldAtCopy map[string]bool) []error {
	root := r.spoolRoot()
	if len(d.Archives) == 0 {
		// Nothing sends: there is nothing to make, and no folder means
		// nothing left over to remove.
		if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
			r.setSpools(nil)
			return nil
		}
	}
	// Only root may look inside: each database sees its own folder alone.
	if err := os.MkdirAll(root, 0o700); err != nil {
		return []error{fmt.Errorf("could not make %s: %w", root, err)}
	}
	if err := os.Chmod(root, 0o700); err != nil {
		return []error{err}
	}
	var errs []error
	sends := false
	old := r.snapshotSpools()
	spools := map[string]*spool{}
	listed := map[string]map[string]bool{}
	for _, a := range d.Archives {
		if a.ServiceID == "" || strings.ContainsAny(a.ServiceID, `/\.`) || !proto.ValidTimeline(a.Timeline) {
			continue
		}
		if listed[a.ServiceID] == nil {
			listed[a.ServiceID] = map[string]bool{}
		}
		listed[a.ServiceID][a.Timeline] = true
		dir := filepath.Join(root, a.ServiceID, a.Timeline)
		if err := MakeSpoolDir(filepath.Join(root, a.ServiceID)); err != nil {
			errs = append(errs, fmt.Errorf("could not make where database %s spools its changes: %w", a.ServiceID, err))
			continue
		}
		if err := MakeSpoolDir(dir); err != nil {
			errs = append(errs, fmt.Errorf("could not make where database %s spools its changes: %w", a.ServiceID, err))
			continue
		}
		key := filepath.Join(a.ServiceID, a.Timeline)
		switch {
		case a.Keep:
			// A passing error on the control server: go on as before.
			if s, ok := old[key]; ok {
				spools[key] = s
			} else {
				spools[key] = &spool{dir: dir, err: errors.New("the control server could not say where to send")}
			}
		case a.Off:
			spools[key] = &spool{dir: dir, off: true}
		default:
			a := a
			s := &spool{dir: dir, archive: &a}
			if err := r.checkArchive(a); err != nil {
				s.archive, s.err = nil, err
				errs = append(errs, fmt.Errorf("database %s cannot send its changes: %w", a.ServiceID, err))
			}
			spools[key] = s
		}
		if s := spools[key]; s.archive != nil {
			sends = true
			r.notePlace(key, s.archive.Prefix)
		} else {
			// Listed again, even with no working place (Keep, a key that
			// won't open): its grace starts afresh if it is unlisted later.
			r.listedAgain(key)
		}
	}
	// A folder may hold changes not sent yet, so it goes only when nothing
	// can still need it (#941): its database is gone from this server, or
	// runs without keeping its changes (turned off on purpose). A database
	// that still keeps them but is missing from this list (a partial or
	// late list, an entry not made yet) keeps its folder; its changes wait
	// there and are sent once it is listed again. A timeline no longer
	// listed goes once it holds nothing unsent.
	//
	// A kept folder is never left unwatched (#995): it joins the spools as
	// one with nowhere to send yet, so the disk guard covers it (past its
	// limits its changes are dropped and the drop is recorded, as for any
	// spool), and sending reports that changes wait. The timeline a running
	// database writes to now is always kept, whatever the list says. An old
	// timeline whose changes have waited past OldTimelineGrace will never be
	// listed again (the control server lists an old one for an hour): its
	// changes are dropped and the drop recorded, so the gap is known.
	archiving := map[string]bool{}
	command := map[string]string{}
	for _, s := range d.Services {
		if slices.Contains(s.Command, proto.ArchiveOnFlag) {
			archiving[s.ID] = true
			command[s.ID] = strings.Join(s.Command, " ")
		}
	}
	current := func(svc, tl string) bool {
		return archiving[svc] && strings.Contains(command[svc], proto.WALSpoolPath(tl)+"/")
	}
	waiting := func(svc, tl, dir, why string, oldTL bool) {
		key := filepath.Join(svc, tl)
		if _, ok := spools[key]; ok {
			return
		}
		s := &spool{dir: dir, err: errors.New(why), oldTL: oldTL}
		if o := old[key]; o != nil {
			if o.archive != nil {
				s.was = o.archive.Prefix
			} else {
				s.was = o.was
			}
		}
		if s.was == "" {
			// After a restart nothing is in memory: the place kept on disk.
			r.spoolMu.Lock()
			s.was = r.send(key).Place
			r.spoolMu.Unlock()
		}
		spools[key] = s
	}
	now := r.now()
	svcs, _ := os.ReadDir(root)
	for _, s := range svcs {
		dir := filepath.Join(root, s.Name())
		timelines, ok := listed[s.Name()]
		// A database a deploy is starting is not listed until the deploy
		// switches (an app's first deploy starts its database before the
		// release step, minutes before the switch), yet its running container
		// is bound to this folder: removing it leaves the container with a
		// deleted folder it never sees again (#1939, #1750). The hold ends
		// with the switch, or when the deploy is given up.
		if !ok && !archiving[s.Name()] && !heldAtCopy[s.Name()] && !r.held(s.Name()) {
			_ = os.RemoveAll(dir)
			continue
		}
		awaitingSwitch := !ok && (heldAtCopy[s.Name()] || r.held(s.Name()))
		folders, _ := os.ReadDir(dir)
		for _, e := range folders {
			if timelines[e.Name()] {
				continue
			}
			tl := filepath.Join(dir, e.Name())
			switch {
			case !ok || current(s.Name(), e.Name()):
				// Still keeping its changes but not listed: they wait.
				waiting(s.Name(), e.Name(), tl, "the database keeps its changes, but the control server has not said where to send them", !current(s.Name(), e.Name()))
				// A database a deploy holds is not listed until the switch: that is
				// expected, so it is not said at every heal (#1942).
				if r.Logf != nil && hasSpooled(tl) && !awaitingSwitch {
					r.Logf("database %s keeps its changes but was not in the list of where to send them; its unsent changes are kept until it is", s.Name())
				}
			case !hasSpooled(tl):
				_ = os.RemoveAll(tl)
			default:
				// The grace counts from when the timeline was first seen unlisted,
				// and its place is the last it was told, both kept across restarts
				// (#1002).
				key := filepath.Join(s.Name(), e.Name())
				since, place := r.unlisted(key, now)
				if now.Sub(since) > OldTimelineGrace {
					prefix := place
					if o := old[key]; o != nil {
						if o.archive != nil {
							prefix = o.archive.Prefix
						} else if o.was != "" {
							prefix = o.was
						}
					}
					r.dropOldTimeline(key, tl, prefix, now)
					continue
				}
				waiting(s.Name(), e.Name(), tl, "an older timeline, no longer listed, still holds changes not sent", true)
			}
		}
	}
	r.setSpools(spools)
	if sends && r.WALG != nil {
		r.WALG.Fetch(ctx, r.Logf)
	}
	return errs
}

// OldTimelineGrace is how long an old timeline's unsent changes are kept
// once the control server no longer lists it (it lists one for an hour
// after the database leaves it), before they are dropped and the drop
// recorded (#995).
const OldTimelineGrace = 6 * time.Hour

// dropOldTimeline removes an old timeline's unsent changes and its folder,
// recording the drop as the disk guard does, so the gap is known. The drop
// names the old timeline's own place (prefix, or where it last sent): never
// "-", which the control server reads as the open generation and would end
// the database's current history for an old timeline's gap.
func (r *Reconciler) dropOldTimeline(key, dir, prefix string, now time.Time) {
	dropped := 0
	for _, f := range spooledFiles(dir) {
		if os.Remove(f) == nil {
			dropped++
		}
	}
	_ = os.RemoveAll(dir)
	r.spoolMu.Lock()
	w := r.send(key)
	if prefix == "" {
		prefix = w.Prefix
	}
	if prefix == "" {
		// Never told where it went: "-", which the control server puts on
		// this timeline's newest generation, never the current one (#1024).
		prefix = "-"
	}
	w.DroppedAt, w.Dropped, w.DroppedPrefix = now, dropped, prefix
	r.saveGuardLocked()
	r.spoolMu.Unlock()
	if r.Logf != nil {
		r.Logf("%d changes of an old timeline (%s) waited over %s with nowhere to go; they were removed, and the gap is recorded", dropped, key, OldTimelineGrace)
	}
}

// hasSpooled reports whether a spool folder, or any folder in it, holds a
// file: a change copied there and not sent yet (a .part being written counts).
func hasSpooled(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(_ string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// checkArchive checks that a's key opens and its storage is an S3 one, so
// a wrong setting is reported when it arrives, not first at a send.
func (r *Reconciler) checkArchive(a proto.Archive) error {
	key, err := r.archiveKey(a)
	if err != nil {
		return err
	}
	clear(key)
	_, _, err = walgS3(a.Repo, a.Prefix)
	return err
}

func (r *Reconciler) archiveKey(a proto.Archive) ([]byte, error) {
	wk, err := r.openBackupKey(a.Wrapped)
	if err != nil {
		return nil, err
	}
	return WALGKey(wk, a.ServiceID)
}

func (r *Reconciler) setSpools(s map[string]*spool) {
	r.spoolMu.Lock()
	r.spools = s
	r.spoolsSet = true
	r.spoolMu.Unlock()
}

func (r *Reconciler) snapshotSpools() map[string]*spool {
	r.spoolMu.Lock()
	defer r.spoolMu.Unlock()
	out := make(map[string]*spool, len(r.spools))
	for k, v := range r.spools {
		out[k] = v
	}
	return out
}

// SendSpooled sends every spooled file it can, oldest name first in each
// folder, and removes each only after WAL-G says the storage has it. A file
// that fails stops its folder until the next round; other folders go on.
// A database no policy covers has its spooled files removed unsent.
func (r *Reconciler) SendSpooled(ctx context.Context) []error {
	var errs []error
	spools := r.snapshotSpools()
	keys := make([]string, 0, len(spools))
	for k := range spools {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		s := spools[k]
		files := spooledFiles(s.dir)
		if len(files) == 0 {
			continue
		}
		if s.off {
			for _, f := range files {
				_ = os.Remove(f)
			}
			continue
		}
		if s.archive == nil {
			if s.err != nil {
				errs = append(errs, fmt.Errorf("%d changes wait in %s: %w", len(files), s.dir, s.err))
			}
			continue
		}
		if r.sendHeld(k, s.archive.Prefix) {
			// The disk guard dropped changes: nothing more goes to the
			// generation they were missing from (walguard.go).
			continue
		}
		push := r.WALPush
		if push == nil {
			if r.WALG == nil || !r.WALG.Ready() {
				if r.WALG != nil {
					r.WALG.Fetch(ctx, r.Logf)
				}
				errs = append(errs, fmt.Errorf("%d changes wait in %s: WAL-G is not ready yet", len(files), s.dir))
				continue
			}
			push = r.WALG.Push
		}
		key, err := r.archiveKey(*s.archive)
		if err != nil {
			errs = append(errs, fmt.Errorf("%d changes wait in %s: %w", len(files), s.dir, err))
			continue
		}
		home := os.TempDir()
		if r.WALG != nil && r.WALG.Dir != "" {
			home = r.WALG.Dir
		}
		env, err := WALGEnv(key, s.archive.Repo, s.archive.Prefix, home)
		clear(key)
		if err != nil {
			errs = append(errs, fmt.Errorf("%d changes wait in %s: %w", len(files), s.dir, err))
			continue
		}
		for _, f := range files {
			// The spooled copy keeps the WAL file's own time (cp -p), when
			// its last change was written: once sent, every second up to
			// then can be gone back to, and none after it is claimed.
			var finished time.Time
			if st, err := os.Stat(f); err == nil {
				finished = st.ModTime()
			}
			if err := push(ctx, env, f); err != nil {
				r.noteSend(k, s.archive.Prefix, "", time.Time{}, err)
				errs = append(errs, fmt.Errorf("could not send %s: %w", filepath.Base(f), err))
				break
			}
			r.noteSend(k, s.archive.Prefix, filepath.Base(f), finished, nil)
			if err := os.Remove(f); err != nil {
				errs = append(errs, err)
				break
			}
		}
	}
	return errs
}

// spooledFiles are the finished files in dir, oldest name first. A copy
// still being made has a dot name and is left alone.
func spooledFiles(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	slices.Sort(out)
	return out
}

// RunSender sends spooled files every interval until ctx ends, logging
// what waits at most once every ten minutes.
func (r *Reconciler) RunSender(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	var said time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		r.GuardSpools(ctx)
		if errs := r.SendSpooled(ctx); len(errs) > 0 && r.Logf != nil && time.Since(said) > 10*time.Minute {
			said = time.Now()
			r.Logf("Database changes wait to be sent: %v", errors.Join(errs...))
		}
	}
}

// WALGVersion is the WAL-G release databases send their changes with.
const WALGVersion = "3.0.10"

// walgSums are the SHA-256 checksums of the release's
// wal-g-pg-22.04-<amd64|aarch64>.tar.gz, as the owner pinned them (they
// match GitHub's recorded digests and the release's own .sha256 files).
var walgSums = map[string]string{
	"amd64": "5dac31ca337fda10a0e22cf722ee751cd64d4b972fb99fe3cedac1f73f5a2fa4",
	"arm64": "d1b720fc1f6f716939fbf29c32b755994dd96a9b374de03cdab607d036bfaea7",
}

// walgBinSums are the SHA-256 checksums of the binaries those archives
// hold, so a binary cut short (a full disk, a crash while writing) is found
// and fetched again.
var walgBinSums = map[string]string{
	"amd64": "ef16ca5fc079feab65c79cfdb75d80ce0d84622a3ab25b1fd2c8a3b9f1e0d9e5",
	"arm64": "b137200f2adef0787ac5b460d0c2be56be0284811bbb42f5f8819daa82058223",
}

// WALG keeps the pinned WAL-G binary in Dir on the server; only the helper
// runs it.
type WALG struct {
	Dir  string // on the server
	Arch string // amd64 or arm64; "" is this machine's
	// Get downloads a URL; nil uses HTTPS.
	Get func(ctx context.Context, url string) (io.ReadCloser, error)
	// Sums and BinSums replace the pinned checksums, for tests.
	Sums, BinSums map[string]string

	mu       sync.Mutex
	running  bool
	last     time.Time
	verified bool // the kept binary was checked since the helper started
}

// Bin is where the binary is kept.
func (w *WALG) Bin() string { return filepath.Join(w.Dir, "wal-g") }

// Ready reports whether the kept binary was checked against its pinned
// checksum since the helper started.
func (w *WALG) Ready() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.verified
}

// Push sends one file with wal-g wal-push, with env as its whole
// environment. It returns only once WAL-G has finished: nil means the
// storage has the file.
func (w *WALG) Push(ctx context.Context, env []string, file string) error {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cfg, plain, done, err := w.configFile(env)
	if err != nil {
		return err
	}
	defer done()
	cmd := exec.CommandContext(cctx, w.Bin(), "--config", cfg, "wal-push", file)
	cmd.Env = plain
	cmd.Dir = filepath.Dir(file)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 400 {
			msg = msg[len(msg)-400:]
		}
		return fmt.Errorf("%w: %s", err, msg)
	}
	return nil
}

// Run runs one WAL-G command on the server, with env as its whole
// environment, and gives what it wrote to stdout. A command that fails
// gives the end of what it wrote to stderr.
func (w *WALG) Run(ctx context.Context, env []string, args ...string) ([]byte, error) {
	cfg, plain, done, err := w.configFile(env)
	if err != nil {
		return nil, err
	}
	defer done()
	cmd := exec.CommandContext(ctx, w.Bin(), append([]string{"--config", cfg}, args...)...)
	cmd.Env = plain
	cmd.Dir = os.TempDir()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), fmt.Errorf("%w: %s", err, lastLine(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// configFile writes WAL-G's settings from env (the storage, its keys and
// the database's key) to a file only root can read, for one run, and gives
// its path, the environment left (PATH and HOME only) and a func that
// removes it. The key never rides in a process's environment, where a
// process listing of the server could show it (#251).
func (w *WALG) configFile(env []string) (path string, plain []string, done func(), err error) {
	m := map[string]string{}
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "PATH" || k == "HOME" {
			plain = append(plain, kv)
			continue
		}
		m[k] = v
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return "", nil, nil, err
	}
	defer clear(raw)
	dir := w.Dir
	if dir == "" {
		dir = os.TempDir()
	}
	f, err := os.CreateTemp(dir, ".walg-*.json")
	if err != nil {
		return "", nil, nil, fmt.Errorf("could not write WAL-G's settings: %w", err)
	}
	path = f.Name()
	done = func() { _ = os.Remove(path) }
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		done()
		return "", nil, nil, err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		done()
		return "", nil, nil, err
	}
	if err := f.Close(); err != nil {
		done()
		return "", nil, nil, err
	}
	return path, plain, done, nil
}

// lastLine is the last line of out that says something, at most 400 bytes.
func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	msg := storageWords(strings.TrimSpace(lines[len(lines)-1]))
	if len(msg) > 400 {
		msg = msg[len(msg)-400:]
	}
	return msg
}

// Fetch downloads WAL-G in the background unless it is there, at most once
// every ten minutes.
func (w *WALG) Fetch(ctx context.Context, logf func(string, ...any)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running || w.verified || time.Since(w.last) < 10*time.Minute {
		return
	}
	w.running, w.last = true, time.Now()
	go func() {
		defer func() { w.mu.Lock(); w.running = false; w.mu.Unlock() }()
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
		defer cancel()
		if err := w.Ensure(cctx); err != nil && logf != nil {
			logf("Databases cannot send their changes yet: %v", err)
		}
	}()
}

// Ensure downloads and unpacks WAL-G unless the binary kept is the pinned
// one. A download whose checksum is not the pinned one is refused and not
// kept; a kept binary that does not match (cut short) is replaced. Once it
// succeeds, the binary is Ready.
func (w *WALG) Ensure(ctx context.Context) error {
	err := w.ensure(ctx)
	if err == nil {
		w.mu.Lock()
		w.verified = true
		w.mu.Unlock()
	}
	return err
}

func (w *WALG) ensure(ctx context.Context) error {
	arch := w.Arch
	if arch == "" {
		arch = runtime.GOARCH
	}
	name, ok := map[string]string{"amd64": "amd64", "arm64": "aarch64"}[arch]
	if !ok {
		return fmt.Errorf("WAL-G is not offered for %s servers", arch)
	}
	sums := w.Sums
	if sums == nil {
		sums = walgSums
	}
	want := sums[arch]
	if want == "" {
		return fmt.Errorf("WAL-G %s's checksum for %s is not pinned in this version of Stackstead", WALGVersion, arch)
	}
	binSums := w.BinSums
	if binSums == nil {
		binSums = walgBinSums
	}
	wantBin := binSums[arch]
	if wantBin == "" {
		return fmt.Errorf("WAL-G %s's binary checksum for %s is not pinned in this version of Stackstead", WALGVersion, arch)
	}
	if kept, err := os.ReadFile(w.Bin()); err == nil {
		if sum := sha256.Sum256(kept); hex.EncodeToString(sum[:]) == wantBin {
			return nil
		}
		_ = os.Remove(w.Bin()) // cut short or changed: fetched again
	}
	file := "wal-g-pg-22.04-" + name
	url := "https://github.com/wal-g/wal-g/releases/download/v" + WALGVersion + "/" + file + ".tar.gz"
	get := w.Get
	if get == nil {
		get = httpGet
	}
	body, err := get(ctx, url)
	if err != nil {
		return fmt.Errorf("could not download WAL-G: %w", err)
	}
	defer func() { _ = body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(body, 200<<20))
	if err != nil {
		return fmt.Errorf("could not download WAL-G: %w", err)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != want {
		return errors.New("the WAL-G download does not match its pinned checksum, so it was not used")
	}
	bin, err := untarOne(raw, file)
	if err != nil {
		return fmt.Errorf("the WAL-G download could not be unpacked: %w", err)
	}
	if sum := sha256.Sum256(bin); hex.EncodeToString(sum[:]) != wantBin {
		return errors.New("the WAL-G binary does not match its pinned checksum, so it was not used")
	}
	if err := os.MkdirAll(w.Dir, 0o755); err != nil {
		return err
	}
	return writeSynced(w.Bin(), bin, 0o755)
}

// writeSynced writes path whole or not at all: a temporary file, flushed to
// disk, then renamed, then the folder flushed.
func writeSynced(path string, b []byte, mode os.FileMode) error {
	tmp := path + ".partial"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp, mode)
	}
	if werr != nil {
		_ = os.Remove(tmp)
		return werr
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if d, err := os.Open(filepath.Dir(path)); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// untarOne reads the binary from a .tar.gz: the file named name, or else
// the one regular file named wal-g*.
func untarOne(raw []byte, name string) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(zr)
	var other []byte
	others := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			if others == 1 {
				return other, nil
			}
			return nil, fmt.Errorf("%s is not in it", name)
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		base := path.Base(h.Name)
		if base == name {
			return io.ReadAll(io.LimitReader(tr, 300<<20))
		}
		if strings.HasPrefix(base, "wal-g") {
			others++
			if other, err = io.ReadAll(io.LimitReader(tr, 300<<20)); err != nil {
				return nil, err
			}
		}
	}
}

func httpGet(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, fmt.Errorf("%s answered %s", url, res.Status)
	}
	return res.Body, nil
}
