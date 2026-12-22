// The builder container's side of the Docker driver: the one privileged
// container Stackstead starts, how its state is read, and a connection to
// the BuildKit inside it.
package docker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// What the builder gets of the server when apps want it too: a quarter of an
// app's CPU weight and the lowest disk weight Docker's default scale allows
// builds to keep working with.
const (
	builderCPUShares   = 256
	builderBlkioWeight = 100
)

// StartBuilder creates and starts the builder container: privileged (BuildKit
// runs build steps in containers of its own), with s.CPU and s.MemoryBytes as
// hard limits, no swap beyond its memory, and a low share of CPU and disk
// when the server is busy. It has no restart policy: the helper restarts it,
// so a restart cannot hide that it ran out of memory. Nothing in a desired
// state reaches this; only the helper's builder calls it.
//
// Not every kernel can weigh disk use (it takes an I/O scheduler that does),
// and Docker finds out only when the container starts. A builder without a
// disk weight is better than no builder, so a failed start is tried once more
// without it.
func (d *Driver) StartBuilder(ctx context.Context, s proto.DesiredService, name string) (string, error) {
	id, err := d.startBuilder(ctx, s, name, builderBlkioWeight)
	if err != nil && ctx.Err() == nil {
		if id2, err2 := d.startBuilder(ctx, s, name, 0); err2 == nil {
			return id2, nil
		}
	}
	return id, err
}

// startBuilder is one attempt at StartBuilder. It leaves no container behind
// when it fails.
func (d *Driver) startBuilder(ctx context.Context, s proto.DesiredService, name string, diskWeight uint16) (string, error) {
	id, err := d.createWith(ctx, s, name, s.Command, nil, false, func(hc *container.HostConfig) {
		hc.Privileged = true
		hc.MemorySwap = s.MemoryBytes
		hc.CPUShares = builderCPUShares
		hc.BlkioWeight = diskWeight
	})
	if err != nil {
		return "", err
	}
	if _, err := d.c.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		_, _ = d.c.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true})
		return "", fmt.Errorf("could not start %s: %w", name, err)
	}
	return id, nil
}

// BuilderState reads the builder container's state by name. A container that
// does not exist is an answer, not an error; one Stackstead did not create
// is refused.
func (d *Driver) BuilderState(ctx context.Context, name string) (proto.BuilderState, error) {
	in, err := d.inspectManaged(ctx, name)
	if cerrdefs.IsNotFound(err) {
		return proto.BuilderState{}, nil
	}
	if err != nil {
		return proto.BuilderState{}, err
	}
	st := proto.BuilderState{Exists: true, Spec: in.Config.Labels[labelBuilderSpec]}
	if in.State != nil {
		st.Running, st.OutOfMemory = in.State.Running, in.State.OOMKilled
	}
	return st, nil
}

// labelBuilderSpec is agent.LabelBuilderSpec; the helper's package cannot be
// imported from here.
const labelBuilderSpec = "stackstead.spec"

// Dial runs cmd inside the container and returns its input and output as a
// connection: what is written goes to the command's input, what is read is
// its output. Reading ends when the command does; what it wrote to its error
// output is in the error then.
func (d *Driver) Dial(ctx context.Context, name string, cmd []string) (net.Conn, error) {
	if _, err := d.inspectManaged(ctx, name); err != nil {
		return nil, err
	}
	ex, err := d.c.ExecCreate(ctx, name, client.ExecCreateOptions{AttachStdin: true, AttachStdout: true, AttachStderr: true, Cmd: cmd})
	if err != nil {
		return nil, err
	}
	resp, err := d.c.ExecAttach(ctx, ex.ID, client.ExecAttachOptions{})
	if err != nil {
		return nil, err
	}
	// Without a terminal Docker sends both outputs down one stream, framed.
	// Take them apart: the output is the connection, the errors are kept.
	pr, pw := io.Pipe()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		var stderr tailBuffer
		_, err := stdcopy.StdCopy(pw, &stderr, resp.Reader)
		if msg := strings.TrimSpace(stderr.String()); msg != "" && err == nil {
			err = fmt.Errorf("%s: %s", strings.Join(cmd, " "), msg)
		}
		_ = pw.CloseWithError(err) // nil reads as the end of the output
	}()
	return &execConn{Conn: resp.Conn, out: pr, close: resp.Close, closeWrite: resp.CloseWrite, ended: ended}, nil
}

