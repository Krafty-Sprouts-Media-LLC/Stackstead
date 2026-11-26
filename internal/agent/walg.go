// Sending a PostgreSQL database's changes off the server as they happen
// (Phase 9 point-in-time, design 5.1). PostgreSQL's archive_command runs
// WAL-G inside the database's container; WAL-G reads its storage settings
// and its key from walg.env, which this file writes into a memory-only
// (tmpfs) folder on the server that is given to the container read-only.
//
// The key never leaves the helper in plain form anywhere else: it is not in
// the DesiredService, the container's environment, Docker's config, the
// control server or a test copy. It is derived in memory from the workspace
// backup key (which reaches the helper only wrapped to its own key pair).
//
// After a server restart the memory-only folder is empty, so sending fails
// (PostgreSQL keeps the files and tries again) until the helper writes the
// file again as it heals. It never sends nothing silently: only a database
// no backup policy covers gets the file that reports each change done.
package agent

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// DefaultWALGRunRoot is where each database's memory-only folder is on the
// server: /run is a tmpfs on every systemd server. The database with id X
// gets DefaultWALGRunRoot/X as proto.WALGEnvDir, and timeline T's file is
// DefaultWALGRunRoot/X/T/walg.env (proto.WALGEnvFile).
const DefaultWALGRunRoot = "/run/stackstead/walg"

// walgEnvName is the file's name in a timeline's folder.
const walgEnvName = "walg.env"

// postgresUID is the postgres user in the official Debian PostgreSQL images
// (and pgvector's, built on them): archive_command runs as it, so the file
// is its own, readable only by it.
const postgresUID = 999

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

// WriteWALGEnv writes WAL-G's settings and key to dir/walg.env, readable
// only by the database's postgres user (mode 0400). dir must be on a
// memory-only file system: a key file on a disk is refused.
func WriteWALGEnv(dir string, key []byte, storage proto.Repo, prefix string) error {
	if len(key) != WALGKeySize {
		return fmt.Errorf("the WAL-G key must be %d bytes", WALGKeySize)
	}
	body, err := walgEnv(key, storage, prefix)
	if err != nil {
		return err
	}
	return writeWALGFile(dir, body)
}

// WriteWALGOff writes the file for a database no backup policy covers:
// archive_command reports each change done without sending it, so changes
// do not pile up on the database's disk. There is nothing to go back to.
func WriteWALGOff(dir string) error {
	return writeWALGFile(dir, []byte("# Written by the Stackstead helper: no backup policy covers this database, so its changes are not kept.\nexit 0\n"))
}

