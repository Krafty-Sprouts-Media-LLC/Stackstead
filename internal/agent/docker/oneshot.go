package docker

// One-off containers that stream: restic runs in them (internal/agent/restic.go).
// Each is created, fed stdin, read until it ends, and removed. Secret files
// are copied into the container before it starts (read-only, mode 0400, in
// Docker's root-only storage), so they never appear in its environment or
// command line, and go away with it.

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

// Mount is one mount of a one-off container: a named volume, or a host
// folder (Bind).
type Mount struct {
	Volume   string
	Bind     string
	Target   string
	ReadOnly bool
}

// OneShot is a short-lived container.
type OneShot struct {
	Image       string
	Entrypoint  []string // replaces the image's, when set
	Cmd         []string
	Env         []string // never secrets: use Files
	Files       map[string][]byte
	Mounts      []Mount
	NanoCPUs    int64
	Memory      int64
	BlkioWeight uint16
	Labels      map[string]string
	// User is the user the container runs as ("" for the image's own).
	User string
	// Network is Docker's network mode: empty for the default, or
	// "container:<id>" to share a running container's network (Beside).
	Network string
}

// ExitError is a one-off container that ended with an exit code other than 0.
type ExitError struct {
	Code   int
	Stderr string
	// OutOfMemory is set when its main process was killed for memory
	// (#306): Docker's OOMKilled, or its oom event when the container was
	// already gone. Memory is its cap then, 0 for none.
	OutOfMemory bool
	Memory      int64
}

func (e *ExitError) Error() string {
	if e.OutOfMemory {
		return e.memoryWords()
	}
	if e.Stderr != "" {
		return fmt.Sprintf("ended with exit code %d: %s", e.Code, e.Stderr)
	}
	return fmt.Sprintf("ended with exit code %d", e.Code)
}

// Memory_ says the container ran out of memory, at its cap when it had one:
// "ran out of memory at its 512 MB cap".
func (e *ExitError) memoryWords() string {
	if e.Memory > 0 {
		return "ran out of memory at its " + capWords(e.Memory) + " cap"
	}
	return "ran out of memory"
}

// OutOfMemoryAs is the sentence for a job that ran out of memory: what
// ("The backup") and its cap, or "" when err is not that.
func OutOfMemoryAs(err error, what string) string {
	var ee *ExitError
	if errors.As(err, &ee) && ee.OutOfMemory {
		return what + " " + ee.memoryWords() + "."
	}
	return ""
}

// capWords is a cap as people say it: "512 MB", "1 GB", "1.5 GB".
func capWords(b int64) string {
	if b >= 1<<30 {
		g := float64(b) / (1 << 30)
		if g == float64(int64(g)) {
			return fmt.Sprintf("%.0f GB", g)
		}
		return fmt.Sprintf("%.1f GB", g)
	}
	return fmt.Sprintf("%d MB", (b+(1<<19))>>20)
}

// errNotStarted marks a one-off container that could not start: nothing was
// read from its input yet, so it can be tried again.
type errNotStarted struct{ err error }

func (e errNotStarted) Error() string { return "could not start the container: " + e.err.Error() }
func (e errNotStarted) Unwrap() error { return e.err }

// RunOnce runs o, streaming stdin (when not nil) in and stdout out, and gives
// the last 4 KiB of stderr. When reading stdin fails, the container is killed
// and the error returned, so a half-fed input never counts as whole.
//
// Not every kernel can weigh disk use, and Docker finds out only when the
// container starts, so one that does not start is tried once more without a
// disk weight (as the builder does).
func (d *Driver) RunOnce(ctx context.Context, o OneShot, stdin io.Reader, stdout io.Writer) (string, error) {
	stderr, err := d.runOnce(ctx, o, stdin, stdout)
	var ns errNotStarted
	if errors.As(err, &ns) && o.BlkioWeight != 0 && ctx.Err() == nil {
		o.BlkioWeight = 0
		return d.runOnce(ctx, o, stdin, stdout)
	}
	return stderr, err
}

