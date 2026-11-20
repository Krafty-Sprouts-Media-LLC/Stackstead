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
	DefaultRootDir    = "/var/lib/stackstead-update"
	DefaultResultPath = "/var/lib/stackstead/update-result.json"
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
	// Run runs `sh <dir>/install-control.sh --upgrade --from <dir>`
	// (RunInstaller when nil).
	Run func(ctx context.Context, dir string) (string, error)
	// AfterCopy is for tests: called on the root copy before it is checked.
	AfterCopy func(dir string)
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
	finish := func(res Result) Result {
		if req.Dir != "" && filepath.Dir(filepath.Clean(req.Dir)) == filepath.Clean(o.DownloadsDir) {
			_ = os.RemoveAll(req.Dir)
		}
		if req.Version != "" {
			_ = os.RemoveAll(filepath.Join(o.RootDir, filepath.Base(req.Version)))
		}
		res.At = time.Now().UTC()
		if wb, err := json.Marshal(res); err == nil {
			_ = os.WriteFile(o.ResultPath, wb, 0o644)
		}
		return res
	}
	if err := json.Unmarshal(b, &req); err != nil {
		return finish(refuse("The update request could not be read."))
	}
	r.Version, r.From = req.Version, req.From
	if _, err := ParseVersion(req.Version); err != nil {
		return finish(refuse("The update request names no version."))
	}
	if filepath.Clean(req.Dir) != filepath.Join(filepath.Clean(o.DownloadsDir), req.Version) {
		return finish(refuse("The update request points outside the downloads folder."))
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
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		in, err := os.Open(filepath.Join(src, e.Name()))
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

// ReportResult records a finished update once: in Activity, and as the
// undone version (or none) for the screen and the automatic window. The
// file is removed after.
func ReportResult(ctx context.Context, q db.Querier, path string) error {
	r, err := ReadResult(path)
	if err != nil || r == nil || r.Outcome == "" {
		return err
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
	if _, err := q.Exec(ctx, `update instance set update_undone = $1, update_offer = case when $2 then null else update_offer end where id = 1`,
		undone, r.Outcome == "updated"); err != nil {
		return err
	}
	if err := activity.Insert(ctx, q, activity.Entry{ActorKind: "system", ActorLabel: "Stackstead", Action: "platform.update.result",
		TargetKind: "installation", Summary: summary, Detail: map[string]any{"version": r.Version, "from": r.From, "outcome": r.Outcome, "output": r.Output}}); err != nil {
		return err
	}
	return os.Remove(path)
}
