// A terminal on the server itself, as the stackstead user, in a new pseudo
// terminal. The shell gets a small clean environment, never the helper's
// own, so nothing the helper knows leaks into it.
package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"golang.org/x/sys/unix"
)

// HostShell starts s.Cmd on this server as s.User in a new terminal.
func HostShell(_ context.Context, s TermSpec) (TermProc, error) {
	if len(s.Cmd) == 0 {
		return nil, errors.New("nothing to run")
	}
	u, err := user.Lookup(s.User)
	if err != nil {
		return nil, errors.New("the " + s.User + " user is missing on this server; restart the helper to make it")
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	cmd := exec.Command(s.Cmd[0], s.Cmd[1:]...)
	cmd.Dir = u.HomeDir
	if _, err := os.Stat(u.HomeDir); err != nil {
		cmd.Dir = "/"
	}
	cmd.Env = append([]string{
		"HOME=" + u.HomeDir, "USER=" + u.Username, "LOGNAME=" + u.Username, "SHELL=" + s.Cmd[0],
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8",
	}, s.Env...)
	attrs := &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if uid != os.Geteuid() {
		var groups []uint32
		if ids, err := u.GroupIds(); err == nil {
			for _, g := range ids {
				if n, err := strconv.Atoi(g); err == nil {
					groups = append(groups, uint32(n))
				}
			}
		}
		attrs.Credential = &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: groups}
	}
	cols, rows := docker.TermSize(s.Cols, s.Rows)
	f, err := pty.StartWithAttrs(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}, attrs)
	if err != nil {
		return nil, err
	}
	p := &hostProc{f: f, cmd: cmd, exited: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(p.exited) }()
	return p, nil
}

// hostProc is a shell in a pseudo terminal on the server.
type hostProc struct {
	f      *os.File
	cmd    *exec.Cmd
	exited chan struct{}
}

func (p *hostProc) Read(b []byte) (int, error) {
	n, err := p.f.Read(b)
	if err != nil && errors.Is(err, syscall.EIO) {
		err = os.ErrClosed // the shell ended: Linux says EIO on the terminal
	}
	return n, err
}

func (p *hostProc) Write(b []byte) (int, error) { return p.f.Write(b) }

// PID is the shell's process id.
func (p *hostProc) PID() int { return p.cmd.Process.Pid }

// Resize sets the terminal's size.
func (p *hostProc) Resize(cols, rows int) error {
	return pty.Setsize(p.f, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

// Echo reads the terminal's echo flag. The master side shares the
// settings of the terminal the shell uses.
func (p *hostProc) Echo() (bool, error) {
	var on bool
	var ierr error
	rc, err := p.f.SyscallConn()
	if err != nil {
		return true, err
	}
	err = rc.Control(func(fd uintptr) {
		t, e := unix.IoctlGetTermios(int(fd), unix.TCGETS)
		if e != nil {
			ierr = e
			return
		}
		on = echoing(t)
	})
	if err == nil {
		err = ierr
	}
	return on, err
}

// Close hangs up the shell's session, then kills it if it lingers.
func (p *hostProc) Close() error {
	if p.cmd.Process != nil {
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGHUP)
		select {
		case <-p.exited:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
		}
	}
	return p.f.Close()
}

// echoing reports whether typed keys are shown: false only at a password
// prompt (whole lines, echo off). A line editor turns echo off too but shows
// keys itself (docker.echoing says the same for app terminals).
func echoing(t *unix.Termios) bool {
	return t.Lflag&unix.ECHO != 0 || t.Lflag&unix.ICANON == 0
}
