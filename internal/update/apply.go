package update

// The root one-shot (design section 7 step 5, and section 13 call 1):
// `stackstead-brain update-apply`, started by stackstead-update.path when a
// request appears. It trusts nothing the service account wrote: it copies
// the download into a root-only folder, verifies the signed manifest and
// every file there, and only then runs that release's own installer
// (`install-control.sh --upgrade`), which brings the database up to date,
// swaps the files and puts the old version back if the new one does not
// start. It writes how it ended for the control server to report.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Default places on a control server for the root side.
const (
	DefaultRootDir = "/var/lib/stackstead-update"
	// DefaultResultPath is in a folder only root writes (and all may read),
	// so root never writes where the service account could plant a link.
	DefaultResultPath = "/var/lib/stackstead-update-result/result.json"
)

// Result is how an update ended.
type Result struct {
	Version string    `json:"version"`
	From    string    `json:"from"`
	Outcome string    `json:"outcome"` // updated, undone, failed or refused
	Output  string    `json:"output"`  // the last lines the installer printed, or why it was refused
	At      time.Time `json:"at"`
}

// ApplyOptions are where Apply reads and writes, and how it runs the
// installer.
type ApplyOptions struct {
	DownloadsDir, RequestDir, RootDir, ResultPath string
	Keys                                          []ed25519.PublicKey
	// Running is the installed version (RunningVersion when nil): root
	// refuses anything not newer, even if we signed it.
	Running func() string
	// Run runs `sh <dir>/install-control.sh --upgrade --from <dir>`
	// (RunInstaller when nil).
	Run func(ctx context.Context, dir string) (string, error)
	// AfterCopy is for tests: called on the root copy before it is checked.
	AfterCopy func(dir string)
}

