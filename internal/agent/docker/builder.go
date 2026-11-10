// The builder container's side of the Docker driver: the one privileged
// container Stackstead starts, how its state is read, and a connection to
// the BuildKit inside it.
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"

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
	go func() {
		var stderr tailBuffer
		_, err := stdcopy.StdCopy(pw, &stderr, resp.Reader)
		if msg := strings.TrimSpace(stderr.String()); msg != "" && err == nil {
			err = fmt.Errorf("%s: %s", strings.Join(cmd, " "), msg)
		}
		_ = pw.CloseWithError(err) // nil reads as the end of the output
	}()
	return &execConn{Conn: resp.Conn, out: pr, close: resp.Close}, nil
}

// execConn is a command's input and output as one connection.
type execConn struct {
	net.Conn // the command's input, and the deadlines
	out      *io.PipeReader
	close    func()
}

func (c *execConn) Read(p []byte) (int, error) { return c.out.Read(p) }

// Close ends the command's input and output. The command sees its input
// close and exits.
func (c *execConn) Close() error {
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
