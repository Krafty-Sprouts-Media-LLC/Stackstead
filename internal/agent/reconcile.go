// The desired state: what this server should run, saved to disk before the
// helper acts on it, and healed towards every few seconds whether or not the
// control server is reachable. Copies are named after their version (a hash
// of their spec), so the helper can tell current copies from old ones alone.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Files the reconciler keeps in the state directory.
const (
	desiredFile = "desired.json"
	imagesFile  = "images.json"
	madeFile    = "made.json" // images built or copied here, and when
	// ownDigestsFile is digests seen under Stackstead's names (#845).
	ownDigestsFile = "own-digests.json"
	foreignFile    = "foreign-images.json"
	runsFile       = "jobruns.json"
)

// DefaultJobTimeout stops a scheduled run that sets no timeout of its own.
const DefaultJobTimeout = time.Hour

// Driver is what the reconciler needs from Docker (internal/agent/docker).
type Driver interface {
	Pull(ctx context.Context, image string, auth *proto.RegistryAuth) error
	EnsureNetwork(ctx context.Context, name string, labels map[string]string) error
	EnsureVolume(ctx context.Context, name string, labels map[string]string) error
	Start(ctx context.Context, s proto.DesiredService, name string) (string, error)
	Stop(ctx context.Context, id string, grace time.Duration) error
	// Restart stops a copy (waiting up to grace) and starts the same
	// container again, keeping its files.
	Restart(ctx context.Context, id string, grace time.Duration) error
	Remove(ctx context.Context, id string) error
	List(ctx context.Context, serviceID string) ([]proto.ContainerState, error)
	Exec(ctx context.Context, image string, s proto.DesiredService, cmd []string, timeout time.Duration) (string, int, error)
	RemoveImage(ctx context.Context, image string) error
	Usage(ctx context.Context, id string) (float64, int64, error)
	Stats(ctx context.Context, id string) (proto.ContainerStats, error)
	Health(ctx context.Context, id string, hc proto.HealthCheck, timeout time.Duration) error
	Listening(ctx context.Context, id string) ([]int, error)
	Address(ctx context.Context, id string) (string, error)
	Logs(ctx context.Context, id string, since time.Time, follow bool) (<-chan proto.LogLine, error)
}

// ProxyApplier loads web proxy routes (the Caddy manager, proxy.go).
type ProxyApplier interface {
	Apply(ctx context.Context, c proto.ProxyConfig) error
}

// ProxyRestarter is implemented by a proxy that can be restarted on request.
type ProxyRestarter interface {
	Restart(ctx context.Context) error
}

// ProxyReporter is implemented by a proxy that can say how it is doing.
type ProxyReporter interface {
	State(ctx context.Context) (ok bool, version string, certs []proto.CertState)
}

