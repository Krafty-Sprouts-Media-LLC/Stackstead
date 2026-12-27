// Terminals inside a running copy (Phase 9): a docker exec with a terminal,
// as the user the copy's image says it runs as. Only copies Stackstead made
// are opened. The helper runs as root on the server, so it reads the exec's
// echo setting and ends its session through the host's /proc and signals.
package docker

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/holdpipe"
	"github.com/moby/moby/client"
)

// ImageUser is the user the copy runs as: its image's USER ("" means root).
func (d *Driver) ImageUser(ctx context.Context, id string) (string, error) {
	in, err := d.inspectManaged(ctx, id)
	if err != nil {
		return "", err
	}
	return in.Config.User, nil
}

// ImageDir is the copy's working folder: its image's WORKDIR ("" for /).
func (d *Driver) ImageDir(ctx context.Context, id string) (string, error) {
	in, err := d.inspectManaged(ctx, id)
	if err != nil {
		return "", err
	}
	return in.Config.WorkingDir, nil
}

// Fifo makes the hold pipe /tmp/name inside the copy, owned by root with
// mode 0600. The bash hook reads the person's answer to a stopped command
// from it. The copy's root is opened through /proc/<pid>/root, and /tmp is
// resolved inside it with no links followed, so a copy cannot point the
// pipe at a host file (issue #539).
func (d *Driver) Fifo(ctx context.Context, id, name string) (*holdpipe.Pipe, error) {
	in, err := d.inspectManaged(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.State == nil || in.State.Pid == 0 {
		return nil, errors.New("the copy is not running")
	}
	return holdpipe.Make("/proc/"+strconv.Itoa(in.State.Pid)+"/root", "tmp", name)
}

// HasPath reports whether a file exists inside the copy, without running
// anything in it (an image may have no shell at all).
func (d *Driver) HasPath(ctx context.Context, id, path string) bool {
	_, err := d.c.ContainerStatPath(ctx, id, client.ContainerStatPathOptions{Path: path})
	return err == nil
}

// TermSize is the size a shell starts at: what was asked for, within reason,
// and the usual 80 by 24 when nothing was (#2492). A shell one column wide
// prints no prompt at all.
func TermSize(cols, rows int) (int, int) {
	if cols < 1 || rows < 1 {
		return 80, 24
	}
	return min(cols, 1000), min(rows, 1000)
}

// ExecTTY starts cmd as user with a terminal inside the copy id. env is
// added to the copy's own environment.
func (d *Driver) ExecTTY(ctx context.Context, id, user string, cmd, env []string, cols, rows int) (*ExecTerm, error) {
	if _, err := d.inspectManaged(ctx, id); err != nil {
		return nil, err
	}
	cols, rows = TermSize(cols, rows)
	size := client.ConsoleSize{Height: uint(rows), Width: uint(cols)}
	ex, err := d.c.ExecCreate(ctx, id, client.ExecCreateOptions{
		User: user, TTY: true, ConsoleSize: size, Env: env, Cmd: cmd,
		AttachStdin: true, AttachStdout: true, AttachStderr: true,
	})
	if err != nil {
		return nil, err
	}
	att, err := d.c.ExecAttach(ctx, ex.ID, client.ExecAttachOptions{TTY: true, ConsoleSize: size})
	if err != nil {
		return nil, err
	}
	p := &ExecTerm{d: d, id: ex.ID, conn: att.Conn, r: att.Reader}
	// The exec's process id, for its echo and to end it; it is there once
	// Docker has started it.
	for range 20 {
		in, err := d.c.ExecInspect(ctx, ex.ID, client.ExecInspectOptions{})
		if err == nil && in.PID > 0 {
			p.pid = in.PID
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return p, nil
}

// ExecTerm is a docker exec with a terminal.
type ExecTerm struct {
	d    *Driver
	id   string
	pid  int
	conn net.Conn
	r    interface{ Read([]byte) (int, error) }
	once sync.Once
}

// PID is the exec's process id as the host sees it; 0 when unknown.
func (p *ExecTerm) PID() int { return p.pid }

// Read reads the terminal's output.
func (p *ExecTerm) Read(b []byte) (int, error) { return p.r.Read(b) }

// Write types into the terminal.
func (p *ExecTerm) Write(b []byte) (int, error) { return p.conn.Write(b) }

// Resize sets the exec's terminal size.
func (p *ExecTerm) Resize(cols, rows int) error {
	_, err := p.d.c.ExecResize(context.Background(), p.id, client.ExecResizeOptions{Height: uint(rows), Width: uint(cols)})
	return err
}

// Echo reads the echo flag of the exec's terminal.
func (p *ExecTerm) Echo() (bool, error) {
	if p.pid == 0 {
		return true, errors.New("the exec has no process id")
	}
	return ttyEcho(p.pid)
}

// Close hangs up the exec's session, then kills it if it lingers, and
// drops the connection.
func (p *ExecTerm) Close() error {
	p.once.Do(func() {
		if p.pid > 0 {
			endSession(p.pid)
		}
		_ = p.conn.Close()
	})
	return nil
}
