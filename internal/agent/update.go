// The helper updating itself: the control server sends a version with its
// address and SHA-256; the helper downloads it over its pinned connection,
// checks it, keeps the version it had, swaps them and restarts. A new version
// that cannot reach the control server within 3 minutes puts the old one back.
package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ExitRestart is the exit code that asks systemd to start the helper again
// (its unit restarts on failure).
const ExitRestart = 75

// TrialPeriod is how long a new version has to reach the control server.
const TrialPeriod = 3 * time.Minute

// ErrRestart asks the caller to exit with ExitRestart.
var ErrRestart = errors.New("the helper is restarting to finish an update")

// Updater replaces the helper's own executable.
type Updater struct {
	BinPath string
	HTTP    *http.Client
	// Held, when set, says why the helper must keep its version now: an
	// update or a going back in the middle of a move could leave a helper
	// that knows nothing of it (#1408 item 6). Empty when it may change.
	Held func() string
}

// Install downloads the version, checks it, and puts it in place, keeping
// the current one as .previous.
func (u Updater) Install(ctx context.Context, up proto.Update) error {
	if why := u.held(); why != "" {
		return errors.New(why)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, up.URL, nil)
	if err != nil {
		return err
	}
	hc := u.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("could not download %s: %w", up.Version, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("could not download %s: the control server answered %s", up.Version, res.Status)
	}
	next := u.BinPath + ".new"
	f, err := os.OpenFile(next, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, 200<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(next)
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != up.SHA256 {
		_ = os.Remove(next)
		return fmt.Errorf("the download of %s does not match its checksum; nothing was changed", up.Version)
	}
	_ = os.Remove(u.BinPath + ".previous")
	if err := os.Rename(u.BinPath, u.BinPath+".previous"); err != nil {
		_ = os.Remove(next)
		return err
	}
	if err := os.Rename(next, u.BinPath); err != nil {
		_ = os.Rename(u.BinPath+".previous", u.BinPath)
		return err
	}
	return nil
}

// OnTrial reports whether this version just replaced another and has not
// yet reached the control server.
func (u Updater) OnTrial() bool {
	_, err := os.Stat(u.BinPath + ".previous")
	return err == nil
}

// Restore puts the previous version back, unless the helper is held.
func (u Updater) Restore() error {
	if why := u.held(); why != "" {
		return errors.New(why)
	}
	return os.Rename(u.BinPath+".previous", u.BinPath)
}

func (u Updater) held() string {
	if u.Held == nil {
		return ""
	}
	return u.Held()
}

// Confirm keeps this version: it reached the control server.
func (u Updater) Confirm() { _ = os.Remove(u.BinPath + ".previous") }
