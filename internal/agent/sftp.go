package agent

// SFTP to one volume (#815, decision 0021). For each volume the desired
// state lists, the helper runs one container (docker.SFTPSpec) that holds
// only that volume and publishes one port; one it does not list is removed,
// which ends its sessions. What each container says (sign-ins, refused
// sign-ins, changes) is read from its output and sent to the control server
// for Activity.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/sftpd"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// SFTPDriver runs SFTP containers (docker.Driver).
type SFTPDriver interface {
	StartSFTP(ctx context.Context, s docker.SFTPSpec) error
	SFTPContainers(ctx context.Context) ([]docker.SFTPContainer, error)
	// StopSFTP stops one, ending its sessions; its output can still be read.
	StopSFTP(ctx context.Context, name string) error
	RemoveSFTP(ctx context.Context, name string) error
	VolumeDir(ctx context.Context, name string) (string, error)
	HasImage(ctx context.Context, ref string) bool
}

// sftpEventsFile keeps SFTP events not yet sent, and the time of the last
// line read from each access's container, across a helper restart.
const sftpEventsFile = "sftp-events.json"

// sftpMaxPending bounds the events kept while the control server can't be
// reached; the oldest go first.
const sftpMaxPending = 10000

var sftpIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

type sftpSaved struct {
	Pending []proto.SFTPEvent    `json:"pending,omitempty"`
	Seen    map[string]time.Time `json:"seen,omitempty"`
}

// sftpKeeper is the helper's SFTP bookkeeping.
type sftpKeeper struct {
	mu        sync.Mutex
	loaded    bool
	saved     sftpSaved
	following map[string]*follower // container name -> its follower
	out       chan struct{}
	states    []proto.SFTPState // at the last heal
}

// SFTPStates is how each listed SFTP access was doing at the last heal.
func (r *Reconciler) SFTPStates() []proto.SFTPState {
	k := r.sftpK()
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.states)
}

func (r *Reconciler) setSFTPStates(st []proto.SFTPState) {
	k := r.sftpK()
	k.mu.Lock()
	k.states = st
	k.mu.Unlock()
}

func (r *Reconciler) sftpK() *sftpKeeper {
	r.sftpOnce.Do(func() {
		r.sftp = &sftpKeeper{following: map[string]*follower{}, out: make(chan struct{}, 1)}
	})
	k := r.sftp
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.loaded && r.StateDir != "" {
		if err := loadJSON(filepath.Join(r.StateDir, sftpEventsFile), &k.saved); err != nil {
			r.Logf("Could not read the SFTP events kept on disk: %v", err)
		}
		k.loaded = true
	}
	if k.saved.Seen == nil {
		k.saved.Seen = map[string]time.Time{}
	}
	return k
}

// SFTPWaiting signals when an SFTP event is waiting to be sent.
func (r *Reconciler) SFTPWaiting() <-chan struct{} { return r.sftpK().out }

// PendingSFTP is every SFTP event not yet sent, oldest first.
func (r *Reconciler) PendingSFTP() []proto.SFTPEvent {
	k := r.sftpK()
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.saved.Pending)
}

// AckSFTP drops the first n pending events once the control server has them.
func (r *Reconciler) AckSFTP(n int) error {
	k := r.sftpK()
	k.mu.Lock()
	defer k.mu.Unlock()
	n = min(n, len(k.saved.Pending))
	k.saved.Pending = slices.Clone(k.saved.Pending[n:])
	return r.saveSFTP(k)
}

func (r *Reconciler) saveSFTP(k *sftpKeeper) error {
	if r.StateDir == "" {
		return nil
	}
	return saveJSON(r.StateDir, sftpEventsFile, k.saved)
}