// execConn is a command's input and output as one connection.
type execConn struct {
	net.Conn // the command's input, and the deadlines
	out      *io.PipeReader
	close    func()
	// closeWrite ends the command's input only; ended closes when the
	// command's output has ended.
	closeWrite func() error
	ended      <-chan struct{}
}

// execEndWait is how long Close lets the command end by itself.
const execEndWait = 3 * time.Second

func (c *execConn) Read(p []byte) (int, error) { return c.out.Read(p) }

// Close ends the command's input, waits for the command to exit and for
// Docker to finish writing its output, and only then closes the attach.
// Closing it while Docker still writes makes dockerd log "exec attach
// failed: broken pipe" every time (#889). A command that does not end in
// execEndWait is cut off.
func (c *execConn) Close() error {
	if c.closeWrite != nil {
		_ = c.closeWrite()
		select {
		case <-c.ended:
		case <-time.After(execEndWait):
		}
	}
	c.close()
	return c.out.Close()
}

// tailBuffer keeps the last few kilobytes written to it.
type tailBuffer struct{ b []byte }

const tailBufferSize = 4 << 10

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > tailBufferSize {
		t.b = t.b[len(t.b)-tailBufferSize:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.b) }

// LoadImage adds the images in a docker save archive to Docker, with their
// tags. Docker answers with a stream of messages; an error is one of them.
func (d *Driver) LoadImage(ctx context.Context, archive io.Reader) error {
	res, err := d.c.ImageLoad(ctx, archive, client.ImageLoadWithQuiet(true))
	if err != nil {
		return err
	}
	defer func() { _ = res.Close() }()
	dec := json.NewDecoder(res)
	for {
		var m struct {
			Error string `json:"error"`
		}
		if err := dec.Decode(&m); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		if m.Error != "" {
			return errors.New(m.Error)
		}
	}
}

// ImageID is the ID of the image ref names: what a container can be started
// from even after the tag moves.
func (d *Driver) ImageID(ctx context.Context, ref string) (string, error) {
	in, err := d.c.ImageInspect(ctx, ref)
	if err != nil {
		return "", err
	}
	return in.ID, nil
}

// SaveImage writes an image as a docker save archive.
func (d *Driver) SaveImage(ctx context.Context, ref string) (io.ReadCloser, error) {
	return d.c.ImageSave(ctx, []string{ref})
}

// TagImage names the image id as tag.
func (d *Driver) TagImage(ctx context.Context, id, tag string) error {
	_, err := d.c.ImageTag(ctx, client.ImageTagOptions{Source: id, Target: tag})
	return err
}