// Reconciler keeps the server's containers matching the desired state.
type Reconciler struct {
	Driver   Driver
	StateDir string
	// SystemRoot is the top of the server's own files, measured with the disk
	// (#2524); empty measures none of them.
	SystemRoot string
	Proxy      ProxyApplier // optional
	Builder    *Builder     // optional: the builder container image builds run in
	// PreviewBuilder, optional, builds pull requests' previews (#1306),
	// and nothing else: a preview build never runs in Builder.
	PreviewBuilder *Builder
	// WallsLost, optional, reports that a preview's firewall rules are gone
	// (agent.Walls.Lost); Loop heals at once when they are.
	WallsLost func(ctx context.Context) bool
	// SendFrame sends binary frames to the control server and Streams takes
	// the ones it sends: images copied between servers ride on them.
	SendFrame func(id uint32, p []byte) error
	Streams   *Streams
	// FilesFlow keeps Files downloads to the control server's window (#1078).
	FilesFlow *FilesFlow
	// SnapshotRoot is where database snapshots are kept (SnapshotRoot when empty).
	SnapshotRoot string
	// LogRoot is where services' output is kept (LogRoot when empty).
	LogRoot string
	// Logs is the kept output, which log search jobs read; Run sets it.
	Logs *LogStore
	// Restic runs backup jobs (backup.go); nil when Docker is not available.
	Restic *Restic
	// WALG keeps the WAL-G binary the helper sends databases' spooled
	// changes with (walg.go); nil when Docker is not available.
	WALG *WALG
	// WALSpoolRoot is where databases' spool folders are
	// (DefaultWALSpoolRoot when empty).
	WALSpoolRoot string
	// WALPush sends one spooled file; nil uses WALG.Push. Tests replace it.
	WALPush func(ctx context.Context, env []string, file string) error
	// WALGRun runs one other WAL-G command on the server (listing and
	// removing base backups); nil uses WALG.Run. Tests replace it.
	WALGRun func(ctx context.Context, env []string, args ...string) ([]byte, error)
	// PutMap writes the bucket's map after a backup (#1097); nil uses
	// bucketrules.PutFiles. Tests replace it.
	PutMap func(ctx context.Context, repo proto.Repo, files []proto.BucketFile) error

	// WALDiskUsed is how full the disk the spool and the databases' data
	// are on is, 0 to 1; nil measures where the spool is. PGArchive is what
	// PostgreSQL says about copying its changes; nil asks it in the
	// database's container. Tests replace them.
	WALDiskUsed func() (float64, error)
	PGArchive   func(ctx context.Context, serviceID string) (PGArchive, error)

	spoolMu sync.Mutex
	spools  map[string]*spool
	sends   map[string]*walSend // by spool key, kept across desired states
	// spoolsSet: the spools were set by a desired state since this helper
	// started; until then a missing spool says nothing (#1024 review).
	spoolsSet bool
	finals    []proto.PeakFinal // runs' last peaks, until a sample sends them (#1795)
	// OOM finds out-of-memory kills for each sample (#306); nil: none.
	OOM *OOMWatch
	// DiskFree is the free space where Docker keeps volumes; nil measures
	// the system disk.
	DiskFree func() (int64, error)
	Now      func() time.Time
	Logf     func(string, ...any)

	heal sync.Mutex // one Apply or Heal at a time

	sftpOnce sync.Once
	sftp     *sftpKeeper // SFTP containers' followers and events (sftp.go)

	disk diskMeasure // the last measure of what fills the disk (#845)

	mu sync.Mutex
	// dockerDown is Docker's error when its last listing failed at once (#1961).
	dockerDown string
	desired    proto.Desired
	applied    int64                // the desired revision last applied in full (proxy included)
	appliedCh  chan struct{}        // closed, and replaced, each time a revision is applied
	holds      map[string]hold      // service id -> the deploy that holds it
	images     map[string]bool      // every image a desired version used
	made       map[string]time.Time // images built or copied here, and when
	madeMu     sync.Mutex           // held while an image is added to made and saved
	// leaving are parts this server no longer runs, as they last ran, for how
	// they are stopped. In memory only.
	leaving map[string]proto.DesiredService
	foreign map[string]bool      // images on the server before Stackstead first used them
	pulled  map[string]time.Time // images pulled lately, for a deploy on its way (not saved)
	// ownDigests are digest references seen on images under names
	// Stackstead tracks: once such an image loses its name, it is still
	// known to be Stackstead's (#845).
	ownDigests    map[string]bool
	cancels       map[string]context.CancelCauseFunc // running jobs a JobCancel can stop
	runs          []proto.JobRun                     // scheduled runs not yet reported
	running       map[string]bool                    // scheduled jobs running now
	checked       map[string]time.Time               // scheduled jobs: last time due runs were looked for
	runsOut       chan struct{}                      // a new run is waiting to be reported
	deaths        []proto.Death                      // copies that died, not yet reported
	stopped       []proto.StoppedCopy                // last lines of copies that stopped, not yet reported (#960)
	restarts      map[string]int                     // running copies: Docker's restart count at the last look
	began         time.Time                          // when this helper started: a copy made since then has no restarts it already reported
	exits         map[string][]exitInfo              // copies: how each ended lately, oldest first, from Docker's events
	ownStops      map[string]bool                    // copies Stackstead stopped on purpose, not yet removed (#1052)
	io            map[string]ioMark                  // running copies: byte totals at the last sample
	ownContainers []proto.OwnPart                    // the proxy's and the builder's use at the last Containers reading (#781)
	copies        int                                // copies running at the last Containers reading
	dockerFound   dockerFound                        // Docker's processes, found once and kept (#781)
	dbRead        time.Time                          // when databases' own numbers were last read
	dbMarks       map[string]dbMark                  // database service id -> its counters at the last read

	backupSlot  chan struct{} // one backup, forget, restore or removal at a time
	restoreSlot chan struct{} // one restore to a second at a time, beside the backups

	// The quiet time of a move this server is leaving (movelease.go).
	// leaseMu is held through each of its steps; quiet (parts kept
	// stopped), leaseView and ended are under mu.
	leaseMu   sync.Mutex
	lease     *moveLease
	quiet     map[string]bool
	leaseView *leaseView
	// importHeld are MariaDB/MySQL parts held stopped after a conversion
	// copied their data (importhold.go), under mu.
	importHeld map[string]bool
	ended      leaseEnded
	endedPast  []leaseEnded // earlier ended moves, newest first, under leaseMu
	// healAfterUndo asks for a heal once leaseMu is let go (#1397 item 4).
	healAfterUndo bool
	// leaseDamaged is why the lease on disk could not be read, and
	// damagedHeld the parts kept stopped for it until a move's undo or
	// "move end" (movedamaged.go), both under mu; nil held until the first
	// heal has looked.
	leaseDamaged string
	damagedHeld  map[string]bool
	// damagedEnded is when "move end" cleared a damaged record, under
	// leaseMu (zero: never).
	damagedEnded time.Time
	// MotdPath is where the helper's own words about a waiting move go,
	// for whoever logs in (DefaultMotdPath when empty).
	MotdPath string
	// TelegramURL is Telegram's API (https://api.telegram.org when empty).
	TelegramURL string

	// RestoreDisk, when set, gives the free and total bytes of the disk a
	// volume is on (tests); otherwise the volume's folder is measured.
	RestoreDisk func(ctx context.Context, volume string) (free, total uint64, err error)
}