func (d *Driver) runOnce(ctx context.Context, o OneShot, stdin io.Reader, stdout io.Writer) (string, error) {
	labels := managedLabels(o.Labels)
	labels[LabelOneOff] = "true"
	cfg := &container.Config{Image: o.Image, Cmd: o.Cmd, Env: o.Env, Labels: labels, User: o.User,
		AttachStdout: true, AttachStderr: true, AttachStdin: stdin != nil, OpenStdin: stdin != nil, StdinOnce: stdin != nil}
	if len(o.Entrypoint) > 0 {
		cfg.Entrypoint = o.Entrypoint
	}
	// Nothing kept in Docker's log: a restore's restic dump prints the whole
	// database, which would otherwise sit under /var/lib/docker (twice the
	// disk, and a plain copy of the data) until the container goes (#1290).
	// The output is streamed through the attach below, never read back.
	hc := &container.HostConfig{LogConfig: container.LogConfig{Type: "none"}}
	hc.NanoCPUs = o.NanoCPUs
	hc.Memory = o.Memory
	hc.BlkioWeight = o.BlkioWeight
	hc.NetworkMode = container.NetworkMode(o.Network)
	for _, m := range o.Mounts {
		if m.Bind == "" {
			if err := d.madeManaged(ctx, m.Volume); err != nil {
				return "", err
			}
		}
		mm := mount.Mount{Type: mount.TypeVolume, Source: m.Volume, Target: m.Target, ReadOnly: m.ReadOnly}
		if m.Bind != "" {
			mm.Type, mm.Source = mount.TypeBind, m.Bind
		}
		hc.Mounts = append(hc.Mounts, mm)
	}
	res, err := d.c.ContainerCreate(ctx, client.ContainerCreateOptions{Config: cfg, HostConfig: hc})
	if err != nil {
		return "", fmt.Errorf("could not create the container: %w", err)
	}
	id := res.ID
	defer func() {
		// Its anonymous volumes go with it (#227); named volumes stay.
		_, _ = d.c.ContainerRemove(context.WithoutCancel(ctx), id, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	}()
	if len(o.Files) > 0 {
		if err := d.copySecretFiles(ctx, id, o.Files); err != nil {
			return "", err
		}
	}
	att, err := d.c.ContainerAttach(ctx, id, client.ContainerAttachOptions{Stream: true, Stdin: stdin != nil, Stdout: true, Stderr: true})
	if err != nil {
		return "", fmt.Errorf("could not attach to the container: %w", err)
	}
	defer att.Close()
	// When its time runs out, the stream is closed, so a one-off that prints
	// nothing more (a restic stalled on its storage) still ends then (#1290).
	stop := context.AfterFunc(ctx, att.Close)
	defer stop()
	w := d.c.ContainerWait(ctx, id, client.ContainerWaitOptions{Condition: container.WaitConditionNextExit})
	if _, err := d.c.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		return "", errNotStarted{err}
	}
	stdinErr := make(chan error, 1)
	if stdin != nil {
		go func() {
			_, err := io.Copy(att.Conn, stdin)
			if err != nil {
				_, _ = d.c.ContainerKill(context.WithoutCancel(ctx), id, client.ContainerKillOptions{Signal: "KILL"})
			} else {
				_ = att.CloseWrite()
			}
			stdinErr <- err
		}()
	} else {
		stdinErr <- nil
	}
	stderr := &tailBuffer{}
	if stdout == nil {
		stdout = io.Discard
	}
	_, copyErr := stdcopy.StdCopy(stdout, stderr, att.Reader)
	if err := ctx.Err(); err != nil {
		return stderr.String(), err // the deferred remove stops it
	}
	if copyErr != nil {
		// Whoever reads the output stopped (pg_restore reading only a dump's
		// table of contents): nothing reads the container's output any more,
		// so it would block on it until the job's time ran out (#1268).
		// The attach stream is closed first: while the daemon is blocked
		// writing to it, a kill can wait on it too.
		att.Close()
		kctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		_, _ = d.c.ContainerKill(kctx, id, client.ContainerKillOptions{Signal: "KILL"})
		cancel()
	}
	code := -1
	select {
	case r := <-w.Result:
		code = int(r.StatusCode)
	case err := <-w.Error:
		return stderr.String(), err
	case <-ctx.Done():
		return stderr.String(), ctx.Err()
	}
	if err := <-stdinErr; err != nil {
		return stderr.String(), fmt.Errorf("the input stopped: %w", err)
	}
	if copyErr != nil {
		return stderr.String(), copyErr
	}
	if code != 0 {
		return stderr.String(), &ExitError{Code: code, Stderr: stderr.String(), OutOfMemory: d.killedForMemory(ctx, id, code, o.Memory > 0), Memory: o.Memory}
	}
	return stderr.String(), nil
}

// killedForMemory reports whether a one-off that ended was killed for
// memory: Docker's OOMKilled while the container is still there, or its
// oom event, which may come just after the exit (#306). Docker can report
// the exit before it sets OOMKilled (#1569), so an exit 137 (the kill
// signal) that is not yet marked is asked about again for a short while,
// by inspect and by the event, before it is called something else.
// Docker sometimes never sets it (#1667): see oomVerdict for capped.
func (d *Driver) killedForMemory(ctx context.Context, id string, code int, capped bool) bool {
	inspect := func() (killed, known bool) {
		in, err := d.c.ContainerInspect(context.WithoutCancel(ctx), id, client.ContainerInspectOptions{})
		if err != nil || in.Container.State == nil {
			return false, false
		}
		return in.Container.State.OOMKilled, true
	}
	return oomVerdict(code, inspect, func() bool { return d.oomSaid(id) }, capped, 20, 100*time.Millisecond)
}

