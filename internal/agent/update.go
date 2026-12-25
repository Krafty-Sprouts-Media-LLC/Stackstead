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
	// Busy, when set, says why a new version should wait a while: a backup
	// runs, which the restart would cut short (#2234). It never holds a going
	// back.
	Busy func() string
}

// Install downloads the version, checks it, and puts it in place, keeping
// the current one as .previous.
func (u Updater) Install(ctx context.Context, up proto.Update) error {
	if why := u.held(); why != "" {
		return &HeldError{Why: why}
	}
	if u.Busy != nil {
		if why := u.Busy(); why != "" {
			return &HeldError{Why: why}
		}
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
	// A move may have begun during the download (review of #1598).
	if why := u.held(); why != "" {
		_ = os.Remove(next)
		return &HeldError{Why: why}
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
		return &HeldError{Why: why}
	}
	return os.Rename(u.BinPath+".previous", u.BinPath)
}

// HeldError is an update or a going back refused while the helper is held.
type HeldError struct{ Why string }

func (e *HeldError) Error() string { return e.Why }

func (u Updater) held() string {
	if u.Held == nil {
		return ""
	}
	return u.Held()
}

// Confirm keeps this version: it reached the control server.
func (u Updater) Confirm() { _ = os.Remove(u.BinPath + ".previous") }

// trialRetry is how often a version on trial that was held from going
// back tries again.
var trialRetry = time.Minute

// watchTrial watches a version on trial: it stays once it reaches the
// control server (connected); if it has not within period, the previous
// version comes back, and true asks the caller to restart. While the helper
// is held, going back waits and is tried again every retry, until it
// connects, the hold ends, or ctx ends (review of #1598).
func (u Updater) watchTrial(ctx context.Context, connected <-chan struct{}, period, retry time.Duration, logf func(string, ...any)) bool {
	select {
	case <-connected:
		u.Confirm()
		logf("The updated helper reached the control server; it stays.")
		return false
	case <-time.After(period):
	case <-ctx.Done():
		return false
	}
	logf("The updated helper could not reach the control server within %s; going back to the previous version.", period)
	said := false
	for {
		select {
		case <-connected: // it may have connected as the hold ended
			u.Confirm()
			logf("The updated helper reached the control server; it stays.")
			return false
		default:
		}
		err := u.Restore()
		if err == nil {
			return true
		}
		if !said {
			logf("Could not go back to the previous version yet: %v", err)
			said = true
		}
		select {
		case <-connected:
			u.Confirm()
			logf("The updated helper reached the control server; it stays.")
			return false
		case <-time.After(retry):
		case <-ctx.Done():
			return false
		}
	}
}