// NewReconciler loads the saved desired state, images and unreported runs.
func NewReconciler(d Driver, stateDir string) (*Reconciler, error) {
	r := &Reconciler{
		Driver: d, StateDir: stateDir, Now: time.Now, Logf: func(string, ...any) {}, began: time.Now(),
		holds: map[string]hold{}, images: map[string]bool{}, made: map[string]time.Time{}, running: map[string]bool{},
		checked: map[string]time.Time{}, runsOut: make(chan struct{}, 1), appliedCh: make(chan struct{}),
		restarts: map[string]int{}, io: map[string]ioMark{}, ownDigests: map[string]bool{},
		backupSlot: make(chan struct{}, 1), restoreSlot: make(chan struct{}, 1),
	}
	var imgs, foreign, digests []string
	for name, v := range map[string]any{desiredFile: &r.desired, imagesFile: &imgs, runsFile: &r.runs, madeFile: &r.made, foreignFile: &foreign, ownDigestsFile: &digests} {
		err := loadJSON(filepath.Join(stateDir, name), v)
		if errors.Is(err, errDamaged) && (name == madeFile || name == imagesFile || name == ownDigestsFile) {
			// These only say which images the clean-up may remove: without
			// them fewer are removed, and the apps still run (#2280).
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	for _, i := range imgs {
		r.images[i] = true
	}
	for _, i := range digests {
		r.ownDigests[i] = true
	}
	r.foreign = map[string]bool{}
	for _, i := range foreign {
		r.foreign[i] = true
	}
	if r.made == nil {
		r.made = map[string]time.Time{}
	}
	for i := range r.made {
		r.images[i] = true
	}
	var held []string
	if err := loadJSON(filepath.Join(stateDir, importHeldFile), &held); err != nil {
		return nil, err
	}
	r.importHeld = map[string]bool{}
	for _, id := range held {
		r.importHeld[id] = true
	}
	// A move's quiet time kept on disk holds from the first heal on.
	if err := r.loadLease(); err != nil {
		return nil, err
	}
	// The saved state is what the helper runs; it heals to it as it starts.
	r.applied = r.desired.Revision
	return r, nil
}

func loadJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		// A file there that can't be read (a disk error, #1527 item 5) is
		// damaged like one that is not JSON: the helper starts and says so,
		// rather than stopping.
		return fmt.Errorf("%s: %w: %w", filepath.Base(path), errDamaged, err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w: %w", filepath.Base(path), errDamaged, err)
	}
	return nil
}

// errDamaged marks a state file that exists but cannot be read as JSON
// (an empty file after a power cut, a disk fault).
var errDamaged = errors.New("damaged")

// saving is held while a state file is written.
var saving sync.Mutex

// saveJSON writes atomically (a temporary file, then rename), readable by root only.
func saveJSON(dir, name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	// Two writers of one file shared its temporary one, and could leave it
	// unreadable (#2280).
	saving.Lock()
	defer saving.Unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(dir, name+".tmp")
	// Flushed to the disk before the rename, and the folder after it: on a
	// power cut the rename can otherwise land before the bytes, leaving
	// an empty file where the state was (#1397 item 2).
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		return err
	}
	syncDir(dir)
	return nil
}

// syncDir flushes a folder's entries, so a rename in it survives a power
// cut. Best effort: some systems cannot open a folder for this.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}

// Revision is the desired revision last saved.
func (r *Reconciler) Revision() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.desired.Revision
}

// hold is a deploy in progress: it starts copies of version, and healing
// leaves the service's other versions alone until it switches to it.
type hold struct {
	until   time.Time
	started time.Time // when the hold began: renewals never pass started + maxHold
	version string    // proto.SpecHash of the version being deployed
}

// Hold leaves s's other versions alone for d while a deploy starts copies of
// s. Only a desired state that switches the service to s ends it early; any
// other push keeps it (#132). When the hold ends without the switch (the
// control server stopped mid-deploy), the unfinished copies are removed.
func (r *Reconciler) Hold(s proto.DesiredService, d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.Now()
	r.holds[s.ID] = hold{until: now.Add(d), started: now, version: proto.SpecHash(s)}
}

// maxHold is the longest a hold lasts from its start however often it is
// renewed: the deploy hold, the release step's limit (30 minutes) and a margin.
const maxHold = DeployHold + 30*time.Minute + 5*time.Minute

// Renew lengthens the hold on serviceID so it lasts at least d from now. It
// does nothing for a service not held: a step that finds no deploy holding it
// must not start one (#1942).
func (r *Reconciler) Renew(serviceID string, d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.renewLocked(serviceID, d)
}

// RenewAll lengthens every hold that is live now (see Renew). The release
// step runs for the deploy group's app while its new database, started just
// before, waits held: the step carries no database's id, so every deploy under
// way keeps its hold through it (#1942).
func (r *Reconciler) RenewAll(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range r.holds {
		r.renewLocked(id, d)
	}
}

func (r *Reconciler) renewLocked(serviceID string, d time.Duration) {
	h, ok := r.holds[serviceID]
	now := r.Now()
	if !ok || !now.Before(h.until) {
		return
	}
	until := now.Add(d)
	// A deploy whose end never came (the control server went away mid-deploy)
	// must not be kept alive by other apps' steps for ever (#1942).
	if limit := h.started.Add(maxHold); until.After(limit) {
		until = limit
	}
	if until.After(h.until) {
		h.until = until
		r.holds[serviceID] = h
	}
}

// heldSetLocked is the ids held now, read under r.mu with the desired state a
// heal copies, so a switch that ends a hold between that copy and the heal's
// spool step cannot make the heal see a database as unheld (#1942).
func (r *Reconciler) heldSetLocked() map[string]bool {
	now := r.Now()
	out := map[string]bool{}
	for id, h := range r.holds {
		if now.Before(h.until) {
			out[id] = true
		}
	}
	return out
}

// Release ends a hold.
func (r *Reconciler) Release(serviceID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.holds, serviceID)
}

func (r *Reconciler) held(serviceID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Now().Before(r.holds[serviceID].until)
}

// Apply saves d and makes the server match it. A revision that is not newer
// than the saved one is ignored.
func (r *Reconciler) Apply(ctx context.Context, d proto.Desired) error {
	r.mu.Lock()
	if d.Revision <= r.desired.Revision {
		r.mu.Unlock()
		return nil
	}
	now := r.Now()
	wentLive := false
	for _, s := range d.Services {
		r.images[s.Image] = true
		// A downloaded image that went live is kept by its part from now on,
		// not for a day more: it can be downloaded again.
		if _, ok := r.pulled[s.Image]; ok {
			delete(r.made, s.Image)
			wentLive = true
		}
		// The switch to the held version ends its deploy hold: it is current now.
		if h, ok := r.holds[s.ID]; ok && h.version == proto.SpecHash(s) {
			delete(r.holds, s.ID)
		}
		// A new scheduled job counts its next run from now.
		if _, ok := r.checked[s.ID]; s.Schedule != "" && !ok {
			r.checked[s.ID] = now
		}
	}
	imgs := make([]string, 0, len(r.images))
	for i := range r.images {
		imgs = append(imgs, i)
	}
	slices.Sort(imgs)
	if err := saveJSON(r.StateDir, desiredFile, d); err != nil {
		r.mu.Unlock()
		return fmt.Errorf("could not save the desired state: %w", err)
	}
	_ = saveJSON(r.StateDir, imagesFile, imgs)
	if wentLive {
		_ = saveJSON(r.StateDir, madeFile, r.made)
	}
	wanted := map[string]bool{}
	for _, s := range d.Services {
		wanted[s.ID] = true
		delete(r.leaving, s.ID)
	}
	for _, s := range r.desired.Services {
		if !wanted[s.ID] {
			if r.leaving == nil {
				r.leaving = map[string]proto.DesiredService{}
			}
			r.leaving[s.ID] = s
		}
	}
	r.desired = d
	r.dropImportHoldsLocked(wanted)
	r.mu.Unlock()
	// SFTP that ended stops now, before a heal that may wait (#1493).
	r.stopEndedSFTP(ctx, d)
	err := r.Heal(ctx)
	r.mu.Lock()
	if d.Revision > r.applied {
		r.applied = d.Revision
		close(r.appliedCh)
		r.appliedCh = make(chan struct{})
	}
	r.mu.Unlock()
	return err
}

