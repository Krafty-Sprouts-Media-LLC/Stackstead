// The hold pipe on Linux, where helpers run: handles opened with openat2 and
// O_PATH, so no step follows a link the shell's user planted.
package holdpipe

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

// Pipe is a hold pipe the helper made and keeps a handle on. The zero of a
// *Pipe (nil) is no pipe: answering it fails and closing it does nothing.
type Pipe struct {
	mu     sync.Mutex
	dir    int // O_PATH handle on the folder the pipe is in
	fd     int // O_PATH handle on the pipe itself
	name   string
	dev    uint64
	ino    uint64
	closed bool
}

// Make makes the pipe name, mode 0600, in the folder dir under root. root
// is trusted and opened as given (a copy's /proc/<pid>/root, or the server's
// temporary folder); dir is resolved inside root and must not contain any
// link, so a copy cannot point it outside itself.
func Make(root, dir, name string) (*Pipe, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return nil, errors.New("not a pipe name: " + strconv.Quote(name))
	}
	rfd, err := unix.Open(root, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: root, Err: err}
	}
	defer func() { _ = unix.Close(rfd) }()
	dfd, err := unix.Openat2(rfd, dir, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_IN_ROOT | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS,
	})
	if err != nil {
		return nil, &os.PathError{Op: "openat2", Path: dir, Err: err}
	}
	p, err := makeIn(dfd, name)
	if err != nil {
		_ = unix.Close(dfd)
		return nil, err
	}
	return p, nil
}

// makeIn makes and opens the pipe in the folder handle dfd.
func makeIn(dfd int, name string) (*Pipe, error) {
	// mknod never follows a link in its last part: a name already taken
	// (by a link or anything else) fails here.
	if err := unix.Mkfifoat(dfd, name, 0o600); err != nil {
		return nil, &os.PathError{Op: "mkfifo", Path: name, Err: err}
	}
	fd, err := unix.Openat(dfd, name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: name, Err: err}
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	// Swapped between being made and being opened: a link, a file, or a
	// pipe someone else made.
	if st.Mode&unix.S_IFMT != unix.S_IFIFO || int(st.Uid) != os.Geteuid() {
		_ = unix.Close(fd)
		return nil, ErrMoved
	}
	return &Pipe{dir: dfd, fd: fd, name: name, dev: st.Dev, ino: st.Ino}, nil
}

// same reports whether the pipe's name still leads to the pipe itself.
func (p *Pipe) same() bool {
	var st unix.Stat_t
	if err := unix.Fstatat(p.dir, p.name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return false
	}
	return st.Dev == p.dev && st.Ino == p.ino
}

// Check fails when the pipe was closed or its name was replaced.
func (p *Pipe) Check() error {
	if p == nil {
		return errors.New("no hold pipe")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.check()
}

func (p *Pipe) check() error {
	if p.closed {
		return errors.New("the hold pipe is closed")
	}
	if !p.same() {
		return ErrMoved
	}
	return nil
}

// Give hands the pipe to uid and gid (the shell's user), so only that user
// and root can open it. It changes the pipe through its handle, never
// through its name, and fails if the name was replaced.
func (p *Pipe) Give(uid, gid int) error {
	if p == nil {
		return errors.New("no hold pipe")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.check(); err != nil {
		return err
	}
	if uid == os.Geteuid() && gid == os.Getegid() {
		return nil
	}
	return unix.Fchownat(p.fd, "", uid, gid, unix.AT_EMPTY_PATH)
}

// Answer writes the person's answer into the pipe without waiting: the hook
// opened it before asking, so a reader is there; if not, nothing waits. The
// write goes through the pipe's own handle. If the pipe's name was replaced
// the hook is told "no" and Answer fails, so the held command does not run.
func (p *Pipe) Answer(run bool) error {
	if p == nil {
		return errors.New("no hold pipe")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("the hold pipe is closed")
	}
	// Reopening the O_PATH handle through /proc/self/fd opens the same
	// pipe, by its handle, not by any name in the shell's folder.
	w, err := unix.Open("/proc/self/fd/"+strconv.Itoa(p.fd), unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(w) }()
	var st unix.Stat_t
	if err := unix.Fstat(w, &st); err != nil || st.Dev != p.dev || st.Ino != p.ino {
		return ErrMoved
	}
	a := "n\n"
	moved := !p.same()
	if run && !moved {
		a = "y\n"
	}
	if _, err := unix.Write(w, []byte(a)); err != nil {
		return err
	}
	if moved {
		return ErrMoved
	}
	return nil
}

// Close removes the pipe, if its name still leads to it, and lets go of
// its handles. It is safe to call more than once.
func (p *Pipe) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.closed = true
	if p.same() {
		_ = unix.Unlinkat(p.dir, p.name, 0)
	}
	_ = unix.Close(p.fd)
	_ = unix.Close(p.dir)
}
