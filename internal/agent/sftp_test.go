// #815, decision 0021: the helper runs one SFTP container for each volume
// the desired state lists, removes every other one (ending its sessions),
// and sends what each says to the control server for Activity.
package agent_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// sftpDocker is fakeDocker that also runs SFTP containers.
type sftpDocker struct {
	*fakeDocker
	smu     sync.Mutex
	sftp    map[string]*docker.SFTPContainer
	specs   map[string]docker.SFTPSpec
	started []string
	removed []string
	volDir  string
	lines   map[string]chan proto.LogLine // what each SFTP container says
	stopped map[string]bool               // its output has ended, but can still be read
	since   map[string]time.Time
}

func newSFTPDocker(t *testing.T) *sftpDocker {
	return &sftpDocker{fakeDocker: newFakeDocker(), sftp: map[string]*docker.SFTPContainer{}, specs: map[string]docker.SFTPSpec{},
		volDir: t.TempDir(), lines: map[string]chan proto.LogLine{}, stopped: map[string]bool{}, since: map[string]time.Time{}}
}

func (s *sftpDocker) StartSFTP(_ context.Context, sp docker.SFTPSpec) error {
	s.smu.Lock()
	defer s.smu.Unlock()
	s.sftp[sp.Name] = &docker.SFTPContainer{Name: sp.Name, AccessID: sp.AccessID, Hash: sp.Hash, Running: true}
	s.specs[sp.Name] = sp
	s.started = append(s.started, sp.Name)
	if s.lines[sp.Name] == nil || s.stopped[sp.Name] {
		s.lines[sp.Name] = make(chan proto.LogLine, 16)
		delete(s.stopped, sp.Name)
	}
	return nil
}

func (s *sftpDocker) SFTPContainers(context.Context) ([]docker.SFTPContainer, error) {
	s.smu.Lock()
	defer s.smu.Unlock()
	var out []docker.SFTPContainer
	for _, c := range s.sftp {
		out = append(out, *c)
	}
	return out, nil
}

func (s *sftpDocker) StopSFTP(_ context.Context, name string) error {
	s.smu.Lock()
	defer s.smu.Unlock()
	if c := s.sftp[name]; c != nil {
		c.Running = false
	}
	if ch := s.lines[name]; ch != nil && !s.stopped[name] {
		close(ch) // its output ends with it; what it said can still be read
		s.stopped[name] = true
	}
	return nil
}

func (s *sftpDocker) RemoveSFTP(_ context.Context, name string) error {
	s.smu.Lock()
	defer s.smu.Unlock()
	delete(s.sftp, name)
	s.removed = append(s.removed, name)
	if ch := s.lines[name]; ch != nil && !s.stopped[name] {
		close(ch)
	}
	delete(s.lines, name)
	delete(s.stopped, name)
	return nil
}

func (s *sftpDocker) VolumeDir(context.Context, string) (string, error) { return s.volDir, nil }
func (s *sftpDocker) HasImage(context.Context, string) bool             { return true }

func (s *sftpDocker) Logs(ctx context.Context, id string, since time.Time, follow bool) (<-chan proto.LogLine, error) {
	s.smu.Lock()
	ch, ok := s.lines[id]
	s.since[id] = since
	s.smu.Unlock()
	if !ok {
		return s.fakeDocker.Logs(ctx, id, since, follow)
	}
	return ch, nil
}

func (s *sftpDocker) say(name string, line string) {
	s.smu.Lock()
	ch := s.lines[name]
	s.smu.Unlock()
	ch <- proto.LogLine{At: time.Now(), Stream: "stdout", Text: line, Container: name}
}

func sftpAccess(id string, until time.Time) proto.SFTPAccess {
	return proto.SFTPAccess{ID: id, Volume: "ss-vol-files", Port: 2222, User: "web-files",
		AuthorizedKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl", HostKey: "host key pem",
		Until: until.Unix()}
}

func sftpDesired(rev int64, as ...proto.SFTPAccess) proto.Desired {
	d := desired(rev)
	d.Volumes = []proto.Volume{{Name: "ss-vol-files"}}
	d.SFTP = as
	return d
}