// RemoveWALGEnv removes the file, so sending fails (and says so) rather than
// sending with settings that are no longer right.
func RemoveWALGEnv(dir string) error {
	err := os.Remove(filepath.Join(dir, walgEnvName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// onTmpfs reports whether dir is on a memory-only file system; tests
// replace it.
var onTmpfs = isTmpfs

func writeWALGFile(dir string, body []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ok, err := onTmpfs(dir)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s is not on a memory-only file system, so the WAL-G key is not written there", dir)
	}
	file := filepath.Join(dir, walgEnvName)
	if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, body) {
		return nil
	}
	tmp := filepath.Join(dir, "."+walgEnvName+".new")
	_ = os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
	if err != nil {
		return err
	}
	_, werr := f.Write(body)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil && os.Geteuid() == 0 {
		werr = os.Chown(tmp, postgresUID, postgresUID)
	}
	if werr == nil {
		werr = os.Chmod(tmp, 0o400) // whatever the umask was
	}
	if werr != nil {
		_ = os.Remove(tmp)
		return werr
	}
	return os.Rename(tmp, file)
}

// walgEnv is the file's text: shell exports, each value single-quoted.
func walgEnv(key []byte, storage proto.Repo, prefix string) ([]byte, error) {
	endpoint, s3prefix, err := walgS3(storage, prefix)
	if err != nil {
		return nil, err
	}
	region := storage.Region
	if region == "" {
		region = "us-east-1"
	}
	var b strings.Builder
	b.WriteString("# Written by the Stackstead helper. It lives in memory only; do not copy it.\n")
	b.WriteString("export PATH=" + shQuote(proto.WALGBinDir) + `:"$PATH"` + "\n")
	for _, kv := range [][2]string{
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
	} {
		b.WriteString("export " + kv[0] + "=" + shQuote(kv[1]) + "\n")
	}
	return []byte(b.String()), nil
}

// walgS3 turns a backup storage's restic address
// (s3:https://endpoint/bucket/base/stackstead/<workspace>) and a WAL prefix
// (stackstead/wal/<database>/<generation>) into WAL-G's endpoint and
// s3://bucket/base/stackstead/wal/<database>/<generation>.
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

// shQuote single-quotes s for sh.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// walgRoot holds every database's memory-only folder on the server.
func (r *Reconciler) walgRoot() string {
	if r.WALGRunRoot == "" {
		return DefaultWALGRunRoot
	}
	return r.WALGRunRoot
}

// walgDir is a database's memory-only folder on the server.
func (r *Reconciler) walgDir(serviceID string) string {
	return filepath.Join(r.walgRoot(), serviceID)
}

// writeArchives writes each sending database's key files, one per timeline
// listed, before any copy is started. A file that cannot be written is
// removed, so its sending fails and says so, never a silent gap; so is the
// file of a timeline no longer listed for a listed database.
func (r *Reconciler) writeArchives(ctx context.Context, d proto.Desired) []error {
	var errs []error
	sends := false
	listed := map[string]map[string]bool{}
	root := r.walgRoot()
	if len(d.Archives) == 0 {
		// Nothing sends: there is nothing to write, and no folder means
		// nothing left over to remove.
		if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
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
	for _, a := range d.Archives {
		if a.ServiceID == "" || strings.ContainsAny(a.ServiceID, `/\.`) || !proto.ValidTimeline(a.Timeline) {
			continue
		}
		if listed[a.ServiceID] == nil {
			listed[a.ServiceID] = map[string]bool{}
		}
		listed[a.ServiceID][a.Timeline] = true
		if a.Keep {
			continue // a passing error on the control server: the file stays
		}
		dir := filepath.Join(r.walgDir(a.ServiceID), a.Timeline)
		var err error
		if a.Off {
			err = WriteWALGOff(dir)
		} else {
			sends = true
			err = r.writeArchive(dir, a)
		}
		if err != nil {
			_ = RemoveWALGEnv(dir)
			errs = append(errs, fmt.Errorf("could not write where database %s sends its changes: %w", a.ServiceID, err))
		}
	}
	// What is no longer listed goes: a timeline's file, and the folder of a
	// database that was removed, moved or stopped sending.
	svcs, _ := os.ReadDir(root)
	for _, s := range svcs {
		timelines, ok := listed[s.Name()]
		if !ok {
			_ = os.RemoveAll(filepath.Join(root, s.Name()))
			continue
		}
		old, _ := os.ReadDir(filepath.Join(root, s.Name()))
		for _, e := range old {
			if e.IsDir() && !timelines[e.Name()] {
				_ = os.RemoveAll(filepath.Join(root, s.Name(), e.Name()))
			}
		}
	}
	if sends && r.WALG != nil {
		r.WALG.Fetch(ctx, r.Logf)
	}
	return errs
}

func (r *Reconciler) writeArchive(dir string, a proto.Archive) error {
	wk, err := r.openBackupKey(a.Wrapped)
	if err != nil {
		return err
	}
	key, err := WALGKey(wk, a.ServiceID)
	if err != nil {
		return err
	}
	defer clear(key)
	return WriteWALGEnv(dir, key, a.Repo, a.Prefix)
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

// WALG keeps the pinned WAL-G binary in Dir, which is given read-only to
// databases that send their changes (as proto.WALGBinDir).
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
		err := w.Ensure(cctx)
		if err != nil && logf != nil {
			logf("Databases cannot send their changes yet: %v", err)
		}
		w.mu.Lock()
		w.verified = err == nil
		w.mu.Unlock()
	}()
}

// Ensure downloads and unpacks WAL-G unless the binary kept is the pinned
// one. A download whose checksum is not the pinned one is refused and not
// kept; a kept binary that does not match (cut short) is replaced.
func (w *WALG) Ensure(ctx context.Context) error {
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