// WaitApplied waits until the desired revision rev has been applied in full
// (the web proxy included), for at most max. It reports whether it was.
func (r *Reconciler) WaitApplied(ctx context.Context, rev int64, max time.Duration) bool {
	deadline := time.NewTimer(max)
	defer deadline.Stop()
	for {
		r.mu.Lock()
		done, ch := r.applied >= rev, r.appliedCh
		r.mu.Unlock()
		if done {
			return true
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return false
		case <-deadline.C:
			return false
		}
	}
}

// Prepare returns s as it runs: its copies also answer to their version's
// upstream alias, which proxy routes point at.
func Prepare(s proto.DesiredService) proto.DesiredService {
	alias := proto.UpstreamAlias(s)
	s.Aliases = append(slices.Clone(s.Aliases), alias)
	return s
}

// want is how many copies of s should run.
func want(s proto.DesiredService) int {
	n := max(s.Replicas, 0)
	if s.OneCopyAtATime && n > 1 {
		n = 1
	}
	return n
}

// Heal makes the containers match the saved desired state: missing copies
// are started, stopped copies replaced, copies of old versions retired once
// enough current ones run, and services no longer wanted removed.
func (r *Reconciler) Heal(ctx context.Context) error {
	r.heal.Lock()
	defer r.heal.Unlock()
	// A damaged lease holds what was stopped before anything is started.
	if err := r.holdDamaged(ctx); err != nil {
		return err
	}
	r.mu.Lock()
	d := r.desired
	heldAtCopy := r.heldSetLocked()
	quiet := maps.Clone(r.quiet)
	if quiet == nil && len(r.importHeld) > 0 {
		quiet = map[string]bool{}
	}
	for id := range r.importHeld {
		quiet[id] = true // held stopped after a conversion's copy
	}
	r.mu.Unlock()

	if r.Builder != nil {
		// The builder follows the limits in the background: replacing its
		// container waits for running builds, and healing must not.
		r.Builder.Set(d.Builds, d.ServerName)
		r.Builder.SetOff(d.BuildsOff)
		r.Builder.Kick(ctx)
	}
	if r.PreviewBuilder != nil {
		// Made at its first build; its limits follow the app builder's.
		r.PreviewBuilder.Set(PreviewLimits(d.Builds), d.ServerName)
		r.PreviewBuilder.SetOff(d.BuildsOff)
	}

	var errs []error
	// SFTP to one volume (#815), first, so one turned off ends at once,
	// not after the slower steps below: every container listed runs, every
	// other one goes.
	if err := r.healSFTP(ctx, d); err != nil {
		errs = append(errs, err)
	}
	if r.PreviewBuilder != nil {
		if err := r.PreviewBuilder.Rewall(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	// A preview network whose walls can't be put in place: its previews
	// stop, and none starts, until they are (owner's review of #1401, 2).
	unwalled := map[string]bool{}
	for _, n := range d.Networks {
		if err := r.Driver.EnsureNetwork(ctx, n.Name, n.Labels); err != nil {
			errs = append(errs, err)
			if n.Labels[proto.LabelPreview] == "true" {
				unwalled[n.Name] = true
			}
		}
	}
	stopped := map[string]bool{} // services that must not run now
	for _, v := range d.Volumes {
		if err := r.ensureVolume(ctx, v.Name, v.Labels, v.Adopted); err != nil {
			errs = append(errs, err)
		}
	}
	// Key files first: a database that starts finds its own.
	errs = append(errs, r.writeArchives(ctx, d, heldAtCopy)...)
	all, err := r.Driver.List(ctx, "")
	if err != nil {
		return err
	}
	byService := map[string][]proto.ContainerState{}
	for _, c := range all {
		if isProxy(c.ServiceID) || c.ServiceID == BuilderName {
			continue // the proxy and the builder look after their own containers
		}
		byService[c.ServiceID] = append(byService[c.ServiceID], c)
	}
	var live []proto.ContainerState
	for _, cs := range byService {
		for _, c := range cs {
			if c.State == "running" || c.State == "restarting" {
				live = append(live, c)
			}
		}
	}
	r.noteRestarts(live, r.Now())

	type retire struct {
		s    proto.DesiredService
		olds []proto.ContainerState
	}
	var retiring []retire
	wanted := map[string]bool{}
	for _, s := range d.Services {
		if s.Preview && unwalled[s.Network] {
			stopped[s.ID] = true
			continue
		}
		wanted[s.ID] = true
		if s.Schedule != "" {
			continue // scheduled jobs run on their schedule, not all the time
		}
		if quiet[s.ID] {
			continue // stopped for a move's quiet time until it ends
		}
		hash := proto.SpecHash(s)
		var current, olds []proto.ContainerState
		used := map[int]bool{}
		for _, c := range byService[s.ID] {
			h, n, ok := proto.ParseContainerName(c.Name)
			switch {
			case ok && h == hash && (c.State == "running" || c.State == "restarting"):
				current = append(current, c)
				used[n] = true
			case ok && h == hash:
				// A current copy that stopped: replace it. One Stackstead stopped
				// itself (a deploy's clean-up, a restore) is no crash (#1052).
				ours := r.takeOwnStop(c.Name)
				if !ours {
					r.died(c, r.Now(), true)
				}
				r.keepLastOutput(ctx, c)
				r.noteStopped(ctx, c, ours)
				if err := r.Driver.Remove(ctx, c.Name); err != nil {
					errs = append(errs, err)
				}
			default:
				olds = append(olds, c)
			}
		}
		held := r.held(s.ID)
		missing := want(s) - len(current)
		if missing > 0 && s.OneCopyAtATime && !held {
			// Never two copies: the old one stops before the new one starts.
			for _, c := range olds {
				errs = append(errs, r.retireReplaced(ctx, s, c))
			}
			olds = nil
		}
		for n := 1; missing > 0; n++ {
			if used[n] {
				continue
			}
			if err := r.start(ctx, s, proto.ContainerName(s, n)); err != nil {
				errs = append(errs, err)
				break
			}
			used[n] = true
			missing--
		}
		if !held && missing <= 0 && len(olds) > 0 {
			retiring = append(retiring, retire{s, olds})
		}
	}
	// Routes move to the current copies before the old ones stop.
	if r.Proxy != nil {
		if err := r.Proxy.Apply(ctx, d.Proxy); err != nil {
			errs = append(errs, fmt.Errorf("could not update the web proxy: %w", err))
		}
	}
	for _, rt := range retiring {
		for _, c := range rt.olds {
			errs = append(errs, r.retireReplaced(ctx, rt.s, c))
		}
	}
	for _, id := range r.stopOrder(slices.Sorted(maps.Keys(byService))) {
		if (wanted[id] || heldAtCopy[id] || r.held(id)) && !stopped[id] {
			continue
		}
		for _, c := range byService[id] {
			errs = append(errs, r.retire(ctx, proto.DesiredService{StopGrace: r.leavingGrace(id)}, c))
		}
	}
	// Deleted previews' networks, firewall rules and volumes (#1306), once
	// their containers are gone, and only when the state lists every
	// preview here.
	if pc, ok := r.Driver.(PreviewCleaner); ok && d.Previews {
		nets, vols := map[string]bool{}, map[string]bool{}
		for _, n := range d.Networks {
			nets[n.Name] = true
		}
		for _, v := range d.Volumes {
			vols[v.Name] = true
		}
		if r.PreviewBuilder != nil {
			// The preview builder's own network and cache are no preview's.
			nets[r.PreviewBuilder.Network], vols[r.PreviewBuilder.volume()] = true, true
		}
		envs := map[string]bool{}
		for _, e := range d.PreviewEnvironments {
			envs[e] = true
		}
		if err := pc.RemovePreviews(ctx, nets, vols, envs); err != nil {
			errs = append(errs, err)
		}
	}
	// Networks of environments and restores this state no longer lists,
	// with nothing on them (#2026): each holds one of Docker's address pools.
	if nc, ok := r.Driver.(NetworkCleaner); ok {
		keep := map[string]bool{}
		for _, n := range d.Networks {
			keep[n.Name] = true
		}
		if r.PreviewBuilder != nil {
			keep[r.PreviewBuilder.Network] = true
		}
		removed, err := nc.RemoveIdleNetworks(ctx, keep, r.now())
		if err != nil {
			errs = append(errs, err)
		}
		for _, n := range removed {
			r.logf("Removed the unused network %s.", n)
		}
	}
	return errors.Join(errs...)
}

// maxLeavingGrace bounds how long a part that is no longer wanted has to
// finish: its stop holds up the server's other changes.
const maxLeavingGrace = 2 * time.Minute

// stopOrder puts the databases Stackstead runs last, so the parts of a
// stopped app end while their database still answers (#2192).
func (r *Reconciler) stopOrder(ids []string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	slices.SortStableFunc(ids, func(a, b string) int {
		x, y := r.leaving[a].ManagedDatabase, r.leaving[b].ManagedDatabase
		switch {
		case x == y:
			return 0
		case x:
			return 1
		}
		return -1
	})
	return ids
}

// leavingGrace is how long a part that is no longer wanted has to stop: its
// own time, at least 30 seconds, at most maxLeavingGrace.
func (r *Reconciler) leavingGrace(id string) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return min(max(r.leaving[id].StopGrace, 30*time.Second), maxLeavingGrace)
}

// NetworkCleaner removes the networks of environments and restores that
// nothing uses any more (docker.Driver, #2026).
type NetworkCleaner interface {
	RemoveIdleNetworks(ctx context.Context, keep map[string]bool, now time.Time) ([]string, error)
}

// PreviewCleaner removes deleted previews' networks (with their firewall
// rules) and volumes: those not listed to keep (docker.Driver).
type PreviewCleaner interface {
	RemovePreviews(ctx context.Context, keepNetworks, keepVolumes, keepEnvironments map[string]bool) error
}

// isProxy reports whether a container belongs to the web proxy, which the
// reconciler never heals or removes.
func isProxy(serviceID string) bool { return strings.HasPrefix(serviceID, ProxyServiceID) }

func (r *Reconciler) start(ctx context.Context, s proto.DesiredService, name string) error {
	r.takeOwnStop(name) // a copy started again is judged afresh
	run := Prepare(s)
	if _, err := r.Driver.Start(ctx, run, name); err == nil {
		return nil
	}
	// Usually the image is missing (a cleaned-up or rebooted server): fetch it, then try once more.
	if err := r.pullImage(ctx, s.Image, s.Auth); err != nil {
		return err
	}
	_, err := r.Driver.Start(ctx, run, name)
	return err
}

func (r *Reconciler) retire(ctx context.Context, s proto.DesiredService, c proto.ContainerState) error {
	if c.State == "running" || c.State == "restarting" {
		if err := r.stopOnPurpose(ctx, c.Name, s.StopGrace); err != nil {
			return err
		}
	}
	r.noteStopped(ctx, c, true)
	return r.Driver.Remove(ctx, c.Name)
}

// ensureVolume is EnsureVolume, except that an adopted volume, which has
// no Stackstead label, is used as it is (#227).
func (r *Reconciler) ensureVolume(ctx context.Context, name string, labels map[string]string, adopted bool) error {
	if adopted && !proto.IsAnonVolume(name) {
		// Only a volume Docker named itself is ever adopted: never the web
		// proxy's, another environment's or other software's named volume.
		return fmt.Errorf("the volume %s cannot be adopted: only a volume Docker named itself can", name)
	}
	err := r.Driver.EnsureVolume(ctx, name, labels)
	if adopted && errors.Is(err, docker.ErrNotManaged) {
		return nil
	}
	return err
}

// copyVolumeRemover is a driver that can remove a copy with its anonymous
// volumes (#227).
type copyVolumeRemover interface {
	RemoveWithVolumes(ctx context.Context, id string) error
}

// replaced removes an old copy of s that a newer version replaced, or a new
// copy a failed start leaves: with its anonymous volumes when each is for a
// folder s drops and no part adopted it (#227), else keeping them.
func (r *Reconciler) replaced(ctx context.Context, s proto.DesiredService, c proto.ContainerState) error {
	if vr, ok := r.Driver.(copyVolumeRemover); ok && r.dropsVolumes(s, c) {
		return vr.RemoveWithVolumes(ctx, c.Name)
	}
	return r.Driver.Remove(ctx, c.Name)
}

// dropsVolumes reports whether every anonymous volume of c is at a folder s
// drops, and none is a volume any part mounts by name (adopted) or adopted
// before (KeepVolumes).
func (r *Reconciler) dropsVolumes(s proto.DesiredService, c proto.ContainerState) bool {
	if len(c.AnonVolumes) == 0 {
		return false
	}
	r.mu.Lock()
	named := map[string]bool{}
	for _, d := range append(slices.Clone(r.desired.Services), s) {
		for _, m := range d.Volumes {
			named[m.Volume] = true
		}
		for _, v := range d.KeepVolumes {
			named[v] = true
		}
	}
	r.mu.Unlock()
	for _, a := range c.AnonVolumes {
		if !slices.Contains(s.DropFolders, a.Folder) || named[a.Volume] {
			return false
		}
	}
	return true
}

// retireReplaced is retire for an old copy a newer version replaced.
func (r *Reconciler) retireReplaced(ctx context.Context, s proto.DesiredService, c proto.ContainerState) error {
	if c.State == "running" || c.State == "restarting" {
		if err := r.stopOnPurpose(ctx, c.Name, s.StopGrace); err != nil {
			return err
		}
	}
	r.noteStopped(ctx, c, true)
	return r.replaced(ctx, s, c)
}

// CollectImages removes images that no current service uses and that are
// not kept for rollback. Docker refuses images a container still uses.
func (r *Reconciler) CollectImages(ctx context.Context) error {
	r.mu.Lock()
	keep := map[string]bool{}
	for _, s := range r.desired.Services {
		keep[s.Image] = true
	}
	for _, i := range r.desired.KeepImages {
		keep[i] = true
	}
	var drop []string
	now := r.Now()
	for i := range r.images {
		if keep[i] || r.foreign[i] {
			continue
		}
		// Built or copied for a deploy that may still be on its way (waiting
		// for checks, say): kept for a day after it was made.
		if at, ok := r.made[i]; ok && now.Sub(at) < madeKept {
			continue
		}
		drop = append(drop, i)
	}
	r.mu.Unlock()
	slices.Sort(drop)
	var errs []error
	for _, i := range drop {
		if err := r.Driver.RemoveImage(ctx, i); err != nil {
			errs = append(errs, err)
			continue
		}
		r.mu.Lock()
		delete(r.images, i)
		delete(r.made, i)
		r.mu.Unlock()
	}
	r.mu.Lock()
	imgs := make([]string, 0, len(r.images))
	for i := range r.images {
		imgs = append(imgs, i)
	}
	r.mu.Unlock()
	slices.Sort(imgs)
	errs = append(errs, saveJSON(r.StateDir, imagesFile, imgs))
	r.mu.Lock()
	made := maps.Clone(r.made)
	r.mu.Unlock()
	errs = append(errs, saveJSON(r.StateDir, madeFile, made))
	return errors.Join(errs...)
}

// RunDue starts every scheduled job whose time has come since it was last
// checked. A job still running skips its turn, and the skip is reported.
func (r *Reconciler) RunDue(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Schedules are UTC, whatever the server's own time zone: the
	// dashboard shows them so and the control server judges missed runs so.
	now := r.Now().UTC()
	for _, s := range r.desired.Services {
		if s.Schedule == "" {
			continue
		}
		sched, err := cron.ParseStandard(s.Schedule)
		if err != nil {
			continue // the control server checks schedules; a bad one never runs
		}
		last, ok := r.checked[s.ID]
		r.checked[s.ID] = now
		if !ok {
			continue
		}
		// A schedule whose date never comes (30 February) has no next time:
		// it is never due, not always.
		if next := sched.Next(last.UTC()); next.IsZero() || next.After(now) {
			continue
		}
		if r.running[s.ID] {
			r.addRun(proto.JobRun{ServiceID: s.ID, StartedAt: now, FinishedAt: now, ExitCode: -1,
				Outcome: proto.RunSkipped, Output: "skipped: the previous run is still going"})
			continue
		}
		if r.quiet[s.ID] {
			r.addRun(proto.JobRun{ServiceID: s.ID, StartedAt: now, FinishedAt: now, ExitCode: -1,
				Outcome: proto.RunSkipped, Output: "skipped: the app is moving to another server"})
			continue
		}
		r.running[s.ID] = true
		go r.runJob(ctx, s, now)
	}
}

func (r *Reconciler) runJob(ctx context.Context, s proto.DesiredService, started time.Time) {
	timeout := s.Health.Timeout
	if timeout <= 0 {
		timeout = DefaultJobTimeout
	}
	// A scheduled run can be the first to mount the app's volumes: made here,
	// labelled, not by Docker without labels (#1902).
	var out string
	var code int
	var err error
	for _, m := range s.Volumes {
		if err = r.ensureVolume(ctx, m.Volume, s.Labels, m.Adopted); err != nil {
			break
		}
	}
	if err == nil {
		out, code, err = r.Driver.Exec(ctx, s.Image, Prepare(s), s.Command, timeout)
	}
	run := proto.JobRun{ServiceID: s.ID, StartedAt: started, ExitCode: code}
	switch {
	case err != nil && strings.Contains(err.Error(), "did not finish within"):
		run.Outcome = proto.RunTimedOut
		out = strings.TrimSpace(out + "\n" + err.Error())
	case err != nil:
		run.Outcome = proto.RunFailed
		out = strings.TrimSpace(out + "\n" + err.Error())
	case code == 0:
		run.Outcome = proto.RunSucceeded
	default:
		run.Outcome = proto.RunFailed
	}
	if len(out) > proto.JobRunOutputMax {
		out = out[len(out)-proto.JobRunOutputMax:] // keep the end, where errors are
	}
	run.Output = out
	r.mu.Lock()
	defer r.mu.Unlock()
	run.FinishedAt = r.Now()
	r.running[s.ID] = false
	r.addRun(run)
}

// addRun queues a run for reporting and saves the queue. Called with r.mu held.
func (r *Reconciler) addRun(run proto.JobRun) {
	r.runs = append(r.runs, run)
	if len(r.runs) > 1000 { // a long time offline: keep the newest
		r.runs = r.runs[len(r.runs)-1000:]
	}
	if err := saveJSON(r.StateDir, runsFile, r.runs); err != nil {
		r.Logf("Could not save a scheduled run's result: %v", err)
	}
	select {
	case r.runsOut <- struct{}{}:
	default:
	}
}

// PendingRuns returns the scheduled runs not yet reported, oldest first.
func (r *Reconciler) PendingRuns() []proto.JobRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.runs)
}