func TestHealSFTP_RunsWhatIsListedAndRemovesTheRest(t *testing.T) {
	ctx := context.Background()
	f := newSFTPDocker(t)
	// One left from an access that is no longer wanted.
	f.sftp["stackstead-sftp-old"] = &docker.SFTPContainer{Name: "stackstead-sftp-old", AccessID: "old", Running: true}
	dir := t.TempDir()
	r, err := agent.NewReconciler(f, dir)
	if err != nil {
		t.Fatal(err)
	}
	a := sftpAccess("acc1", time.Now().Add(time.Hour))
	if err := r.Apply(ctx, sftpDesired(1, a)); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.removed, "stackstead-sftp-old") {
		t.Fatalf("the unwanted SFTP container stayed; removed %v", f.removed)
	}
	sp, ok := f.specs["stackstead-sftp-acc1"]
	if !ok {
		t.Fatalf("no SFTP container was started; started %v", f.started)
	}
	if sp.Volume != "ss-vol-files" || sp.Port != 2222 || sp.Image != agent.RsyncImage || sp.ReadOnly {
		t.Fatalf("spec %+v", sp)
	}
	// Its settings: in a folder only root enters, readable only by its user.
	st, err := os.Stat(filepath.Dir(sp.Settings))
	if err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("settings folder: %v %v", st, err)
	}
	st, err = os.Stat(sp.Settings)
	if err != nil || st.Mode().Perm() != 0o400 {
		t.Fatalf("settings file: %v %v", st, err)
	}
	b, err := os.ReadFile(sp.Settings)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["user"] != "web-files" || cfg["authorizedKey"] != a.AuthorizedKey || cfg["hostKey"] != "host key pem" || int64(cfg["until"].(float64)) != a.Until {
		t.Fatalf("settings %s", b)
	}
	// Healing again changes nothing.
	if err := r.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.started) != 1 {
		t.Fatalf("started again: %v", f.started)
	}
	// A new sign-in replaces it (ending the old one's sessions).
	a.AuthorizedKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBnew"
	if err := r.Apply(ctx, sftpDesired(2, a)); err != nil {
		t.Fatal(err)
	}
	if len(f.started) != 2 || !slices.Contains(f.removed, "stackstead-sftp-acc1") {
		t.Fatalf("not replaced: started %v removed %v", f.started, f.removed)
	}
	// Turned off: removed, with its settings.
	if err := r.Apply(ctx, sftpDesired(3)); err != nil {
		t.Fatal(err)
	}
	if _, on := f.sftp["stackstead-sftp-acc1"]; on {
		t.Fatal("SFTP stayed on after it was turned off")
	}
	if _, err := os.Stat(sp.Settings); !os.IsNotExist(err) {
		t.Fatalf("its settings stayed: %v", err)
	}
}

func TestHealSFTP_RefusesWhatItShouldNotRun(t *testing.T) {
	ctx := context.Background()
	f := newSFTPDocker(t)
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ended := sftpAccess("ended", time.Now().Add(-time.Minute))
	otherVol := sftpAccess("othervol", time.Now().Add(time.Hour))
	otherVol.Volume = "not-a-part-volume"
	badPort := sftpAccess("badport", time.Now().Add(time.Hour))
	badPort.Port = 22
	badID := sftpAccess("../x", time.Now().Add(time.Hour))
	err = r.Apply(ctx, sftpDesired(1, ended, otherVol, badPort, badID))
	if len(f.started) != 0 {
		t.Fatalf("started %v", f.started)
	}
	for _, want := range []string{"not-a-part-volume", "port 22", "../x"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("error %v does not name %q", err, want)
		}
	}
	// One whose time is up is removed even if the state still lists it.
	f.sftp["stackstead-sftp-ended"] = &docker.SFTPContainer{Name: "stackstead-sftp-ended", AccessID: "ended", Running: true}
	_ = r.Heal(ctx)
	if _, on := f.sftp["stackstead-sftp-ended"]; on {
		t.Fatal("an access whose time is up kept running")
	}
}