// RunningVersion asks the installed control server program, which only root
// can change, for its version.
func RunningVersion() string {
	out, err := exec.Command("/usr/local/bin/stackstead-brain", "version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// RunInstaller runs a release's installer from dir as an upgrade.
func RunInstaller(ctx context.Context, dir string) (string, error) {
	out, err := exec.CommandContext(ctx, "sh", filepath.Join(dir, "install-control.sh"), "--upgrade", "--from", dir).CombinedOutput()
	return string(out), err
}

// Apply carries out the waiting request, if there is one. It always removes
// the request, the download and the root copy, and writes the result (an
// empty Outcome means there was nothing to do).
func Apply(ctx context.Context, o ApplyOptions) Result {
	reqPath := filepath.Join(o.RequestDir, "request.json")
	b, err := os.ReadFile(reqPath)
	if err != nil {
		return Result{}
	}
	_ = os.Remove(reqPath)
	var req Request
	r := Result{At: time.Now().UTC()}
	refuse := func(why string) Result {
		r.Outcome, r.Output = "refused", why
		return r
	}
	// finish removes only root's own copy (the download is the service
	// account's to remove) and writes the result by rename in root's folder.
	finish := func(res Result) Result {
		if _, err := ParseVersion(req.Version); err == nil {
			_ = os.RemoveAll(filepath.Join(o.RootDir, req.Version))
		}
		res.At = time.Now().UTC()
		if wb, err := json.Marshal(res); err == nil {
			_ = writeByRename(o.ResultPath, wb)
		}
		return res
	}
	if err := json.Unmarshal(b, &req); err != nil {
		return finish(refuse("The update request could not be read."))
	}
	r.Version, r.From = req.Version, req.From
	want, err := ParseVersion(req.Version)
	if err != nil {
		return finish(refuse("The update request names no version."))
	}
	runningFn := o.Running
	if runningFn == nil {
		runningFn = RunningVersion
	}
	if running, err := ParseVersion(runningFn()); err != nil || !running.Less(want) {
		return finish(refuse(req.Version + " is not newer than the version running."))
	}
	if filepath.Clean(req.Dir) != filepath.Join(filepath.Clean(o.DownloadsDir), req.Version) {
		return finish(refuse("The update request points outside the downloads folder."))
	}
	if fi, err := os.Lstat(req.Dir); err != nil || !fi.IsDir() {
		return finish(refuse("The download is not a plain folder."))
	}
	// Copy into a folder only root can read, then check the copy.
	if err := os.MkdirAll(o.RootDir, 0o700); err != nil {
		return finish(refuse("The root-only folder could not be made: " + err.Error()))
	}
	dst := filepath.Join(o.RootDir, req.Version)
	_ = os.RemoveAll(dst)
	if err := copyFlat(req.Dir, dst); err != nil {
		return finish(refuse("The download could not be copied: " + err.Error()))
	}
	if o.AfterCopy != nil {
		o.AfterCopy(dst)
	}
	if why := verifyDir(dst, req.Version, o.Keys); why != "" {
		return finish(refuse(why))
	}
	run := o.Run
	if run == nil {
		run = RunInstaller
	}
	out, err := run(ctx, dst)
	r.Output = lastLines(out, 20)
	switch {
	case err == nil:
		r.Outcome = "updated"
	case strings.Contains(out, "was undone"):
		r.Outcome = "undone"
	default:
		r.Outcome = "failed"
	}
	return finish(r)
}

// verifyDir checks the signed manifest in dir and every file it lists, and
// that the installer is one of them. It returns why it is refused, or "".
func verifyDir(dir, version string, keys []ed25519.PublicKey) string {
	body, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return "The release has no manifest."
	}
	sig, err := os.ReadFile(filepath.Join(dir, "manifest.sig"))
	if err != nil || Verify(body, sig, keys) != nil {
		return "The release was not signed by Stackstead."
	}
	var m Manifest
	if err := json.Unmarshal(body, &m); err != nil || m.Version != version {
		return "The release's manifest is for another version."
	}
	hasInstaller := false
	for _, f := range m.Files {
		if filepath.Base(f.Name) != f.Name {
			return "The release names a file outside its folder."
		}
		fb, err := os.ReadFile(filepath.Join(dir, f.Name))
		if err != nil {
			return "The release is missing " + f.Name + "."
		}
		sum := sha256.Sum256(fb)
		if hex.EncodeToString(sum[:]) != f.SHA256 || int64(len(fb)) != f.Size {
			return f.Name + " does not match the signed release."
		}
		if f.Name == "install-control.sh" {
			hasInstaller = true
		}
	}
	if !hasInstaller {
		return "The signed release has no installer."
	}
	return ""
}

// copyFlat copies the regular files of src (not folders, not links) into a
// new folder dst, readable by root only.
func copyFlat(src, dst string) error {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	// src is opened as an os.Root, so no link in it can lead outside it.
	root, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		if fi, err := root.Lstat(e.Name()); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		in, err := root.Open(e.Name())
		if err != nil {
			return err
		}
		out, err := os.OpenFile(filepath.Join(dst, e.Name()), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			_ = in.Close()
			return err
		}
		_, err = io.Copy(out, in)
		_ = in.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// writeByRename writes b to a new file beside path and renames it over path,
// so a link planted at path is replaced, never followed.
func writeByRename(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".result-*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// ReadResult reads the result the one-shot left, or nil if there is none.
func ReadResult(path string) (*Result, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r Result
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// ReportResult records a finished update once (the file is root's, so it
// is remembered by its time, not removed): in Activity, and as the undone
// version (or none) for the screen and the automatic window. Then it
// removes the download, as the service account that made it.
func ReportResult(ctx context.Context, q db.Querier, path, downloadsDir string) error {
	r, err := ReadResult(path)
	if err != nil || r == nil || r.Outcome == "" {
		return err
	}
	var reported *time.Time
	if err := q.QueryRow(ctx, `select update_reported_at from instance where id = 1`).Scan(&reported); err != nil {
		return err
	}
	// PostgreSQL keeps microseconds: compare (and store) at that precision,
	// or a result would always look newer than when it was reported.
	at := r.At.Truncate(time.Microsecond)
	if reported != nil && !at.After(*reported) {
		return nil
	}
	summary := map[string]string{
		"updated": "Updated the control server from " + r.From + " to " + r.Version,
		"undone":  r.Version + " did not start, so the control server went back to " + r.From + " by itself",
		"failed":  "The update to " + r.Version + " did not finish; " + r.From + " is still running",
		"refused": "The update to " + r.Version + " was refused: " + r.Output,
	}[r.Outcome]
	undone := ""
	if r.Outcome == "undone" {
		undone = r.Version
	}
	last, _ := json.Marshal(r)
	if _, err := q.Exec(ctx, `update instance set update_undone = $1, update_offer = case when $2 then null else update_offer end,
		update_reported_at = $3, update_last = $4 where id = 1`, undone, r.Outcome == "updated", at, last); err != nil {
		return err
	}
	if err := activity.Insert(ctx, q, activity.Entry{ActorKind: "system", ActorLabel: "Stackstead", Action: "platform.update.result",
		TargetKind: "installation", Summary: summary, Detail: map[string]any{"version": r.Version, "from": r.From, "outcome": r.Outcome, "output": r.Output}}); err != nil {
		return err
	}
	if _, err := ParseVersion(r.Version); err == nil && downloadsDir != "" {
		_ = os.RemoveAll(filepath.Join(downloadsDir, r.Version))
	}
	return nil
}

// WatchResults reports a finished update as soon as its result appears.
// The installer restarts the control server before the one-shot writes the
// result, so reading it only at start would always be one update late; the
// time guard in ReportResult keeps each result to one report.
func WatchResults(ctx context.Context, q db.Querier, path, downloadsDir string, every time.Duration, logf func(string, ...any)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := ReportResult(ctx, q, path, downloadsDir); err != nil && logf != nil {
			logf("update: could not report the last update: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