// LayerChains lists the chain IDs of the layers of every image Docker has:
// what a copy of another image to this server can leave out.
func (d *Driver) LayerChains(ctx context.Context) ([]string, error) {
	list, err := d.c.ImageList(ctx, client.ImageListOptions{})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, img := range list.Items {
		in, err := d.c.ImageInspect(ctx, img.ID)
		if err != nil {
			continue
		}
		for _, c := range chainIDs(in.RootFS.Layers) {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// chainIDs gives each layer's chain ID from the layers' diff IDs.
func chainIDs(diffIDs []string) []string {
	out := make([]string, 0, len(diffIDs))
	for i, id := range diffIDs {
		if i == 0 {
			out = append(out, id)
			continue
		}
		h := sha256.Sum256([]byte(out[i-1] + " " + id))
		out = append(out, "sha256:"+hex.EncodeToString(h[:]))
	}
	return out
}

// PushImage pushes the image local to a registry as remote. The login goes
// in the request to Docker for this push only; it is never written to
// Docker's config. Tags never change once pushed: a tag already in the
// registry is refused, and so is :latest (or no tag).
func (d *Driver) PushImage(ctx context.Context, local, remote string, auth proto.RegistryAuth) error {
	slash := strings.LastIndex(remote, "/")
	colon := strings.LastIndex(remote, ":")
	if colon <= slash || remote[colon+1:] == "latest" {
		return errors.New("an image is pushed under its own tag, never :latest")
	}
	b, err := json.Marshal(map[string]string{"username": auth.Username, "password": auth.Password, "serveraddress": auth.Server})
	if err != nil {
		return err
	}
	enc := base64.URLEncoding.EncodeToString(b)
	if _, err := d.c.DistributionInspect(ctx, remote, client.DistributionInspectOptions{EncodedRegistryAuth: enc}); err == nil {
		return errors.New(remote + " is already in the registry; a pushed tag never changes")
	}
	if _, err := d.c.ImageTag(ctx, client.ImageTagOptions{Source: local, Target: remote}); err != nil {
		return err
	}
	// Only the registry's name for it goes; the image stays under its own.
	defer func() { _, _ = d.c.ImageRemove(context.WithoutCancel(ctx), remote, client.ImageRemoveOptions{}) }()
	res, err := d.c.ImagePush(ctx, remote, client.ImagePushOptions{RegistryAuth: enc})
	if err != nil {
		return err
	}
	defer func() { _ = res.Close() }()
	return res.Wait(ctx)
}

// ExecIn runs cmd in the running container name, with stdin (or none) and
// stdout, and gives what it wrote to stderr (its last 4 KiB). A command that
// ends with another exit code than 0 is an error.
func (d *Driver) ExecIn(ctx context.Context, name string, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
	// Docker stops nothing it runs this way when the caller gives up: run
	// under a shell that notes its process, so it can be stopped (#1957).
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	pidFile := "/tmp/stackstead-exec-" + hex.EncodeToString(b) + ".pid"
	wrapped := append([]string{"sh", "-c", `find /tmp -maxdepth 1 -name 'stackstead-exec-*.pid' -mmin +1440 -delete 2>/dev/null; echo $$ > ` + pidFile + `; exec "$@"`, "sh"}, cmd...)
	out, err := d.execStream(ctx, name, wrapped, stdin, stdout, pidFile)
	if err != nil && errors.Is(err, errNoShell) {
		// A container with no shell runs it as it is, as before.
		return d.execStream(ctx, name, cmd, stdin, stdout, "")
	}
	return out, err
}

// errNoShell is a container that has no sh to run a command under.
var errNoShell = errors.New("no shell in the container")

// execStream is ExecIn for cmd as given; pidFile, when set, is where cmd's
// process is noted, to stop it when ctx ends first.
func (d *Driver) execStream(ctx context.Context, name string, cmd []string, stdin io.Reader, stdout io.Writer, pidFile string) (string, error) {
	ex, err := d.c.ExecCreate(ctx, name, client.ExecCreateOptions{AttachStdin: stdin != nil, AttachStdout: true, AttachStderr: true, Cmd: cmd})
	if err != nil {
		return "", err
	}
	if pidFile != "" {
		defer func() {
			if ctx.Err() != nil {
				d.stopExec(name, pidFile)
			}
		}()
	}
	resp, err := d.c.ExecAttach(ctx, ex.ID, client.ExecAttachOptions{})
	if err != nil {
		return "", err
	}
	defer resp.Close()
	// The attached stream does not end with ctx by itself.
	stop := context.AfterFunc(ctx, resp.Close)
	defer stop()
	if stdin != nil {
		go func() {
			_, _ = io.Copy(resp.Conn, stdin)
			_ = resp.CloseWrite()
		}()
	}
	stderr := &tailBuffer{} // its last 4 KiB
	if _, err := stdcopy.StdCopy(stdout, stderr, resp.Reader); err != nil {
		return stderr.String(), err
	}
	in, err := d.c.ExecInspect(context.WithoutCancel(ctx), ex.ID, client.ExecInspectOptions{})
	if err != nil {
		return stderr.String(), err
	}
	// sh: not found (126/127) before anything ran: the container has no shell.
	if pidFile != "" && (in.ExitCode == 126 || in.ExitCode == 127) && strings.Contains(stderr.String(), "sh") && !strings.Contains(stderr.String(), "stackstead-exec") {
		return stderr.String(), errNoShell
	}
	if in.ExitCode != 0 {
		return stderr.String(), fmt.Errorf("%s ended with exit code %d", cmd[0], in.ExitCode)
	}
	return stderr.String(), nil
}

// stopExec stops the process noted in pidFile inside container name: TERM,
// then KILL after 10 seconds if it is still there (#1957).
func (d *Driver) stopExec(name, pidFile string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	script := `p=$(cat ` + pidFile + ` 2>/dev/null) || exit 0; kill -TERM "$p" 2>/dev/null; i=0; while kill -0 "$p" 2>/dev/null && [ $i -lt 10 ]; do sleep 1; i=$((i+1)); done; kill -KILL "$p" 2>/dev/null; rm -f ` + pidFile
	ex, err := d.c.ExecCreate(ctx, name, client.ExecCreateOptions{Cmd: []string{"sh", "-c", script}})
	if err != nil {
		return
	}
	if _, err := d.c.ExecStart(ctx, ex.ID, client.ExecStartOptions{Detach: true}); err != nil {
		return
	}
	for ctx.Err() == nil {
		in, err := d.c.ExecInspect(ctx, ex.ID, client.ExecInspectOptions{})
		if err != nil || !in.Running {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}