func TestHealSFTP_StoppedContainerIsMadeAgain(t *testing.T) {
	ctx := context.Background()
	f := newSFTPDocker(t)
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(ctx, sftpDesired(1, sftpAccess("acc1", time.Now().Add(time.Hour)))); err != nil {
		t.Fatal(err)
	}
	f.smu.Lock()
	f.sftp["stackstead-sftp-acc1"].Running = false
	f.smu.Unlock()
	if err := r.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.started) != 2 || !f.sftp["stackstead-sftp-acc1"].Running {
		t.Fatalf("a stopped SFTP container was not made again: %v", f.started)
	}
}

func TestSFTPEvents_AreKeptUntilSent(t *testing.T) {
	ctx := context.Background()
	f := newSFTPDocker(t)
	dir := t.TempDir()
	r, err := agent.NewReconciler(f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(ctx, sftpDesired(1, sftpAccess("acc1", time.Now().Add(time.Hour)))); err != nil {
		t.Fatal(err)
	}
	f.say("stackstead-sftp-acc1", `{"kind":"signin","remote":"203.0.113.9"}`)
	f.say("stackstead-sftp-acc1", `not an event`)
	f.say("stackstead-sftp-acc1", `{"kind":"change","op":"write","path":"/a.txt"}`)
	deadline := time.Now().Add(5 * time.Second)
	for len(r.PendingSFTP()) < 2 && time.Now().Before(deadline) {
		select {
		case <-r.SFTPWaiting():
		case <-time.After(50 * time.Millisecond):
		}
	}
	got := r.PendingSFTP()
	if len(got) != 2 || got[0].Kind != "signin" || got[0].Remote != "203.0.113.9" || got[0].AccessID != "acc1" ||
		got[1].Kind != "change" || got[1].Op != "write" || got[1].Path != "/a.txt" || got[1].At == 0 {
		t.Fatalf("events %+v", got)
	}
	// Kept on disk across a restart until the control server has them.
	r2, err := agent.NewReconciler(f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(r2.PendingSFTP()); n != 2 {
		t.Fatalf("after a restart %d events wait", n)
	}
	if err := r2.AckSFTP(2); err != nil {
		t.Fatal(err)
	}
	if n := len(r2.PendingSFTP()); n != 0 {
		t.Fatalf("%d events wait after they were sent", n)
	}
	// The restarted helper follows from the last line read, not the start.
	if err := r2.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	f.smu.Lock()
	since := f.since["stackstead-sftp-acc1"]
	f.smu.Unlock()
	if since.IsZero() {
		t.Fatal("the restarted helper read the container's output from the start again")
	}
}

// A container this helper was not following (it started again while the
// container ran) is read to its end before it is removed: what was done
// meanwhile still reaches Activity.
func TestHealSFTP_ReadsAContainerItWasNotFollowingBeforeRemovingIt(t *testing.T) {
	ctx := context.Background()
	f := newSFTPDocker(t)
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Left running from before this helper started, and said things since.
	if err := f.StartSFTP(ctx, docker.SFTPSpec{Name: "stackstead-sftp-old1", AccessID: "old1", Hash: "h"}); err != nil {
		t.Fatal(err)
	}
	f.say("stackstead-sftp-old1", `{"kind":"signin","remote":"203.0.113.9"}`)
	f.say("stackstead-sftp-old1", `{"kind":"change","op":"remove","path":"/gone.txt"}`)
	// Turned off meanwhile: not listed any more.
	if err := r.Apply(ctx, sftpDesired(1)); err != nil {
		t.Fatal(err)
	}
	if len(f.removed) != 1 {
		t.Fatalf("removed %v", f.removed)
	}
	got := r.PendingSFTP()
	if len(got) != 2 || got[0].AccessID != "old1" || got[1].Op != "remove" || got[1].Path != "/gone.txt" {
		t.Fatalf("what it said before it was removed was lost: %+v", got)
	}
}