// AckRuns drops the first n pending runs once the control server has them.
func (r *Reconciler) AckRuns(n int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	n = min(n, len(r.runs))
	r.runs = slices.Clone(r.runs[n:])
	return saveJSON(r.StateDir, runsFile, r.runs)
}

// RunsWaiting signals when a run is waiting to be reported.
func (r *Reconciler) RunsWaiting() <-chan struct{} { return r.runsOut }

// Actual reports what the server runs: every managed copy, grouped by
// service, with its usage, and the proxy's state.
func (r *Reconciler) Actual(ctx context.Context) proto.Actual {
	a, _ := r.ActualWithin(ctx, 0, 0)
	return a
}

// usagePool is how many containers' usage is read at once.
const usagePool = 8

// ActualWithin is Actual with a deadline on the container listing (listWithin) and a
// budget for the usage numbers (usageWithin); 0 is no limit. Reading usage costs about
// a second a container, so it runs in parallel, and a container not read in time says
// UsageUnknown, never zeros. ok is false when the listing failed: the report would say
// nothing runs, and the caller should not send it (#1953).
func (r *Reconciler) ActualWithin(ctx context.Context, listWithin, usageWithin time.Duration) (a proto.Actual, ok bool) {
	within := func(d time.Duration) (context.Context, context.CancelFunc) {
		if d <= 0 {
			return ctx, func() {}
		}
		return context.WithTimeout(ctx, d)
	}
	r.mu.Lock()
	a = proto.Actual{Revision: r.desired.Revision, MoveDamaged: r.leaseDamaged}
	order := make([]string, 0, len(r.desired.Services))
	for _, s := range r.desired.Services {
		order = append(order, s.ID)
	}
	r.mu.Unlock()
	lctx, lcancel := within(listWithin)
	all, err := r.Driver.List(lctx, "")
	lcancel()
	ok = err == nil
	if err != nil {
		r.Logf("Could not list containers: %v", err)
	}
	// An error at once, not a listing cut short, is a Docker that is not
	// running: said as that, while the helper keeps reporting (#1961).
	r.mu.Lock()
	switch {
	case err == nil:
		r.dockerDown = ""
	case !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) && ctx.Err() == nil:
		r.dockerDown = err.Error()
	}
	r.mu.Unlock()
	if !ok {
		// Not sent, so the proxy and the builder are not asked: with a silent
		// Docker each would wait its limit too, and the heartbeat with it (#2002).
		return a, false
	}
	kept := make([]proto.ContainerState, 0, len(all))
	for _, c := range all {
		if !isProxy(c.ServiceID) && c.ServiceID != BuilderName {
			kept = append(kept, c)
		}
	}
	uctx, ucancel := within(usageWithin)
	var wg sync.WaitGroup
	slots := make(chan struct{}, usagePool)
	for i := range kept {
		if kept[i].State != "running" {
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func(c *proto.ContainerState) {
			defer wg.Done()
			defer func() { <-slots }()
			if uctx.Err() != nil {
				c.UsageUnknown = true
				return
			}
			var uerr error
			c.CPUPercent, c.MemoryBytes, uerr = r.Driver.Usage(uctx, c.Name)
			if uerr != nil {
				c.CPUPercent, c.MemoryBytes, c.UsageUnknown = 0, 0, true
			}
			// Which ports it really listens on, so the control server can say
			// when visitors are sent to another one (issue 454).
			c.ListensOn, _ = r.Driver.Listening(uctx, c.Name)
		}(&kept[i])
	}
	wg.Wait()
	ucancel()
	byService := map[string][]proto.ContainerState{}
	for _, c := range kept {
		if !slices.Contains(order, c.ServiceID) {
			order = append(order, c.ServiceID) // not wanted any more: shown, so drift is visible
		}
		byService[c.ServiceID] = append(byService[c.ServiceID], c)
	}
	for _, id := range order {
		a.Services = append(a.Services, proto.ActualService{ID: id, Containers: byService[id]})
	}
	pctx, pcancel := within(listWithin)
	defer pcancel()
	if p, has := r.Proxy.(ProxyReporter); has {
		a.ProxyOK, a.CaddyVersion, a.Certs = p.State(pctx)
	}
	if r.Builder != nil {
		a.CacheUsedBytes = r.Builder.Used(pctx)
	}
	a.WAL = r.WALStates()
	a.SFTP = r.SFTPStates()
	return a, ok
}