// sftpLine takes one line an SFTP container wrote: a JSON event, kept to
// send. Anything else (an error it printed) goes to the helper's log.
func (r *Reconciler) sftpLine(accessID string, l proto.LogLine) {
	k := r.sftpK()
	k.mu.Lock()
	if l.At.After(k.saved.Seen[accessID]) {
		k.saved.Seen[accessID] = l.At
	}
	var e sftpd.Event
	ok := l.Stream == "stdout" && json.Unmarshal([]byte(l.Text), &e) == nil && e.Kind != ""
	if ok {
		at := l.At
		if at.IsZero() {
			at = r.Now()
		}
		k.saved.Pending = append(k.saved.Pending, proto.SFTPEvent{
			AccessID: accessID, Kind: e.Kind, Remote: e.Remote, Op: e.Op, Path: e.Path, To: e.To, At: at.Unix(),
		})
		if over := len(k.saved.Pending) - sftpMaxPending; over > 0 {
			k.saved.Pending = slices.Clone(k.saved.Pending[over:])
		}
	}
	err := r.saveSFTP(k)
	k.mu.Unlock()
	if err != nil {
		r.Logf("Could not keep an SFTP event on disk: %v", err)
	}
	if ok {
		select {
		case k.out <- struct{}{}:
		default:
		}
	} else if strings.TrimSpace(l.Text) != "" {
		r.Logf("SFTP %s: %s", accessID, l.Text)
	}
}

// follow reads an SFTP container's output from the last line read, until
// the container goes; the next heal follows it again if it is still there.
func (r *Reconciler) followSFTP(ctx context.Context, name, accessID string) {
	k := r.sftpK()
	k.mu.Lock()
	if _, on := k.following[name]; on {
		k.mu.Unlock()
		return
	}
	since := k.saved.Seen[accessID]
	fctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	f := &follower{cancel: cancel, done: make(chan struct{})}
	k.following[name] = f
	k.mu.Unlock()
	if !since.IsZero() {
		since = since.Add(time.Nanosecond)
	}
	lines, err := r.Driver.Logs(fctx, name, since, true)
	if err != nil {
		close(f.done)
		r.forgetFollower(name, f)
		r.Logf("Could not read what SFTP %s says: %v", accessID, err)
		return
	}
	go func() {
		defer r.forgetFollower(name, f)
		defer close(f.done)
		for l := range lines {
			r.sftpLine(accessID, l)
		}
	}()
}

// follower reads one SFTP container's output; done closes when it has
// read all of it.
type follower struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// forgetFollower drops f, once it has ended, unless another follower took its place.
func (r *Reconciler) forgetFollower(name string, f *follower) {
	k := r.sftpK()
	k.mu.Lock()
	if k.following[name] == f {
		delete(k.following, name)
	}
	k.mu.Unlock()
	f.cancel()
}

// sftpDrain is how long the output of an SFTP container that was stopped
// is read before it is removed: its last changes are told too.
const sftpDrain = 3 * time.Second

// removeSFTP ends an SFTP container: it is stopped at once (its sessions
// end), what it said last is read, and it is removed. A container this
// helper was not following (it started again since, or the server did) is
// read from the last line told, so nothing it said is lost.
func (r *Reconciler) removeSFTP(ctx context.Context, sd SFTPDriver, name, accessID string) error {
	stopErr := sd.StopSFTP(ctx, name)
	k := r.sftpK()
	k.mu.Lock()
	f := k.following[name]
	k.mu.Unlock()
	if f == nil && stopErr == nil && accessID != "" {
		r.followSFTP(ctx, name, accessID)
		k.mu.Lock()
		f = k.following[name]
		k.mu.Unlock()
	}
	if f != nil {
		if stopErr == nil {
			select {
			case <-f.done:
			case <-time.After(sftpDrain):
			}
		}
		r.forgetFollower(name, f)
	}
	return sd.RemoveSFTP(ctx, name)
}

// sftpDir holds the settings files, readable by root only; each file in it
// is readable by its container's user only.
func (r *Reconciler) sftpDir() string { return filepath.Join(r.StateDir, "sftp") }