// oomVerdict decides whether an exit was for memory. A marked container
// is. For an exit 137 not yet marked, or a container already gone, it asks
// again up to tries times, step apart; any other exit is not for memory.
//
// Docker sometimes never sets OOMKilled for a kill that was for memory
// (#1667): its memory event is lost when the container's cgroup goes as
// fast as its process, so asking again cannot help. Stackstead never kills
// a one-off whose exit it then reads (its own kills return another error
// first), so an exit 137 of a one-off with a memory cap (capped) that
// Docker never marked is called out of memory once the asking is over.
func oomVerdict(code int, inspect func() (killed, known bool), said func() bool, capped bool, tries int, step time.Duration) bool {
	for i := 0; ; i++ {
		killed, known := inspect()
		if killed || said() {
			return true
		}
		if known && code != 137 {
			return false
		}
		if i >= tries {
			return capped && code == 137
		}
		time.Sleep(step)
	}
}

// copySecretFiles puts files into a created container, read-only for root.
func (d *Driver) copySecretFiles(ctx context.Context, id string, files map[string][]byte) error {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for p := range files {
		names = append(names, p)
	}
	sort.Strings(names)
	dirs := map[string]bool{}
	for _, p := range names {
		p = path.Clean("/" + p)
		for dir := path.Dir(p); dir != "/" && !dirs[dir]; dir = path.Dir(dir) {
			dirs[dir] = true
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: dir[1:] + "/", Mode: 0o700}); err != nil {
				return err
			}
		}
		b := files[p]
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: p[1:], Mode: 0o400, Size: int64(len(b))}); err != nil {
			return err
		}
		if _, err := tw.Write(b); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if _, err := d.c.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: "/", Content: &buf}); err != nil {
		return fmt.Errorf("could not copy files into the container: %w", err)
	}
	return nil
}

// HasImage reports whether an image is already on this server.
func (d *Driver) HasImage(ctx context.Context, ref string) bool {
	_, err := d.c.ImageInspect(ctx, ref)
	return err == nil
}

// RemoveVolume removes a volume Stackstead made (#587): one it did not make
// is refused, as EnsureVolume refuses it, and one already gone is done. A
// volume a container uses is not removed.
func (d *Driver) RemoveVolume(ctx context.Context, name string) error {
	in, err := d.c.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if in.Volume.Labels[LabelManaged] != "true" {
		return fmt.Errorf("volume %s: %w", name, ErrNotManaged)
	}
	_, err = d.c.VolumeRemove(ctx, name, client.VolumeRemoveOptions{})
	return err
}

// IsNotFound says err is Docker's "no such volume, container or image".
func IsNotFound(err error) bool { return cerrdefs.IsNotFound(err) }

// VolumeDir is where a named volume's files are on the server.
func (d *Driver) VolumeDir(ctx context.Context, name string) (string, error) {
	in, err := d.c.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if err != nil {
		return "", err
	}
	return in.Volume.Mountpoint, nil
}

// Beside is what a one-off container needs to work beside a running
// container: its image, its named volumes at the same places, and its
// network, so a program in it sees the same files at the same paths and
// reaches the container's own 127.0.0.1. Nothing else of the container
// comes with it: no bind mount (a spool folder), no environment.
type Beside struct {
	Image   string
	Volumes []Mount
	Network string
	// Password is the container's POSTGRES_PASSWORD, when it has one, for
	// a secret file of the one-off (never its environment).
	Password string
}

// Beside describes the running managed container name for a one-off that
// works beside it.
func (d *Driver) Beside(ctx context.Context, name string) (Beside, error) {
	in, err := d.inspectManaged(ctx, name)
	if err != nil {
		return Beside{}, err
	}
	if in.State == nil || !in.State.Running {
		return Beside{}, errors.New("the container is not running")
	}
	b := Beside{Image: in.Image, Network: "container:" + in.ID}
	for _, m := range in.Mounts {
		if m.Type == mount.TypeVolume && m.Name != "" {
			b.Volumes = append(b.Volumes, Mount{Volume: m.Name, Target: m.Destination, ReadOnly: !m.RW})
		}
	}
	if in.Config != nil {
		for _, e := range in.Config.Env {
			if v, ok := strings.CutPrefix(e, "POSTGRES_PASSWORD="); ok {
				b.Password = v
			}
		}
	}
	return b, nil
}

// madeManaged makes the named volume, labelled as Stackstead's, when it does
// not exist yet; one that exists is left as it is, whoever made it. A volume
// a one-off mounts is otherwise made by Docker with no labels, and the app's
// first deploy then refuses it as "not created by Stackstead" (#1685): a
// backup runs before the first deploy when "backed up every night" is on.
func (d *Driver) madeManaged(ctx context.Context, name string) error {
	if _, err := d.c.VolumeInspect(ctx, name, client.VolumeInspectOptions{}); err == nil {
		return nil
	} else if !cerrdefs.IsNotFound(err) {
		return err
	}
	_, err := d.c.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name, Labels: managedLabels(nil)})
	return err
}