// sweepEvery is how often one-off containers that were left are looked for.
const sweepEvery = 10 * time.Minute

// sweeper removes one-off containers that ended and were left (docker.Driver).
type sweeper interface {
	SweepOneOffs(ctx context.Context, now time.Time) (int, error)
}

// sweepOneOffs removes them, and says so when there were any.
func (r *Reconciler) sweepOneOffs(ctx context.Context, now time.Time) {
	d, ok := r.Driver.(sweeper)
	if !ok {
		return
	}
	n, err := d.SweepOneOffs(ctx, now)
	if n > 0 {
		r.Logf("Removed %d containers of release steps and scheduled runs that had ended and were left.", n)
	}
	if err != nil && ctx.Err() == nil {
		r.Logf("Could not remove every ended one-off container: %v", err)
	}
}

// Loop heals every `every`, runs scheduled jobs on time and cleans up images
// hourly, for as long as ctx lasts, connected or not.
func (r *Reconciler) Loop(ctx context.Context, every time.Duration) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var lastHeal, lastImages, lastSweep time.Time
	for {
		now := r.Now()
		// A firewall reload took a preview's walls: heal now, not in up to
		// `every`, which puts them back or stops the previews.
		if r.WallsLost != nil && r.WallsLost(ctx) {
			lastHeal = time.Time{}
		}
		if now.Sub(lastHeal) >= every {
			if err := r.Heal(ctx); err != nil && ctx.Err() == nil {
				r.Logf("Could not bring every service to its desired state: %v", err)
			}
			lastHeal = now
		}
		r.RunDue(ctx)
		if r.Builder != nil {
			r.Builder.Tick(ctx, now)
		}
		// At the start too: a helper that stopped or updated during a run
		// left its container behind (#2491).
		if now.Sub(lastSweep) >= sweepEvery {
			r.sweepOneOffs(ctx, now)
			lastSweep = now
		}
		if now.Sub(lastImages) >= time.Hour {
			if !lastImages.IsZero() {
				if err := r.CollectImages(ctx); err != nil && ctx.Err() == nil {
					r.Logf("Could not remove unused images: %v", err)
				}
			}
			lastImages = now
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// pullImage downloads a service's image. An image that was already on the
// server before Stackstead first used it belongs to other software (a
// Compose project that is down, say): it is noted, and the clean-up never
// removes it (#586).
func (r *Reconciler) pullImage(ctx context.Context, image string, auth *proto.RegistryAuth) error {
	if h, ok := r.Driver.(interface {
		HasImage(ctx context.Context, ref string) bool
	}); ok {
		r.mu.Lock()
		known := r.images[image] || r.foreign[image]
		r.mu.Unlock()
		if !known && h.HasImage(ctx, image) {
			r.mu.Lock()
			r.foreign[image] = true
			list := slices.Sorted(maps.Keys(r.foreign))
			r.mu.Unlock()
			if err := saveJSON(r.StateDir, foreignFile, list); err != nil {
				r.Logf("could not save the images other software uses: %v", err)
			}
		}
	}
	if err := r.Driver.Pull(ctx, image, auth); err != nil {
		return err
	}
	// Clear leaves it alone until the deploy's next step starts it (#845).
	r.mu.Lock()
	if r.pulled == nil {
		r.pulled = map[string]time.Time{}
	}
	r.pulled[image] = r.Now()
	ours := !r.foreign[image] && !slices.Contains(toolImages, image) &&
		!slices.ContainsFunc(r.desired.Services, func(s proto.DesiredService) bool { return s.Image == image })
	r.mu.Unlock()
	// Tracked from its download, not from when the deploy goes live: one of a
	// deploy that failed is removed a day later, and is not taken for other
	// software's when it is downloaded again (#2083).
	if ours {
		r.MadeImage(image)
	}
	return nil
}

// madeKept is how long an image built, copied or downloaded here is kept although no
// deploy keeps it yet.
const madeKept = 24 * time.Hour

// MadeImage remembers an image this helper built, copied in or downloaded, so the
// clean-up removes it once no deploy keeps it, a day after it was made: one
// built for a deploy that never went live is not kept for ever.
func (r *Reconciler) MadeImage(ref string) {
	// One at a time, so an older list never lands over a newer one (#2280).
	r.madeMu.Lock()
	defer r.madeMu.Unlock()
	r.mu.Lock()
	r.images[ref] = true
	r.made[ref] = r.Now()
	made := maps.Clone(r.made)
	r.mu.Unlock()
	if err := saveJSON(r.StateDir, madeFile, made); err != nil {
		r.Logf("could not save the images made here: %v", err)
	}
}

// DockerDown is Docker's own error when its last listing failed at once, as
// a stopped dockerd does, or "" (#1961).
func (r *Reconciler) DockerDown() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dockerDown
}
