package update

// Starting an update (design section 7, steps 1 to 4), as the control
// server's service account: download every file of the offered version and
// check it against the signed manifest, check there is room, back
// Stackstead up, then write a request for the root one-shot. Nothing is
// stopped or changed until the request is written; any failure stops here
// and says why.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
)

// sentence is an error that is a whole sentence for the screen (capital
// letter and full stop), which Go's usual error style does not allow.
type sentence string

func (s sentence) Error() string { return string(s) }

// Errors, each a plain sentence for the screen.
var (
	ErrUpdateRunning error = sentence("An update is already running.")
	ErrNoRoom        error = sentence("There is not enough free disk for the update and its backup.")
	ErrNoBackup      error = sentence("There is no backup of Stackstead to go back to.")
	ErrBackupFailed  error = sentence("Stackstead could not be backed up, so the update did not start.")
	ErrBadFile       error = sentence("A downloaded file did not match the signed release, so the update did not start.")
	ErrNotOffered    error = sentence("That version is not the one on offer; check for updates first.")
)

// DeploysRunning is the refusal while n deploys are queued or running:
// updating restarts the control server, which would fail them (#1741).
func DeploysRunning(n int) error {
	if n == 1 {
		return deploysRunning("1 deploy is running or waiting for a choice. Update once it ends: updating restarts the control server, which would cut it short.")
	}
	return deploysRunning(fmt.Sprintf("%d deploys are running or waiting for a choice. Update once they end: updating restarts the control server, which would cut them short.", n))
}

// deploysRunning is DeploysRunning's refusal, told apart so the automatic
// window waits it out (#1753).
type deploysRunning string

func (s deploysRunning) Error() string { return string(s) }

// Default places, on a control server.
const (
	DefaultDir        = "/var/lib/stackstead/updates"
	DefaultRequestDir = "/var/lib/stackstead/update-requests"
)

// Request is what the root one-shot is asked to do.
type Request struct {
	Version   string    `json:"version"`
	From      string    `json:"from"`
	Dir       string    `json:"dir"`
	StartedBy string    `json:"startedBy"`
	At        time.Time `json:"at"`
}

// Progress is where a started update is, for the screen.
type Progress struct {
	Version string `json:"version"`
	Step    string `json:"step"` // downloading, backing up, updating, or "" when idle
	Error   string `json:"error"`
}

// Starter starts updates.
type Starter struct {
	Checker  *Checker
	Registry *actions.Registry
	// Dir holds downloads (a folder per version); RequestDir the request
	// the root one-shot watches for. DefaultDir and DefaultRequestDir when empty.
	Dir, RequestDir string
	// Backup backs Stackstead up now; it returns ErrNoBackup (or wraps
	// backups.ErrNoPlatformBackup through NoBackup) when none is set.
	Backup func(ctx context.Context) error
	// Recent reports a good backup in the last 15 minutes.
	Recent func(ctx context.Context) (bool, error)
	// NoBackup tells Backup's "nothing set up" error apart.
	NoBackup func(err error) bool
	// Free is the free disk at a path (FreeBytes when nil).
	Free func(path string) (int64, error)
	// Deploying counts the deploys queued, running or waiting: an update
	// restarts this server, which would cut them short (#1741). Nil counts none.
	Deploying func(ctx context.Context) (int, error)

	mu         sync.Mutex
	running    bool
	progress   Progress
	switchedAt time.Time
	// autoWaiting is why the automatic window, open now, has not started
	// the update (#1753); "" when it has nothing to wait for. autoSpent
	// names the window (its date and hour) that failed for another reason
	// than running deploys, so it is not tried again until the next.
	autoWaiting, autoSpent string
}

// Progress reports where the current or last start is.
func (s *Starter) Progress() Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progress
}

// Updating says whether an update is under way: a start running, or a
// switch the root one-shot took that may still restart this server. One it
// refused never restarts it, so it ends after switchWait, as Start's guard
// does (#1778).
func (s *Starter) Updating() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running || s.switchingLocked()
}

// switchingLocked is whether the one-shot is switching; s.mu is held.
func (s *Starter) switchingLocked() bool {
	return s.progress.Step == "updating" && s.progress.Error == "" && time.Since(s.switchedAt) < switchWait
}

func (s *Starter) step(v, step, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress = Progress{Version: v, Step: step, Error: msg}
}

func (s *Starter) dirs() (string, string) {
	d, r := s.Dir, s.RequestDir
	if d == "" {
		d = DefaultDir
	}
	if r == "" {
		r = DefaultRequestDir
	}
	return d, r
}

// switchWait is how long a handed-over update counts as running.
const switchWait = 15 * time.Minute

// RecentBackup is how fresh a backup must be to count for an update.
const RecentBackup = 15 * time.Minute