// sftpProgram is the helper's own program, which runs inside each SFTP
// container ("agent sftp").
var sftpProgram = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// healSFTP brings the SFTP containers to d.SFTP: each listed access that
// has not ended runs, with its settings as listed; every other SFTP
// container is removed.
func (r *Reconciler) healSFTP(ctx context.Context, d proto.Desired) error {
	sd, ok := r.Driver.(SFTPDriver)
	if !ok {
		return nil
	}
	have, err := sd.SFTPContainers(ctx)
	if err != nil {
		err = fmt.Errorf("could not list SFTP containers: %w", err)
		var states []proto.SFTPState
		for _, a := range d.SFTP {
			states = append(states, proto.SFTPState{ID: a.ID, Problem: err.Error()})
		}
		r.setSFTPStates(states)
		return err
	}
	now := r.Now()
	// Listed after the list: a heal that began on an older desired state
	// never starts again an access a newer one ended and stopEndedSFTP
	// stopped (#1493 review). Apply saves the new state before that stop.
	r.mu.Lock()
	still := map[string]bool{}
	for _, a := range r.desired.SFTP {
		still[a.ID] = true
	}
	r.mu.Unlock()
	volumes := map[string]bool{}
	for _, v := range d.Volumes {
		volumes[v.Name] = true
	}
	for _, s := range d.Services {
		for _, m := range s.Volumes {
			volumes[m.Volume] = true
		}
	}
	var errs []error
	var states []proto.SFTPState
	defer func() { r.setSFTPStates(states) }()
	want := map[string]proto.SFTPAccess{}
	for _, a := range d.SFTP {
		var bad error
		switch {
		case !sftpIDRe.MatchString(a.ID):
			bad = fmt.Errorf("SFTP access %q has a name this helper does not take", a.ID)
		case !volumes[a.Volume]:
			bad = fmt.Errorf("SFTP access %s names volume %q, which no part here uses", a.ID, a.Volume)
		case a.Until <= now.Unix(), !still[a.ID]:
			// Its time is up, or a newer state ended it: it does not run.
		case a.Port < proto.SFTPPortFirst || a.Port > proto.SFTPPortLast:
			bad = fmt.Errorf("SFTP access %s asks for port %d, outside %d to %d", a.ID, a.Port, proto.SFTPPortFirst, proto.SFTPPortLast)
		default:
			want[proto.SFTPContainerName(a.ID)] = a
		}
		if bad != nil {
			errs = append(errs, bad)
			states = append(states, proto.SFTPState{ID: a.ID, Problem: bad.Error()})
		}
	}
	byName := map[string]docker.SFTPContainer{}
	for _, c := range have {
		a, wanted := want[c.Name]
		if wanted && c.AccessID == a.ID {
			byName[c.Name] = c
			continue
		}
		if err := r.removeSFTP(ctx, sd, c.Name, c.AccessID); err != nil {
			errs = append(errs, fmt.Errorf("could not remove %s: %w", c.Name, err))
			continue
		}
		_ = os.Remove(filepath.Join(r.sftpDir(), c.AccessID+".json"))
	}
	// Settings files of accesses that have gone.
	if ents, err := os.ReadDir(r.sftpDir()); err == nil {
		for _, e := range ents {
			id := strings.TrimSuffix(e.Name(), ".json")
			if _, on := want[proto.SFTPContainerName(id)]; !on {
				_ = os.Remove(filepath.Join(r.sftpDir(), e.Name()))
			}
		}
	}
	names := make([]string, 0, len(want))
	for n := range want {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, name := range names {
		st := proto.SFTPState{ID: want[name].ID, Running: true}
		if err := r.runSFTP(ctx, sd, want[name], byName[name]); err != nil {
			errs = append(errs, fmt.Errorf("SFTP for volume %s: %w", want[name].Volume, err))
			st.Running, st.Problem = false, err.Error()
		}
		states = append(states, st)
	}
	return errors.Join(errs...)
}

// runSFTP makes sure one access's container runs as listed.
func (r *Reconciler) runSFTP(ctx context.Context, sd SFTPDriver, a proto.SFTPAccess, have docker.SFTPContainer) error {
	name := proto.SFTPContainerName(a.ID)
	dir, err := sd.VolumeDir(ctx, a.Volume)
	if err != nil {
		return fmt.Errorf("could not find the volume: %w", err)
	}
	uid, gid, err := folderOwner(dir)
	if err != nil {
		return fmt.Errorf("could not read who owns the volume's top folder: %w", err)
	}
	settings, err := json.Marshal(sftpd.Config{
		User: a.User, AuthorizedKey: a.AuthorizedKey, PasswordHash: a.PasswordHash,
		HostKey: a.HostKey, ReadOnly: a.ReadOnly, Until: a.Until,
	})
	if err != nil {
		return err
	}
	program, err := sftpProgram()
	if err != nil {
		return fmt.Errorf("could not find this helper's own program: %w", err)
	}
	spec := docker.SFTPSpec{
		Name: name, AccessID: a.ID, Image: RsyncImage, Volume: a.Volume, ReadOnly: a.ReadOnly,
		Port: a.Port, Program: program, Settings: filepath.Join(r.sftpDir(), a.ID+".json"),
		User: fmt.Sprintf("%d:%d", uid, gid),
	}
	spec.Hash = sftpHash(spec, settings)
	if have.Name != "" && have.Hash == spec.Hash && have.Running {
		r.followSFTP(ctx, name, a.ID)
		return nil
	}
	if have.Name != "" {
		// Changed or stopped: replaced, which ends its sessions.
		if err := r.removeSFTP(ctx, sd, name, a.ID); err != nil {
			return fmt.Errorf("could not remove the old SFTP container: %w", err)
		}
	}
	if err := writeSFTPSettings(r.sftpDir(), spec.Settings, settings, uid, gid); err != nil {
		return fmt.Errorf("could not write its settings: %w", err)
	}
	if !sd.HasImage(ctx, RsyncImage) {
		if err := r.Driver.Pull(ctx, RsyncImage, nil); err != nil {
			return fmt.Errorf("could not download its image (%s): %w", RsyncImage, err)
		}
	}
	if err := sd.StartSFTP(ctx, spec); err != nil {
		return err
	}
	r.followSFTP(ctx, name, a.ID)
	return nil
}

// sftpHash is what an SFTP container was made from: when any of it
// changes, the container is made again.
func sftpHash(s docker.SFTPSpec, settings []byte) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00%t\x00%d\x00%s\x00%s\x00%s\x00", s.AccessID, s.Image, s.Volume, s.ReadOnly, s.Port, s.Program, s.Settings, s.User)
	_, _ = h.Write(settings)
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// writeSFTPSettings writes a settings file in a folder only root can
// enter, readable only by uid (mode 0400): the sign-in's public half and
// the host key never sit in an environment or a command line.
func writeSFTPSettings(dir, file string, b []byte, uid, gid int) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	tmp := file + ".tmp"
	_ = os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := chownFile(tmp, uid, gid); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, file)
}

// stopEndedSFTP stops at once each running SFTP container whose access d no
// longer lists, or whose time is up, without waiting for the heal lock: its
// sessions and its key end now, not after a heal that may run for minutes
// (#1493). The heal reads what it said and removes it afterwards, as before.
func (r *Reconciler) stopEndedSFTP(ctx context.Context, d proto.Desired) {
	sd, ok := r.Driver.(SFTPDriver)
	if !ok {
		return
	}
	have, err := sd.SFTPContainers(ctx)
	if err != nil {
		r.Logf("Could not list SFTP containers to stop the ended ones: %v", err)
		return // the heal says why too
	}
	now := r.Now().Unix()
	on := map[string]bool{}
	for _, a := range d.SFTP {
		if a.Until > now {
			on[a.ID] = true
		}
	}
	for _, c := range have {
		if c.Running && !on[c.AccessID] {
			if err := sd.StopSFTP(ctx, c.Name); err != nil {
				r.Logf("Could not stop SFTP %s at once; the heal removes it: %v", c.Name, err)
			}
		}
	}
}