// Start updates to version, which must be the one on offer. Only an
// instance admin (or the system, for the automatic window) may start it.
func (s *Starter) Start(ctx context.Context, actor actions.Actor, version string, confirmNoBackup bool) (err error) {
	if !actor.InstanceAdmin {
		return actions.ErrForbidden
	}
	dir, reqDir := s.dirs()
	reqPath := filepath.Join(reqDir, "request.json")
	s.mu.Lock()
	// Refused while a start is under way, a request waits, or the one-shot
	// is switching (it took the request; this server restarts when done).
	// A switch the one-shot refused never restarts this server, so the guard
	// lapses after switchWait.
	switching := s.switchingLocked()
	if _, statErr := os.Stat(reqPath); s.running || switching || statErr == nil {
		s.mu.Unlock()
		return ErrUpdateRunning
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		if err != nil {
			s.step(version, "", err.Error())
		}
	}()

	st, err := s.Checker.State(ctx)
	if err != nil {
		return err
	}
	if st.Offer == nil || st.Offer.Version != version {
		return ErrNotOffered
	}
	if err := s.noDeploys(ctx); err != nil {
		return err
	}
	// 1. Download, and check every file against a manifest read again now.
	s.step(version, "downloading", "")
	src, err := s.Checker.source(ctx)
	if err != nil {
		return err
	}
	m, err := ReadManifest(ctx, src, version, s.Checker.Keys)
	if err != nil {
		return err
	}
	free := s.Free
	if free == nil {
		free = FreeBytes
	}
	var size int64
	for _, f := range m.Files {
		size += f.Size
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if n, err := free(dir); err == nil && n < 2*size+(512<<20) {
		return ErrNoRoom
	}
	vdir := filepath.Join(dir, version)
	_ = os.RemoveAll(vdir)
	if err := os.MkdirAll(vdir, 0o750); err != nil {
		return err
	}
	for _, f := range m.Files {
		b, err := src.Get(ctx, "releases/"+version+"/"+f.Name)
		if err != nil {
			return errUnreachable{err}
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != f.SHA256 || int64(len(b)) != f.Size || filepath.Base(f.Name) != f.Name {
			_ = os.RemoveAll(vdir)
			return ErrBadFile
		}
		if err := os.WriteFile(filepath.Join(vdir, f.Name), b, 0o640); err != nil {
			return err
		}
	}
	// The signed manifest goes along, for the root side to check again.
	for _, n := range []string{"manifest.json", "manifest.sig"} {
		b, err := src.Get(ctx, "releases/"+version+"/"+n)
		if err != nil {
			return errUnreachable{err}
		}
		if err := os.WriteFile(filepath.Join(vdir, n), b, 0o640); err != nil {
			return err
		}
	}
	// 3. Back up, unless a good backup is minutes old.
	s.step(version, "backing up", "")
	recent := false
	if s.Recent != nil {
		recent, _ = s.Recent(ctx)
	}
	if !recent && s.Backup != nil {
		if err := s.Backup(ctx); err != nil {
			noBackup := errors.Is(err, ErrNoBackup) || (s.NoBackup != nil && s.NoBackup(err))
			switch {
			case noBackup && !confirmNoBackup:
				return ErrNoBackup
			case !noBackup:
				return fmt.Errorf("%w %s", ErrBackupFailed, err.Error())
			}
		}
	}
	// 4. Hand over to the root one-shot. The download and backup take
	// minutes, so a deploy may have started meanwhile: count again (#1753).
	// Refused this late, the work is done once: the automatic window does
	// not wait it out, which would download and back up again.
	if err := s.noDeploys(ctx); err != nil {
		return sentence(err.Error())
	}
	if err := os.MkdirAll(reqDir, 0o770); err != nil {
		return err
	}
	req, _ := json.Marshal(Request{Version: version, From: s.Checker.Running, Dir: vdir, StartedBy: actor.Label, At: time.Now().UTC()})
	tmp := reqPath + ".tmp"
	if err := os.WriteFile(tmp, req, 0o640); err != nil {
		return err
	}
	if err := os.Rename(tmp, reqPath); err != nil {
		return err
	}
	s.step(version, "updating", "")
	s.mu.Lock()
	s.switchedAt = time.Now()
	s.mu.Unlock()
	raw, _ := json.Marshal(map[string]string{"from": s.Checker.Running, "to": version})
	_, err = s.Registry.Execute(context.WithoutCancel(ctx), "platform.update", actions.Call{Actor: actor, Input: raw})
	return err
}

// noDeploys refuses while deploys are queued, running or waiting (#1741).
func (s *Starter) noDeploys(ctx context.Context) error {
	if s.Deploying == nil {
		return nil
	}
	n, err := s.Deploying(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return DeploysRunning(n)
	}
	return nil
}

// registerStart adds platform.update, which records an update in Activity
// once its request is written (the work itself is Starter.Start).
func registerStart(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "platform.update", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(_ context.Context, _ pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ From, To string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{
				Summary: "Started updating the control server from " + in.From + " to " + in.To, TargetKind: "installation"}}, nil
		},
	})
}
